#!/usr/bin/env bash
set -euo pipefail

# Collect the licences of everything that the binary contains.
out=${1:?usage: bash packaging/notices.sh DESTINATION}
mkdir -p "$out/go"
cp LICENSE "$out/"
cp -R packaging/notices/philips-gallery "$out/"
# Guigui embeds the Inter font, but its module does not carry the licence of the font.
cp -R packaging/notices/inter "$out/"
cp -R packaging/notices/jetbrains-mono "$out/"
cp -R packaging/notices/philips "$out/"
goroot=$(go env GOROOT)
licence=$goroot/LICENSE
# Nix omits the root licence but keeps the same Go licence in x/sys.
[[ -f $licence ]] || licence=$goroot/src/vendor/golang.org/x/sys/LICENSE
cp "$licence" "$out/go/LICENSE"
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/prontosaurus |
    sort -u | while read -r module dir; do
    mkdir -p "$out/go/$module"
    # A module without a licence file fails here.
    cp "$dir"/LICENSE* "$out/go/$module/"
    for file in "$dir"/COPYING* "$dir"/NOTICE* "$dir"/THIRD_PARTY*; do
        if [[ -f $file ]]; then
            cp "$file" "$out/go/$module/"
        fi
    done
done
find "$out" -type f -exec chmod 644 {} +
