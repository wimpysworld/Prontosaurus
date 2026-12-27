#!/usr/bin/env bash
set -euo pipefail

# Build the packages for this computer in artifacts/.
version=${1:?usage: bash packaging/build.sh VERSION}
case "$(go env GOOS)/$(go env GOARCH)" in
    linux/amd64 | linux/arm64) package=linux ;;
    darwin/amd64 | darwin/arm64) package=macos ;;
    *)
        echo "Unsupported release target" >&2
        exit 1
        ;;
esac
export CGO_ENABLED=0
rm -rf build/notices
bash packaging/notices.sh build/notices
mkdir -p build/bin artifacts
go build -trimpath -ldflags "-s -w -X main.version=$version" -o build/bin/prontosaurus ./cmd/prontosaurus
build/bin/prontosaurus --version | grep -Fx "prontosaurus $version"
bash "packaging/$package.sh" "$version"
