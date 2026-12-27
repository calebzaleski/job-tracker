-- Draws the list, the form, and the message and commands at the bottom.

local data = require("jobs_data")

local draw = {}
local FIELDS = data.FIELDS

local LIST_HELP = "q quit  ↑↓ move  ⏎ edit  a add  p paste link  s status  f fit  t type  o open job  c company site  d delete  / search  h finished  1-7 sort"
local FORM_HELP = "↑↓ field  type to change  ←→ pick  ⏎ or esc save"
local FAILED_HELP = "not saved yet  fix it, or esc again to close"
local PROMPT_HELP = "⏎ done  esc cancel"
local FIT_HELP = "⏎ or esc save"
local PROMPT_LABELS = { link = "Job link: ", search = "Search: ", fit = "Fit, 1 to 100 (empty clears it): " }

-- ---------- Colors ----------

local TEAL = "#22b8cf"
local GRAY, RED, AMBER, GREEN = "#8b95a5", "#f87171", "#fbbf24", "#34d399"
local PURPLE, BLUE, WHITE = "#a78bfa", "#60a5fa", "#e6e9ee"
local FIELD_BACKGROUND, SELECTED_BACKGROUND = "#1b212a", "#2b3543"

local STATUS_COLORS = {
  ["Saved"] = GRAY,
  ["Applying"] = AMBER,
  ["Applied"] = BLUE,
  ["Online test"] = PURPLE,
  ["Interview"] = PURPLE,
  ["Final round"] = PURPLE,
  ["Offer"] = GREEN,
  ["Accepted"] = GREEN,
  ["Rejected"] = RED,
  ["No reply"] = GRAY,
  ["Withdrawn"] = GRAY,
}

-- Returns text in a color, ready to print. The background and bold are optional.
local styles = {} -- made once and used again
local function paint(text, color, background, bold)
  local name = (color or "") .. (background or "") .. (bold and "bold" or "")
  if not styles[name] then
    styles[name] = rex.tui.style{ fg = color, bg = background, bold = bold or nil }
  end
  return styles[name](text)
end

-- ---------- Making text fit ----------

-- Makes text exactly `width` wide, by cutting it or adding spaces.
local function fit(text, width)
  if width <= 0 then return "" end
  text = tostring(text or ""):gsub("%c+", " ") -- no line breaks
  if rex.text.width(text) > width then
    text = rex.text.truncate(text, width - 1) .. "…"
  end
  local spaces = width - rex.text.width(text)
  return text .. (" "):rep(spaces)
end

-- Splits text into lines that fit, breaking between words. A word that is too long, such as a link, is cut.
local function wrap(text, width)
  local lines = {}
  text = text:gsub("\r", "")
  for paragraph in (text .. "\n"):gmatch("(.-)\n") do
    local line = ""
    for word in paragraph:gmatch("%S+") do
      local longer = line == "" and word or line .. " " .. word
      if rex.text.width(longer) <= width then
        line = longer
      else
        if line ~= "" then table.insert(lines, line) end
        while rex.text.width(word) > width do
          local start = rex.text.truncate(word, width)
          table.insert(lines, start)
          word = word:sub(#start + 1)
        end
        line = word
      end
    end
    table.insert(lines, line)
  end
  return lines
end

-- Cuts text from the front, so the end where you are typing stays in view.
local function keep_end(text, width)
  local first_letter = "^[^\128-\191][\128-\191]*" -- letters like é are more than one byte
  while text ~= "" and rex.text.width(text) > math.max(width, 1) do
    text = text:gsub(first_letter, "")
  end
  return text
end

-- Works out which rows to show, so that the selected one is in view.
local function scroll(state, selected, total, row_count)
  row_count = math.max(1, row_count)
  local first_row = selected - math.ceil(row_count / 2)
  first_row = math.min(first_row, total - row_count)
  state.first_row = math.max(0, first_row) -- how many rows are hidden above
  state.row_count = row_count
  return math.min(row_count, total - state.first_row)
end

-- ---------- The list ----------

-- Returns how long is left, like "6 days", and its color. Red is missed, amber is within a week, green is later.
-- The date itself is in the form.
local function describe_deadline(job)
  local days = job.days_left
  if job.deadline == "" or job.closed then return "–", GRAY end
  if type(days) ~= "number" then return job.deadline, GRAY end -- text that isn't a date
  if job.overdue then return "overdue", RED end
  if days < 0 then return "passed", GRAY end

  local color = days <= 7 and AMBER or GREEN
  if days == 0 then return "today", color end
  if days == 1 then return "1 day", color end
  return days .. " days", color
end

-- Green is a good fit, amber is in the middle, red is low.
local function fit_color(job)
  local score = tonumber(job.fit or "")
  if not score then return GRAY end
  if score >= 70 then return GREEN end
  if score >= 40 then return AMBER end
  return RED
end

-- Your own labels all get the same color.
local function type_color(job)
  if job.type == "Job" then return BLUE end
  if job.type == "Internship" then return PURPLE end
  return TEAL
end

-- The top line, like "Jobs  3 open, search: intern".
local function draw_title(state, frame, width, columns)
  local open_count = 0
  for _, job in ipairs(state.jobs) do
    if not job.closed then open_count = open_count + 1 end
  end
  local summary = open_count .. " open"
  if state.show_closed then summary = summary .. ", showing finished" end
  local sorts_hidden_column = state.sort_column and not columns[state.sort_column]
  if sorts_hidden_column then summary = summary .. ", sorted by " .. state.sort_column end
  if state.search ~= "" then summary = summary .. ", search: " .. state.search end
  frame:print(2, 1, paint("Jobs  ", GREEN, nil, true), paint(fit(summary, width - 6), GRAY))
end

-- Works out how wide each column is. The role gets whatever is left over.
local function column_widths(state, width)
  local columns = { deadline = 8, status = 11, fit = 3 }
  local spaces_between = 4
  local left = width - columns.deadline - columns.status - columns.fit - spaces_between
  if width >= 65 then -- a narrower pane has no room for the location. It's still in the form
    columns.location = 18
    left = left - columns.location - 1
  end
  if width >= 76 then -- the type only shows when there is room for both
    columns.type = 10
    left = left - columns.type - 1
  end
  left = math.max(0, left)

  -- The company is only as wide as the longest name, and never more than 18 or 40% of the space.
  local longest = #"Company"
  for _, job in ipairs(state.visible) do
    longest = math.max(longest, rex.text.width(job.company))
  end
  columns.company = math.min(longest, 18, math.floor(left * 0.4))
  columns.role = left - columns.company
  return columns
end

local function draw_job(frame, line, job, columns, is_selected)
  local background = is_selected and SELECTED_BACKGROUND or nil
  local color = is_selected and WHITE or nil
  if job.closed then color = GRAY end
  local deadline, deadline_color = describe_deadline(job)

  frame:print(2, line,
    paint(fit(job.company, columns.company) .. " ", color, background, true),
    paint(fit(job.role, columns.role) .. " ", color, background),
    paint(fit(deadline, columns.deadline) .. " ", deadline_color, background),
    paint(fit(job.status, columns.status) .. " ", STATUS_COLORS[job.status] or color, background),
    paint(fit(job.fit, columns.fit), fit_color(job), background),
    columns.type and paint(" " .. fit(job.type, columns.type), type_color(job), background) or "",
    columns.location and paint(" " .. fit(job.location, columns.location), color, background) or "")
end

-- Draws the column names. The one the list is sorted by has an arrow.
local function draw_headings(state, frame, columns)
  state.heading_spots = {}
  local left = 2
  for _, column in ipairs(data.COLUMNS) do
    local width = columns[column]
    if width then
      local name = column:sub(1, 1):upper() .. column:sub(2)
      local text, color = fit(name, width), GRAY
      if column == state.sort_column then
        local is_descending = (column == "fit") ~= state.sort_reverse -- fit starts with the highest
        text = rex.text.truncate(name, width) .. (is_descending and "▼" or "▲") -- the arrow can use the space after it
        color = WHITE
      end
      frame:print(left, 3, paint(text, color))
      table.insert(state.heading_spots, { column = column, left = left, right = left + width })
      left = left + width + 1
    end
  end
end

local function draw_list(state, frame, width, help_height)
  local columns = column_widths(state, width)
  draw_title(state, frame, width, columns)
  draw_headings(state, frame, columns)

  local shown = scroll(state, state.selected, #state.visible, frame.height - 5 - help_height)
  for row = 1, shown do
    local index = state.first_row + row
    draw_job(frame, 3 + row, state.visible[index], columns, index == state.selected)
  end

  if #state.visible == 0 and not state.problem then
    local text = "No jobs match. Press h to show finished ones."
    if #state.jobs == 0 then text = "No jobs yet. Press a to add one, or p to paste a link." end
    frame:print(2, 5, paint(fit(text, width), GRAY))
  end
end

-- ---------- The form ----------

local LABEL_WIDTH = 15

-- Returns what the type field says while it's picked.
local function describe_type_field(form)
  local value = form.values.type
  if form.is_typing_type then return value .. "█" end
  if value == "" then return "‹ pick or type one ›" end
  if data.is_listed_type(value) then return "‹ " .. value .. " ›" end
  return value .. "█"
end

-- Returns what the company field says while it's picked.
local function describe_company_field(form, has_companies)
  local value = form.values.company
  if form.is_company_picked then return "‹ " .. value .. " ›" end
  if value == "" and has_companies then return "‹ pick or type one ›" end
  return value .. "█"
end

local function draw_field(frame, line, row, form, is_selected, width, has_companies)
  local field = data.shown_field(form, row)
  local label = " " .. field.label
  if is_selected and FIELDS[row].switch then label = "‹ " .. field.label .. " ›" end
  local value = form.values[field.name]
  local label_color, text_color, background = GRAY, WHITE, FIELD_BACKGROUND
  local text = value:gsub("%c+", " ")
  local hints = { deadline = "YYYY-MM-DD", date_applied = "YYYY-MM-DD", location = "City, State" }

  if is_selected then
    label_color, background = GREEN, SELECTED_BACKGROUND
    if field.name == "status" then
      text = "‹ " .. text .. " ›"
    elseif field.name == "type" then
      text = describe_type_field(form)
    elseif field.name == "company" then
      text = describe_company_field(form, has_companies)
    else
      text = text .. "█"
    end
    text = keep_end(text, width - LABEL_WIDTH)
  elseif value == "" then
    text_color = GRAY
    text = hints[field.name] or ""
  end

  frame:print(2, line,
    paint(fit(label, LABEL_WIDTH), label_color, background),
    paint(fit(text, width - LABEL_WIDTH), text_color, background))
end

-- Draws one line of the notes. The label is next to the first line you can see.
local function draw_notes_line(frame, line, text, has_label, is_selected, width)
  local label = has_label and " Notes" or ""
  local background = is_selected and SELECTED_BACKGROUND or FIELD_BACKGROUND
  frame:print(2, line,
    paint(fit(label, LABEL_WIDTH), is_selected and GREEN or GRAY, background),
    paint(fit(text, width - LABEL_WIDTH), WHITE, background))
end

local function draw_form(state, frame, width, help_height)
  local form = state.form
  local title = form.id and "Edit job" or "Add job"
  frame:print(2, 1, paint(fit(title, width), GREEN, nil, true))

  -- Each field takes one row, except the notes. They come last and take as many as they need.
  local notes_index = #FIELDS
  local notes_selected = form.selected == notes_index
  local notes = wrap(form.values.notes .. (notes_selected and "█" or ""), width - LABEL_WIDTH)
  local total = notes_index - 1 + #notes
  state.form_rows = total

  local selected_row = notes_selected and total or form.selected -- the end of the notes is where you type
  local shown = scroll(state, selected_row, total, frame.height - 4 - help_height)
  for row = 1, shown do
    local index = state.first_row + row
    if index >= notes_index then
      local text = notes[index - notes_index + 1]
      local has_more_below = row == shown and index < total
      if has_more_below then text = fit(text, width - LABEL_WIDTH - 2) .. " …" end
      draw_notes_line(frame, 2 + row, text, row == 1 or index == notes_index, notes_selected, width)
    else
      draw_field(frame, 2 + row, index, form, index == form.selected, width, #state.jobs > 0)
    end
  end
end

-- ---------- The bottom lines ----------

-- Shows the search, link or fit box, or a message if there is one.
local function draw_message(state, frame, width, help_height)
  local line = frame.height - help_height -- right above the commands
  if state.prompt then
    local label = PROMPT_LABELS[state.prompt.kind]
    local room = width - #label
    local text = keep_end(state.prompt.text, room - 1) .. "█"
    frame:print(2, line,
      paint(label, GREEN, SELECTED_BACKGROUND, true),
      paint(fit(text, room), WHITE, SELECTED_BACKGROUND))
  elseif state.problem then
    frame:print(2, line, paint(fit(state.problem, width), RED))
  elseif state.message then
    frame:print(2, line, paint(fit(state.message, width), AMBER))
  end
end

-- Splits the commands into lines that fit the pane. A command is never split in half.
local function help_lines(state, frame, width)
  local help = LIST_HELP
  if state.form then help = state.form.esc_failed and FAILED_HELP or FORM_HELP end
  if state.prompt then help = state.prompt.kind == "fit" and FIT_HELP or PROMPT_HELP end

  local lines = { "" }
  for command in (help .. "  "):gmatch("(.-)  ") do -- two spaces come after each command
    local line = lines[#lines]
    local longer = line == "" and command or line .. "  " .. command
    if rex.text.width(longer) <= width then
      lines[#lines] = longer
    else
      table.insert(lines, command)
    end
  end

  -- In a short pane, leave out the last lines so there's still room for three jobs.
  local most_lines = math.max(1, frame.height - 8)
  while #lines > most_lines do table.remove(lines) end
  return lines
end

local function draw_help(lines, frame, width)
  local first_line = frame.height - #lines
  for i, text in ipairs(lines) do
    frame:print(2, first_line + i, paint(fit(text, width), GRAY))
  end
end

-- ---------- What Rex calls ----------

function draw.block(block, frame)
  local state = block.cache
  local width = frame.width - 2
  local too_small = width < 20 or frame.height < 7
  if too_small then return end

  local help = help_lines(state, frame, width)
  if state.form then
    draw_form(state, frame, width, #help)
  else
    draw_list(state, frame, width, #help)
  end
  draw_message(state, frame, width, #help)
  draw_help(help, frame, width)
end

return draw
