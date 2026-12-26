-- The job tracker as a Rex block. It talks to the app's API, so it shows the same jobs as the web page.
local URL = os.getenv("JOBS_URL") or "http://127.0.0.1:8010"
local HERE = package.path:match("([^;]+)/rex/%?%.lua") -- the project folder, from the Rex config
local FIELDS = {
  { "company", "Company" }, { "role", "Role" }, { "status", "Status" }, { "deadline", "Deadline" },
  { "date_applied", "Date applied" }, { "job_url", "Job link" }, { "company_url", "Company site" },
  { "location", "Location" }, { "pay", "Pay" }, { "contact", "Contact" }, { "notes", "Notes" },
}
local HELP = "q quit  ↑↓ move  ⏎ edit  a add  p paste link  s status  o open job  c company site  d delete  / search  h finished"

local DIM, RED, AMBER, GREEN, PURPLE = "#8b95a5", "#f87171", "#fbbf24", "#34d399", "#a78bfa"
local BLUE, PANEL, PICKED, INK = "#60a5fa", "#1b212a", "#2b3543", "#e6e9ee"
local STATUS_COLOR = {
  Saved = DIM, Applying = AMBER, Applied = BLUE, ["Online test"] = PURPLE, Interview = PURPLE,
  ["Final round"] = PURPLE, Offer = GREEN, Accepted = GREEN, Rejected = RED, ["No reply"] = DIM, Withdrawn = DIM,
}

local styles = {}
local function ink(fg, bg, bold)
  local key = (fg or "") .. (bg or "") .. (bold and "b" or "")
  if not styles[key] then styles[key] = rex.tui.style{ fg = fg, bg = bg, bold = bold or nil } end
  return styles[key]
end

-- One line, exactly `width` columns wide.
local function fit(text, width)
  if width <= 0 then return "" end
  text = tostring(text or ""):gsub("%c+", " ")
  if rex.text.width(text) > width then text = rex.text.truncate(text, width - 1) .. "…" end
  return text .. (" "):rep(width - rex.text.width(text))
end

-- ---- The app

local function ask(method, path, body)
  local argv = { "curl", "-s", "-m", "15", "-X", method, URL .. "/api" .. path }
  if body then
    for _, arg in ipairs({ "-H", "Content-Type: application/json", "--data-raw", rex.json.encode(body) }) do
      argv[#argv + 1] = arg
    end
  end
  local result = rex.exec(argv)
  if not result or result.code ~= 0 or not result.stdout or result.stdout == "" then
    return nil, "The app is not running. Open Docker Desktop, then run: docker compose up -d"
  end
  local answer = rex.json.decode(result.stdout)
  if type(answer) ~= "table" then return nil, "The app gave an answer this block can't read." end
  if type(answer.detail) == "string" then return nil, answer.detail end
  if type(answer.detail) == "table" then
    local first = answer.detail[1] or {}
    return nil, (tostring(first.msg or "That didn't work"):gsub("^Value error, ", ""))
  end
  return answer
end

local function arrange(c)
  c.shown = {}
  local words = c.search:lower()
  for _, job in ipairs(c.jobs) do
    local text = (job.company .. " " .. job.role .. " " .. job.location .. " " .. job.notes):lower()
    if (c.finished or not job.closed) and text:find(words, 1, true) then c.shown[#c.shown + 1] = job end
  end
  c.at = 1
  for i, job in ipairs(c.shown) do
    if job.id == c.picked then c.at = i end
  end
  c.picked = c.shown[c.at] and c.shown[c.at].id
end

local function sync(block)
  local c = block.cache
  if c.busy then return end
  c.busy = true
  if #c.statuses == 0 then c.statuses = ask("GET", "/statuses") or {} end
  local jobs, problem = ask("GET", "/jobs")
  c.problem = problem
  if jobs then
    c.jobs = jobs
    arrange(c)
  end
  c.busy = false
  block:redraw()
end

-- Runs one change, then reads the jobs again. Returns whether it worked.
local function change(block, method, path, body)
  local done, problem = ask(method, path, body)
  block.cache.note = problem
  if done and done.id then block.cache.picked = done.id end
  if done then sync(block) end
  return done ~= nil
end

-- ---- The form

local function open_form(c, job, id, note)
  local values, before = {}, {}
  for _, field in ipairs(FIELDS) do
    local value = job[field[1]] or ""
    values[field[1]], before[field[1]] = value, value
  end
  if values.status == "" then values.status = "Saved" end
  c.form = { id = id, values = values, before = before, at = 1 }
  c.note = note
end

local function save_form(block)
  local c = block.cache
  local form, body, any = c.form, {}, false
  for _, field in ipairs(FIELDS) do
    local key = field[1]
    if not form.id or form.values[key] ~= form.before[key] then
      body[key], any = form.values[key], true
    end
  end
  local done = not any
  if any then
    done = change(block, form.id and "PATCH" or "POST", form.id and "/jobs/" .. form.id or "/jobs", body)
  end
  if done then c.form = nil end
end

local function step_status(c, status, by)
  local n = #c.statuses
  if n == 0 then return status end
  for i, name in ipairs(c.statuses) do
    if name == status then return c.statuses[(i - 1 + by) % n + 1] end
  end
  return c.statuses[1]
end

-- ---- Leaving

-- Runs one of the project's scripts so that it outlives this block. Rex ends a block's programs when it closes, so
-- the script gets a session of its own (setsid). It is told where the rex command is, which is the program that
-- runs this file, and which terminal this block hides.
local function launch(block, script, mode)
  if not HERE then return end
  rex.exec({ "/usr/bin/perl", "-MPOSIX", "-e", [[
    my $rex = qx(/bin/ps -o comm= -p ${\getppid}); chomp $rex;
    exit if fork; setsid();
    open STDIN, "</dev/null"; open STDOUT, ">/dev/null"; open STDERR, ">/dev/null";
    exec shift, $rex, @ARGV]], HERE .. "/" .. script, block.id, block.options.hides or "", mode or "" })
end

-- Puts the hidden terminal back in this block's place, and closes this block.
local function quit(block)
  local hidden = block.options.hides
  if hidden and rex.session.move_block{ block_id = hidden, anchor_block_id = block.id } then
    rex.session.focus_block{ block_id = hidden }
  end
  block:close()
end

-- ---- Keys

-- `char` is what the key types: "N" where `key` is "shift+n".
local function typed(text, key, char)
  if key == "backspace" then return (text:gsub("[^\128-\191][\128-\191]*$", "")) end
  if key == "space" or key == "shift+space" then return text .. " " end
  if key:match("ctrl%+") or key:match("super%+") then return text end
  if char and char ~= "" and not char:find("%c") then return text .. char end
  return text
end

local function form_key(block, key, char)
  local c = block.cache
  local form = c.form
  local field = FIELDS[form.at][1]
  if key == "esc" or key == "escape" then
    c.form, c.note = nil, nil
  elseif key == "enter" then
    save_form(block)
  elseif key == "down" or key == "tab" then
    form.at = form.at % #FIELDS + 1
  elseif key == "up" or key == "shift+tab" then
    form.at = (form.at - 2) % #FIELDS + 1
  elseif field == "status" then
    if key == "right" or key == "space" then form.values.status = step_status(c, form.values.status, 1) end
    if key == "left" then form.values.status = step_status(c, form.values.status, -1) end
  else
    form.values[field] = typed(form.values[field], key, char)
  end
end

local function read_link(block)
  local c = block.cache
  local link = c.line.text
  c.note = "Reading the page…"
  block:redraw()
  local got, problem = ask("POST", "/preview", { url = link })
  if not got then c.note = problem return end
  c.line = nil
  open_form(c, got.job, nil, got.note ~= "" and got.note or "Check these details before you save.")
end

local function line_key(block, key, char)
  local c = block.cache
  if key == "esc" or key == "escape" then
    if c.line.kind == "search" then c.search = "" end
    c.line, c.note = nil, nil
  elseif key == "enter" then
    if c.line.kind == "link" then return read_link(block) end
    c.line = nil
  else
    c.line.text = typed(c.line.text, key, char)
  end
  if c.line and c.line.kind == "search" then c.search = c.line.text end
  arrange(c)
end

local function visit(c, link)
  if not link or not link:match("^https?://") then c.note = "This job doesn't have that link yet." return end
  rex.exec({ "/usr/bin/open", link })
end

local function list_key(block, key)
  local c = block.cache
  local job = c.shown[c.at]
  if c.deleting then
    local id = c.deleting
    c.deleting, c.note = nil, nil
    if key == "y" then change(block, "DELETE", "/jobs/" .. id) end
    return
  end
  c.note = nil
  if key == "a" then open_form(c, {})
  elseif key == "p" then c.line = { kind = "link", text = "" }
  elseif key == "/" then c.line = { kind = "search", text = c.search }
  elseif key == "h" then
    c.finished = not c.finished
    arrange(c)
  elseif key == "r" then sync(block)
  elseif key == "q" then quit(block)
  elseif not job then return
  elseif key == "up" or key == "k" or key == "down" or key == "j" then
    local by = (key == "up" or key == "k") and -1 or 1
    c.at = math.max(1, math.min(#c.shown, c.at + by))
    c.picked = c.shown[c.at].id
  elseif key == "enter" or key == "e" then open_form(c, job, job.id)
  elseif key == "s" then change(block, "PATCH", "/jobs/" .. job.id, { status = step_status(c, job.status, 1) })
  elseif key == "o" then visit(c, job.job_url)
  elseif key == "c" then visit(c, job.company_url)
  elseif key == "d" then
    c.deleting = job.id
    c.note = "Delete " .. job.company .. "? Press y to delete, any other key to keep it."
  end
end

-- ---- Drawing

local function due(job)
  local days = type(job.days_left) == "number" and job.days_left or nil
  if job.deadline == "" then return "–", DIM end
  if job.closed or not days then return job.deadline, DIM end
  if job.overdue then return job.deadline .. " overdue", RED end
  if days < 0 then return job.deadline .. " passed", DIM end
  local when = days == 0 and "today" or days == 1 and "tomorrow" or "in " .. days .. " days"
  return job.deadline .. " " .. when, days <= 7 and AMBER or GREEN
end

local function draw_list(c, frame, width)
  local open_jobs = 0
  for _, job in ipairs(c.jobs) do
    if not job.closed then open_jobs = open_jobs + 1 end
  end
  local head = open_jobs .. " open" .. (c.finished and ", showing finished" or "")
  if c.search ~= "" then head = head .. ", search: " .. c.search end
  frame:print(2, 1, ink(GREEN, nil, true)("Jobs  "), ink(DIM)(fit(head, width - 6)))

  local when, status = width >= 60 and 23 or 11, 12
  local room = math.max(0, width - when - status - 3)
  local company = math.floor(room * 0.4)
  local role = room - company
  frame:print(2, 3, ink(DIM)(fit(fit("Company", company) .. " " .. fit("Role", role) .. " " .. fit("Deadline", when)
    .. " " .. fit("Status", status), width)))

  local rows = math.max(1, frame.height - 6)
  local first = math.max(0, math.min(c.at - math.ceil(rows / 2), #c.shown - rows))
  c.first, c.rows = first, rows
  for i = 1, math.min(rows, #c.shown - first) do
    local job = c.shown[first + i]
    local ground = first + i == c.at and PICKED or nil
    local text = job.closed and DIM or (ground and INK or nil)
    local day, color = due(job)
    frame:print(2, 3 + i,
      ink(text, ground, true)(fit(job.company, company) .. " "),
      ink(text, ground)(fit(job.role, role) .. " "),
      ink(color or text, ground)(fit(day, when) .. " "),
      ink(STATUS_COLOR[job.status] or text, ground)(fit(job.status, status)))
  end
  if #c.shown == 0 and not c.problem then
    frame:print(2, 5, ink(DIM)(fit(#c.jobs == 0 and "No jobs yet. Press a to add one, or p to paste a link."
      or "No jobs match. Press h to show finished ones.", width)))
  end
end

local function draw_form(c, frame, width)
  local form = c.form
  frame:print(2, 1, ink(GREEN, nil, true)(fit(form.id and "Edit job" or "Add job", width)))
  local rows = math.max(1, frame.height - 5)
  local first = math.max(0, math.min(form.at - math.ceil(rows / 2), #FIELDS - rows))
  c.first, c.rows = first, rows
  for i = 1, math.min(rows, #FIELDS - first) do
    local key, name = unpack(FIELDS[first + i])
    local on = first + i == form.at
    local value, room = form.values[key]:gsub("%c+", " "), width - 15
    if key == "status" then
      value = on and "‹ " .. value .. " ›" or value
    elseif value == "" and not on and (key == "deadline" or key == "date_applied") then
      value = "YYYY-MM-DD"
    elseif on then
      value = value .. "█"
    end
    while on and rex.text.width(value) > room and room > 1 do -- keep the end, where you type, in view
      value = value:gsub("^[^\128-\191][\128-\191]*", "")
    end
    local ground = on and PICKED or PANEL
    frame:print(2, 2 + i, ink(on and GREEN or DIM, ground)(fit(" " .. name, 15)),
      ink(form.values[key] == "" and not on and DIM or INK, ground)(fit(value, room)))
  end
end

local function draw(block, frame)
  local c = block.cache
  local width = frame.width - 2
  if width < 20 or frame.height < 7 then return end
  if c.form then draw_form(c, frame, width) else draw_list(c, frame, width) end
  local foot = frame.height - 1
  if c.line then
    local name = c.line.kind == "link" and "Job link: " or "Search: "
    local text = c.line.text
    while rex.text.width(text) > width - #name - 1 do text = text:gsub("^[^\128-\191][\128-\191]*", "") end
    frame:print(2, foot, ink(GREEN, PICKED, true)(name), ink(INK, PICKED)(fit(text .. "█", width - #name)))
  elseif c.problem or c.note then
    frame:print(2, foot, ink(c.problem and RED or AMBER)(fit(c.problem or c.note, width)))
  end
  local help = HELP
  if c.form then help = "↑↓ field  type to change  ←→ status  ⏎ save  esc cancel" end
  if c.line then help = "⏎ done  esc cancel" end
  frame:print(2, frame.height, ink(DIM)(fit(help, width)))
end

rex.block_type{
  name = "com.calebzaleski.jobs",
  title = "Jobs",
  options = { hides = "string?" },
  create = function(block)
    local c = block.cache
    c.jobs, c.shown, c.statuses, c.search, c.at = {}, {}, {}, "", 1
    if block.options.hides then launch(block, "restore.sh", "watch") end
    block:every(5, sync)
    block:after(0, function() sync(block) end)
  end,
  close = function(block)
    launch(block, "stop.sh")
  end,
  key = function(block, event)
    local c = block.cache
    if c.form then form_key(block, event.key, event.text)
    elseif c.line then line_key(block, event.key, event.text)
    else list_key(block, event.key) end
    block:redraw()
  end,
  on = {
    mouse = function(block, event)
      local c = block.cache
      if event.kind ~= "press" or event.button ~= "left" or c.line or c.deleting then return end
      local row = event.y - (c.form and 2 or 3)
      if row < 1 or row > (c.rows or 0) then return end
      local i = c.first + row
      if c.form then
        if FIELDS[i] then c.form.at = i end
      elseif c.shown[i] then
        if i == c.at then open_form(c, c.shown[i], c.shown[i].id) end -- a second click edits
        c.at, c.picked = i, c.shown[i].id
      end
      block:redraw()
    end,
    paste = function(block, event)
      local c = block.cache
      local text = (event.text or ""):gsub("%s+", " "):gsub("^ ", ""):gsub(" $", "")
      if c.line then
        c.line.text = c.line.text .. text
        if c.line.kind == "search" then c.search = c.line.text arrange(c) end
      elseif c.form and FIELDS[c.form.at][1] ~= "status" then
        local key = FIELDS[c.form.at][1]
        c.form.values[key] = c.form.values[key] .. text
      end
      block:redraw()
    end,
  },
  draw = draw,
}
