#!/usr/bin/env bash
set -euo pipefail

# Install the bundle and open it in its sandbox. Needs a session bus and an X server.
version=${1:?usage: dbus-run-session -- xvfb-run -a bash packaging/verify-flatpak.sh VERSION}
id=world.wimpys.prontosaurus

flatpak remote-add --user --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo
flatpak install --user --noninteractive --assumeyes "artifacts/prontosaurus-$version-$(uname -m).flatpak"
flatpak run --user "$id" --version | grep -Fx "prontosaurus $version"

# GTK loads when the first file dialogue opens. Its window proves that the runtime has it.
flatpak run --user "$id" &
trap 'flatpak kill "$id" || true' EXIT
window=$(timeout 60 xdotool search --sync --onlyvisible --class '^prontosaurus$' | head -1)
sleep 3 # The first frame draws after the window opens.
# Tab moves to the Open button.
xdotool windowfocus --sync "$window" key Tab sleep 1 key Return
for _ in {1..20}; do
    if xdotool search --onlyvisible --name . | grep -vFx "$window" | grep -q .; then
        echo "The file dialogue opened"
        exit 0
    fi
    sleep 1
done
echo "The file dialogue did not open" >&2
exit 1
