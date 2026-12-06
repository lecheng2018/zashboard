#!/bin/sh
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
mkdir -p "$root/release"
cd "$root/manager"
for arch in amd64 arm64 arm; do
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" GOARM=7 go build -trimpath -ldflags='-s -w' -o "$root/release/zashboard-manager-linux-$arch" .
done
