#!/usr/bin/env sh
# Runs the Go tests with the race detector in a Linux container, so the host needs no C compiler.
# Usage: scripts/test-race.sh [go test args]   (default: ./...)
# Builds with -tags nodynamic, as releases do.
# SQLite itself (modernc.org/sqlite/lib, a third-party machine translation of the C code) is
# built without race checks: they made internal/storage five times slower and let its 5-second
# close limit expire. Every package of this project is still checked. -count=1 always runs
# the tests; a cached result is not evidence.
set -eu

IMAGE="golang:1.26.12-bookworm@sha256:3b99e9aac875be108f84977411858dff8155b1ee26f154a4c025139f7b3353ff"

cd "$(dirname "$0")/.."
SRC="$(pwd -W 2>/dev/null || pwd)" # Windows path under Git Bash

# MSYS_NO_PATHCONV stops Git Bash rewriting /src into a Windows path.
MSYS_NO_PATHCONV=1 docker run --rm \
  -v "$SRC:/src" -w /src \
  -v kitandbard-gomod:/go/pkg/mod \
  -v kitandbard-gobuild:/root/.cache/go-build \
  -e CGO_ENABLED=1 -e "GOFLAGS=-buildvcs=false -tags=nodynamic" \
  "$IMAGE" go test -race -count=1 '-gcflags=modernc.org/sqlite/lib=-race=false' -timeout 15m "${@:-./...}"
