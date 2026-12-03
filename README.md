# OffGridResume

A CV builder that runs entirely in your browser. No account, no upload, no server.

Your career data goes into your own browser's storage and comes out as a `.json` file you own.
There is nothing to sign up for, nothing to install, and nobody to trust with it, because there
is no backend to send it to. That is a fact about how it is built, not a promise in a privacy
policy: the whole thing is a folder of static files, and the editor, the layouts and the PDF
renderer are compiled to WebAssembly and run inside your tab.

Three CV layouts, a live PDF preview, and a saved version per application, in seven languages.

![The editor with the example CV loaded: the section list on the left, the entries of the open section beside it, the PDF preview next to those, and the look, data and saved versions settings on the right](screenshot.png)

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
- A live PDF preview that refreshes on every edit. Download PDF asks for the file name.
- Jobs and studies take a role above the employer, one date line with a Current tick, a text,
  bullet points, or both. Studies sort newest first. Activities take a role, an organisation and
  dates. Street and postcode are optional.
- The CV language is set per saved version: English, Dutch, French, German, Spanish, Italian
  or Portuguese. It sets the headings and the short dates, and a date with no month
  prints as the year only.
- A saved version per application. You open it and work in it. It has a name, a description and
  its own ticks, template, accent colour, photo, language, section order and order of entries.
- A tick on every row decides what is on the CV. Untick a row to leave it off without losing it.
- Sections are reordered per version by dragging them in the sidebar or with the up and down
  keys, and entries by dragging them in their list. The sidebar folds to a bar of icons.
- Every PDF carries a machine-readable copy of the same data
  ([JSON Resume](https://jsonresume.org)) embedded inside it.
- Everything you type is saved in your browser as you type, and comes out as one `.json` file you
  own. Export, import and export again produces a byte-identical file. Import refuses a file
  that is not an export, and files from older versions are converted when they load.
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

1. Open the page. A welcome note explains how the program and saving work. The editor starts
   **empty**: nothing is loaded that you did not put there. "Show example" in the right-hand
   column shows a fictional CV if you want to see a finished one first; your own stays as it is,
   and "Back to my resume" brings it back.
2. Fill in your details and career in the middle pane, one section at a time. Press Enter to add
   the next entry. Everything is saved as you type.
3. **The tick decides what is on the CV.** Untick a row to leave it off without losing it.
4. Pick the template, colour, photo and language under Look.
5. **Save as a version** per application and give it a name. It opens at once, and its ticks,
   look and section order belong to it.
6. **Download PDF** gives the CV under a file name you choose. **Export a copy** under Your data
   saves everything as a `.json` file. Do this now and then.

Editing an entry changes it in every version that uses it. That is deliberate: fix a typo once
and every application you have saved is fixed.

## The three templates

Not three looks. Each is the best answer to a different question, and which one you pick is a
decision about the reader.

- **Double column**: the best looking of the three. Rail with your photo, work history beside
  it.
- **Single column**: one reading order, laid out for a person. Still ATS safe.
- **Plain ATS**: plain text, no colour, no photo ever. For a portal you do not trust.

All three draw their text so it extracts in reading order rather than as interleaved columns.

## Requirements

A desktop browser. Chrome, Firefox, Safari and Edge all behave identically.

**Not phones.** The editor is several panes beside a full-size page preview, and iOS Safari will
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
tools/             browsercheck.py and the fixture generator with its character sheets
verify/            the golden-file harness and its reference images
```

`internal/resume` is deliberately one package. The store calls the renderer, the renderer uses a
type declared alongside the router, and the two render tests reach unexported store methods, so
there is no seam to cut along that would not mean rewriting the tests that guard the output.

## Tests

```bash
./test.sh              # formatting, go vet, the Go tests, a WASM build and the golden pages
go test ./...          # the Go tests
tools/browsercheck.py  # checks in a real browser, with dist/ served
verify/goldens.sh      # renders every template and diffs it against the references
```

`test.sh` is the one command for the checks that need no browser. A passing Go suite does not
prove the page works, so `tools/browsercheck.py` drives a real browser against a built `dist/`.
The golden pages need `pdftoppm` (poppler-utils).

## Licence

Apache License 2.0. See `LICENSE`.

Written by Claude Sonnet 5.5.
