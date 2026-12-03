# OffGridResume: working rules

A resume builder that runs entirely in the browser. Static files, no backend, no account. The
career data lives in the user's own IndexedDB and is exported to a real `.json` file they own.
The page's host cannot see anyone's data, because there is no server to see with.

Version 1.0.0. Module `offgridresume`. Apache License 2.0. Go 1.26.5 or newer.

## Branches and publishing

- Work lands on `dev` and reaches `main` by pull request.
- `main` and its tags reach GitHub through a publish job started by hand, and GitHub Pages serves
  the site from there.
- The repository holds the program and its tests only. Notes, plans and design rationale stay
  outside it.

## The layout

`internal/resume` is the application and is one package on purpose: the store calls the
renderer, the renderer uses a type declared in `ui.go`, and the render tests reach unexported
`Store` methods. `internal/web` is the transport shim that replaces `net/http`. `static/` is
served as plain files. `dist/` is built by `build.sh` and not tracked. `tools/` holds the browser
check and the fixture generator. `verify/` holds the golden page harness.

## Hard rules

- `render_test.go` and `render_layout_test.go` are the renderer's contract. Editing a test to
  make it pass is how a regression ships. Changing a fixture is allowed, changing what an
  assertion means is not.
- The stored document is a contract: it is the only durable copy a user has. Renaming a key or
  changing a shape needs a migration in `comeForward` and a test that a document written by the
  previous format still loads with everything in it. `adoptFormat1` is the worked example.
- Never reuse `jsonresume.go` as a storage schema. It is lossy.
- A new dependency or copied asset gets its licence text in `THIRD-PARTY-NOTICES.txt`.
- `verify/goldens.sh -update` re-records the reference images. Never run it because a check went
  red.

## Testing

`./test.sh` is the one command: gofmt, `go vet`, the Go tests, a WASM build, syntax checks and
the golden pages (when `pdftoppm` is installed). It drives no browser. A green suite once sat
over a dead application, because no Go test crosses the boundary between `main_wasm.go` and the
JavaScript. So also drive the page:

```bash
./build.sh
cd dist && python3 -m http.server 8080      # leave it running
tools/browsercheck.py                        # 69 stages in a real browser
```

Traps: the PDF preview pane renders blank under headless Chrome (mask it and rasterise the PDF
with `pdftoppm`), PDFs are never byte identical (`CreationDate`), `wasm_exec.js` is at
`$(go env GOROOT)/lib/wasm/`, and a screenshot taken before the 11MB WASM binary has compiled
shows a blank page (wait for a condition in the page first).
