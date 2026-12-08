#!/usr/bin/env bash
# Build tstest for Windows into dist/tstest.exe.
# Usage: ./build.sh

set -euo pipefail

repoRoot="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
outputFile="dist/tstest.exe"

if ! command -v go >/dev/null 2>&1; then
  echo "build failed: Go was not found on PATH. Install Go 1.24 or newer." >&2
  exit 1
fi

cd "$repoRoot"
mkdir -p dist

# tstest is a Windows program, so always target Windows, even from Linux or macOS.
if ! GOOS=windows GOARCH=amd64 go build -o "$outputFile" ./src; then
  echo "build failed: go build returned an error. See the messages above." >&2
  exit 1
fi

echo "built $repoRoot/$outputFile"
