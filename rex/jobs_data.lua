-- Gets jobs from the app and saves changes. The app is main.go, which runs on this computer.
--
-- block.cache is where a block remembers things. The other files call it `state`. It holds:
--   jobs, statuses       what the app sent
--   visible              the jobs in the list right now, after searching
--   selected             which visible job is picked, as a number: 1 is the top one
--   selected_id          that job's id, so it stays picked when the list changes
--   search               the search words
--   show_closed          whether closed jobs are in the list
--   form                 the open form, or nil
--   prompt               the open search, link or fit box, or nil
--   deleting_id          the job waiting for you to confirm deleting it, or nil
--   message, problem     what the bottom line says
--   first_row, row_count which rows fit on the screen

local data = {}

local APP = os.getenv("JOBS_URL") or "http://127.0.0.1:8010"

data.FIELDS = {
  { name = "company", label = "Company" },
  { name = "role", label = "Role" },
  { name = "type", label = "Type" },
  { name = "status", label = "Status" },
  { name = "fit", label = "Fit (1-100)" },
  { name = "location", label = "Location" },
  { name = "deadline", label = "Deadline" },
  { name = "date_applied", label = "Date applied" },
  { name = "job_url", label = "Job link" },
  { name = "company_url", label = "Company site" },
  { name = "pay", label = "Pay" },
  { name = "contact", label = "Contact" },
  { name = "notes", label = "Notes" },
}

-- The types to pick from. You can also type a label of your own.
data.TYPES = { "Job", "Internship", "Other" }

function data.set_up(block)
  local state = block.cache
  state.jobs = {}
  state.statuses = {}
  state.visible = {}
  state.selected = 1
  state.search = ""
end

-- Sends a request to the app. Returns its answer, or nil and the reason it didn't work.
function data.ask(method, path, body)
  local command = { "curl", "-s", "-m", "15", "-X", method, APP .. "/api" .. path }
  if body then
    table.insert(command, "-H")
    table.insert(command, "Content-Type: application/json")
    table.insert(command, "--data-raw")
    table.insert(command, rex.json.encode(body))
  end

  local result = rex.exec(command)
  local worked = result and result.code == 0 and result.stdout and result.stdout ~= ""
  if not worked then
    return nil, "The app is not running. Press q, then run: rex do jobs"
  end

  local answer = rex.json.decode(result.stdout)
  if type(answer) ~= "table" then
    return nil, "The app gave an answer this block can't read."
  end
  if type(answer.detail) == "string" then -- the app explains problems here
    return nil, answer.detail
  end
  return answer
end

-- Gets the jobs again and redraws the block.
function data.load_jobs(block)
  local state = block.cache
  if state.loading then return end
  state.loading = true

  if #state.statuses == 0 then
    state.statuses = data.ask("GET", "/statuses") or {}
  end
  local jobs, problem = data.ask("GET", "/jobs")
  state.problem = problem
  if jobs then
    state.jobs = jobs
    data.update_list(state)
  end

  state.loading = false
  block:redraw()
end

-- Saves one change, then gets the jobs again. Returns whether it worked.
function data.save(block, method, path, body)
  local state = block.cache
  local answer, problem = data.ask(method, path, body)
  state.message = problem
  if not answer then return false end

  if answer.id then state.selected_id = answer.id end
  data.load_jobs(block)
  return true
end

-- Works out which jobs to show, and keeps the same job picked.
function data.update_list(state)
  state.visible = {}
  state.selected = 1
  for _, job in ipairs(state.jobs) do
    if data.matches(state, job) then
      table.insert(state.visible, job)
      if job.id == state.selected_id then state.selected = #state.visible end
    end
  end

  local job = state.visible[state.selected]
  state.selected_id = job and job.id
end

-- Says if a job belongs in the list right now.
function data.matches(state, job)
  if job.closed and not state.show_closed then return false end
  local text = job.company .. " " .. job.role .. " " .. job.type .. " " .. job.location .. " " .. job.notes
  return text:lower():find(state.search:lower(), 1, true) ~= nil
end

-- Returns the choice after this one, or the one before it if `step` is -1. It goes around at the ends.
function data.next_choice(choices, current, step)
  for i, name in ipairs(choices) do
    if name == current then
      local next_index = (i - 1 + step) % #choices + 1
      return choices[next_index]
    end
  end
  return choices[1] or current -- the current one isn't in the list
end

-- Says if a type is one of the three to pick from, and not a label of your own.
function data.is_listed_type(type_name)
  for _, name in ipairs(data.TYPES) do
    if name == type_name then return true end
  end
  return false
end

return data
