# Shared by build.sh and dump.sh. Sets HERE, WORK, and JAVA as a command array.
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
WORK=${PRONTOSAURUS_REFERENCE:-${XDG_CACHE_HOME:-$HOME/.cache}/prontosaurus-reference}
NIXPKGS=github:NixOS/nixpkgs/1fbe61b5b2777efca71359c92e61e1a638760997
JDK=$(nix build --no-link --print-out-paths "$NIXPKGS#jdk_headless")
# hashCode=2 gives every object the same identity hash. Tonto orders records by
# Hashtable iteration, so without it the record order depends on the JVM.
JAVA=("$JDK/bin/java" -Djava.awt.headless=true -XX:+UnlockExperimentalVMOptions
	-XX:hashCode=2 -cp "$WORK/classes")
