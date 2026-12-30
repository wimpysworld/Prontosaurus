{ pkgs, self, ... }:
let
  # The release workflow writes nix/version into the commit that the latest tag names.
  version =
    if builtins.pathExists ./version then
      pkgs.lib.trim (builtins.readFile ./version)
    else
      "0.0.0-${self.sourceInfo.shortRev or (self.sourceInfo.dirtyShortRev or "dirty")}";
  inherit (pkgs.stdenv.hostPlatform) isLinux;
  runtime = import ./lib/go-ebitengine-runtime.nix { inherit pkgs; } ++ [
    pkgs.glib
    pkgs.gtk3
  ];
in
pkgs.buildGoModule {
  pname = "prontosaurus";
  inherit version;
  src = self;
  # A vendor directory omits the third-party notices of Ebitengine.
  proxyVendor = true;
  vendorHash = "sha256-He1yix7me4BYb4vAE7UxeCwItFVRl3Vr/MYrb5dwNvk=";
  subPackages = [ "cmd/prontosaurus" ];
  env.CGO_ENABLED = 0;
  ldflags = [
    "-s"
    "-w"
    "-X main.version=${version}"
  ]
  # The application loads the graphics and GTK libraries at run time.
  ++ pkgs.lib.optional isLinux "-r ${pkgs.lib.makeLibraryPath runtime}";
  dontPatchELF = true;
  # The GTK file chooser stops the application when it cannot find its settings schemas.
  nativeBuildInputs = pkgs.lib.optional isLinux pkgs.wrapGAppsHook3;
  buildInputs = pkgs.lib.optional isLinux pkgs.gtk3;
  # Ebitengine runs glxinfo to choose between GLX and EGL.
  preFixup = pkgs.lib.optionalString isLinux ''
    gappsWrapperArgs+=(
      --suffix XDG_DATA_DIRS : "${pkgs.adwaita-icon-theme}/share"
      --suffix PATH : "${pkgs.mesa-demos}/bin"
    )
  '';
  postInstall = ''
    bash packaging/notices.sh "$out/share/doc/prontosaurus"
  ''
  + pkgs.lib.optionalString isLinux ''
    install -Dm644 packaging/prontosaurus.desktop -t "$out/share/applications"
    install -Dm644 pages/icon.svg "$out/share/icons/hicolor/scalable/apps/prontosaurus.svg"
    install -Dm644 packaging/70-prontosaurus.rules -t "$out/lib/udev/rules.d"
  '';
  meta.mainProgram = "prontosaurus";
}
