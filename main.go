// Job Tracker keeps job applications in one CSV file, and serves them to a web page and a Rex block.
package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	_ "time/tzdata" // the Docker image has no time zones of its own
)

//go:embed static/index.html
var page []byte

func main() {
	program, _ := os.Executable()
	dir := setting("DATA_DIR", filepath.Join(filepath.Dir(program), "data"))
	addr := setting("ADDR", "127.0.0.1:8010") // only this computer can reach it
	log.Printf("Job Tracker: http://%s, jobs in %s", addr, dir)
	log.Fatal(http.ListenAndServe(addr, newServer(&store{dir: dir})))
}

func setting(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func newServer(s *store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("GET /api/statuses", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, statuses)
	})
	mux.HandleFunc("GET /api/jobs", func(w http.ResponseWriter, r *http.Request) {
		jobs, err := s.list()
		answer(w, 200, jobs, err)
	})
	mux.HandleFunc("POST /api/jobs", func(w http.ResponseWriter, r *http.Request) {
		values, err := readJob(w, r)
		if err == nil && values["company"] == "" {
			err = invalid("company can't be empty")
		}
		if err != nil {
			answer(w, 0, nil, err)
			return
		}
		job, err := s.add(values)
		answer(w, 201, job, err)
	})
	mux.HandleFunc("PATCH /api/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		values, err := readJob(w, r)
		if err != nil {
			answer(w, 0, nil, err)
			return
		}
		job, err := s.update(r.PathValue("id"), values)
		answer(w, 200, job, err)
	})
	mux.HandleFunc("DELETE /api/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		answer(w, 200, map[string]string{"deleted": id}, s.delete(id))
	})
	// Reads a job page and returns what it found. Saves nothing.
	mux.HandleFunc("POST /api/preview", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ URL string }
		err := readBody(w, r, &body)
		link := strings.TrimSpace(body.URL)
		if err == nil && link == "" {
			err = invalid("paste a link first")
		} else if err == nil && !isLink(link) {
			err = invalid("links must start with http:// or https://")
		}
		if err != nil {
			answer(w, 0, nil, err)
			return
		}
		note := ""
		found, err := preview(link)
		if err != nil { // the form still opens
			found, note = row{}, "Couldn't read that page, so fill in the details yourself."
		}
		found["job_url"] = link
		reply(w, 200, map[string]any{"job": found, "note": note})
	})
	return guard(mux)
}

// guard keeps other websites out. The Host check stops a DNS trick, and asking for JSON stops a hidden form.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "localhost" && host != "127.0.0.1" {
			reply(w, 400, map[string]string{"detail": "Open this at http://localhost"})
			return
		}
		hasBody := r.Method == "POST" || r.Method == "PATCH"
		if hasBody && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			reply(w, 415, map[string]string{"detail": "Send JSON, with Content-Type: application/json"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---- What comes in

// invalid is a problem with what someone typed.
type invalid string

func (e invalid) Error() string { return string(e) }

func readBody(w http.ResponseWriter, r *http.Request, into any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(into); err != nil {
		return invalid("That isn't JSON the app can read. Every value must be text.")
	}
	return nil
}

func readJob(w http.ResponseWriter, r *http.Request) (row, error) {
	values := row{}
	if err := readBody(w, r, &values); err != nil {
		return nil, err
	}
	for field, value := range values {
		if field == "id" || !slices.Contains(fields, field) {
			return nil, invalid(fmt.Sprintf("there is no field named %q", field))
		}
		value = strings.TrimSpace(value)
		switch field {
		case "company":
			if value == "" {
				return nil, invalid("company can't be empty")
			}
		case "status":
			status, ok := findStatus(value)
			if !ok {
				return nil, invalid("status must be one of: " + strings.Join(statuses, ", "))
			}
			value = status
		case "deadline", "date_applied":
			date, ok := parseDate(value)
			if !ok && value != "" {
				return nil, invalid("dates look like 2027-01-31")
			}
			value = date
		case "job_url", "company_url":
			if value != "" && !isLink(value) {
				return nil, invalid("links must start with http:// or https://")
			}
		}
		values[field] = value
	}
	return values, nil
}

func isLink(text string) bool {
	return strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://")
}

// ---- What goes out

func (j job) MarshalJSON() ([]byte, error) {
	out := map[string]any{}
	for _, field := range fields {
		out[field] = ""
	}
	for column, value := range j.row {
		out[column] = value
	}
	out["closed"], out["days_left"], out["overdue"] = j.closed, j.daysLeft, j.overdue
	return json.Marshal(out)
}

func answer(w http.ResponseWriter, code int, value any, err error) {
	var bad invalid
	switch {
	case err == nil:
		reply(w, code, value)
		return
	case errors.Is(err, errNotFound):
		code = 404
	case errors.As(err, &bad):
		code = 422
	default: // the CSV can't be read or written, so nothing was changed
		code = 409
	}
	reply(w, code, map[string]string{"detail": err.Error()})
}

func reply(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(value)
}
