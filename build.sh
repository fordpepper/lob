#!/bin/sh
# Static binaries for every platform into dist/
set -e
cd "$(dirname "$0")"
mkdir -p dist
for t in linux/amd64 linux/arm64 linux/arm android/arm64 windows/amd64 darwin/arm64 darwin/amd64; do
  os=${t%/*}; arch=${t#*/}; ext=; [ "$os" = windows ] && ext=.exe
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "dist/lob-$os-$arch$ext" .
done
ls -lh dist
