#!/usr/bin/env bash
# Copyright (2026) Christophe Pallier <christophe@pallier.org>
# Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

# Cross-compile the game for Linux x86-64, Windows x86-64 and macOS arm64, and
# package it as one zip per platform in dist/. From anywhere:
#
#   ./package.sh [VERSION]
#
# VERSION (e.g. v1.2.0) goes into the macOS bundle; default 0.0.0.

set -euo pipefail
cd "$(dirname "$0")"

VERSION="${1:-0.0.0}"
VERSION="${VERSION#v}"
export CGO_ENABLED=0
NAME=flappy-bird

command -v zip >/dev/null 2>&1 || { echo "error: 'zip' is not installed" >&2; exit 1; }

DIST="$(pwd)/dist"
STAGE="$(mktemp -d)"
trap 'rm -rf "${STAGE}"' EXIT
rm -rf "${DIST}"
mkdir -p "${DIST}"

build() {
  local goos="$1" goarch="$2" out="$3" ldflags="$4"
  GOOS="${goos}" GOARCH="${goarch}" go build -trimpath -ldflags="${ldflags}" -o "${out}" "./cmd/${NAME}"
}

for platform in Linux_x86_64 Windows_x86_64 MacOS_arm64; do
  mkdir -p "${STAGE}/${platform}/bin"
  cp README.md LICENSE.txt NOTICE site.example.toml site.f310.toml site.neurospin.toml "${STAGE}/${platform}/"
  cp cmd/flappy-bird/assets/LICENSE "${STAGE}/${platform}/LICENSE-assets.txt"
done

build linux amd64 "${STAGE}/Linux_x86_64/bin/${NAME}" "-s -w"
build windows amd64 "${STAGE}/Windows_x86_64/bin/${NAME}.exe" "-s -w -H windowsgui"

# macOS: an unsigned bundle
app="${STAGE}/MacOS_arm64/bin/${NAME}.app"
mkdir -p "${app}/Contents/MacOS" "${app}/Contents/Resources"
cat > "${app}/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>${NAME}</string>
  <key>CFBundleIdentifier</key>
  <string>org.pallier.${NAME}</string>
  <key>CFBundleVersion</key>
  <string>${VERSION}</string>
  <key>CFBundleShortVersionString</key>
  <string>${VERSION}</string>
  <key>CFBundleExecutable</key>
  <string>${NAME}</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
</dict>
</plist>
PLIST
build darwin arm64 "${app}/Contents/MacOS/${NAME}" "-s -w"

for platform in Linux_x86_64 Windows_x86_64 MacOS_arm64; do
  (cd "${STAGE}/${platform}" && zip -q -r -X -y "${DIST}/${NAME}_${platform}.zip" .)
done

(cd "${DIST}" && sha256sum -- *.zip > SHA256SUMS)
ls -l dist
