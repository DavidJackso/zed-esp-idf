#!/usr/bin/env bash
# Build the two release assets from a clean checkout with the Go version in CI.
set -euo pipefail
out=${1:?Usage: scripts/build-cli.sh OUTPUT_DIRECTORY}
mkdir -p "$out"
out=$(cd "$out" && pwd)
cd "$(dirname "$0")/../cli"
for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -buildvcs=false \
        -ldflags="-s -w -buildid=" -o "$out/espctl-linux-$arch" ./cmd/espctl
done
cd "$out"
sha256sum espctl-linux-amd64 espctl-linux-arm64 > SHA256SUMS
