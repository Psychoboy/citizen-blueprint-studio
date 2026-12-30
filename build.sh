#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
export PATH="$HOME/.local/go/bin:$PATH"
mkdir -p dist
version="${VERSION:-$(git describe --tags --always --dirty 2> /dev/null || echo dev)}"
flags="-s -w -X main.version=$version"
echo "Building $version"
export GOARCH=amd64 CGO_ENABLED=0
GOOS=linux go build -trimpath -ldflags "$flags" -o dist/citizen-blueprint-studio-linux .
GOOS=windows go build -trimpath -ldflags "$flags -H=windowsgui" -o dist/new.exe .
mv dist/new.exe dist/citizen-blueprint-studio.exe
