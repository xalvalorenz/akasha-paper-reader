#!/bin/bash
# Linux audit build. Requires installed Zig, Go, Python, rcodesign and file.
# No SDK, downloads, developer credentials or publication. Keep output for audit.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd -P)"
src="$(cd "$here/../.." && pwd -P)"
export GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOENV=off GOFLAGS= PYTHONDONTWRITEBYTECODE=1
for bin in zig go python3 rcodesign file; do command -v "$bin" >/dev/null; done
work="$(mktemp -d /tmp/akasha-cross.XXXXXXXX)"
printf 'Working directory %s\n' "$work"
cd "$work"
ln -s "$src" Akasha
mkdir -p build3/sdk
for arch in aarch64 x86_64; do
  short=arm
  if [ "$arch" = x86_64 ]; then short=x86; fi
  zig cc -target "$arch-macos.13.0" -Os -fobjc-arc -fblocks -c Akasha/native/main.m -o "build3/$short.o"
done
python3 "$here/stubs.py"
for arch in aarch64 x86_64; do
  short=arm
  if [ "$arch" = x86_64 ]; then short=x86; fi
  zig cc -target "$arch-macos.13.0" -Os "build3/$short.o" -Lbuild3/sdk -lAppKit -lFoundation -lWebKit -lobjc -lCoreFoundation -lSecurity -Wl,-headerpad,0x400 -o "build3/$short"
done
(
  cd "$src"
  for cpu in amd64 arm64; do
    CGO_ENABLED=0 GOOS=darwin GOARCH="$cpu" go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$work/build3/service-$cpu" .
  done
)
python3 "$here/bundle.py"
app="$work/build3/虚空终端.app"
rcodesign sign "$app/Contents/Helpers/AkashaService"
rcodesign sign "$app"
file "$app/Contents/MacOS/Akasha" "$app/Contents/Helpers/AkashaService"
python3 "$here/check.py" "$app"
printf 'App %s\n' "$app"
