package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	fields = []string{"id", "company", "role", "status", "deadline", "date_applied", "job_url",
		"company_url", "location", "pay", "contact", "notes"}
	statuses = []string{"Saved", "Applying", "Applied", "Online test", "Interview", "Final round",
		"Offer", "Accepted", "Rejected", "No reply", "Withdrawn"}
	closed  = []string{"Accepted", "Rejected", "No reply", "Withdrawn"}
	notSent = []string{"Saved", "Applying"} // only these can miss an application deadline

	errNotFound = errors.New("No job has that id")
)

const keepBackups = 50

// A row is one line of the CSV, by column name. Columns the app doesn't know are kept.
type row map[string]string

// A job is a row plus what the pages need to show it.
type job struct {
	row
	closed   bool
	daysLeft *int
	overdue  bool
}

// store reads the CSV again for every request, so hand edits show up.
type store struct {
	dir string
	mu  sync.Mutex
}

func (s *store) path() string { return filepath.Join(s.dir, "applications.csv") }

// ---- The file

func (s *store) read() (columns []string, rows []row, err error) {
	raw, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return fields, nil, s.write(fields, nil)
	}
	if err != nil {
		return nil, nil, err
	}
	text := strings.TrimPrefix(toUTF8(raw), "\ufeff")
	if strings.TrimSpace(text) == "" {
		return fields, nil, nil
	}
	if !strings.Contains(text, "\n") { // some older Mac programs end lines this way
		text = strings.ReplaceAll(text, "\r", "\n")
	}

	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("applications.csv can't be read: %w", err)
	}
	for i := range header {
		header[i] = strings.TrimSpace(header[i])
		if slices.Contains(header[:i], header[i]) {
			return nil, nil, fmt.Errorf("applications.csv has two columns named %q", header[i])
		}
	}
	if !slices.Contains(header, "company") {
		return nil, nil, errors.New("applications.csv needs a first row of column names, including 'company'. " +
			"Fix it or restore a copy from data/backups.")
	}
	columns = slices.Clone(header)
	for _, field := range fields {
		if !slices.Contains(columns, field) {
			columns = append(columns, field)
		}
	}

	seen, changed := map[string]bool{}, false
	for {
		cells, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("applications.csv can't be read: %w", err)
		}
		if strings.TrimSpace(strings.Join(cells, "")) == "" {
			continue
		}
		if len(cells) > len(header) {
			line, _ := reader.FieldPos(0)
			return nil, nil, fmt.Errorf("Line %d of applications.csv has too many columns. "+
				"Text that contains a comma needs \"quotes\" around it.", line)
		}
		r := row{}
		for i, cell := range cells {
			r[header[i]] = cell
		}
		if id := strings.TrimSpace(r["id"]); id == "" || seen[id] { // typed or copied by hand
			r["id"], changed = newID(), true
		}
		seen[r["id"]] = true
		for _, field := range []string{"deadline", "date_applied"} {
			if date, ok := parseDate(r[field]); ok {
				r[field] = date
			}
		}
		if status, ok := findStatus(r["status"]); ok {
			r["status"] = status
		} else if strings.TrimSpace(r["status"]) == "" {
			r["status"] = "Saved"
		}
		rows = append(rows, r)
	}
	if changed {
		err = s.write(columns, rows)
	}
	return columns, rows, err
}

// write keeps a backup, then swaps in the new file in one step, so a crash can't leave half a file.
func (s *store) write(columns []string, rows []row) error {
	var out bytes.Buffer
	out.WriteString("\ufeff") // tells Excel that the text is UTF-8
	writer := csv.NewWriter(&out)
	writer.Write(columns)
	for _, r := range rows {
		cells := make([]string, len(columns))
		for i, column := range columns {
			cells[i] = r[column]
		}
		writer.Write(cells)
	}
	writer.Flush()

	backups := filepath.Join(s.dir, "backups")
	if err := os.MkdirAll(backups, 0o755); err != nil {
		return err
	}
	if old, err := os.ReadFile(s.path()); err == nil {
		name := "applications-" + time.Now().Format("20060102-150405.000000") + ".csv"
		if err := os.WriteFile(filepath.Join(backups, name), old, 0o644); err != nil {
			return err
		}
		names, _ := filepath.Glob(filepath.Join(backups, "applications-*.csv")) // sorted, oldest first
		for len(names) > keepBackups {
			os.Remove(names[0])
			names = names[1:]
		}
	}
	temp := s.path() + ".new"
	if err := os.WriteFile(temp, out.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(temp, s.path())
}

// ---- Jobs

func (s *store) list() ([]job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, rows, err := s.read()
	if err != nil {
		return nil, err
	}
	jobs := make([]job, 0, len(rows))
	for _, r := range rows {
		jobs = append(jobs, view(r))
	}
	slices.SortStableFunc(jobs, compare)
	return jobs, nil
}

func (s *store) add(values row) (job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	columns, rows, err := s.read()
	if err != nil {
		return job{}, err
	}
	r := row{"status": "Saved"}
	for field, value := range values {
		r[field] = value
	}
	r["id"] = newID()
	return view(r), s.write(columns, append(rows, r))
}

func (s *store) update(id string, values row) (job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	columns, rows, err := s.read()
	if err != nil {
		return job{}, err
	}
	for _, r := range rows {
		if r["id"] == id {
			for field, value := range values {
				r[field] = value
			}
			return view(r), s.write(columns, rows)
		}
	}
	return job{}, errNotFound
}

func (s *store) delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	columns, rows, err := s.read()
	if err != nil {
		return err
	}
	left := slices.DeleteFunc(slices.Clone(rows), func(r row) bool { return r["id"] == id })
	if len(left) == len(rows) {
		return errNotFound
	}
	return s.write(columns, left)
}

func view(r row) job {
	j := job{row: r, closed: slices.Contains(closed, r["status"])}
	if due, err := time.Parse(time.DateOnly, r["deadline"]); err == nil {
		today, _ := time.Parse(time.DateOnly, time.Now().Format(time.DateOnly))
		days := int(due.Sub(today).Hours() / 24)
		j.daysLeft = &days
		j.overdue = days < 0 && slices.Contains(notSent, r["status"])
	}
	return j
}

// compare puts the next deadline first, then jobs with nothing due, then finished ones.
func compare(a, b job) int {
	rank := func(j job) (group, days int) {
		switch {
		case j.closed:
			return 2, 0
		case j.daysLeft != nil && (*j.daysLeft >= 0 || j.overdue):
			return 0, *j.daysLeft
		}
		return 1, 0
	}
	groupA, daysA := rank(a)
	groupB, daysB := rank(b)
	if groupA != groupB {
		return groupA - groupB
	}
	if daysA != daysB {
		return daysA - daysB
	}
	return strings.Compare(strings.ToLower(a.row["company"]), strings.ToLower(b.row["company"]))
}

// ---- Values

func newID() string { return fmt.Sprintf("%08x", rand.Uint32()) }

// parseDate returns YYYY-MM-DD. Spreadsheets like to turn dates into 1/5/27.
func parseDate(text string) (string, bool) {
	for _, layout := range []string{"2006-1-2", "1/2/2006", "1/2/06"} {
		if date, err := time.Parse(layout, strings.TrimSpace(text)); err == nil {
			return date.Format(time.DateOnly), true
		}
	}
	return "", false
}

func findStatus(text string) (string, bool) {
	for _, status := range statuses {
		if strings.EqualFold(status, strings.TrimSpace(text)) {
			return status, true
		}
	}
	return "", false
}

// toUTF8 also reads the older Windows encoding that some spreadsheets save.
func toUTF8(raw []byte) string {
	if utf8.Valid(raw) {
		return string(raw)
	}
	special := []rune("€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ") // 0x80 to 0x9f
	var out strings.Builder
	for _, b := range raw {
		if b >= 0x80 && b <= 0x9f {
			out.WriteRune(special[b-0x80])
		} else {
			out.WriteRune(rune(b))
		}
	}
	return out.String()
}
