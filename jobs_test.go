package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// useFile makes the app use a new, separate file with this text in it. Empty text means there is no file yet.
func useFile(t *testing.T, text string) {
	t.Helper()
	dataFolder = t.TempDir()
	if text != "" {
		must(t, os.WriteFile(filePath(), []byte(text), 0o644))
	}
}

// must stops the test if something went wrong.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// jobsByCompany returns the jobs in the file, so a test can look one up by its company.
func jobsByCompany(t *testing.T) map[string]Job {
	t.Helper()
	jobs, err := listJobs()
	must(t, err)
	found := map[string]Job{}
	for _, job := range jobs {
		found[job["company"]] = job
	}
	return found
}

func TestAddUpdateDelete(t *testing.T) {
	useFile(t, "")
	notes := "line one\nline \"two\", é"
	j, err := addJob(Job{"company": "Acme, Inc.", "notes": notes})
	must(t, err)
	if got := jobsByCompany(t)["Acme, Inc."]["notes"]; got != notes {
		t.Errorf("notes = %q", got)
	}
	j, err = changeJob(j["id"], Job{"status": "Applied"})
	must(t, err)
	if j["company"] != "Acme, Inc." || j["status"] != "Applied" {
		t.Errorf("updated = %v", j)
	}
	if _, err := changeJob("nope", Job{}); err != errNoSuchJob {
		t.Errorf("err = %v", err)
	}
	must(t, deleteJob(j["id"]))
	if len(jobsByCompany(t)) != 0 || deleteJob(j["id"]) != errNoSuchJob {
		t.Error("the job is still there")
	}
}

func TestHandEditsSurvive(t *testing.T) {
	useFile(t, "\ufeffcompany,deadline,status,my column\r\nAcme,1/5/27,applied,keep me\r\nGlobex,soon,,x\r\n,,,\r\n")
	before := jobsByCompany(t)
	if j := before["Acme"]; j["deadline"] != "2027-01-05" || j["status"] != "Applied" {
		t.Errorf("Acme = %v", j)
	}
	_, err := changeJob(before["Globex"]["id"], Job{"role": "Intern"})
	must(t, err)
	after := jobsByCompany(t)
	if len(after) != 2 || after["Acme"]["my column"] != "keep me" || after["Globex"]["deadline"] != "soon" ||
		after["Acme"]["id"] != before["Acme"]["id"] {
		t.Errorf("after = %v", after)
	}
}

func TestTypeInTheFile(t *testing.T) {
	useFile(t, "company,type\nAcme,JOB\nGlobex,Research fellow\nZed,\n")
	jobs := jobsByCompany(t)
	if jobs["Acme"]["type"] != "Job" || jobs["Globex"]["type"] != "Research fellow" || jobs["Zed"]["type"] != "" {
		t.Errorf("jobs = %v", jobs)
	}
}

func TestCopiedRowGetsItsOwnID(t *testing.T) {
	useFile(t, "id,company\na1,Acme\na1,Globex\n")
	jobs := jobsByCompany(t)
	if jobs["Acme"]["id"] == jobs["Globex"]["id"] {
		t.Error("two jobs share an id")
	}
}

func TestOldMacLineEndings(t *testing.T) {
	useFile(t, "company,deadline\rAcme,2027-1-5\rGlobex,\r")
	jobs := jobsByCompany(t)
	if len(jobs) != 2 || jobs["Acme"]["deadline"] != "2027-01-05" {
		t.Errorf("jobs = %v", jobs)
	}
}

func TestOldWindowsEncoding(t *testing.T) {
	useFile(t, "company\nCaf\xe9 \x96 Co\n")
	if _, found := jobsByCompany(t)["Café – Co"]; !found {
		t.Error("the name was misread")
	}
}

func TestBrokenFileIsNotOverwritten(t *testing.T) {
	for _, text := range []string{"id,company\na1,Acme,extra\n", "Acme,Intern\n", "company,company\na,b\n", "company\n\"Acme\n"} {
		useFile(t, text)
		if _, err := addJob(Job{"company": "New"}); err == nil {
			t.Errorf("%q was accepted", text)
		}
		if now, _ := os.ReadFile(filePath()); string(now) != text {
			t.Errorf("%q became %q", text, now)
		}
	}
}

func TestOldBackupsAreRemoved(t *testing.T) {
	useFile(t, "")
	for i := range backupsToKeep + 5 {
		_, err := addJob(Job{"company": fmt.Sprint(i)})
		must(t, err)
	}
	if files, _ := os.ReadDir(dataFolder + "/backups"); len(files) != backupsToKeep {
		t.Errorf("%d backups", len(files))
	}
}

func TestOrderAndOverdue(t *testing.T) {
	useFile(t, "")
	day := func(n int) string { return time.Now().AddDate(0, 0, n).Format(time.DateOnly) }
	for _, j := range [][3]string{{"Closed", "Rejected", day(1)}, {"None", "Saved", ""}, {"Later", "Saved", day(9)},
		{"Late", "Saved", day(-1)}, {"Sent", "Applied", day(-1)}} {
		_, err := addJob(Job{"company": j[0], "status": j[1], "deadline": j[2]})
		must(t, err)
	}
	jobs, err := listJobs()
	must(t, err)
	var order, late []string
	for _, j := range jobs {
		order = append(order, j["company"])
		if isOverdue(j) {
			late = append(late, j["company"])
		}
	}
	if !slices.Equal(order, []string{"Late", "Later", "None", "Sent", "Closed"}) || !slices.Equal(late, []string{"Late"}) {
		t.Errorf("order = %v, late = %v", order, late)
	}
}

func TestBetterFitGoesFirst(t *testing.T) {
	useFile(t, "company,fit,deadline\nAlpha,,\nBeta,40,\nGamma,100,\nDelta,9,\nOdd,lots,\nSoon,1,"+
		time.Now().AddDate(0, 0, 3).Format(time.DateOnly)+"\n")
	jobs, err := listJobs()
	must(t, err)
	var order []string
	for _, job := range jobs {
		order = append(order, job["company"])
	}
	if !slices.Equal(order, []string{"Soon", "Gamma", "Beta", "Delta", "Alpha", "Odd"}) {
		t.Errorf("order = %v", order)
	}
}

func TestAPI(t *testing.T) {
	useFile(t, "")
	server := newServer()
	for _, c := range []struct {
		method, path, body, host, kind string
		code                           int
		want                           string
	}{
		{"GET", "/api/jobs", "", "", "", 200, "[]"},
		{"POST", "/api/jobs", `{"company":" Acme ","status":"applying","deadline":"1/5/2027"}`, "", "", 201, `"deadline":"2027-01-05"`},
		{"GET", "/api/jobs", "", "", "", 200, `"company":"Acme"`},
		{"POST", "/api/jobs", `{"role":"x"}`, "", "", 422, "company can't be empty"},
		{"POST", "/api/jobs", `{"company":"x","deadline":"soon"}`, "", "", 422, "dates look like"},
		{"POST", "/api/jobs", `{"company":"x","status":"hm"}`, "", "", 422, "status must be"},
		{"POST", "/api/jobs", `{"company":"x","job_url":"javascript:alert(1)"}`, "", "", 422, "isn't a web link"},
		{"POST", "/api/jobs", `{"company":"x","company_url":"see the site"}`, "", "", 422, "isn't a web link"},
		{"POST", "/api/jobs", `{"company":"x","company_url":"bob@acme.com"}`, "", "", 422, "isn't a web link"},
		{"POST", "/api/jobs", `{"company":"x","company_url":"www.nasa.gov/a?b=c.d"}`, "", "", 201, `"company_url":"https://www.nasa.gov/a?b=c.d"`},
		{"POST", "/api/jobs", `{"company":"x","job_url":"HTTP://Acme.com/Jobs"}`, "", "", 201, `"job_url":"http://Acme.com/Jobs"`},
		{"POST", "/api/jobs", `{"company":"x","fit":"085"}`, "", "", 201, `"fit":"85"`},
		{"POST", "/api/jobs", `{"company":"x","fit":"100"}`, "", "", 201, `"fit":"100"`},
		{"POST", "/api/jobs", `{"company":"x","fit":""}`, "", "", 201, `"fit":""`},
		{"POST", "/api/jobs", `{"company":"x","fit":"0"}`, "", "", 422, "from 1 to 100"},
		{"POST", "/api/jobs", `{"company":"x","fit":"101"}`, "", "", 422, "from 1 to 100"},
		{"POST", "/api/jobs", `{"company":"x","fit":"7.5"}`, "", "", 422, "from 1 to 100"},
		{"POST", "/api/jobs", `{"company":"x","fit":"good"}`, "", "", 422, "from 1 to 100"},
		{"POST", "/api/jobs", `{"company":"x","type":" internship "}`, "", "", 201, `"type":"Internship"`},
		{"POST", "/api/jobs", `{"company":"x","type":"Co-op"}`, "", "", 201, `"type":"Co-op"`},
		{"POST", "/api/jobs", `{"company":"x","type":""}`, "", "", 201, `"type":""`},
		{"POST", "/api/jobs", `{"company":"x","id":"1"}`, "", "", 422, "no field named"},
		{"POST", "/api/jobs", `{"company":1}`, "", "", 422, "must be text"},
		{"PATCH", "/api/jobs/nope", `{"role":"x"}`, "", "", 404, "No job"},
		{"DELETE", "/api/jobs/nope", "", "", "", 404, "No job"},
		{"GET", "/api/jobs", "", "evil.com", "", 400, "localhost"},
		{"POST", "/api/jobs", `{"company":"evil"}`, "", "text/plain", 415, "JSON"},
	} {
		request := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		request.Host = "localhost:8010"
		if c.host != "" {
			request.Host = c.host
		}
		request.Header.Set("Content-Type", "application/json")
		if c.kind != "" {
			request.Header.Set("Content-Type", c.kind)
		}
		got := httptest.NewRecorder()
		server.ServeHTTP(got, request)
		if got.Code != c.code || !strings.Contains(got.Body.String(), c.want) {
			t.Errorf("%s %s %s = %d %s", c.method, c.path, c.body, got.Code, got.Body)
		}
	}
}
