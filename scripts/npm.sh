#!/usr/bin/env sh
# Runs npm for web/ in a digest-pinned Node 24 LTS container, so the host
# needs no matching Node. node_modules lives in a Docker volume, never on the host, so Linux and
# Windows native binaries are never mixed.
# Usage: scripts/npm.sh <npm args>        e.g. scripts/npm.sh ci, scripts/npm.sh run check
#        KB_DOCKER_ARGS="-p 5173:5173" scripts/npm.sh run dev
#        scripts/npm.sh --sh '<command>'   run a shell command in the same container instead
set -eu

CMD="npm"
if [ "${1:-}" = "--sh" ]; then
  CMD="sh"
  shift
  set -- -c "$1"
fi

IMAGE="node:24-bookworm-slim@sha256:55fb5f5a527ea2c5c4a95f963e48ef90aa38c7b346054fdc8ee9957a2b55d205"

cd "$(dirname "$0")/.."
SRC="$(pwd -W 2>/dev/null || pwd)" # Windows path under Git Bash

TTY=""
if [ -t 0 ] && [ -t 1 ]; then TTY="-it"; fi

# MSYS_NO_PATHCONV stops Git Bash rewriting /src into a Windows path.
# shellcheck disable=SC2086 # KB_DOCKER_ARGS and TTY are intentionally word-split
MSYS_NO_PATHCONV=1 docker run --rm $TTY ${KB_DOCKER_ARGS:-} \
  -v "$SRC:/src" -w /src/web \
  -v "${KB_NODE_MODULES_VOLUME:-kitandbard-node-modules}:/src/web/node_modules" \
  -v kitandbard-npm-cache:/root/.npm \
  -e CHOKIDAR_USEPOLLING=1 \
  "$IMAGE" "$CMD" "$@"
