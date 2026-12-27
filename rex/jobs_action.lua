-- The `rex do jobs` command. It starts the app if it's off, and opens Jobs in place of the terminal you ran it in.
-- That terminal keeps running out of sight, and comes back when you quit Jobs.

local PROJECT = rex.fs.script_dir():gsub("/rex/?$", "") -- the project folder
local JOBS_BLOCK = "com.calebzaleski.jobs"
local TERMINAL_BLOCK = "com.superlogical.terminal.shell"

-- Returns the id of a Jobs block that is already open, or nil.
local function find_open_jobs()
  for _, block in ipairs(assert(rex.session.list_blocks{}).blocks) do
    if block.flavor == JOBS_BLOCK and block.placement == "placed" then return block.block_id end
  end
end

-- Opens Jobs next to the terminal, then hides the terminal, so Jobs gets its space. Returns the new block's id.
local function open_jobs(terminal)
  local created = assert(rex.session.new_split{
    anchor_id = terminal,
    direction = "horizontal",
    side = "after",
    focus = true,
    layout = rex.layout.block{ flavor = JOBS_BLOCK, label = "jobs", options = { hides = terminal } },
  })
  if terminal then assert(rex.session.detach_block{ block_id = terminal }) end
  return created.block_ids[1]
end

-- Runs start.sh in a small terminal under Jobs, so you can see it build the app or see what went wrong.
-- The small terminal closes by itself once the app is on.
local function show_start(jobs)
  assert(rex.session.new_split{
    anchor_id = jobs,
    direction = "vertical",
    side = "after",
    ratio = 0.6,
    layout = rex.layout.block{
      flavor = TERMINAL_BLOCK,
      label = "starting jobs",
      options = { command = { PROJECT .. "/start.sh" }, shell = "none", cwd = PROJECT },
    },
  })
end

rex.action{
  name = "jobs",
  title = "Open Job Tracker",
  description = "Swaps this pane for Jobs, and starts the app if it is off.",
  keywords = "internship applications tracker",
  run = function(ctx)
    local start = rex.exec({ PROJECT .. "/start.sh", "--quick" })
    local app_is_on = start and start.ok

    local jobs = find_open_jobs()
    if jobs then
      assert(rex.session.focus_block{ block_id = jobs })
    else
      jobs = open_jobs(ctx.block_id)
    end

    if not app_is_on then show_start(jobs) end
  end,
}
