#!/bin/zsh
# Starts the app if it's off, and waits until it's ready. `rex do jobs` runs this.
#
#   start.sh          builds the app first if needed, and shows any problem
#   start.sh --quick  only starts an app that is already built. If it can't, it fails without a word
cd "${0:A:h}" || exit 1
app=$PWD/job-tracker
mode=$1

app_is_on() { curl -fs -m 2 -o /dev/null http://127.0.0.1:8010/api/statuses }

needs_build() {
  [[ ! -x $app ]] && return 0
  local newer=$(find *.go go.mod static/* -newer "$app")
  [[ -n $newer ]] # code that changed after the last build
}

# Shows a problem and stops. It waits for Enter, because the terminal closes when this script ends.
fail() {
  [[ $mode == --quick ]] && exit 1
  echo "\n$1"
  read -r "?Press Enter to close. "
  exit 1
}

# Starts the app on its own, so it stays on after this terminal closes. Prints its process number.
start_app() {
  /usr/bin/perl -MPOSIX -e '
    my $process = fork;
    if ($process) { print "$process\n"; exit }
    setsid();  # separate the app from this terminal
    open STDIN,  "<", "/dev/null";
    open STDOUT, ">", "job-tracker.log";
    open STDERR, ">&", \*STDOUT;
    exec @ARGV;
  ' "$app"
}

# 1. Is it on already?
app_is_on && exit 0

# 2. Build it if needed.
if needs_build; then
  [[ $mode == --quick ]] && exit 1
  echo "Building the app…"
  ./build.sh || fail "The app wasn't built. The reason is above."
fi

# 3. Start it. stop.sh uses the process number to stop it later.
start_app > .rex-started

# 4. Wait up to 5 seconds for it to be ready.
for try in {1..50}; do
  app_is_on && exit 0
  sleep 0.1
done
[[ $mode == --quick ]] || cat job-tracker.log
fail "The app didn't start. The reason is above."
