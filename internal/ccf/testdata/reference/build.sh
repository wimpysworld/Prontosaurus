#!/usr/bin/env bash
# Compiles the pinned Tonto revision without its serial code, authors the examples
# again, and checks that they match the committed files.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/env.sh"
REVISION=be1657a50dec084be4e736be08d8ca980be46cc5

if [ ! -d "$WORK/tonto" ]; then
	git clone --quiet --no-checkout https://github.com/stewartoallen/tonto "$WORK/tonto"
	git -C "$WORK/tonto" checkout --quiet --detach "$REVISION"
fi
test "$(git -C "$WORK/tonto" rev-parse HEAD)" = "$REVISION"
test -z "$(git -C "$WORK/tonto" status --porcelain)"

rm -rf "$WORK/classes" "$WORK/example"
mkdir -p "$WORK/classes" "$WORK/example"
# The stubs come first, so javac never reads Tonto's own Tonto.java and Comm.java.
"$JDK/bin/javac" -nowarn -encoding ISO-8859-1 -implicit:class -d "$WORK/classes" \
	-sourcepath "$HERE/stubs:$HERE/src:$WORK/tonto/source" \
	"$HERE"/src/com/neuron/app/tonto/*.java

"${JAVA[@]}" com.neuron.app.tonto.Author "$WORK/example/ru940-example.ccf" \
	"$WORK/example/ru940-invalid-dangling-icon.ccf"
"$HERE/dump.sh" "$WORK/example/ru940-example.ccf" > "$WORK/example/ru940-example.expected.txt"
"${JAVA[@]}" com.neuron.app.tonto.AuthorColor "$WORK/example/ru970-example.ccf"
"$HERE/dump.sh" "$WORK/example/ru970-example.ccf" > "$WORK/example/ru970-example.expected.txt"
for file in "$WORK"/example/*; do
	cmp "$file" "$HERE/../$(basename "$file")"
	echo "matches: $(basename "$file")"
done
