# Requires just 1.29.0 or later.
import 'just/loader.just'

# List available recipes
default:
    @just --list

# Build and run Prontosaurus, with an optional file to open
[positional-arguments]
run *args: build
    $(command -v with-gtk) ./bin/prontosaurus "$@"
