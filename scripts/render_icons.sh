#!/usr/bin/env bash
# Renders the PNG icons in assets/icon from the SVG masters.
#
#   scripts/render_icons.sh
#
# The large sizes come straight from space.svg and space-light.svg. The small
# ones (128 and below) are drawn again for each size, with every measure
# rounded to whole pixels and a lighter, wider third bar, so the mark stays
# readable at 16 pixels. The PNG files are committed: run this only after the
# masters change.
set -euo pipefail

cd "$(dirname "$0")/.."
DIR="assets/icon"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

command -v sips >/dev/null || { echo "sips not found: this script needs macOS" >&2; exit 1; }

# png <svg> <pixels> <output>
png() {
  sips -s format png -z "$2" "$2" "$1" --out "$3" >/dev/null
  echo "$3"
}

# small <pixels>: the icon drawn for exactly that size.
small() {
  awk -v px="$1" '
    function round(x) { return int(x + 0.5) }
    function atleast(n, x) { return x < n ? n : x }
    BEGIN {
      tiny = px <= 16
      r    = round(px * 0.227)
      pad  = round(px * (tiny ? 0.19 : 0.21))
      gap  = atleast(1, round(px * 0.068))
      bh   = atleast(2, round(px * 0.095))
      br   = atleast(1, round(px * 0.02))
      w    = px - 2 * pad
      y    = (px - (3 * bh + 2 * gap)) / 2
      printf "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%d\" height=\"%d\" viewBox=\"0 0 %d %d\">\n", px, px, px, px
      printf "<rect width=\"%d\" height=\"%d\" rx=\"%d\" fill=\"#0F0F12\"/>\n", px, px, r
      bar = "<rect x=\"%d\" y=\"%g\" width=\"%g\" height=\"%d\" rx=\"%d\" fill=\"%s\"/>\n"
      printf bar, pad, y, w, bh, br, "#FFFFFF"
      printf bar, pad, y + bh + gap, w * 0.62, bh, br, "#8B8B93"
      printf bar, pad, y + 2 * (bh + gap), w * (tiny ? 0.40 : 0.30), bh, br, "#4A4A52"
      print "</svg>"
    }' >"$TMP/space-$1.svg"
  png "$TMP/space-$1.svg" "$1" "$DIR/space-$1.png"
}

png "$DIR/space.svg" 1024 "$DIR/space-1024.png"
png "$DIR/space.svg" 512 "$DIR/space-512.png"
png "$DIR/space-light.svg" 1024 "$DIR/space-light-1024.png"
for px in 128 64 32 16; do
  small "$px"
done
