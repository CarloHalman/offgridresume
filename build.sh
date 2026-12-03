#!/usr/bin/env bash
# Build the static site into dist/. There is no backend, so this is the whole deployment:
# copy dist/ anywhere that serves files.
set -euo pipefail
cd "$(dirname "$0")"

mkdir -p dist/static
# -trimpath because a Go binary records the absolute path of every file it was compiled from,
# and a scan of text files cannot see inside app.wasm. Without this the binary ships the
# directory layout of whichever machine built it.
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o dist/app.wasm .
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" dist/wasm_exec.js
cp index.html dist/index.html
cp static/app.css static/app.js static/boot.js static/icon.svg dist/static/
cp static/demo.json dist/demo.json
# the licences of what is built in ask for their text to travel with it
cp LICENSE THIRD-PARTY-NOTICES.txt dist/

printf 'app.wasm %s (%s gzipped)\n' \
  "$(du -h dist/app.wasm | cut -f1)" "$(gzip -9 -c dist/app.wasm | wc -c | numfmt --to=iec)"
