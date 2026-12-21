#!/bin/bash
# Copy bundled notices and all vendor license texts, retaining relative paths.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
dest="$(cd "$1" && pwd)/Notices"
cd "$root"
mkdir -p "$dest/licenses"
cp THIRD_PARTY_NOTICES.md Go-LICENSE "$dest/"
cp licenses/*.txt licenses/*.json "$dest/licenses/"
find ui/vendor -type f \( -iname '*license*' -o -iname '*notice*' -o -name 'OFL.txt' -o -iname '*copyright*' \) -print0 |
while IFS= read -r -d '' f; do
  mkdir -p "$dest/$(dirname "$f")"
  cp "$f" "$dest/$f"
done
