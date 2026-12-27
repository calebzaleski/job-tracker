package main

// This file answers requests from the web page and the Rex block.
// Each address, such as GET /api/jobs, has its own function below.

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// The web page's files are packed inside the program.
//
//go:embed static
var staticFiles embed.FS

// newServer connects each address to the function that answers it.
func newServer() http.Handler {
	webPage, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatal(err)
	}

	server := http.NewServeMux()
	server.Handle("GET /", http.FileServerFS(webPage))
	server.HandleFunc("GET /api/statuses", handleStatuses)
	server.HandleFunc("GET /api/jobs", handleList)
	server.HandleFunc("POST /api/jobs", handleAdd)
	server.HandleFunc("PATCH /api/jobs/{id}", handleChange)
	server.HandleFunc("DELETE /api/jobs/{id}", handleDelete)
	server.HandleFunc("POST /api/preview", handlePreview)
	return blockOtherWebsites(server)
}

// ---------- One function for each address ----------

// GET /api/statuses: every status a job can have.
func handleStatuses(w http.ResponseWriter, r *http.Request) {
	sendJSON(w, 200, statuses)
}

// GET /api/jobs: every job, in the order to show them. Add ?sort=fit to sort by a column, and &reverse=true to flip it.
func handleList(w http.ResponseWriter, r *http.Request) {
	column := r.URL.Query().Get("sort")
	reverse := r.URL.Query().Get("reverse") == "true"
	if column != "" && !slices.Contains(sortableColumns, column) {
		sendProblem(w, 422, errors.New("sort must be one of: "+strings.Join(sortableColumns, ", ")))
		return
	}

	jobs, err := listJobs()
	if err != nil {
		sendFileProblem(w, err)
		return
	}
	if column != "" {
		sortJobsBy(jobs, column, reverse)
	}

	list := []map[string]any{}
	for _, job := range jobs {
		list = append(list, jobToShow(job))
	}
	sendJSON(w, 200, list)
}

// POST /api/jobs: adds a job.
func handleAdd(w http.ResponseWriter, r *http.Request) {
	values, err := readJobValues(w, r)
	if err == nil && values["company"] == "" {
		err = errors.New("company can't be empty")
	}
	if err != nil {
		sendProblem(w, 422, err)
		return
	}

	job, err := addJob(values)
	if err != nil {
		sendFileProblem(w, err)
		return
	}
	sendJSON(w, 201, jobToShow(job))
}

// PATCH /api/jobs/{id}: changes only the values that were sent.
func handleChange(w http.ResponseWriter, r *http.Request) {
	values, err := readJobValues(w, r)
	if err != nil {
		sendProblem(w, 422, err)
		return
	}

	job, err := changeJob(r.PathValue("id"), values)
	if err != nil {
		sendFileProblem(w, err)
		return
	}
	sendJSON(w, 200, jobToShow(job))
}

// DELETE /api/jobs/{id}: deletes a job.
func handleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := deleteJob(id)
	if err != nil {
		sendFileProblem(w, err)
		return
	}
	sendJSON(w, 200, map[string]string{"deleted": id})
}

// POST /api/preview: reads a pasted link and sends back what it found. It saves nothing.
func handlePreview(w http.ResponseWriter, r *http.Request) {
	var body struct{ URL string }
	err := readJSON(w, r, &body)
	link := tidyLink(body.URL)
	if err == nil && link == "" {
		err = errors.New("paste a link first")
	}
	if err == nil {
		err = checkLink(link)
	}
	if err != nil {
		sendProblem(w, 422, err)
		return
	}

	note := ""
	job, err := readJobPage(link)
	if err != nil {
		// The form still opens, just without the details filled in.
		job = Job{}
		note = "Couldn't read that page, so fill in the details yourself."
	}
	useKnownCompany(job)
	job["job_url"] = link
	sendJSON(w, 200, map[string]any{"job": job, "note": note})
}

// ---------- Checking what came in ----------

// readJSON reads the JSON that was sent into `into`. Anything over 1 MB is refused.
func readJSON(w http.ResponseWriter, r *http.Request, into any) error {
	body := http.MaxBytesReader(w, r.Body, 1_000_000)
	err := json.NewDecoder(body).Decode(into)
	if err != nil {
		return errors.New("That isn't JSON the app can read. Every value must be text.")
	}
	return nil
}

// readJobValues reads the job details that were sent, and checks each one.
func readJobValues(w http.ResponseWriter, r *http.Request) (Job, error) {
	sent := Job{}
	err := readJSON(w, r, &sent)
	if err != nil {
		return nil, err
	}

	checked := Job{}
	for column, value := range sent {
		checked[column], err = checkValue(column, strings.TrimSpace(value))
		if err != nil {
			return nil, err
		}
	}
	return checked, nil
}

// checkValue checks one job detail, and returns it the way it should be saved.
func checkValue(column, value string) (string, error) {
	if column == "id" || !slices.Contains(columns, column) {
		return "", fmt.Errorf("there is no field named %q", column)
	}

	switch column {
	case "company":
		if value == "" {
			return "", errors.New("company can't be empty")
		}

	case "type":
		return tidyType(value), nil

	case "status":
		status, found := findStatus(value)
		if !found {
			return "", errors.New("status must be one of: " + strings.Join(statuses, ", "))
		}
		return status, nil

	case "fit":
		if value == "" {
			return "", nil
		}
		score, valid := readFit(value)
		if !valid {
			return "", errors.New("fit must be a whole number from 1 to 100")
		}
		return strconv.Itoa(score), nil

	case "deadline", "date_applied":
		if value == "" {
			return "", nil
		}
		date, valid := readDate(value)
		if !valid {
			return "", errors.New("dates look like 2027-01-31")
		}
		return date, nil

	case "contact_email":
		if value != "" && (!strings.Contains(value, "@") || strings.Contains(value, " ")) {
			return "", errors.New("that isn't an email address. They look like name@school.edu")
		}

	case "job_url", "company_url":
		if value != "" {
			link := tidyLink(value)
			return link, checkLink(link)
		}
	}
	return value, nil
}

func checkLink(link string) error {
	if !isLink(link) {
		return errors.New("that isn't a web link. Links look like https://acme.com")
	}
	return nil
}

// blockOtherWebsites stops other websites you visit from reading or changing your jobs.
func blockOtherWebsites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only answer when the address is this computer's own name.
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil { // there was no port, so it is only a name
			host = r.Host
		}
		if host != "localhost" && host != "127.0.0.1" {
			sendProblem(w, 400, errors.New("Open this at http://localhost"))
			return
		}

		// A hidden form on another website can't send JSON, so only accept JSON.
		sendsData := r.Method == "POST" || r.Method == "PATCH"
		isJSON := strings.HasPrefix(r.Header.Get("Content-Type"), "application/json")
		if sendsData && !isJSON {
			sendProblem(w, 415, errors.New("Send JSON, with Content-Type: application/json"))
			return
		}

		next.ServeHTTP(w, r)
	})
}

// ---------- Sending answers back ----------

// jobToShow adds what the web page and Rex need to show a job.
func jobToShow(job Job) map[string]any {
	show := map[string]any{}
	for _, column := range columns {
		show[column] = job[column]
	}
	for column, value := range job { // any columns you added yourself
		show[column] = value
	}

	show["closed"] = isClosed(job)
	show["overdue"] = isOverdue(job)
	show["days_left"] = nil
	days, hasDeadline := daysLeft(job)
	if hasDeadline {
		show["days_left"] = days
	}
	return show
}

func sendJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(value)
}

func sendProblem(w http.ResponseWriter, code int, problem error) {
	sendJSON(w, code, map[string]string{"detail": problem.Error()})
}

// sendFileProblem is for when the job isn't in the file, or the file can't be read or saved.
func sendFileProblem(w http.ResponseWriter, problem error) {
	if problem == errNoSuchJob {
		sendProblem(w, 404, problem)
		return
	}
	sendProblem(w, 409, problem)
}
