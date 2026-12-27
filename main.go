// Job Tracker keeps your job applications in one spreadsheet file (CSV).
// It shows them on a web page and in a Rex block.
//
// Where to find things:
//
//	main.go   starts the app
//	api.go    answers requests from the web page and Rex
//	jobs.go   lists, adds, changes, deletes and sorts jobs
//	csv.go    reads and saves the spreadsheet file
//	links.go  fills in a job from a pasted link
package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	_ "time/tzdata" // time zones, because the Docker image has none
)

func main() {
	// Docker sets both of these. Without Docker, the values here are used.
	address := setting("ADDR", "127.0.0.1:8010") // 127.0.0.1 means only this computer can open it
	dataFolder = setting("DATA_DIR", filepath.Join(appFolder(), "data"))

	log.Printf("Job Tracker: http://%s, jobs in %s", address, dataFolder)
	err := http.ListenAndServe(address, newServer())
	log.Fatal(err) // only gets here if the app can't run
}

// setting reads a setting from the environment, or returns the usual value if it isn't set.
func setting(name, usual string) string {
	value := os.Getenv(name)
	if value == "" {
		return usual
	}
	return value
}

// appFolder is the folder this program is in.
func appFolder() string {
	program, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	return filepath.Dir(program)
}
