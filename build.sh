#!/bin/sh
# Build the game into bin/.
set -e
cd "$(dirname "$0")"
go build -o bin/ ./cmd/...
