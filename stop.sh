#!/bin/zsh
# Runs when a Jobs block closes. It stops the app, but only if `rex do jobs` started it and no Jobs block is open.
#
#   stop.sh REX_COMMAND JOBS_BLOCK [HIDDEN_TERMINAL]
cd "${0:A:h}" || exit 1
rex=$1
[[ -x $rex ]] || exit 1

# Looks for a Jobs block in every Rex session.
jobs_is_open() {
  local session
  for session in $("$rex" --autostart=false session ls --json 2>/dev/null | grep -oE 'session:[0-9a-f-]+' | sort -u); do
    "$rex" --autostart=false block list -s "$session" --json 2>/dev/null | grep -q '"com.calebzaleski.jobs"' && return 0
  done
  return 1
}

# 1. Bring back the terminal, if Jobs closed without doing it.
./restore.sh "$@"

# 2. Wait, because Rex also "closes" a block when it only reloads it. A reloaded block is back by then.
sleep 5
jobs_is_open && exit 0

# 3. Check that `rex do jobs` started the app, and that it's still the same program.
[[ -s .rex-started ]] || exit 0
process=$(<.rex-started)
[[ $(ps -o comm= -p "$process") == "$PWD/job-tracker" ]] || exit 0

# 4. Stop it.
kill "$process"
rm -f .rex-started

# 5. If Jobs was opened again at that same moment, start the app again.
sleep 0.3
jobs_is_open && ./start.sh --quick
exit 0
