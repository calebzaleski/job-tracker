#!/bin/zsh -l
# Used by `rex do jobs`. Starts Docker Desktop if it's off, then the job tracker, and waits until it answers.
# It notes this run in .rex-started, so stop.sh only stops an app that Rex started.
cd "${0:A:h}" || exit 1

fail() {
  echo "\n$1"
  read -r "?Press Enter to close. "
  exit 1
}

if ! docker info >/dev/null 2>&1; then
  echo "Starting Docker Desktop…"
  open -a Docker || fail "Docker Desktop didn't open."
  for i in {1..90}; do
    docker info >/dev/null 2>&1 && break
    sleep 2
  done
  docker info >/dev/null 2>&1 || fail "Docker Desktop didn't start within 3 minutes."
fi

was_on=$(docker compose ps -q --status running 2>/dev/null)
docker compose up -d || fail "The job tracker didn't start. The reason is above."
for i in {1..30}; do
  curl -fs -m 2 -o /dev/null http://127.0.0.1:8010/api/statuses && {
    if [[ -z $was_on ]]; then
      # When this run began, and where the rex command is: stop.sh runs without it on its PATH.
      { docker inspect -f '{{.State.StartedAt}}' job-tracker; whence -p rex } > .rex-started
    fi
    exit 0
  }
  sleep 1
done
fail "The job tracker started but isn't answering. Try: docker compose logs"
