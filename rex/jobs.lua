-- The Jobs block for Rex. It shows the same jobs as the web page.
--
-- Where to find things:
--   jobs.lua         sets up the block (this file)
--   jobs_action.lua  the `rex do jobs` command
--   jobs_data.lua    gets jobs from the app and saves changes
--   jobs_keys.lua    what each key and click does
--   jobs_draw.lua    draws the list and the form
--   jobs_pane.lua    puts your terminal back when you leave

local data = require("jobs_data")
local keys = require("jobs_keys")
local draw = require("jobs_draw")
local pane = require("jobs_pane")

rex.block_type{
  name = "com.calebzaleski.jobs",
  title = "Jobs",
  options = { hides = "string?" }, -- the terminal this block took the place of

  create = function(block)
    data.set_up(block)
    pane.watch_terminal(block)
    block:after(0, function() data.load_jobs(block) end) -- now
    block:every(5, data.load_jobs)                       -- and every 5 seconds
  end,

  close = pane.stop_app,
  draw = draw.block,
  key = keys.press,
  on = {
    mouse = keys.click,
    paste = keys.paste,
  },
}
