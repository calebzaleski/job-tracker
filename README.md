# Application Tracker

A small, simple tracker for job and internship applications. Everything is stored in one CSV file that you own.

(vibe coded to meet criteria)

You can use it two ways, and both show the same jobs:

| | Docker only | With Rex |
|---|---|---|
| **What you see** | A web page at http://localhost:8010 | A clickable block inside the [Rex](https://www.superlogical.com/rex) terminal, plus the web page |
| **Start** | `docker compose up -d` | `rex do jobs` |
| **Stop** | `docker compose down` | Press `q` in the Jobs block |
| **Runs on** | Anything with Docker | A Mac with Rex 1.1 or newer. Docker isn't used to run it |

## What it does

- Tracks company, role, type, status, fit, deadline, date applied, links, location, pay, contact (with an email and phone number) and notes
- Puts the next deadline first, and shows how long is left, like `6 days` or `overdue`
- Gives each job a fit score from 1 to 100, for how much you like it. When jobs tie, the better fit goes first
- Remembers your companies, so you can pick one instead of typing it. All jobs at a company share one company site
- Marks each one as a job, an internship, or a label of your own, like `Co-op`
- Colors deadlines (red is missed, amber is within a week, green is later) and statuses
- Fills in a job from a pasted link when the site allows it (you check it before saving)
- Sorts by any column when you click its name. Click again to reverse it, and once more for the normal order
- Has an API, so scripts and AI tools can add and update jobs
- Rereads the CSV every time, so you can edit it by hand
- Keeps the last 50 versions of the CSV in `data/backups`

## Get the code

```sh
git clone https://github.com/calebzaleski/job-tracker.git
cd job-tracker
```

## Option 1: Docker only

1. Install and open [Docker Desktop](https://www.docker.com/products/docker-desktop/), or use Docker on Linux.
2. Start the app:
   ```sh
   docker compose up -d
   ```
3. Open http://localhost:8010.

It stays on until you run `docker compose down`. Your jobs stay in the `data` folder.

Deadlines use New York time. To change that, start it with your own time zone:
`TZ=America/Chicago docker compose up -d`

## Option 2: With Rex

1. Install [Rex](https://www.superlogical.com/rex), and either [Go](https://go.dev/dl) or Docker Desktop. That one is
   only used to build the app, which is a single program with nothing else to install.
2. Add these lines to your Rex config file, `~/.config/rex/init.lua`. Change the path to where you cloned this:
   ```lua
   package.path = "/path/to/job-tracker/rex/?.lua;" .. package.path
   rex.plugin{ name = "jobs", module = "jobs" }
   require("jobs_action")
   ```
3. Reload the config, then open the tracker:
   ```sh
   rex config reload
   rex do jobs
   ```

The first start builds the app, so it takes longer. It builds again only when the code changes.

### Keys in the Jobs block

| Key | Does | Key | Does |
|---|---|---|---|
| `↑` `↓` | Move | `o` | Open the job page |
| `enter` | Edit | `c` | Open the company site |
| `a` | Add a job | `d` | Delete (asks first) |
| `p` | Paste a job link | `/` | Search |
| `s` | Next status | `h` | Show or hide finished jobs |
| `f` | Set the fit score | `r` | Refresh |
| `t` | Switch the type | `1` to `7` | Sort by a column, from left to right |
| `q` | Quit, and get your terminal back | | |

You can also click a job to pick it, and click it again to edit it.

In the form, use `←` `→` to pick a company, a status or a type, and to switch between the contact's email and phone.
You can also type a new company, or your own label as the type.
`enter` or `esc` saves. `cmd+delete` or `ctrl+delete` clears the box you are in.

The list shows the location when the pane is at least 67 characters wide, and the type when it is at least 78 wide.
The full deadline date is in the edit form.

### How it connects to Rex

```
Jobs block (rex/jobs.lua)  ──┐
                             ├──>  API on localhost:8010 (main.go)  ──>  data/applications.csv
Web page (static/)           ┘
```

- `rex/jobs.lua` is a Rex block plugin. It uses the same API as the web page.
- `rex/jobs_action.lua` adds the `rex do jobs` command. It swaps the pane you ran it in for the Jobs block, and runs
  `start.sh` if the app is off. Your terminal keeps running out of sight.
- `restore.sh` brings that terminal back if Jobs is closed some other way than with `q`.
- `stop.sh` runs when a Jobs block closes. It stops the app only if Rex started it and no other Jobs block is open.
  If you started it another way, such as with `docker compose up -d`, it stays on.
- `build.sh` makes the `job-tracker` program. You can also run that by itself, without Rex or Docker.

Rex's block plugins are new, so a Rex update could break the block. The web page doesn't depend on Rex.

## Editing the CSV by hand

Open `data/applications.csv` in any spreadsheet app and save it as CSV. Close it before you use the tracker,
so an old copy doesn't overwrite newer changes. Extra columns are kept.

## API

```sh
curl http://localhost:8010/api/jobs

curl http://localhost:8010/api/jobs -H 'Content-Type: application/json' \
  -d '{"company": "Acme", "role": "Software Intern", "deadline": "2027-01-31"}'

curl -X PATCH http://localhost:8010/api/jobs/JOB_ID -H 'Content-Type: application/json' \
  -d '{"status": "Applied"}'
```

| Call | Does |
|---|---|
| `GET /api/jobs` | Lists the jobs. Add `?sort=fit` to sort by a column, and `&reverse=true` to flip it |
| `POST /api/jobs` | Adds a job. Only `company` is required |
| `PATCH /api/jobs/{id}` | Changes the fields you send |
| `DELETE /api/jobs/{id}` | Deletes a job |
| `POST /api/preview` | Reads a job link, `{"url": "…"}`, and saves nothing |
| `GET /api/statuses` | Lists the statuses |

**Fields** (all are text): company, role, type, status, fit (1 to 100), deadline, date_applied, job_url, company_url, location, pay, contact, contact_email, contact_phone, notes.
Write dates like `2027-01-31`, and locations like `Boston, MA`. The type is `Job`, `Internship`, or any label you like.
Changing `company_url` on one job changes it on every job at that company. Capital letters in the name don't matter.

**Statuses:** Saved, Applying, Applied, Online test, Interview, Final round, Offer, Accepted, Rejected, No reply, Withdrawn.

## Privacy

There is no login, so the app only answers on your own computer. Don't put it on the internet without adding a login
in front of it. Git ignores the `data` folder, so your applications aren't committed.

Paste link only reads public web pages. It refuses links that lead to your computer or home network.

## How the code is organized

Each file does one thing, and starts with a comment that says what.

| Part | File | What it does |
|---|---|---|
| **App** | `main.go` | Starts the app |
| | `api.go` | Answers requests from the web page and Rex |
| | `jobs.go` | Lists, adds, changes, deletes and sorts jobs |
| | `csv.go` | Reads and saves the CSV file |
| | `links.go` | Fills in a job from a pasted link |
| **Web page** | `static/index.html` | The layout |
| | `static/style.css` | The colors and spacing |
| | `static/page.js` | The buttons, list and forms |
| **Rex block** | `rex/jobs.lua` | Sets up the block |
| | `rex/jobs_action.lua` | The `rex do jobs` command |
| | `rex/jobs_data.lua` | Gets jobs from the app and saves changes |
| | `rex/jobs_keys.lua` | What each key and click does |
| | `rex/jobs_draw.lua` | Draws the list and the form |
| | `rex/jobs_pane.lua` | Puts your terminal back when you leave |
| **Scripts** | `build.sh`, `start.sh`, `stop.sh`, `restore.sh` | Build, start and stop the app, and bring your terminal back |

## Tests

```sh
go test ./...
```

## License

[MIT + NO CLAUDE (MITNC-1.0)](LICENSE). It gives MIT-style permission to everyone except Anthropic, its affiliates,
and their products and crawlers. Because it excludes a company, it counts as source-available, not open source.
The license text comes from [the-shop/mitnc](https://github.com/the-shop/mitnc).
