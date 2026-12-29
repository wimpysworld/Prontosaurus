#!/usr/bin/env bash
set -euo pipefail

# Put the files of the Debian package in a Flatpak bundle.
version=${1:?usage: bash packaging/flatpak.sh VERSION DEB}
deb=${2:?usage: bash packaging/flatpak.sh VERSION DEB}
id=world.wimpys.prontosaurus
case $(go env GOARCH) in
    amd64) arch=x86_64 ;;
    arm64) arch=aarch64 ;;
    *)
        echo "Unsupported architecture" >&2
        exit 1
        ;;
esac
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
app="$work/app"
share="$app/files/share"

mkdir -p "$app/files" "$app/var"
# flatpak build-init writes the same file, but it needs the whole development kit.
cat >"$app/metadata" <<METADATA
[Application]
name=$id
runtime=org.freedesktop.Platform/$arch/26.08
sdk=org.freedesktop.Sdk/$arch/26.08
METADATA
dpkg-deb --extract "$deb" "$work/deb"
cp -a "$work/deb/usr/." "$app/files/"
# Flatpak exports only the files that have the name of the application.
sed "s/^Icon=.*/Icon=$id/" "$share/applications/prontosaurus.desktop" >"$share/applications/$id.desktop"
rm "$share/applications/prontosaurus.desktop"
mv "$share/icons/hicolor/scalable/apps/"{prontosaurus,"$id"}.svg
mkdir -p "$share/metainfo"
sed -e "s/@VERSION@/$version/" -e "s/@DATE@/$(git log -1 --format=%cs)/" \
    "packaging/$id.metainfo.xml" >"$share/metainfo/$id.metainfo.xml"
appstreamcli validate --no-net "$share/metainfo/$id.metainfo.xml"
appstreamcli compose --no-net --prefix=/ --origin="$id" --components="$id" --result-root="$app/files" \
    --data-dir="$share/app-info/xmls" --icons-dir="$share/app-info/icons/flatpak" "$app/files"

# A configuration can be on any drive, and a save writes a new file beside the original.
# The application draws with X11. On Wayland, --socket=fallback-x11 would leave it without a display.
# A USB to serial adapter has no permission of its own, so it needs --device=all. The application has no network.
flatpak build-finish "$app" --command=prontosaurus \
    --filesystem=host --share=ipc --socket=x11 --device=all
flatpak build-export --arch="$arch" "$work/repo" "$app" stable
flatpak build-bundle --arch="$arch" --runtime-repo=https://dl.flathub.org/repo/flathub.flatpakrepo \
    "$work/repo" "artifacts/prontosaurus-$version-$arch.flatpak" "$id" stable
