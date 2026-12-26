-- `rex do jobs`: swaps the pane you ran it in for the Jobs block, and starts the app if it isn't running.
-- The pane's terminal keeps running out of sight. Jobs puts it back when you quit.
local HERE = rex.fs.script_dir():gsub("/rex/?$", "") -- the project folder
local URL = "http://127.0.0.1:8010/api/statuses"
local FLAVOR = "com.calebzaleski.jobs"
local TERMINAL = "com.superlogical.terminal.shell"

rex.action{
  name = "jobs",
  title = "Open Job Tracker",
  description = "Swaps this pane for Jobs, and starts Docker and the app if they are off.",
  keywords = "internship applications tracker",
  run = function(ctx)
    local jobs
    for _, block in ipairs(assert(rex.session.list_blocks{}).blocks) do
      if block.flavor == FLAVOR and block.placement == "placed" then jobs = block.block_id end
    end
    if jobs then
      assert(rex.session.focus_block{ block_id = jobs })
    else
      jobs = assert(rex.session.new_split{
        anchor_id = ctx.block_id,
        direction = "horizontal",
        side = "after",
        focus = true,
        layout = rex.layout.block{ flavor = FLAVOR, label = "jobs", options = { hides = ctx.block_id } },
      }).block_ids[1]
      if ctx.block_id then assert(rex.session.detach_block{ block_id = ctx.block_id }) end
    end

    local up = rex.exec({ "/usr/bin/curl", "-fs", "-m", "3", "-o", "/dev/null", URL })
    if up and up.ok then return end
    -- The bottom of the pane shows the start, and closes by itself once the app answers.
    assert(rex.session.new_split{
      anchor_id = jobs,
      direction = "vertical",
      side = "after",
      ratio = 0.6,
      layout = rex.layout.block{
        flavor = TERMINAL,
        label = "starting jobs",
        options = { command = { HERE .. "/start.sh" }, shell = "none", cwd = HERE },
      },
    })
  end,
}
