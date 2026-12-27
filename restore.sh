#!/bin/zsh -l
# Jobs hides the terminal you opened it from. This brings the terminal back if Jobs closed without doing that itself,
# as with Cmd+W.
#
#   restore.sh REX_COMMAND JOBS_BLOCK HIDDEN_TERMINAL        checks once
#   restore.sh REX_COMMAND JOBS_BLOCK HIDDEN_TERMINAL watch  waits for Jobs to close
rex_command=$1
jobs=$2
terminal=$3
mode=$4
[[ -x $rex_command && -n $terminal ]] || exit 0

# ---------- Asking Rex ----------

run_rex() { "$rex_command" --autostart=false "$@" 2>/dev/null }

# Prints a line for each block in the session: "placed" if you can see it or "detached" if it's hidden, then its id.
list_blocks() {
  run_rex block list -s "$session" --json |
    /usr/bin/perl -0777 -ne 'while (/"block_id": "([^"]+)".*?"placement": "([^"]+)"/gs) { print "$2 $1\n" }'
}
terminal_is_hidden() { list_blocks | grep -qx "detached $terminal" }
jobs_is_open() { list_blocks | grep -qx "placed $jobs" }

# Sets `session` to the Rex session that has the terminal.
find_session() {
  for session in $(run_rex session ls --json | grep -oE 'session:[0-9a-f-]+' | sort -u); do
    list_blocks | grep -q " $terminal$" && return 0
  done
  return 1
}

# ---------- Waiting for Jobs to close ----------

# Only one copy should watch each Jobs block. Rex starts another each time it reloads Jobs, so stop the older ones.
stop_older_copies() {
  local process
  for process in $(pgrep -f "restore\.sh .*$jobs $terminal watch\$"); do
    [[ $process == $$ ]] || kill "$process" 2>/dev/null
  done
}

wait_until_closed() {
  # Jobs opens just before the terminal is hidden, so give that a moment.
  for try in {1..10}; do
    terminal_is_hidden && break
    sleep 0.2
  done

  # Rex prints a line each time something changes. Look again after each one, except when a program only connected
  # to Rex or left it. Looking does that too, so without this the script would keep waking itself up forever.
  terminal_is_hidden && jobs_is_open &&
    run_rex events -s "$session" --json | while read -r change; do
      [[ $change == *'"type":"client_'* ]] && continue
      terminal_is_hidden && jobs_is_open || break
    done
}

# Rex also "closes" a block when it only reloads it. Then Jobs is still open after this.
wait_a_moment() {
  for try in {1..5}; do
    jobs_is_open || break
    sleep 0.3
  done
}

# ---------- Bringing the terminal back ----------

bring_back() {
  terminal_is_hidden || return

  # The terminal has to go next to another block. If its window is gone, open a temporary one.
  local neighbor=$(list_blocks | awk '$1 == "placed" { print $2; exit }')
  local temporary
  if [[ -z $neighbor ]]; then
    temporary=$(run_rex run -s "$session" --shell none -- /bin/cat | grep -oE 'block:[0-9a-f-]+' | head -1)
    neighbor=$temporary
  fi

  run_rex api call session.move_block \
    "{\"session_id\":\"$session\",\"block_id\":\"$terminal\",\"anchor_block_id\":\"$neighbor\"}" >/dev/null
  run_rex block focus -s "$session" "$terminal"
  [[ -n $temporary ]] && run_rex block close -s "$session" "$temporary"
}

# ---------- Start ----------

find_session || exit 0
if [[ $mode == watch ]]; then
  stop_older_copies
  wait_until_closed
else
  wait_a_moment
fi
jobs_is_open && exit 0

# Two copies of this script can get here at once. Only the one that makes this folder goes on.
lock="${TMPDIR:-/tmp}/jobs-restore-${terminal#block:}"
mkdir "$lock" 2>/dev/null || exit 0
bring_back
rmdir "$lock"
exit 0
