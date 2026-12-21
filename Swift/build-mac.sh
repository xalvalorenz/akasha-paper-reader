#!/bin/bash
# Build for this Mac only. No package manager, network access or Go required.
set -euo pipefail
umask 077
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/.." && pwd)"
if [[ "$(uname -s)" != Darwin ]]; then
    echo '请在装有 Apple Swift 编译器的 Mac 上运行此脚本。' >&2
    exit 1
fi
if ! /usr/bin/xcrun --find swiftc >/dev/null 2>&1; then
    echo '未找到 Swift 工具链。请先运行 xcode-select --install，安装完成后重试。' >&2
    exit 1
fi
for file in Swift/main.swift Swift/Loopback.swift Swift/Library.swift native/Akasha.icns native/Info.plist \
            ui/index.html ui/app.js ui/vendor/pdfjs/pdf.worker.min.mjs sample/barron.json sample/tensor.json; do
    if [[ ! -f "$root/$file" ]]; then
        echo "缺少源码或资源文件 $file。请解压完整源码目录。" >&2
        exit 1
    fi
done
sdk="$(/usr/bin/xcrun --sdk macosx --show-sdk-path)"
out="$(/usr/bin/mktemp -d "$root/Swift-Build-XXXXXX")"
contents="$out/虚空终端.app/Contents"
/bin/mkdir -p "$contents/MacOS" "$contents/Resources"
echo '正在用本机 Swift 工具链编译虚空终端…'
/usr/bin/xcrun --sdk macosx swiftc -swift-version 5 -sdk "$sdk" -target "$(uname -m)-apple-macosx13.3" \
    -framework AppKit -framework WebKit -framework Foundation -framework CryptoKit \
    "$here/main.swift" "$here/Loopback.swift" "$here/Library.swift" -o "$contents/MacOS/Akasha"
/bin/cp "$root/native/Info.plist" "$contents/Info.plist"
/usr/libexec/PlistBuddy -c 'Set :CFBundleIdentifier local.akasha.paperreader.swift' "$contents/Info.plist"
/usr/libexec/PlistBuddy -c 'Set :CFBundleExecutable Akasha' "$contents/Info.plist"
/bin/cp "$root/native/Akasha.icns" "$contents/Resources/Akasha.icns"
/bin/cp -R "$root/ui" "$root/sample" "$contents/Resources/"
/usr/bin/plutil -lint "$contents/Info.plist"
bash "$root/native/copy-notices.sh" "$contents/Resources"
/usr/bin/codesign --force --sign - "$out/虚空终端.app"
/usr/bin/codesign --verify --strict --deep "$out/虚空终端.app"
/usr/bin/file "$contents/MacOS/Akasha"
"$contents/MacOS/Akasha" --self-test
printf '已在本机生成 %s\n' "$out/虚空终端.app"
