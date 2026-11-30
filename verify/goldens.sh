#!/usr/bin/env bash
# goldens.sh - render every template against every fixture and diff the result, pixel for
# pixel, against the reference images in verify/goldens/.
#
#   verify/goldens.sh            check. Exit 1 if a single pixel moved.
#   verify/goldens.sh -update    re-record the references.
#
# What this is for: the renderer's output is the product. A change to a font size, a margin,
# a page-break rule or a draw order can leave every unit test green and still ruin the page.
# This is the check that looks at the page.
#
# What it can and cannot tell you. It proves nothing has drifted since the references were
# recorded. It cannot tell you the references were right in the first place, because it has no
# opinion of its own — it only remembers. That is why -update is not something to run because
# a check went red. Look at what moved first, decide it is an improvement, and only then
# re-record.
#
# PDFs are never byte-identical between runs: CreationDate is stamped into every render. So
# they are rasterised with pdftoppm and compared as images.
#
# 72dpi, not higher. A point is a pixel at 72dpi, so the smallest shift the layout engine can
# express still moves one, and the reference set stays small enough to live in a repository
# people clone.
#
# Needs: go, pdftoppm (poppler-utils).
set -uo pipefail
cd "$(dirname "$0")/.." || exit
ROOT=$PWD
GOLD=$ROOT/verify/goldens
WORK=${WORK:-$(mktemp -d)}
DPI=72
UPDATE=${1:-}

command -v pdftoppm >/dev/null || { echo "pdftoppm not found: apt install poppler-utils"; exit 1; }

mkdir -p "$GOLD" "$WORK"
go build -o "$WORK/ogr" . || exit 1
( cd "$ROOT/verify/pxdiff" && go build -o "$WORK/pxdiff" . ) || exit 1

fixtures=(internal/resume/testdata/fixture.json internal/resume/testdata/bigfixture.json
  internal/resume/testdata/dutchfixture.json)
templates=(double single ats)

fails=0
pages=0

for fx in "${fixtures[@]}"; do
  name=$(basename "$fx" .json)
  for tpl in "${templates[@]}"; do
    for photo in on off; do
      # The ATS template ignores the photo setting rather than honouring it, which
      # TestATSIgnoresAccentAndPhoto asserts. Recording both variants would store two
      # identical images and check the same thing twice.
      [ "$tpl" = ats ] && [ "$photo" = off ] && continue
      arg=""; [ "$photo" = off ] && arg=nophoto
      pdf=$WORK/$name-$tpl-$photo.pdf
      if ! "$WORK/ogr" pdf "$fx" "$tpl" $arg > "$pdf" 2>"$WORK/err"; then
        echo "  RENDER FAILED $name $tpl photo=$photo: $(head -1 "$WORK/err")"
        fails=$((fails + 1)); continue
      fi
      pdftoppm -r $DPI -png "$pdf" "$WORK/$name-$tpl-$photo" || exit 1
      for png in "$WORK/$name-$tpl-$photo"-*.png; do
        page=${png##*-}; page=${page%.png}
        ref=$GOLD/$name-$tpl-$photo-$page.png
        pages=$((pages + 1))
        if [ "$UPDATE" = "-update" ]; then
          cp "$png" "$ref"
          printf '  recorded %-42s\n' "$(basename "$ref")"
          continue
        fi
        if [ ! -f "$ref" ]; then
          printf '  %-42s NO REFERENCE (run -update)\n' "$(basename "$ref")"
          fails=$((fails + 1)); continue
        fi
        n=$("$WORK/pxdiff" "$ref" "$png" 2>&1 | grep -oE '^[0-9]+' | head -1)
        n=${n:-unreadable}
        printf '  %-42s %s pixels\n' "$(basename "$ref")" "$n"
        [ "$n" != "0" ] && fails=$((fails + 1))
      done
    done
  done
done

echo
if [ "$UPDATE" = "-update" ]; then
  echo "recorded $pages reference pages in verify/goldens/"
  echo "Look at them before committing. A reference is a claim that this is correct."
  exit 0
fi
if [ "$fails" -eq 0 ]; then
  echo "$pages pages, every one identical to its reference"
  exit 0
fi
echo "FAILED: $fails of $pages pages differ. Images kept in $WORK"
exit 1
