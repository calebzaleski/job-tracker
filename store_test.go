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

func newStore(t *testing.T, text string) *store {
	t.Helper()
	s := &store{dir: t.TempDir()}
	if text != "" {
		must(t, os.WriteFile(s.path(), []byte(text), 0o644))
	}
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func byCompany(t *testing.T, s *store) map[string]job {
	t.Helper()
	jobs, err := s.list()
	must(t, err)
	found := map[string]job{}
	for _, j := range jobs {
		found[j.row["company"]] = j
	}
	return found
}

func TestAddUpdateDelete(t *testing.T) {
	s := newStore(t, "")
	notes := "line one\nline \"two\", é"
	j, err := s.add(row{"company": "Acme, Inc.", "notes": notes})
	must(t, err)
	if got := byCompany(t, s)["Acme, Inc."].row["notes"]; got != notes {
		t.Errorf("notes = %q", got)
	}
	j, err = s.update(j.row["id"], row{"status": "Applied"})
	must(t, err)
	if j.row["company"] != "Acme, Inc." || j.row["status"] != "Applied" {
		t.Errorf("updated = %v", j.row)
	}
	if _, err := s.update("nope", row{}); err != errNotFound {
		t.Errorf("err = %v", err)
	}
	must(t, s.delete(j.row["id"]))
	if len(byCompany(t, s)) != 0 || s.delete(j.row["id"]) != errNotFound {
		t.Error("the job is still there")
	}
}

func TestHandEditsSurvive(t *testing.T) {
	s := newStore(t, "\ufeffcompany,deadline,status,my column\r\nAcme,1/5/27,applied,keep me\r\nGlobex,soon,,x\r\n,,,\r\n")
	before := byCompany(t, s)
	if j := before["Acme"]; j.row["deadline"] != "2027-01-05" || j.row["status"] != "Applied" {
		t.Errorf("Acme = %v", j.row)
	}
	_, err := s.update(before["Globex"].row["id"], row{"role": "Intern"})
	must(t, err)
	after := byCompany(t, s)
	if len(after) != 2 || after["Acme"].row["my column"] != "keep me" || after["Globex"].row["deadline"] != "soon" ||
		after["Acme"].row["id"] != before["Acme"].row["id"] {
		t.Errorf("after = %v", after)
	}
}

func TestCopiedRowGetsItsOwnID(t *testing.T) {
	jobs := byCompany(t, newStore(t, "id,company\na1,Acme\na1,Globex\n"))
	if jobs["Acme"].row["id"] == jobs["Globex"].row["id"] {
		t.Error("two jobs share an id")
	}
}

func TestOldMacLineEndings(t *testing.T) {
	jobs := byCompany(t, newStore(t, "company,deadline\rAcme,2027-1-5\rGlobex,\r"))
	if len(jobs) != 2 || jobs["Acme"].row["deadline"] != "2027-01-05" {
		t.Errorf("jobs = %v", jobs)
	}
}

func TestOldWindowsEncoding(t *testing.T) {
	if _, ok := byCompany(t, newStore(t, "company\nCaf\xe9 \x96 Co\n"))["Café – Co"]; !ok {
		t.Error("the name was misread")
	}
}

func TestBrokenFileIsNotOverwritten(t *testing.T) {
	for _, text := range []string{"id,company\na1,Acme,extra\n", "Acme,Intern\n", "company,company\na,b\n", "company\n\"Acme\n"} {
		s := newStore(t, text)
		if _, err := s.add(row{"company": "New"}); err == nil {
			t.Errorf("%q was accepted", text)
		}
		if now, _ := os.ReadFile(s.path()); string(now) != text {
			t.Errorf("%q became %q", text, now)
		}
	}
}

func TestOldBackupsAreRemoved(t *testing.T) {
	s := newStore(t, "")
	for i := range keepBackups + 5 {
		_, err := s.add(row{"company": fmt.Sprint(i)})
		must(t, err)
	}
	if files, _ := os.ReadDir(s.dir + "/backups"); len(files) != keepBackups {
		t.Errorf("%d backups", len(files))
	}
}

func TestOrderAndOverdue(t *testing.T) {
	s := newStore(t, "")
	day := func(n int) string { return time.Now().AddDate(0, 0, n).Format(time.DateOnly) }
	for _, j := range [][3]string{{"Closed", "Rejected", day(1)}, {"None", "Saved", ""}, {"Later", "Saved", day(9)},
		{"Late", "Saved", day(-1)}, {"Sent", "Applied", day(-1)}} {
		_, err := s.add(row{"company": j[0], "status": j[1], "deadline": j[2]})
		must(t, err)
	}
	jobs, err := s.list()
	must(t, err)
	var order, late []string
	for _, j := range jobs {
		order = append(order, j.row["company"])
		if j.overdue {
			late = append(late, j.row["company"])
		}
	}
	if !slices.Equal(order, []string{"Late", "Later", "None", "Sent", "Closed"}) || !slices.Equal(late, []string{"Late"}) {
		t.Errorf("order = %v, late = %v", order, late)
	}
}

func TestAPI(t *testing.T) {
	server := newServer(newStore(t, ""))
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
		{"POST", "/api/jobs", `{"company":"x","job_url":"javascript:alert(1)"}`, "", "", 422, "links must start"},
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
