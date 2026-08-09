#!/usr/bin/env bash
# The visual regression harness. "Identical to the desktop editor" is a machine-checkable
# claim, so this is what checks it: screenshot both editors at 1920x1080 and diff the pixels,
# then render both PDFs, rasterise them and diff those.
#
#   tools/regress.sh            everything, and the report Gate A wants
#   tools/regress.sh screens    the 8 editor screens only
#   tools/regress.sh pdfs       the 6 PDFs only
#
# Four things this already knows, each of which costs a day to learn the hard way:
#
#  1. The PDF preview pane renders BLANK under headless Chrome, which ships no PDF plugin, so
#     the viewer rectangle is masked here and the PDF is compared separately.
#  2. PDFs are never byte-identical between runs: CreationDate is stamped per render. They are
#     rasterised with pdftoppm and compared as pixels instead.
#  3. `pkill -f cvindex` kills the shell running this, because that shell's own command line
#     contains the string. The PID is recorded at start and used instead.
#  4. cv.db runs in WAL mode, so copying it without cv.db-wal can hand you a silently empty
#     database. All three are copied, and the desktop binary is pointed at the copy with
#     CVINDEX_DB rather than being copied itself.
#
# A fifth, learned here: a screenshot taken with --virtual-time-budget fires before a 2.5MB
# WASM binary has finished compiling, giving a blank page. cdp waits for a real condition in
# the page instead, which is why every shot goes through it.
set -uo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD
WORK=${WORK:-/tmp/ogr-regress}
SRC=/path/to/cv-index
PORT=${PORT:-8791}
HTTP=${HTTP:-8080}
# the .viewer rectangle at 1920x1080, measured once from the baseline screenshot
MASK=898,0,760,1080
SCREENS="profile descriptions experiences education licences skills languages activities"
TEMPLATES="double single ats"
# #bare leaves out the draft screens that have no desktop equivalent. It is a fragment rather
# than a query parameter so it never reaches the Go router: the HTML being compared is
# unchanged as well as the pixels.
# A fresh browser profile has an empty IndexedDB and this build starts empty on purpose, so
# the example has to be loaded before there is anything to compare with the reference app,
# whose own database is that same fixture.
READY='for (let i=0;i<400;i++){ if (document.querySelector(".grid4")) break; await new Promise(r=>setTimeout(r,50)); } if (resumeDump().length < 2000) { await loadExample(); await new Promise(r=>setTimeout(r,800)); } await new Promise(r=>setTimeout(r,600)); return document.title;'

mkdir -p "$WORK"/{desk,new,pdf}
fails=0

start_desktop() {
  # Delete before copying. The WAL trap has a second half: a stale cv.db-wal left in the
  # destination from a previous run is replayed over the fresh cv.db, so the reference app
  # comes up holding the settings the PDF pass wrote last time and every screen differs by the
  # same handful of pixels. do_pdfs posts a template and a photo choice to this database,
  # which is exactly why it has to be thrown away rather than overwritten.
  rm -f "$WORK"/cv.db "$WORK"/cv.db-wal "$WORK"/cv.db-shm
  for f in cv.db cv.db-wal cv.db-shm; do cp "$SRC/$f" "$WORK/" 2>/dev/null; done
  free_port $PORT
  CVINDEX_DB="$WORK/cv.db" CVINDEX_ADDR=$PORT "$SRC/cvindex" >"$WORK/desktop.log" 2>&1 &
  echo $! > "$WORK/desktop.pid"
  sleep 3
}

start_static() {
  free_port $HTTP
  ( cd "$ROOT/dist" && exec python3 -m http.server $HTTP >"$WORK/static.log" 2>&1 ) &
  echo $! > "$WORK/static.pid"
  sleep 1
}

# free_port kills whatever still holds a port from a previous run. Without it a leftover
# reference app keeps 8791, the freshly started one cannot bind and dies quietly, and every
# screenshot is taken against the OLD process, holding whatever the last PDF pass wrote to its
# settings. That reads as a real regression on every screen at once, which is what it did.
# By port, never by name: `pkill -f cvindex` matches the shell running this script.
free_port() {
  local pid
  pid=$(ss -lptnH "sport = :$1" 2>/dev/null | grep -oE 'pid=[0-9]+' | head -1 | cut -d= -f2)
  [ -n "$pid" ] && { kill "$pid" 2>/dev/null; sleep 1; }
  return 0
}

stop() { # by recorded PID, never by name
  for f in "$WORK/desktop.pid" "$WORK/static.pid"; do
    [ -f "$f" ] && kill "$(cat "$f")" 2>/dev/null
    rm -f "$f"
  done
}
trap stop EXIT

pixels() { # pixels <a.png> <b.png> [maskargs...]
  "$WORK/pxdiff" "$@" 2>&1 | grep -oE '^[0-9]+' | head -1
}

# report counts a difference as a failure. gauge only prints it: after the `pixel-identical`
# tag the editor's own wording, wordmark and data panel are deliberately no longer the desktop
# program's, so the screen comparison became a record of how far it has moved rather than a
# gate. The PDF comparison is still a gate, because the renderer did not change and must not.
report() { # report <label> <count>
  if [ "${2:-x}" = 0 ]; then
    printf '  %-26s %s\n' "$1" "0 pixels"
  else
    printf '  %-26s %s pixels  <-- DIFFERS\n' "$1" "${2:-?}"
    fails=$((fails + 1))
  fi
}

gauge() { printf '  %-26s %s pixels\n' "$1" "${2:-?}"; }

build() {
  ( cd "$ROOT/tools/pxdiff" && go build -o "$WORK/pxdiff" . ) || exit 1
  ( cd "$ROOT" && go build -o "$WORK/ogr" . ) || exit 1
}

do_screens() {
  echo "editor screens, 1920x1080, viewer pane masked at $MASK"
  echo "  (a record, not a gate: see git tag pixel-identical for the run where these were zero)"
  for t in $SCREENS; do
    W=1920 H=1080 cdp "http://127.0.0.1:$PORT/?tab=$t" "$READY" "$WORK/desk/$t.png" >/dev/null 2>&1
    W=1920 H=1080 cdp "http://127.0.0.1:$HTTP/?tab=$t#bare" "$READY" "$WORK/new/$t.png" >/dev/null 2>&1
    gauge "$t" "$(pixels -mask "$MASK" -out "$WORK/new/$t.diff.png" "$WORK/desk/$t.png" "$WORK/new/$t.png")"
  done
}

do_pdfs() {
  echo "PDFs, three templates with the photo on and off, rasterised at 100dpi"
  for tpl in $TEMPLATES; do
    for photo in on off; do
      on=1; arg=""
      [ "$photo" = off ] && { on=0; arg=nophoto; }
      # the desktop renders whatever its settings say, so the settings are what get posted
      curl -s -o /dev/null -X POST --data "key=$tpl"  "http://127.0.0.1:$PORT/template"
      curl -s -o /dev/null -X POST --data "on=$on"    "http://127.0.0.1:$PORT/photo"
      curl -s "http://127.0.0.1:$PORT/pdf" -o "$WORK/pdf/desk-$tpl-$photo.pdf"
      "$WORK/ogr" pdf "$ROOT/dist/demo.json" "$tpl" "$arg" > "$WORK/pdf/new-$tpl-$photo.pdf"
      rm -f "$WORK"/pdf/{desk,new}-"$tpl"-"$photo"-*.png
      pdftoppm -png -r 100 "$WORK/pdf/desk-$tpl-$photo.pdf" "$WORK/pdf/desk-$tpl-$photo"
      pdftoppm -png -r 100 "$WORK/pdf/new-$tpl-$photo.pdf"  "$WORK/pdf/new-$tpl-$photo"
      for page in "$WORK/pdf/new-$tpl-$photo"-*.png; do
        [ -e "$page" ] || continue
        n=$(basename "$page" .png | sed 's/.*-//')
        report "$tpl photo=$photo page $n" \
          "$(pixels -out "$WORK/pdf/diff-$tpl-$photo-$n.png" "$WORK/pdf/desk-$tpl-$photo-$n.png" "$page")"
      done
    done
  done
}

build
case "${1:-all}" in
  screens) start_desktop; start_static; do_screens ;;
  pdfs)    start_desktop; do_pdfs ;;
  *)       start_desktop; start_static; do_screens; do_pdfs ;;
esac

echo
if [ "$fails" = 0 ]; then
  echo "every gated comparison is zero. Images: $WORK"
else
  echo "$fails gated comparison(s) differ. Diff images: $WORK"
fi
exit $((fails > 0))
