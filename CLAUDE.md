# OffGridResume: working rules

A resume builder that runs entirely in the browser. Static files, no backend, no account. The
career data lives in the user's own IndexedDB and is exported to a real `.json` file they own.
The page's host cannot see anyone's data, because there is no server to see with.

Version 0.1.0. Module `offgridresume`. MIT.

## The layout

```
main_native.go  main_wasm.go   the two entry points, package main
internal/resume/               the application: store, renderer, router, templates
internal/web/                  the transport shim that replaces net/http
static/                        app.css, app.js, boot.js, served as plain files
dist/                          the built site, and demo.json
tools/                         pxdiff, regress.sh, browsercheck.py
```

`internal/resume` is one package on purpose. `store.go` calls the renderer, `render.go` uses a
type declared in `ui.go`, and the two render tests reach unexported `Store` methods, so splitting
them apart would mean rewriting the tests that guard the renderer's output. `internal/web` is the
one boundary that is genuinely acyclic.

## Hard rules

- Keep personal data out of the tree. Fixtures hold invented characters only, and source
  comments carry no names and no absolute paths from a developer's machine. Design rationale
  does not go into source comments.
- `render_test.go` and `render_layout_test.go` are the renderer's contract. Editing a test to
  make it pass is how a regression ships. Changing a fixture is allowed, changing what an
  assertion means is not.
- `tools/regress.sh` reads the desktop program's database. Never write to it. Work on a copy.
- Never reuse `jsonresume.go` as a storage schema. It is lossy.
- The stored document is a contract: it is the only durable copy a user has. Renaming a key or
  changing a shape needs a migration in `comeForward` and a test that a document written by the
  previous format still loads with everything in it. `adoptFormat1` is the worked example.

## Retired rules

`app.css`, `app.html` and `layout.html` are no longer byte identical to the desktop program, and
are no longer required to be. That rule existed to prove the WASM port rendered what the desktop
editor rendered. It was proven, and the files had to change to be fit for a public repository.

`tools/regress.sh` still diffs against the desktop program and will stop meaning anything the
moment the fixtures are replaced with invented ones. What replaces it is a golden file harness
that needs neither the desktop program nor its database.

## Before saying it works

A passing test suite does not prove the UI is right, and this project has already produced a
green suite over a dead application: `main_wasm.go` registered `cvGet` and `cvPost` while the
JavaScript had moved to `resumeGet` and `resumePost`. No Go test crosses that boundary.

So drive it:

```bash
go test ./...
./build.sh
cd dist && python3 -m http.server 8080      # leave it running
tools/browsercheck.py                        # 14 checks in a real browser
```

And look at it. A screenshot taken before the 2.5MB WASM binary has finished compiling shows a
blank page, so wait for a real condition in the page first.

Four traps worth keeping:

1. The PDF preview pane renders blank under headless Chrome. There is no PDF plugin. Mask that
   rectangle and compare the PDF separately by rasterising it with `pdftoppm`.
2. PDFs are never byte identical. `CreationDate` is stamped per render. Rasterise, then compare
   pixels.
3. `pkill -f cvindex` kills the shell running it, because the shell's own command line contains
   the string. Use the recorded PID.
4. `wasm_exec.js` is at `$(go env GOROOT)/lib/wasm/`, not the old `misc/` path.
