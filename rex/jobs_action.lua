-- `rex do jobs`: swaps the pane you ran it in for the Jobs block, and starts the app if it isn't running.
-- The pane's terminal keeps running out of sight. Jobs puts it back when you quit.
local HERE = rex.fs.script_dir():gsub("/rex/?$", "") -- the project folder
local FLAVOR = "com.calebzaleski.jobs"
local TERMINAL = "com.superlogical.terminal.shell"

rex.action{
  name = "jobs",
  title = "Open Job Tracker",
  description = "Swaps this pane for Jobs, and starts the app if it is off.",
  keywords = "internship applications tracker",
  run = function(ctx)
    local started = rex.exec({ HERE .. "/start.sh", "--quick" })
    local ready = started and started.ok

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

    if ready then return end
    -- The app has to be built, or didn't start. The bottom of the pane shows it, and closes once the app answers.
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
