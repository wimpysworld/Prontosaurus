#!/usr/bin/env bash
set -euo pipefail

version=${1:?usage: bash packaging/macos.sh VERSION}
stage=$(mktemp -d build/macos.XXXXXXXX)
trap 'rm -rf "$stage"' EXIT
app="$stage/Prontosaurus.app"
contents="$app/Contents"
icons="$stage/Prontosaurus.iconset"
mkdir -p "$contents/MacOS" "$contents/Resources" "$icons"
cp -R build/notices "$contents/Resources/"
cp packaging/Info.plist "$contents/"
plutil -insert CFBundleShortVersionString -string "$version" "$contents/Info.plist"
plutil -insert CFBundleVersion -string "$version" "$contents/Info.plist"

for size in 16 32 128 256 512; do
    sips -z "$size" "$size" packaging/icon.png --out "$icons/icon_${size}x$size.png"
    sips -z $((size * 2)) $((size * 2)) packaging/icon.png --out "$icons/icon_${size}x$size@2x.png"
done
iconutil -c icns "$icons" -o "$contents/Resources/Prontosaurus.icns"

install -m755 build/bin/prontosaurus "$contents/MacOS/Prontosaurus"
codesign --force --sign - "$app"
archive="artifacts/prontosaurus-$version-macos-$(go env GOARCH).zip"
rm -f "$archive"
ditto -c -k --keepParent "$app" "$archive"

ditto -x -k "$archive" "$stage/verify"
app="$stage/verify/Prontosaurus.app"
codesign --verify --deep --strict --verbose "$app"
"$app/Contents/MacOS/Prontosaurus" --version | grep -Fx "prontosaurus $version"
