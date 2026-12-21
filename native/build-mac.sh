#!/bin/bash
# Rebuild on this Mac using the local SDK and Go toolchain. No login, package
# downloads, third-party Go dependencies or remote signing are required.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ "$(uname -s)" == Darwin ]] || { echo '完整版本需要在 macOS 上构建。' >&2; exit 1; }
if [[ "$#" -gt 1 || ( "$#" -eq 1 && "${1:-}" != --universal ) ]]; then
    echo '用法 bash native/build-mac.sh [--universal]' >&2
    exit 2
fi
export GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOENV=off GOFLAGS= CGO_ENABLED=0 GOOS=darwin
command -v go >/dev/null || { echo "此构建需要 Go 1.24 或更高版本。若仅安装了 Apple 工具链，请使用随附的 Swift 版构建脚本。" >&2; exit 1; }
xcrun --sdk macosx --find clang >/dev/null || { echo "找不到 Apple Clang，请安装 Xcode 命令行工具。" >&2; exit 1; }
xcrun --sdk macosx --find lipo >/dev/null || { echo "找不到 lipo，请检查 Apple 工具链。" >&2; exit 1; }
cpu="$(uname -m)"
case "$cpu" in
    arm64) export GOARCH=arm64 ;;
    x86_64) export GOARCH=amd64 ;;
    *) echo "暂不支持当前架构 $cpu" >&2; exit 1 ;;
esac
go version
go test -count=1 -buildvcs=false ./...
out="$(mktemp -d "$PWD/Akasha-build-XXXXXX")"
app="$out/虚空终端.app"
contents="$app/Contents"
main="$contents/MacOS/Akasha"
helper="$contents/Helpers/AkashaService"
mkdir -p "$contents/Helpers" "$contents/MacOS" "$contents/Resources"
cp native/Info.plist "$contents/Info.plist"
cp native/Akasha.icns "$contents/Resources/"
plutil -lint "$contents/Info.plist"

build_slice() {
    local cpu="$1" goarch="$2" reader="$3" service="$4"
    GOARCH="$goarch" go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$service" .
    xcrun --sdk macosx clang -arch "$cpu" -mmacosx-version-min=13.3 -O2 -fobjc-arc -fblocks \
        -framework Cocoa -framework WebKit -framework Security native/main.m -o "$reader"
}

if [[ "${1:-}" == --universal ]]; then
    architectures=(arm64 x86_64)
    build_slice arm64 arm64 "$out/reader-arm64" "$out/service-arm64"
    build_slice x86_64 amd64 "$out/reader-x86_64" "$out/service-x86_64"
    xcrun lipo -create -output "$main" "$out/reader-arm64" "$out/reader-x86_64"
    xcrun lipo -create -output "$helper" "$out/service-arm64" "$out/service-x86_64"
    rm "$out/reader-arm64" "$out/reader-x86_64" "$out/service-arm64" "$out/service-x86_64"
else
    architectures=("$cpu")
    build_slice "$cpu" "$GOARCH" "$main" "$helper"
fi
chmod 755 "$main" "$helper"
for exe in "$main" "$helper"; do
    test -x "$exe"
    file "$exe"
    xcrun lipo "$exe" -verify_arch "${architectures[@]}"
done
bash native/copy-notices.sh "$contents/Resources"
codesign --force --sign - "$helper"
codesign --force --sign - "$app"
codesign --verify --strict --deep "$app"
printf '本机构建完成，应用位于 %s\n' "$app"
echo '此构建只有本地临时签名，未公证。'
