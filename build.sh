#!/bin/zsh -l
# Builds the job-tracker program for this Mac. Uses Go if it's installed, and a Go container in Docker if not.
cd "${0:A:h}" || exit 1
arch=${$(uname -m)/x86_64/amd64}
if whence go >/dev/null; then
  CGO_ENABLED=0 go build -trimpath -o job-tracker .
elif whence docker >/dev/null; then
  if ! docker info >/dev/null 2>&1; then
    echo "Starting Docker Desktop to build the app. This is only needed when its code changes…"
    open -ga Docker
    for i in {1..90}; do
      docker info >/dev/null 2>&1 && break
      sleep 2
    done
  fi
  docker run --rm -v "$PWD":/src -w /src -e CGO_ENABLED=0 -e GOOS=darwin -e GOARCH="$arch" golang:1-alpine \
    go build -buildvcs=false -trimpath -o job-tracker .
else
  echo "Building the app needs Go (https://go.dev/dl) or Docker Desktop."
  exit 1
fi
