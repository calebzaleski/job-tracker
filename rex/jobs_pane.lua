-- Jobs takes the place of the terminal you opened it from. This file puts that terminal back when you leave.

local pane = {}

-- The project folder. The Rex config adds "<project folder>/rex/?.lua" to package.path, so it's found from that.
local PROJECT = package.path:match("([^;]+)/rex/%?%.lua")

-- Rex ends everything a block started when the block closes. This small Perl program starts a script on its own,
-- so that it can finish after the block is gone.
local START_ON_ITS_OWN = [[
  # The program running this block is Rex, so its path is the rex command. The script needs that.
  my $rex = `/bin/ps -o comm= -p ${\getppid}`;
  chomp $rex;

  exit if fork;  # carry on in a copy, and let the block get on with its work
  setsid();      # separate the copy from the block
  open STDIN,  "<", "/dev/null";
  open STDOUT, ">", "/dev/null";
  open STDERR, ">", "/dev/null";

  my $script = shift;
  exec $script, $rex, @ARGV;
]]

local function start_script(block, script, mode)
  if not PROJECT then return end
  local terminal = block.options.hides or ""
  rex.exec({ "/usr/bin/perl", "-MPOSIX", "-e", START_ON_ITS_OWN,
    PROJECT .. "/" .. script, block.id, terminal, mode or "" })
end

-- Waits in the background, and brings the terminal back if Jobs is closed with Cmd+W.
function pane.watch_terminal(block)
  if block.options.hides then start_script(block, "restore.sh", "watch") end
end

-- Stops the app after Jobs closes, if `rex do jobs` was what started it.
function pane.stop_app(block)
  start_script(block, "stop.sh")
end

-- The q key: puts the terminal back in the same spot, then closes Jobs.
function pane.quit(block)
  local terminal = block.options.hides
  if terminal then
    local moved = rex.session.move_block{ block_id = terminal, anchor_block_id = block.id }
    if moved then rex.session.focus_block{ block_id = terminal } end
  end
  block:close()
end

return pane
