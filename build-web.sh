#!/bin/sh
# Build the web page into dist-web/. To try it:
#   ./build-web.sh && python3 -m http.server -d dist-web 8080
#
# The browser needs a fork of go-sdl3, which replaces it for this build only, in
# a copy of go.mod. The version is the one goxpyriment's own go.mod names.
set -e
cd "$(dirname "$0")"
FORK=github.com/chrplr/go-sdl3-wasm@v0.1.7

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp go.mod go.sum "$tmp"
export GOFLAGS="-modfile=$tmp/go.mod -mod=mod"
go mod edit -replace "github.com/Zyko0/go-sdl3=$FORK" "$tmp/go.mod"
go build -o "$tmp/wasmsdl" github.com/Zyko0/go-sdl3/cmd/wasmsdl
rm -rf dist-web
"$tmp/wasmsdl" build -out "$PWD/dist-web" -html "$PWD/web/index.html" ./cmd/flappy-bird
ls -l dist-web
