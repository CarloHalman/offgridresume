# OffGridResume

A CV builder that runs entirely in your browser. No account, no upload, no server.

Your career data goes into your own browser's storage and comes out as a `.json` file you own.
There is nothing to sign up for, nothing to install, and nobody to trust with it, because there
is no backend to send it to. That is a fact about how it is built, not a promise in a privacy
policy: the whole thing is a folder of static files, and the editor, the layouts and the PDF
renderer are compiled to WebAssembly and run inside your tab.

Three CV layouts, a live PDF preview, and a saved version per application.

![The editor with the example CV loaded: sections on the left, the PDF preview in the middle, settings on the right](screenshot.png)

Live at [carlohalman.github.io/offgridresume](https://carlohalman.github.io/offgridresume/),
built and published to GitHub Pages from a separate public copy of this project.

## Quick start

Open the live page and start typing, or build it yourself with Go 1.26 or newer. The result is
static files, so any web server will do:

```bash
./build.sh
cd dist && python3 -m http.server 8080
```

Or with Docker, which also gets the `application/wasm` content type right and so starts a
little faster:

```bash
./build.sh
docker run -d --restart unless-stopped -p 8080:80 \
  -v "$PWD/dist:/usr/share/nginx/html:ro" nginx:alpine
```

Nothing leaves the machine either way.

## Features

- Three CV layouts: double column, single column and plain ATS.
- A live PDF preview that refreshes on every edit.
- A saved version per application, which remembers what was ticked, its own template, accent
  colour and whether it shows your photo.
- A tick on every row decides what is on the CV. Untick a row to leave it off without losing it.
- Every PDF carries a machine-readable copy of the same data
  ([JSON Resume](https://jsonresume.org)) embedded inside it.
- Your data stays in your browser's storage and comes out as one `.json` file you own. Export,
  import and export again produces a byte-identical file.
- No account, no upload and no server. Nothing leaves the machine.
- Works in the desktop versions of Chrome, Firefox, Safari and Edge.

## Why another one

Every neighbour in this space is a service you upload your CV to, or a program you self-host.
Both mean your employment history sits on somebody's machine, and the self-hosted ones ask you
to run a server to avoid it.

| | Account | Your data goes to | To use it |
|---|---|---|---|
| The hosted CV builders | yes | their servers | sign up |
| The self-hosted ones | usually | your server | run a server |
| **OffGridResume** | **no** | **nowhere** | **open a page** |

It replaces **CV Index**, a Windows program with the same editor and the same renderer, frozen
at 0.19.0. Its problem was distribution: ordinary people will not download an unsigned `.exe`,
and asking them to is asking for trust that a CV builder has not earned.

## How your data works

Two copies, and it matters which is which.

- **The browser's copy is the working one.** It is what the editor reads and writes. It is not
  permanent: clearing site data removes it, and **Safari deletes it by itself after seven days
  without a visit**.
- **The exported file is the real save.** One `.json` holding everything: your entries, your
  saved versions, your settings and your picture. Back it up like any other file, carry it to
  another machine, or keep several.

The editor says how long ago you last exported, and warns you before you leave with changes
that are not in a file yet. Export, import and export again produces a byte-identical file, so
a copy can be verified rather than hoped about.

Nothing here is recoverable by anyone else if you lose it, because nobody else has a copy. That
is the same property that means nobody else can read it.

## Using it

1. Open the page. The editor starts **empty**: nothing is loaded that you did not put there.
   "Load the example CV" in the right-hand column fills it with a fictional one if you want to
   see what a finished CV looks like first.
2. Fill in your career in the middle pane, one section at a time. Click a row to edit it, drag
   to reorder, use the chevron on a job to open its bullet points.
3. **The tick decides what is on the CV.** Untick a row to leave it off without losing it.
4. **Save a version** per application. It remembers what was ticked, plus its own template,
   accent colour and whether it shows your photo.
5. **Export** downloads the PDF.

Editing an entry changes it in every version that uses it. That is deliberate: fix a typo once
and every application you have saved is fixed.

## The three templates

Not three looks. Each is the best answer to a different question, and which one you pick is a
decision about the reader.

- **Double column** — the best looking of the three. Rail with your photo, work history beside
  it.
- **Single column** — one reading order, laid out for a person. Still ATS safe.
- **Plain ATS** — plain text, no colour, no photo ever. For a portal you do not trust.

All three draw their text so it extracts in reading order rather than as interleaved columns,
and every PDF carries a machine-readable copy of the same data
([JSON Resume](https://jsonresume.org)) embedded inside it.

## Requirements

A desktop browser. Chrome, Firefox, Safari and Edge all behave identically.

**Not phones.** The editor is four panes beside a full-size page preview, and iOS Safari will
not render a PDF inline at all, so a small screen gets an honest sentence instead of a broken
editor.

The first visit downloads about 2.5MB, which is Go's WebAssembly runtime and is cached after
that. There is no second download, and no network traffic at all once it has loaded.

## Building from source

Go 1.26 or newer. No other dependencies, no toolchain to install, no package manager.

```bash
./build.sh           # writes dist/
```

### Where things are

```
main_native.go     the verification harness's way in, package main
main_wasm.go       the JS to WASM surface, package main
internal/resume/   the application: the store, the PDF renderer, the router, the templates
internal/web/      a ~200 line stand-in for net/http, which costs 1.07MB in a WASM bundle
static/            app.css, app.js and boot.js, served as plain files
dist/              the built site, with demo.json copied in from static/
tools/             browsercheck.py, the fixture generator, and the publishing gate
verify/            the golden-file harness and its reference images
docs/              the plan, the history and the screenshots
_archive/          reference material from the desktop program this was ported from, not maintained
```

`internal/resume` is deliberately one package. The store calls the renderer, the renderer uses a
type declared alongside the router, and the two render tests reach unexported store methods, so
there is no seam to cut along that would not mean rewriting the tests that guard the output.

`docs/README.md` indexes the rest: `docs/history/` holds the plan, the gate report and the
porting notes, `docs/reference/` the design rationale, and `docs/screens/` the finished screens.

## Tests

```bash
./test.sh              # formatting, go vet, the Go tests, a WASM build and the golden pages
go test ./...          # 57 tests
tools/browsercheck.py  # 16 checks in a real browser, with dist/ served
verify/goldens.sh      # renders every template and diffs it against the references
```

`test.sh` is the one command for the checks that need no browser. A passing Go suite does not
prove the page works, so `tools/browsercheck.py` drives a real browser against a built `dist/`.
The golden pages need `pdftoppm` (poppler-utils).

## Licence

Apache License 2.0. See `LICENSE`.

Written by Claude Sonnet 5.5.
