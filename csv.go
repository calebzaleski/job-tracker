package main

// This file reads and saves the spreadsheet file, data/applications.csv.
// The first line has the column names. Every line after it is one job.
//
// You can edit the file by hand. If it has a mistake, the app shows an error and leaves the file alone.

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// columns are the ones the app uses. Any others you add are kept.
var columns = []string{
	"id", "company", "role", "type", "status", "fit", "deadline", "date_applied",
	"job_url", "company_url", "location", "pay", "contact", "contact_email", "contact_phone", "notes",
}

// A Table is everything in the file.
type Table struct {
	columns []string
	jobs    []Job
}

// dataFolder is where the file and its backups are. main.go sets it.
var dataFolder string

const backupsToKeep = 50

// byteOrderMark is an invisible character at the start of the file. It tells Excel how to read accents.
const byteOrderMark = "\ufeff"

func filePath() string {
	return filepath.Join(dataFolder, "applications.csv")
}

// ---------- Reading ----------

// readTable reads the file. If there isn't one yet, it makes an empty one.
func readTable() (Table, error) {
	empty := Table{columns: columns}

	contents, err := os.ReadFile(filePath())
	if errors.Is(err, os.ErrNotExist) {
		return empty, saveTable(empty)
	}
	if err != nil {
		return Table{}, err
	}

	text := strings.TrimPrefix(toUTF8(contents), byteOrderMark)
	if strings.TrimSpace(text) == "" {
		return empty, nil
	}
	if !strings.Contains(text, "\n") { // some old Mac apps end lines with \r
		text = strings.ReplaceAll(text, "\r", "\n")
	}

	header, lines, err := splitCSV(text)
	if err != nil {
		return Table{}, err
	}
	err = checkHeader(header)
	if err != nil {
		return Table{}, err
	}

	table := Table{columns: addMissingColumns(header)}
	for _, line := range lines {
		job := Job{}
		for i, cell := range line {
			job[header[i]] = cell
		}
		tidyJob(job)
		table.jobs = append(table.jobs, job)
	}

	// Save any new ids, so that each job keeps the same one.
	if giveMissingIDs(table.jobs) {
		return table, saveTable(table)
	}
	return table, nil
}

// splitCSV splits the text into the column names and one line of cells for each job.
func splitCSV(text string) (header []string, lines [][]string, err error) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1 // lines may be shorter than the header

	for {
		cells, err := reader.Read()
		if err == io.EOF { // the end of the file
			return header, lines, nil
		}
		if err != nil {
			return nil, nil, fmt.Errorf("applications.csv can't be read: %w", err)
		}

		if header == nil {
			for _, name := range cells {
				header = append(header, strings.TrimSpace(name))
			}
			continue
		}

		isBlank := strings.TrimSpace(strings.Join(cells, "")) == ""
		if isBlank {
			continue
		}
		if len(cells) > len(header) {
			lineNumber, _ := reader.FieldPos(0)
			return nil, nil, fmt.Errorf("Line %d of applications.csv has too many columns. "+
				"Text that contains a comma needs \"quotes\" around it.", lineNumber)
		}
		lines = append(lines, cells)
	}
}

func checkHeader(header []string) error {
	seen := map[string]bool{}
	for _, name := range header {
		if seen[name] {
			return fmt.Errorf("applications.csv has two columns named %q", name)
		}
		seen[name] = true
	}
	if !seen["company"] {
		return errors.New("applications.csv needs a first row of column names, including 'company'. " +
			"Fix it or restore a copy from data/backups.")
	}
	return nil
}

func addMissingColumns(header []string) []string {
	all := header
	for _, column := range columns {
		if !slices.Contains(header, column) {
			all = append(all, column)
		}
	}
	return all
}

// tidyJob fixes small differences that come from editing by hand.
func tidyJob(job Job) {
	for _, column := range []string{"deadline", "date_applied"} {
		date, valid := readDate(job[column])
		if valid {
			job[column] = date
		}
	}

	job["type"] = tidyType(job["type"])

	status, found := findStatus(job["status"])
	if found {
		job["status"] = status
	} else if strings.TrimSpace(job["status"]) == "" {
		job["status"] = "Saved"
	}
}

// giveMissingIDs gives a new id to jobs typed or copied by hand. It returns whether any needed one.
func giveMissingIDs(jobs []Job) bool {
	changed := false
	used := map[string]bool{}
	for _, job := range jobs {
		id := strings.TrimSpace(job["id"])
		if id == "" || used[id] {
			job["id"] = newID()
			changed = true
		}
		used[job["id"]] = true
	}
	return changed
}

// ---------- Saving ----------

// saveTable backs up the old file, then replaces it.
func saveTable(table Table) error {
	err := backUpFile()
	if err != nil {
		return err
	}

	// Write a new file first and then swap it in, so a crash can't leave half a file.
	newFile := filePath() + ".new"
	err = os.WriteFile(newFile, tableToCSV(table), 0o644)
	if err != nil {
		return err
	}
	return os.Rename(newFile, filePath())
}

func tableToCSV(table Table) []byte {
	var out bytes.Buffer
	out.WriteString(byteOrderMark)

	writer := csv.NewWriter(&out)
	writer.Write(table.columns)
	for _, job := range table.jobs {
		var cells []string
		for _, column := range table.columns {
			cells = append(cells, job[column])
		}
		writer.Write(cells)
	}
	writer.Flush()
	return out.Bytes()
}

// backUpFile copies the file into the backups folder, and removes the oldest copies.
func backUpFile() error {
	folder := filepath.Join(dataFolder, "backups")
	err := os.MkdirAll(folder, 0o755) // this makes the data folder too
	if err != nil {
		return err
	}

	contents, err := os.ReadFile(filePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil // there is nothing to back up yet
	}
	if err != nil {
		return err
	}

	name := "applications-" + time.Now().Format("20060102-150405.000000") + ".csv"
	err = os.WriteFile(filepath.Join(folder, name), contents, 0o644)
	if err != nil {
		return err
	}

	// The names have the date in them, so the oldest is first.
	backups, err := filepath.Glob(filepath.Join(folder, "applications-*.csv"))
	if err != nil {
		return err
	}
	for len(backups) > backupsToKeep {
		os.Remove(backups[0])
		backups = backups[1:]
	}
	return nil
}

// ---------- Text ----------

// windowsLetters are the characters that older Windows files store as bytes 0x80 to 0x9F.
var windowsLetters = []rune("€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ")

// toUTF8 turns a file's contents into text. It also reads the older Windows format that some spreadsheet apps save.
func toUTF8(contents []byte) string {
	if utf8.Valid(contents) {
		return string(contents)
	}

	var text strings.Builder
	for _, b := range contents {
		if b >= 0x80 && b <= 0x9F {
			text.WriteRune(windowsLetters[b-0x80])
		} else {
			text.WriteRune(rune(b))
		}
	}
	return text.String()
}
