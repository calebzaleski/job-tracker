#!/bin/zsh -l
# Builds the job-tracker program for this Mac.
# It uses Go if you have it. If not, it uses Go inside Docker.
cd "${0:A:h}" || exit 1

build_with_go() {
  CGO_ENABLED=0 go build -trimpath -o job-tracker .
}

build_with_docker() {
  local processor=${$(uname -m)/x86_64/amd64} # arm64, or amd64 on an Intel Mac
  docker run --rm -v "$PWD":/src -w /src -e CGO_ENABLED=0 -e GOOS=darwin -e GOARCH="$processor" \
    golang:1-alpine go build -buildvcs=false -trimpath -o job-tracker .
}

docker_is_on() { docker info >/dev/null 2>&1 }

open_docker() {
  echo "Opening Docker Desktop to build the app. This is only needed when the code changes…"
  open -ga Docker
  for try in {1..90}; do
    docker_is_on && return
    sleep 2
  done
}

if whence go >/dev/null; then
  build_with_go
elif whence docker >/dev/null; then
  docker_is_on || open_docker
  build_with_docker
else
  echo "Building the app needs Go (https://go.dev/dl) or Docker Desktop."
  exit 1
fi
