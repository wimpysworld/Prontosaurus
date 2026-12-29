{
  description = "Nix flake";

  inputs = {
    nixpkgs.url = "github:nixos/nixpkgs/nixpkgs-unstable";
  };

  outputs =
    {
      self,
      nixpkgs,
      ...
    }:
    let
      supportedSystems = [
        "x86_64-linux"
        "aarch64-darwin"
        "aarch64-linux"
      ];
      forAllSystems = nixpkgs.lib.genAttrs supportedSystems;
    in
    {
      packages = forAllSystems (
        system:
        let
          pkgs = import nixpkgs { inherit system; };
          package = import ./nix/package.nix { inherit pkgs self; };
        in
        # Expose the project package under its pname and as the default package,
        # only on systems that its meta.platforms allows.
        pkgs.lib.optionalAttrs
          (
            builtins.pathExists ./nix/package.nix && pkgs.lib.meta.availableOn pkgs.stdenv.hostPlatform package
          )
          {
            ${package.pname} = package;
            default = package;
          }
        // pkgs.lib.optionalAttrs (builtins.pathExists ./nix/lib/blender.nix) {
          blender-agent-bridge-extension = (import ./nix/lib/blender.nix { inherit pkgs; }).extension;
        }
      );
      devShells = forAllSystems (
        system:
        let
          pkgs = import nixpkgs { inherit system; };
        in
        {
          default = pkgs.mkShell {
            shellHook =
              import ./nix/hooks.nix { inherit pkgs; }
              # The file chooser loads GTK at run time, and GTK stops the
              # application when it cannot find its settings schemas.
              + pkgs.lib.optionalString pkgs.stdenv.hostPlatform.isLinux ''
                tailor_prepend_path LD_LIBRARY_PATH "${
                  pkgs.lib.makeLibraryPath [
                    pkgs.glib
                    pkgs.gtk3
                  ]
                }"
                tailor_prepend_path XDG_DATA_DIRS "$GSETTINGS_SCHEMAS_PATH"
              '';
            packages =
              with pkgs;
              [
                actionlint
                gh
                just
              ]
              ++ pkgs.lib.optionals pkgs.stdenv.hostPlatform.isLinux [
                adwaita-icon-theme
                gtk3
                wrapGAppsHook3
              ]
              ++ import ./nix/loader.nix { inherit pkgs; };
          };
        }
        //
          pkgs.lib.optionalAttrs
            (system == "x86_64-linux" && builtins.pathExists ./nix/shells/go-ebitengine-android.nix)
            {
              android = import ./nix/shells/go-ebitengine-android.nix { inherit pkgs; };
            }
      );
    };
}
