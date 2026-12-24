#!/usr/bin/env bash
# Re-exports every draw.io diagram used by docs/architecture/index.html to SVG.
# Run after editing any .drawio file:  bash docs/architecture/export-diagrams.sh
# Needs draw.io Desktop (winget install JGraph.Draw). Set DRAWIO if it lives elsewhere.
set -euo pipefail

cd "$(dirname "$0")/diagrams"

if [ -z "${DRAWIO:-}" ]; then
	for p in "/d/Program Files/draw.io/draw.io.exe" "/c/Program Files/draw.io/draw.io.exe" \
		"${LOCALAPPDATA:-}/Programs/draw.io/draw.io.exe" "/Applications/draw.io.app/Contents/MacOS/draw.io"; do
		if [ -x "$p" ]; then DRAWIO="$p"; break; fi
	done
fi
if [ -z "${DRAWIO:-}" ]; then
	echo "draw.io not found; set DRAWIO=/path/to/draw.io" >&2
	exit 1
fi

# light theme: the page shows diagrams on a white card in both light and dark mode
export_svg() {
	"$DRAWIO" -x -f svg --theme light --embed-svg-fonts false -b 10 -o "$2" "$1"
}

for f in *.drawio; do
	export_svg "$f" "${f%.drawio}.svg"
done
# the ER diagram stays at docs/er-diagram.drawio (CLAUDE.md points there)
export_svg ../../er-diagram.drawio er-diagram.svg
