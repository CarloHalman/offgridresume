#!/usr/bin/env bash
# The one test command. Needs go. Runs, in order: gofmt, go vet, the Go tests, a WASM build
# (written nowhere), a syntax check of the shell, Python and JavaScript files, and the golden
# pages when pdftoppm is installed. It does not drive a browser: tools/browsercheck.py does.
set -euo pipefail
cd "$(dirname "$0")"

unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
  echo "gofmt: these files need formatting:" >&2
  echo "$unformatted" >&2
  exit 1
fi

go vet ./...
go test ./...
GOOS=js GOARCH=wasm go build -trimpath -o /dev/null .

for f in build.sh test.sh tools/publish/*.sh tools/publish/hooks/* verify/goldens.sh; do
  bash -n "$f"
done

if command -v python3 >/dev/null 2>&1; then
  for f in tools/browsercheck.py tools/fixtures/build.py; do
    python3 -B -c 'import sys; compile(open(sys.argv[1]).read(), sys.argv[1], "exec")' "$f"
  done
fi

if command -v node >/dev/null 2>&1; then
  for f in static/app.js static/boot.js; do
    node --check "$f"
  done
fi

if command -v pdftoppm >/dev/null 2>&1; then
  verify/goldens.sh
else
  echo "pdftoppm not found: the golden pages were not checked"
fi

echo "test.sh: all checks passed"
