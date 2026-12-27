#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
export PATH="$HOME/.local/go/bin:$PATH"
mkdir -p dist
export GOARCH=amd64 CGO_ENABLED=0
GOOS=linux go build -trimpath -ldflags "-s -w" -o dist/citizen-blueprint-studio-linux .
GOOS=windows go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/new.exe .
mv dist/new.exe dist/citizen-blueprint-studio.exe
