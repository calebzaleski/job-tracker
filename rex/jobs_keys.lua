-- What each key and click does.

local data = require("jobs_data")
local pane = require("jobs_pane")

local keys = {}
local FIELDS = data.FIELDS
local HEADING_LINE = 3 -- the line with the column names

local function is_escape(key)
  return key == "esc" or key == "escape"
end

-- Says if a key clears the whole box: cmd or ctrl with either delete key.
local function is_clear(key)
  if key == "ctrl+u" then return true end -- the Rex app sends this when you press cmd+delete
  local modifier, name = key:match("^(%a+)%+(%a+)$")
  local is_modifier = modifier == "super" or modifier == "cmd" or modifier == "ctrl"
  return is_modifier and (name == "backspace" or name == "delete")
end

-- Adds a typed letter to some text, or removes one for backspace.
-- `key` is the key's name, like "shift+n". `letter` is what it types, like "N".
local function type_into(text, key, letter)
  if is_clear(key) then return "" end
  if key == "backspace" then
    local last_letter = "[^\128-\191][\128-\191]*$" -- letters like é are more than one byte
    return (text:gsub(last_letter, ""))
  end
  if key == "space" or key == "shift+space" then return text .. " " end

  local is_shortcut = key:match("ctrl%+") or key:match("cmd%+") or key:match("super%+")
  local is_letter = letter and letter ~= "" and not letter:find("%c")
  if is_letter and not is_shortcut then return text .. letter end
  return text
end

-- ---------- The form ----------

-- Opens the form. Without an id, saving it adds a new job.
local function open_form(state, job, id, message)
  local form = { id = id, values = {}, before = {}, selected = 1 }
  for _, field in ipairs(data.SAVED_FIELDS) do
    local value = job[field.name] or ""
    form.values[field.name] = value
    form.before[field.name] = value
  end
  if form.values.status == "" then form.values.status = "Saved" end
  form.is_switched = form.values.contact_email == "" and form.values.contact_phone ~= "" -- only a phone number
  state.form = form
  state.message = message
end

local function save_new_job(block, form)
  return data.save(block, "POST", "/jobs", form.values)
end

-- Sends only the values that changed.
local function save_edited_job(block, form)
  local changed = {}
  for _, field in ipairs(data.SAVED_FIELDS) do
    local value = form.values[field.name]
    if value ~= form.before[field.name] then changed[field.name] = value end
  end
  local nothing_changed = next(changed) == nil
  if nothing_changed then return true end
  return data.save(block, "PATCH", "/jobs/" .. form.id, changed)
end

local function save_form(block)
  local state = block.cache
  local save = state.form.id and save_edited_job or save_new_job
  local worked = save(block, state.form)
  if worked then state.form = nil end -- if not, the form stays open and shows why
end

-- Says if this is a new job with nothing filled in yet. The status doesn't count, because it starts as Saved.
local function is_empty_form(form)
  if form.id then return false end
  for _, field in ipairs(data.SAVED_FIELDS) do
    if field.name ~= "status" and form.values[field.name] ~= "" then return false end
  end
  return true
end

-- Esc saves and closes. If the app refuses to save, such as with no company, pressing esc again closes the form.
local function leave_form(block, tried_already)
  local state = block.cache
  if tried_already or is_empty_form(state.form) then
    state.form = nil
    state.message = nil
    return
  end
  save_form(block)
  if state.form then state.form.esc_failed = true end
end

-- Picks a form field. It goes around at the ends.
local function select_field(form, index)
  if index > #FIELDS then index = 1 end
  if index < 1 then index = #FIELDS end
  form.selected = index
  form.is_typing_type = false
  form.is_company_picked = false
end

-- Before you type your own type, this clears a picked one, so typing over "Job" doesn't give "JobCo-op".
local function start_typing_type(form)
  if data.is_listed_type(form.values.type) and not form.is_typing_type then
    form.values.type = ""
  end
  form.is_typing_type = true
end

local function press_in_type(form, key, letter)
  if key == "right" or key == "left" then
    form.values.type = data.next_choice(data.TYPES, form.values.type, key == "right" and 1 or -1)
    form.is_typing_type = false
  elseif key == "backspace" or is_clear(key) or type_into("", key, letter) ~= "" then
    start_typing_type(form)
    form.values.type = type_into(form.values.type, key, letter)
  end
end

-- Changes the company in the form. A company already in your list fills in its site, and any other name puts back
-- the site from before.
local function set_company(state, form, company)
  local values = form.values
  values.company = company
  if values.company_url ~= form.filled_site then form.site_before = values.company_url end -- you typed this one

  form.filled_site = data.company_site(state, company, form.id)
  values.company_url = form.filled_site or form.site_before
end

local function press_in_company(state, form, key, letter)
  if key == "right" or key == "left" then
    local companies = data.companies(state)
    set_company(state, form, data.next_choice(companies, form.values.company, key == "right" and 1 or -1))
    form.is_company_picked = #companies > 0
  elseif key == "backspace" or is_clear(key) or type_into("", key, letter) ~= "" then
    local old_text = form.is_company_picked and "" or form.values.company -- typing replaces a picked company
    form.is_company_picked = false
    set_company(state, form, type_into(old_text, key, letter))
  end
end

local function press_in_form(block, key, letter)
  local state = block.cache
  local form = state.form
  local field = data.shown_field(form, form.selected).name
  local has_switch = FIELDS[form.selected].switch ~= nil
  local esc_failed = form.esc_failed
  form.esc_failed = false -- any other key means you are still editing

  if is_escape(key) then
    leave_form(block, esc_failed)
  elseif key == "enter" then
    save_form(block)
  elseif key == "down" or key == "tab" then
    select_field(form, form.selected + 1)
  elseif key == "up" or key == "shift+tab" then
    select_field(form, form.selected - 1)
  elseif field == "status" then
    if key == "right" or key == "space" then
      form.values.status = data.next_choice(state.statuses, form.values.status, 1)
    elseif key == "left" then
      form.values.status = data.next_choice(state.statuses, form.values.status, -1)
    end
  elseif has_switch and (key == "left" or key == "right") then
    form.is_switched = not form.is_switched
  elseif field == "company" then
    press_in_company(state, form, key, letter)
  elseif field == "type" then
    press_in_type(form, key, letter)
  else
    form.values[field] = type_into(form.values[field], key, letter)
  end
end

-- ---------- The search, link and fit boxes ----------

-- Reads the pasted link, then opens the form with what it found.
local function read_link(block)
  local state = block.cache
  state.message = "Reading the page…"
  block:redraw()

  local answer, problem = data.ask("POST", "/preview", { url = state.prompt.text })
  if not answer then
    state.message = problem
    return
  end
  local message = answer.note
  if message == "" then message = "Check these details before you save." end
  state.prompt = nil
  open_form(state, answer.job, nil, message)
end

-- Saves the score from the fit box. An empty box clears the score.
local function save_fit(block)
  local state = block.cache
  local prompt = state.prompt
  state.prompt = nil
  data.save(block, "PATCH", "/jobs/" .. prompt.job_id, { fit = prompt.text })
end

-- Uses the text in the search box as the search, while you type.
local function update_search(state)
  if state.prompt and state.prompt.kind == "search" then
    state.search = state.prompt.text
  end
  data.update_list(state)
end

local function press_in_prompt(block, key, letter)
  local state = block.cache
  local prompt = state.prompt

  if is_escape(key) then
    if prompt.kind == "fit" and prompt.text ~= "" then
      save_fit(block)
      return
    end
    if prompt.kind == "search" then state.search = "" end
    state.prompt = nil
    state.message = nil
  elseif key == "enter" then
    if prompt.kind == "link" then
      read_link(block)
      return
    elseif prompt.kind == "fit" then
      save_fit(block)
      return
    end
    state.prompt = nil
  else
    prompt.text = type_into(prompt.text, key, letter)
  end
  update_search(state)
end

-- ---------- The list ----------

local function select_job(state, index)
  index = math.max(1, math.min(index, #state.visible)) -- stop at the top and bottom
  state.selected = index
  state.selected_id = state.visible[index].id
end

local function open_link(state, link)
  if link and link:match("^https?://") then
    rex.exec({ "/usr/bin/open", link })
  else
    state.message = "This job doesn't have that link yet."
  end
end

-- Keys that always work in the list.
local LIST_KEYS = {
  q = function(block) pane.quit(block) end,
  r = function(block) data.load_jobs(block) end,
  a = function(block, state) open_form(state, {}) end,
  p = function(block, state) state.prompt = { kind = "link", text = "" } end,
  ["/"] = function(block, state) state.prompt = { kind = "search", text = state.search } end,
  h = function(block, state)
    state.show_closed = not state.show_closed
    data.update_list(state)
  end,
}

-- 1 to 7 sort by a column.
for number, column in ipairs(data.COLUMNS) do
  LIST_KEYS[tostring(number)] = function(block) data.sort_by(block, column) end
end

-- Keys that do something to the picked job.
local JOB_KEYS = {
  up = function(block, state) select_job(state, state.selected - 1) end,
  down = function(block, state) select_job(state, state.selected + 1) end,
  enter = function(block, state, job) open_form(state, job, job.id) end,
  o = function(block, state, job) open_link(state, job.job_url) end,
  c = function(block, state, job) open_link(state, job.company_url) end,
  f = function(block, state, job)
    state.prompt = { kind = "fit", text = "", job_id = job.id }
  end,
  s = function(block, state, job)
    local status = data.next_choice(state.statuses, job.status, 1)
    data.save(block, "PATCH", "/jobs/" .. job.id, { status = status })
  end,
  t = function(block, state, job)
    local is_own_label = job.type ~= "" and not data.is_listed_type(job.type)
    if is_own_label then -- don't replace a label you typed
      state.message = "The type is " .. job.type .. ". Press enter to change it."
      return
    end
    data.save(block, "PATCH", "/jobs/" .. job.id, { type = data.next_choice(data.TYPES, job.type, 1) })
  end,
  d = function(block, state, job)
    state.deleting_id = job.id
    state.message = "Delete " .. job.company .. "? Press y to delete, any other key to keep it."
  end,
}
JOB_KEYS.k = JOB_KEYS.up
JOB_KEYS.j = JOB_KEYS.down
JOB_KEYS.e = JOB_KEYS.enter

-- The key after d: y deletes the job, and anything else keeps it.
local function answer_delete(block, key)
  local state = block.cache
  local id = state.deleting_id
  state.deleting_id = nil
  state.message = nil
  if key == "y" then data.save(block, "DELETE", "/jobs/" .. id) end
end

local function press_in_list(block, key)
  local state = block.cache
  if state.deleting_id then
    answer_delete(block, key)
    return
  end

  state.message = nil
  local job = state.visible[state.selected]
  if LIST_KEYS[key] then
    LIST_KEYS[key](block, state)
  elseif JOB_KEYS[key] and job then
    JOB_KEYS[key](block, state, job)
  end
end

-- ---------- What Rex calls ----------

function keys.press(block, event)
  local state = block.cache
  if state.form then
    press_in_form(block, event.key, event.text)
  elseif state.prompt then
    press_in_prompt(block, event.key, event.text)
  else
    press_in_list(block, event.key)
  end
  block:redraw()
end

-- A click picks a job or a form field. Clicking the picked job again edits it.
function keys.click(block, event)
  local state = block.cache
  local is_click = event.kind == "press" and event.button == "left"
  if not is_click or state.prompt or state.deleting_id then return end

  if not state.form and event.y == HEADING_LINE then
    for _, spot in ipairs(state.heading_spots or {}) do
      if event.x >= spot.left and event.x <= spot.right then data.sort_by(block, spot.column) end
    end
    return
  end

  local lines_above = state.form and 2 or HEADING_LINE
  local row = event.y - lines_above
  if row < 1 or row > (state.row_count or 0) then return end
  local index = state.first_row + row

  if state.form then
    if index <= state.form_rows then
      select_field(state.form, math.min(index, #FIELDS)) -- the notes are last, and can take several rows
    end
  elseif state.visible[index] then
    local job = state.visible[index]
    if index == state.selected then open_form(state, job, job.id) end
    select_job(state, index)
  end
  block:redraw()
end

function keys.paste(block, event)
  local state = block.cache
  local text = event.text or ""
  text = text:gsub("%s+", " ")                -- make it one line
  text = text:gsub("^ ", ""):gsub(" $", "")   -- no spaces at the ends
  if text == "" then return end

  if state.prompt then
    local old_text = state.prompt.kind == "link" and "" or state.prompt.text -- a pasted link replaces the old one
    state.prompt.text = old_text .. text
    update_search(state)
  elseif state.form then
    local field = data.shown_field(state.form, state.form.selected).name
    state.form.esc_failed = false
    if field == "type" then start_typing_type(state.form) end
    if field == "company" then
      local old_text = state.form.is_company_picked and "" or state.form.values.company
      state.form.is_company_picked = false
      set_company(state, state.form, old_text .. text)
    elseif field == "job_url" or field == "company_url" then
      state.form.values[field] = text -- a pasted link replaces the old one
    elseif field ~= "status" then
      state.form.values[field] = state.form.values[field] .. text
    end
  end
  block:redraw()
end

return keys
