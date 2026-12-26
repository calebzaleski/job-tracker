"""Reads and writes applications.csv. The file is reread every time, so hand edits show up."""
import csv
import io
import os
import re
import shutil
import tempfile
import threading
import uuid
from datetime import date, datetime
from pathlib import Path

FIELDS = ["id", "company", "role", "status", "deadline", "date_applied", "job_url",
          "company_url", "location", "pay", "contact", "notes"]
DATE_FIELDS = ("deadline", "date_applied")
STATUSES = ["Saved", "Applying", "Applied", "Online test", "Interview", "Final round",
            "Offer", "Accepted", "Rejected", "No reply", "Withdrawn"]
CLOSED = {"Accepted", "Rejected", "No reply", "Withdrawn"}
NOT_SENT = {"Saved", "Applying"}  # only these can miss an application deadline
KEEP_BACKUPS = 50


class StoreError(Exception):
    """The CSV can't be read safely, so nothing is written over it."""


def parse_date(text):
    """Returns YYYY-MM-DD, or None. Spreadsheets like to turn dates into 1/5/27."""
    text = text.strip()
    for fmt in ("%Y-%m-%d", "%m/%d/%Y", "%m/%d/%y"):
        try:
            return datetime.strptime(text, fmt).date().isoformat()
        except ValueError:
            pass
    return None


def tidy_status(text):
    for status in STATUSES:
        if status.lower() == text.strip().lower():
            return status
    return text.strip() or "Saved"


class Store:
    def __init__(self, folder):
        self.path = Path(folder) / "applications.csv"
        self.backups = Path(folder) / "backups"
        self.lock = threading.RLock()

    # ---- the file

    def _read(self):
        """Returns (columns, rows). Columns the app doesn't know are kept."""
        if not self.path.exists():
            self._write(FIELDS, [])
        raw = self.path.read_bytes()
        try:
            text = raw.decode("utf-8-sig")
        except UnicodeDecodeError:
            text = raw.decode("cp1252", errors="replace")
        if not text.strip():
            return list(FIELDS), []
        reader = csv.DictReader(io.StringIO(text, newline=""))
        header = [h.strip() for h in reader.fieldnames or []]
        if "company" not in header or len(set(header)) != len(header):
            raise StoreError("applications.csv needs a first row of column names, each used once, "
                             "including 'company'. Fix it or restore a copy from data/backups.")
        reader.fieldnames = header
        columns = header + [f for f in FIELDS if f not in header]
        rows, seen, changed = [], set(), False
        for number, raw_row in enumerate(reader, start=2):
            if None in raw_row:
                raise StoreError(f"Row {number} of applications.csv has too many columns. "
                                 "Text that contains a comma needs \"quotes\" around it.")
            row = {c: (raw_row.get(c) or "") for c in columns}
            if not any(v.strip() for v in row.values()):
                continue
            if not row["id"].strip() or row["id"] in seen:  # typed or copied by hand
                row["id"] = uuid.uuid4().hex[:8]
                changed = True
            seen.add(row["id"])
            for field in DATE_FIELDS:
                row[field] = parse_date(row[field]) or row[field].strip()
            row["status"] = tidy_status(row["status"])
            rows.append(row)
        if changed:
            self._write(columns, rows)
        return columns, rows

    def _write(self, columns, rows):
        self.path.parent.mkdir(parents=True, exist_ok=True)
        if self.path.exists():
            self.backups.mkdir(exist_ok=True)
            stamp = datetime.now().strftime("%Y%m%d-%H%M%S-%f")
            shutil.copy2(self.path, self.backups / f"applications-{stamp}.csv")
            for old in sorted(self.backups.glob("applications-*.csv"))[:-KEEP_BACKUPS]:
                old.unlink()
        fd, temp = tempfile.mkstemp(dir=self.path.parent, prefix=".applications-")
        try:
            with os.fdopen(fd, "w", newline="", encoding="utf-8-sig") as file:
                writer = csv.DictWriter(file, fieldnames=columns)
                writer.writeheader()
                writer.writerows(rows)
            os.chmod(temp, 0o644)
            os.replace(temp, self.path)
        except BaseException:
            Path(temp).unlink(missing_ok=True)
            raise

    # ---- jobs

    def list(self):
        with self.lock:
            jobs = [self._view(row) for row in self._read()[1]]
        return sorted(jobs, key=self._order)

    def add(self, values):
        with self.lock:
            columns, rows = self._read()
            row = {c: "" for c in columns} | {"status": "Saved"} | values
            row["id"] = uuid.uuid4().hex[:8]
            self._write(columns, rows + [row])
            return self._view(row)

    def update(self, job_id, values):
        with self.lock:
            columns, rows = self._read()
            for row in rows:
                if row["id"] == job_id:
                    row.update(values)
                    self._write(columns, rows)
                    return self._view(row)
        return None

    def delete(self, job_id):
        with self.lock:
            columns, rows = self._read()
            left = [row for row in rows if row["id"] != job_id]
            if len(left) == len(rows):
                return False
            self._write(columns, left)
            return True

    @staticmethod
    def _view(row):
        today, due = date.today(), parse_date(row["deadline"])
        days = (date.fromisoformat(due) - today).days if due else None
        return dict(row) | {
            "closed": row["status"] in CLOSED,
            "days_left": days,
            "overdue": days is not None and days < 0 and row["status"] in NOT_SENT,
        }

    @staticmethod
    def _order(job):
        """Next deadline first, then jobs with nothing due, then finished ones."""
        due = job["days_left"] is not None and (job["days_left"] >= 0 or job["overdue"])
        group = 2 if job["closed"] else 0 if due else 1
        return group, job["days_left"] if due else 0, job["company"].lower()
