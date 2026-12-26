import os
from pathlib import Path

from fastapi import FastAPI, HTTPException, Request
from fastapi.responses import FileResponse, JSONResponse
from pydantic import BaseModel, ConfigDict, field_validator
from starlette.middleware.trustedhost import TrustedHostMiddleware

from preview import preview
from store import STATUSES, Store, StoreError, parse_date

HERE = Path(__file__).parent
store = Store(os.getenv("DATA_DIR", HERE / "data"))
app = FastAPI(title="Job Tracker")
# Only answer to this Mac's own name, so another website can't reach the API through a DNS trick.
app.add_middleware(TrustedHostMiddleware, allowed_hosts=["localhost", "127.0.0.1"])


def check_url(value):
    if value and not value.startswith(("http://", "https://")):
        raise ValueError("links must start with http:// or https://")
    return value


class JobChange(BaseModel):
    model_config = ConfigDict(str_strip_whitespace=True, extra="forbid")
    company: str = ""
    role: str = ""
    status: str = "Saved"
    deadline: str = ""
    date_applied: str = ""
    job_url: str = ""
    company_url: str = ""
    location: str = ""
    pay: str = ""
    contact: str = ""
    notes: str = ""

    @field_validator("company")
    @classmethod
    def _company(cls, value):
        if not value:
            raise ValueError("company can't be empty")
        return value

    @field_validator("status")
    @classmethod
    def _status(cls, value):
        for status in STATUSES:
            if status.lower() == value.lower():
                return status
        raise ValueError("status must be one of: " + ", ".join(STATUSES))

    @field_validator("deadline", "date_applied")
    @classmethod
    def _date(cls, value):
        if value and not parse_date(value):
            raise ValueError("dates look like 2027-01-31")
        return parse_date(value) or ""

    @field_validator("job_url", "company_url")
    @classmethod
    def _url(cls, value):
        return check_url(value)


class NewJob(JobChange):
    company: str


class Link(BaseModel):
    model_config = ConfigDict(str_strip_whitespace=True)
    url: str

    @field_validator("url")
    @classmethod
    def _url(cls, value):
        if not value:
            raise ValueError("paste a link first")
        return check_url(value)


@app.exception_handler(StoreError)
def unreadable(_: Request, problem: StoreError):
    return JSONResponse({"detail": str(problem)}, status_code=409)


@app.get("/", include_in_schema=False)
def page():
    return FileResponse(HERE / "static" / "index.html")


@app.get("/api/statuses")
def statuses():
    return STATUSES


@app.get("/api/jobs")
def list_jobs():
    return store.list()


@app.post("/api/jobs", status_code=201)
def add_job(job: NewJob):
    return store.add(job.model_dump())


@app.patch("/api/jobs/{job_id}")
def update_job(job_id: str, change: JobChange):
    job = store.update(job_id, change.model_dump(exclude_unset=True))
    if not job:
        raise HTTPException(404, "No job has that id")
    return job


@app.delete("/api/jobs/{job_id}")
def delete_job(job_id: str):
    if not store.delete(job_id):
        raise HTTPException(404, "No job has that id")
    return {"deleted": job_id}


@app.post("/api/preview")
def preview_link(link: Link):
    """Reads a job page and returns what it found. Saves nothing."""
    try:
        found, note = preview(link.url), ""
    except Exception:  # any page can fail in its own way, and the form still opens
        found, note = {}, "Couldn't read that page, so fill in the details yourself."
    return {"job": found | {"job_url": link.url}, "note": note}
