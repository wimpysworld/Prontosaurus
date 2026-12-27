#!/usr/bin/env bash
# Usage: dump.sh <file.ccf>. Prints what Tonto reads from the file.
# Run build.sh first.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/env.sh"
exec "${JAVA[@]}" com.neuron.app.tonto.Dump "$1"
