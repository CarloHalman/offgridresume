# OffGridResume

A resume builder that runs entirely in your browser. No account, no upload, no server: your
data stays on your own computer.

Tailoring your resume by hand leaves you with a pile of versions. You rewrite the same things and
try to remember what you wrote last time. OffGridResume keeps everything you have written in one
place. For each application you pick what fits and save it as its own version.

![The editor with an example resume: the sections on the left, the job being edited beside them, the PDF preview, and on the right the look, your data and the saved versions](screenshot.png)

## Quick start

Open [carlohalman.github.io/offgridresume](https://carlohalman.github.io/offgridresume/) in a
desktop browser and start typing. **Show example** shows a finished resume first.

To host it yourself, build it with Go 1.26.5 or newer and serve the folder `dist/`:

```bash
./build.sh
cd dist && python3 -m http.server 8080
```

Then open `http://localhost:8080`.

## Features

- Three layouts: double column, single column, and plain text for job portals.
- A PDF preview that follows every edit.
- One saved version per application, each with its own entries, order, layout, colour and language.
- Hide an entry with its eye, without deleting it.
- The resume prints in English, Dutch, French, German, Spanish, Italian or Portuguese. The editor
  itself is in English.
- Hand the export to the AI agent of your choice for help, then import the result.
- Every PDF also holds your data in the [JSON Resume](https://jsonresume.org) format, for programs
  that read resumes.
- It does not work on phones: the editor needs a wide screen.

## Keep your data safe

Your resume is saved in the browser as you type, but a browser can lose it. Clearing site data
deletes it, and Safari does so by itself after seven days without a visit.

**Export a copy** saves everything in one `.json` file. Do this after each session that matters.
**Import** reads the file back, on this computer or another. Nobody else has a copy, so nobody can
restore it for you.

## Tests

```bash
./test.sh              # everything that needs no browser
tools/browsercheck.py  # the page in Chrome, with dist/ served on port 8080
```

## Licence

Apache License 2.0, see [LICENSE](LICENSE). The code of others that is built in is listed in
[THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).

Written by Claude Opus 5.5 and Claude Sonnet 5.5.
