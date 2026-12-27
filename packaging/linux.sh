#!/usr/bin/env bash
set -euo pipefail

version=${1:?usage: bash packaging/linux.sh VERSION}
GOARCH=$(go env GOARCH)
export VERSION=$version GOARCH
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir "$work/prontosaurus"
install -m755 build/bin/prontosaurus "$work/prontosaurus/"
cp -r build/notices "$work/prontosaurus/"
tar -czf "artifacts/prontosaurus-$version-linux-$GOARCH.tar.gz" -C "$work" prontosaurus
for format in deb rpm archlinux; do
    go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package \
        --config packaging/nfpm.yaml --packager "$format" --target artifacts/
done
bash packaging/flatpak.sh "$version" "artifacts/prontosaurus_${version}_$GOARCH.deb"
