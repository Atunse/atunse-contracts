#!/usr/bin/env sh
set -eu

command -v buf >/dev/null 2>&1 || {
  echo "Buf CLI is required. Install the pinned version documented in SETUP.md." >&2
  exit 1
}

buf generate
