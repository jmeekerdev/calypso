# Arch in a virtual machine. The desktop and the driver are those of the other tests.
{ pkgs, lib }:
let
  image = import ./arch/image.nix { inherit pkgs lib; };
  package = pkgs.runCommand "calypso-arch-package" {
    inherit (pkgs) busybox;
    packages = import ./arch/packages.nix { inherit pkgs; };
    source = lib.fileset.toSource {
      root = ../.;
      fileset = lib.fileset.unions [
        ../LICENSE
        ../arch
        ../cmd
        ../go.mod
        ../internal
        ../nix/update.sh
        ../rules
      ];
    };
    nativeBuildInputs = [
      pkgs.fakeroot
      pkgs.git
      pkgs.go
      pkgs.libarchive
      pkgs.pacman
      pkgs.zstd
    ];
  } (builtins.readFile ./arch/build.sh);
  files = pkgs.runCommand "calypso-files" { } ''
    mkdir -p $out/tests
    cp -r ${package} $out/package
    cp -r ${./arch} $out/tests/arch
  '';
in
pkgs.testers.runNixOSTest {
  name = "calypso-arch";
  nodes = { };
  globalTimeout = 300;
  testScript =
    "machine = create_machine(${builtins.toJSON (image.start { share = files; })}, name=\"machine\")\n"
    + builtins.readFile ./arch/start.py
    + builtins.readFile ./desktop.py
    + builtins.readFile ./arch/setup.py
    + builtins.readFile ./arch/packages.py
    + builtins.readFile ./arch/update.py
    + builtins.readFile ./arch/cleanup.py
    + builtins.readFile ./arch/remove.py;
}
