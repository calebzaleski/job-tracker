-- `rex do jobs`: opens the Jobs block, and starts the app if it isn't running.
local HERE = rex.fs.script_dir():gsub("/rex/?$", "") -- the project folder
local URL = "http://127.0.0.1:8010/api/statuses"
local FLAVOR = "com.calebzaleski.jobs"

-- Goes to the Jobs block in this session, or opens one. Returns its ID.
local function show_block(ctx)
  local listed = assert(rex.session.list_blocks{})
  for _, block in ipairs(listed.blocks) do
    if block.flavor == FLAVOR and block.placement == "placed" then
      assert(rex.session.focus_block{ block_id = block.block_id })
      return block.block_id
    end
  end
  local made = assert(rex.session.new_split{
    anchor_id = ctx.block_id,
    direction = "horizontal",
    side = "after",
    focus = true,
    layout = rex.layout.block{ flavor = FLAVOR, label = "jobs" },
  })
  return made.block_ids[1]
end

rex.action{
  name = "jobs",
  title = "Open Job Tracker",
  description = "Opens the Jobs block, and starts Docker and the app if they are off.",
  keywords = "internship applications tracker",
  run = function(ctx)
    local jobs = show_block(ctx)
    local up = rex.exec({ "/usr/bin/curl", "-fs", "-m", "3", "-o", "/dev/null", URL })
    if up and up.ok then return end
    -- A small terminal shows the start, and closes by itself once the app answers.
    assert(rex.session.new_split{
      anchor_id = jobs,
      direction = "vertical",
      side = "after",
      ratio = 0.7,
      layout = rex.layout.block{
        flavor = "com.superlogical.terminal.shell",
        label = "starting jobs",
        options = { command = { HERE .. "/start.sh" }, shell = "none", cwd = HERE },
      },
    })
  end,
}
