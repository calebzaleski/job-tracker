#!/bin/zsh
# Used by `rex do jobs`. Starts the app if it's off, and waits until it answers.
# With --quick it never builds and never waits for a key, and fails if a person needs to see what happens.
# It notes the app's process in .rex-started, so stop.sh only stops an app that Rex started.
cd "${0:A:h}" || exit 1
app=$PWD/job-tracker

answers() { curl -fs -m 2 -o /dev/null http://127.0.0.1:8010/api/statuses }
fail() {
  [[ $1 == --quick ]] && exit 1
  echo "\n$2"
  read -r "?Press Enter to close. "
  exit 1
}

answers && exit 0
if [[ ! -x $app || -n $(find *.go go.mod static/index.html -newer $app) ]]; then
  [[ $1 == --quick ]] && exit 1
  echo "Building the app…"
  ./build.sh || fail "$1" "The app wasn't built. The reason is above."
fi

# setsid lets the app outlive the pane that started it.
/usr/bin/perl -MPOSIX -e 'my $pid = fork; if ($pid) { print "$pid\n"; exit } setsid();
  open STDIN, "</dev/null"; open STDOUT, ">", "job-tracker.log"; open STDERR, ">&STDOUT"; exec @ARGV' $app > .rex-started
for i in {1..50}; do
  answers && exit 0
  sleep 0.1
done
cat job-tracker.log
fail "$1" "The app didn't start. The reason is above."
