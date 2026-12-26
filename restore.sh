#!/bin/zsh -l
# Brings back the terminal that a Jobs block hides, if the block left without doing it (as with Cmd+W).
# Usage: restore.sh REX_COMMAND JOBS_BLOCK HIDDEN_TERMINAL [watch]
# With "watch" it stays until the terminal is back. Without it, it looks once.
rex=$1 jobs=$2 hidden=$3
[[ -x $rex && -n $hidden ]] || exit 0

r() { "$rex" --autostart=false "$@" 2>/dev/null }

# Prints "PLACEMENT BLOCK" for each block of the session.
blocks() {
  r block list -s "$session" --json |
    /usr/bin/perl -0777 -ne 'while (/"block_id": "([^"]+)".*?"placement": "([^"]+)"/gs) { print "$2 $1\n" }'
}
is_hidden() { blocks | grep -qx "detached $hidden" }
jobs_shown() { blocks | grep -qx "placed $jobs" }

bring_back() {
  local lock="${TMPDIR:-/tmp}/jobs-restore-${hidden#block:}" anchor spare
  mkdir "$lock" 2>/dev/null || return # another copy of this script is on it
  if is_hidden; then
    anchor=$(blocks | awk '$1 == "placed" { print $2; exit }')
    if [[ -z $anchor ]]; then # its window closed too, so make one
      spare=$(r run -s "$session" --shell none -- /bin/cat | grep -oE 'block:[0-9a-f-]+' | head -1)
      anchor=$spare
    fi
    r api call session.move_block \
      "{\"session_id\":\"$session\",\"block_id\":\"$hidden\",\"anchor_block_id\":\"$anchor\"}" >/dev/null
    r block focus -s "$session" "$hidden"
    [[ -n $spare ]] && r block close -s "$session" "$spare"
  fi
  rmdir "$lock"
}

for session in $(r session ls --json | grep -oE 'session:[0-9a-f-]+' | sort -u); do
  blocks | grep -q " $hidden$" && break
  session=
done
[[ -n $session ]] || exit 0

if [[ $4 == watch ]]; then
  for i in {1..10}; do # Jobs opens just before the terminal is hidden
    is_hidden && break
    sleep 0.2
  done
  is_hidden && jobs_shown && r events -s "$session" --json | while read -r event; do
    is_hidden && jobs_shown || break
  done
else
  # Rex also says a block closes when it only reloads it. Then it stays in place, and nothing needs doing.
  for i in {1..5}; do
    jobs_shown || break
    sleep 0.3
  done
fi
jobs_shown || bring_back
exit 0
