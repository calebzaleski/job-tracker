package main

// This file lists, adds, changes, deletes and sorts jobs.
// Each function reads the file again first, so changes you made by hand are included.

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A Job holds one job's details by column name, such as job["company"].
type Job map[string]string

var statuses = []string{
	"Saved", "Applying", "Applied", "Online test", "Interview", "Final round",
	"Offer", "Accepted", "Rejected", "No reply", "Withdrawn",
}

var errNoSuchJob = errors.New("No job has that id")

// fileLock lets only one request use the file at a time.
var fileLock sync.Mutex

// ---------- List, add, change, delete ----------

func listJobs() ([]Job, error) {
	fileLock.Lock()
	defer fileLock.Unlock()

	table, err := readTable()
	if err != nil {
		return nil, err
	}
	sortJobs(table.jobs)
	return table.jobs, nil
}

func addJob(values Job) (Job, error) {
	fileLock.Lock()
	defer fileLock.Unlock()

	table, err := readTable()
	if err != nil {
		return nil, err
	}

	job := Job{"id": newID(), "status": "Saved"}
	for column, value := range values {
		job[column] = value
	}
	table.jobs = append(table.jobs, job)

	// An empty site just means it wasn't filled in, so the company's own site is used.
	hasNewSite := job["company_url"] != ""
	shareCompany(table.jobs, job, "", hasNewSite)
	return job, saveTable(table)
}

func changeJob(id string, values Job) (Job, error) {
	fileLock.Lock()
	defer fileLock.Unlock()

	table, err := readTable()
	if err != nil {
		return nil, err
	}

	for _, job := range table.jobs {
		if job["id"] == id {
			oldCompany := job["company"]
			for column, value := range values {
				job[column] = value
			}
			_, hasNewSite := values["company_url"] // it may be empty, which clears the site
			shareCompany(table.jobs, job, oldCompany, hasNewSite)
			return job, saveTable(table)
		}
	}
	return nil, errNoSuchJob
}

func deleteJob(id string) error {
	fileLock.Lock()
	defer fileLock.Unlock()

	table, err := readTable()
	if err != nil {
		return err
	}

	// Keep every job except the one being deleted.
	var kept []Job
	for _, job := range table.jobs {
		if job["id"] != id {
			kept = append(kept, job)
		}
	}
	if len(kept) == len(table.jobs) {
		return errNoSuchJob
	}
	table.jobs = kept
	return saveTable(table)
}

// ---------- Companies ----------

// shareCompany keeps a company's name and site the same on all of its jobs, after one job was added or changed.
func shareCompany(jobs []Job, job Job, oldCompany string, hasNewSite bool) {
	others := otherJobsAtCompany(jobs, job)
	if len(others) == 0 {
		return
	}

	if !sameName(oldCompany, job["company"]) {
		// The job just joined this company, so it gets the company's spelling and site.
		job["company"] = others[0]["company"]
		if !hasNewSite {
			job["company_url"] = findSite(others)
		}
	}

	for _, other := range others {
		if oldCompany != job["company"] {
			other["company"] = job["company"] // such as Nasa to NASA
		}
		if hasNewSite {
			other["company_url"] = job["company_url"]
		}
	}
}

// useKnownCompany gives details from a pasted link the spelling and site the company already has in your list.
func useKnownCompany(details Job) {
	jobs, err := listJobs()
	if err != nil {
		return // the list itself shows what is wrong with the file
	}
	others := otherJobsAtCompany(jobs, details)
	if len(others) == 0 {
		return
	}
	details["company"] = others[0]["company"]
	site := findSite(others)
	if site != "" {
		details["company_url"] = site
	}
}

func otherJobsAtCompany(jobs []Job, job Job) []Job {
	var others []Job
	for _, other := range jobs {
		if other["id"] != job["id"] && sameName(other["company"], job["company"]) {
			others = append(others, other)
		}
	}
	return others
}

// sameName compares two company names without caring about capital letters. Two empty names don't match.
func sameName(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	return a != "" && strings.EqualFold(a, b)
}

// findSite returns the first company site in these jobs, or "" if none has one.
func findSite(jobs []Job) string {
	for _, job := range jobs {
		if job["company_url"] != "" {
			return job["company_url"]
		}
	}
	return ""
}

// ---------- Deadlines ----------

// isClosed says if there is nothing left to do for a job.
func isClosed(job Job) bool {
	switch job["status"] {
	case "Accepted", "Rejected", "No reply", "Withdrawn":
		return true
	}
	return false
}

// isOverdue says if the deadline passed before you applied.
func isOverdue(job Job) bool {
	notSentYet := job["status"] == "Saved" || job["status"] == "Applying"
	days, hasDeadline := daysLeft(job)
	return notSentYet && hasDeadline && days < 0
}

// daysLeft counts the days until the deadline. It is negative once the deadline has passed.
func daysLeft(job Job) (days int, hasDeadline bool) {
	deadline, err := time.Parse(time.DateOnly, job["deadline"])
	if err != nil {
		return 0, false
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return int(deadline.Sub(today).Hours() / 24), true
}

// ---------- Sorting ----------

// sortJobs puts the next deadline first, then jobs with nothing due, then closed jobs.
// When two jobs tie, the one with the better fit goes first.
func sortJobs(jobs []Job) {
	sort.SliceStable(jobs, func(i, j int) bool {
		return comesFirst(jobs[i], jobs[j])
	})
}

// comesFirst says if job a goes above job b in the list.
func comesFirst(a, b Job) bool {
	groupA, groupB := sortGroup(a), sortGroup(b)
	if groupA != groupB {
		return groupA < groupB
	}
	if groupA == groupDue {
		daysA, _ := daysLeft(a)
		daysB, _ := daysLeft(b)
		if daysA != daysB {
			return daysA < daysB
		}
	}
	fitA, _ := readFit(a["fit"])
	fitB, _ := readFit(b["fit"])
	if fitA != fitB {
		return fitA > fitB
	}
	return strings.ToLower(a["company"]) < strings.ToLower(b["company"])
}

// The groups, from the top of the list to the bottom.
const (
	groupDue = iota
	groupNothingDue
	groupClosed
)

func sortGroup(job Job) int {
	if isClosed(job) {
		return groupClosed
	}
	days, hasDeadline := daysLeft(job)
	if hasDeadline && (days >= 0 || isOverdue(job)) {
		return groupDue
	}
	return groupNothingDue
}

// sortableColumns are the ones you can sort the list by.
var sortableColumns = []string{"company", "role", "deadline", "status", "fit", "type", "location"}

// sortJobsBy sorts by one column. Jobs without a value go last, and closed jobs go after those, even in reverse.
// Jobs that tie stay in the order they were in.
func sortJobsBy(jobs []Job, column string, reverse bool) {
	sort.SliceStable(jobs, func(i, j int) bool {
		a, b := jobs[i], jobs[j]
		if isClosed(a) != isClosed(b) {
			return isClosed(b)
		}
		numberA, textA, hasValueA := sortValue(a, column)
		numberB, textB, hasValueB := sortValue(b, column)
		if hasValueA != hasValueB {
			return hasValueA
		}
		if !hasValueA || (numberA == numberB && textA == textB) {
			return false // both are empty, or they tie
		}

		aIsFirst := textA < textB
		if numberA != numberB {
			aIsFirst = numberA < numberB
		}
		if reverse {
			return !aIsFirst
		}
		return aIsFirst
	})
}

// sortValue returns what to compare for a column, which is either a number or text. The smallest goes first.
func sortValue(job Job, column string) (number int, text string, hasValue bool) {
	switch column {
	case "deadline":
		// A deadline that passed after you applied no longer matters, so it counts as empty.
		days, _ := daysLeft(job)
		return days, "", sortGroup(job) == groupDue
	case "status":
		place := slices.Index(statuses, job["status"])
		return place, "", place >= 0
	case "fit":
		score, valid := readFit(job["fit"])
		return -score, "", valid // the highest score goes first
	}
	text = strings.ToLower(strings.TrimSpace(job[column]))
	return 0, text, text != ""
}

// ---------- Small helpers ----------

// newID makes a random id such as 3fa91c07.
func newID() string {
	return fmt.Sprintf("%08x", rand.Uint32())
}

// findStatus finds a status without caring about capital letters, so "applied" finds "Applied".
func findStatus(text string) (status string, found bool) {
	text = strings.TrimSpace(text)
	for _, status := range statuses {
		if strings.EqualFold(status, text) {
			return status, true
		}
	}
	return "", false
}

// tidyType fixes the capital letters in "job", "internship" and "other". Any other label is kept as you typed it.
func tidyType(text string) string {
	text = strings.TrimSpace(text)
	for _, name := range []string{"Job", "Internship", "Other"} {
		if strings.EqualFold(name, text) {
			return name
		}
	}
	return text
}

// readDate turns a date into the form 2027-01-31. Spreadsheet apps like to write 1/31/27 instead.
func readDate(text string) (date string, valid bool) {
	// Go describes a date format by showing how January 2, 2006 would look in it.
	for _, format := range []string{"2006-1-2", "1/2/2006", "1/2/06"} {
		day, err := time.Parse(format, strings.TrimSpace(text))
		if err == nil {
			return day.Format(time.DateOnly), true
		}
	}
	return "", false
}

// readFit reads a fit score, which is how much you like a job from 1 to 100. A job without a score gets 0.
func readFit(text string) (score int, valid bool) {
	score, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || score < 1 || score > 100 {
		return 0, false
	}
	return score, true
}

// linkWithoutStart matches a web address that is missing its https://, such as acme.com/jobs.
var linkWithoutStart = regexp.MustCompile(`^[\pL\pN_-]+(\.[\pL\pN_-]+)+(:\d+)?([/?#]\S*)?$`)

// tidyLink adds https:// if it's missing, and writes HTTPS:// in small letters.
func tidyLink(text string) string {
	text = strings.TrimSpace(text)
	if linkWithoutStart.MatchString(text) {
		return "https://" + text
	}
	start, rest, found := strings.Cut(text, "://")
	if found {
		return strings.ToLower(start) + "://" + rest
	}
	return text
}

func isLink(text string) bool {
	return strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://")
}
