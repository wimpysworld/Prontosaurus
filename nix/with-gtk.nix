# Runs one command with GTK 3, for the file chooser of a development build. The
# paths are not in the shell itself, because the newer GLib there stops programs
# that were built with an older glibc.
{ pkgs, ... }:
let
  inherit (pkgs) lib;
in
lib.optional pkgs.stdenv.hostPlatform.isLinux (
  pkgs.writeShellScriptBin "with-gtk" ''
    export LD_LIBRARY_PATH="${
      lib.makeLibraryPath [
        pkgs.glib
        pkgs.gtk3
      ]
    }''${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
    # GTK stops the application when it cannot find its settings schemas.
    export XDG_DATA_DIRS="${
      lib.concatStringsSep ":" [
        (pkgs.glib.getSchemaDataDirPath pkgs.gtk3)
        (pkgs.glib.getSchemaDataDirPath pkgs.gsettings-desktop-schemas)
        "${pkgs.adwaita-icon-theme}/share"
        "${pkgs.hicolor-icon-theme}/share"
      ]
    }:''${XDG_DATA_DIRS:-/usr/local/share:/usr/share}"
    export GDK_PIXBUF_MODULE_FILE="${pkgs.librsvg}/${pkgs.gdk-pixbuf.binaryDir}/loaders.cache"
    exec "$@"
  ''
)
