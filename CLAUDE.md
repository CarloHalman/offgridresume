# OffGridResume: working rules for this repository

A CV builder that runs entirely in the browser. Static files, no backend, no account. The
career data lives in the user's own IndexedDB and is exported to a real `.json` file they own.
The page's host cannot see anyone's data, because there is no server to see with.

Version starts at 0.1.0. Module `offgridresume`. MIT.

## The layout

```
main_native.go  main_wasm.go   the two entry points, package main
internal/cv/                   the application: store, renderer, router, templates
internal/web/                  the transport shim that replaces net/http
static/                        app.css, app.js, boot.js, served as plain files
dist/                          the built site, and demo.json
tools/                         pxdiff, dumpdb, regress.sh, browsercheck.py
```

`internal/cv` is one package on purpose. `store.go` calls the renderer, `render.go` uses a type
declared in `ui.go`, and the two protected render tests reach unexported `Store` methods, so
splitting them apart would mean rewriting those tests. `internal/web` is the one boundary that
is genuinely acyclic.

## Background

This is a port of a Windows desktop program to the browser. Same editor, same PDF renderer,
different backend. The desktop program was hard to distribute, because ordinary people will not
download an unsigned `.exe`.

## Settled decisions

These were measured, not guessed.

- Go `html/template` compiled to WASM renders the UI. Verified working under
  `GOOS=js GOARCH=wasm`.
- The 25 HTTP handlers are kept, not rewritten. The desktop program is a hypermedia app: every
  action is a `<form method="post" action="/entries/skills">`. Only the transport changes, so
  `fetch(url, body)` becomes `cvPost(url, body)`. This is the single biggest work saving in the
  project.
- Plain JSON in IndexedDB, no SQLite, no `sqlite-wasm`.
- Store the pool, not `CVData`. `CVData` is a view model with pre formatted display strings.
  Persisting it loses data.
- All four browsers behave identically. No File System Access API.
- Desktop only. iOS Safari will not render a PDF inline in `<object>`.
- The bundle is 2 to 2.5MB gzipped. Measured. This is Go's runtime floor. TinyGo cannot do
  `html/template`. Do not spend a week trying to shrink it.

## Hard rules

- `static/app.css`, `internal/cv/templates/app.html` and `internal/cv/templates/layout.html` are
  copied byte identical from the desktop program. If a change seems to need editing them, the
  change is wrong. Fidelity to the desktop editor is the spec.
- `render_test.go` and `render_layout_test.go` must pass unmodified. They are the contract.
  Editing a test to make it pass is how a renderer regression ships. Two departures are on the
  record and neither touched an assertion: the SQL to JSON fixture rewrite, and the `package`
  clause, which changed from `main` to `cv` when the sources moved under `internal/`.
- Never reuse `jsonresume.go` as a storage schema. It is lossy.
- `tools/dumpdb` and `tools/regress.sh` read the desktop program's database. Never write to it.
  Copy the database file, its `-wal` file and its `-shm` file together, then point the binary at
  the copy with `CVINDEX_DB`. Copying the database file alone can be silently empty, because the
  data sits in the WAL.

## Before saying it works

A passing test suite does not prove the UI is right. This project's whole fidelity claim is
visual, so verify visually:

```bash
go test ./...
GOOS=js GOARCH=wasm go build -o dist/app.wasm .
cd dist && python3 -m http.server 8080
go run ./tools/pxdiff -mask 898,0,760,1080 baseline/home.png new/home.png
```

Zero differing pixels outside the mask. Not "close enough". The CSS and templates are byte
identical, so anything non zero has a real cause worth finding. `-tol` is for cross machine
anti-aliasing, never for hiding a layout bug.

Four traps:

1. The PDF preview pane renders blank under headless Chrome. There is no PDF plugin. Mask that
   rectangle and compare the PDF separately by rasterising it with `pdftoppm`.
2. PDFs are never byte identical. `CreationDate` is stamped per render. Rasterise, then compare
   pixels.
3. `pkill -f cvindex` kills the shell running it, because the shell's own command line contains
   the string. Use the recorded PID.
4. `wasm_exec.js` is at `$(go env GOROOT)/lib/wasm/`, not the old `misc/` path. Node 18 also
   needs `globalThis.crypto = require('crypto').webcrypto` before it.
