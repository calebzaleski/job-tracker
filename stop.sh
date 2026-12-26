#!/bin/zsh -l
# Runs when a Jobs block closes. Stops the app if `rex do jobs` started it and no Jobs block is still open.
# An app started with a plain `docker compose up -d` is left running.
# Rex also "closes" a block when it only reloads it, so this waits for it to come back first.
# Usage: stop.sh REX_COMMAND JOBS_BLOCK [HIDDEN_TERMINAL]
cd "${0:A:h}" || exit 1
rex=$1
[[ -x $rex ]] || exit 1
./restore.sh "$@"

rex_started() {
  [[ -s .rex-started ]] || return 1
  read -r started < .rex-started
  [[ $started == $(docker inspect -f '{{.State.StartedAt}}' job-tracker 2>/dev/null) ]]
}

jobs_open() {
  local id
  for id in $("$rex" --autostart=false session ls --json 2>/dev/null | grep -oE 'session:[0-9a-f-]+' | sort -u); do
    "$rex" --autostart=false block list -s "$id" --json 2>/dev/null | grep -q '"com.calebzaleski.jobs"' && return 0
  done
  return 1
}

sleep 5
rex_started || exit 0
jobs_open && exit 0
docker compose stop -t 3
rm -f .rex-started
# Reopened while it was stopping: start it again.
jobs_open && ./start.sh
exit 0
