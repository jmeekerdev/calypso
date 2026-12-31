# Arch in virtual machines. The desktop and the driver are those of the other tests.
{ pkgs, lib }:
let
  image = import ./arch/image.nix { inherit pkgs lib; };
  # Builds what a PKGBUILD describes. The address is where it would download the source from, and the folder is where it is in there.
  build =
    name: address: folder: source:
    pkgs.runCommand name {
      inherit address folder source;
      inherit (pkgs) busybox;
      packages = import ./arch/packages.nix { inherit pkgs; };
      nativeBuildInputs = [
        pkgs.debugedit
        pkgs.fakeroot
        pkgs.git
        pkgs.go
        pkgs.libarchive
        pkgs.pacman
        pkgs.zstd
      ];
    } (builtins.readFile ./arch/build.sh);
  package = build "calypso-arch-package" "https://github.com/jmeekerdev/calypso.git" "arch" (
    lib.fileset.toSource {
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
    }
  );
  # The real dialogs. Take a newer version when what Calypso says to them changes.
  dialogs =
    build "quickadapt-dialog-arch-package" "https://github.com/jmeekerdev/quickadapt.git"
      "arch/quickadapt-dialog"
      (
        pkgs.fetchFromGitHub {
          owner = "jmeekerdev";
          repo = "quickadapt";
          rev = "08ab1ae1976e7022e6ad99f59ed27702ca4a9a97";
          hash = "sha256-kjHmBUZnuS+S0iH57cZBziqRxtuKZg6jH8FKhMIMduc=";
        }
      );
  files = pkgs.runCommand "calypso-files" { } ''
    mkdir -p $out/tests
    cp -r ${package} $out/package
    cp -r ${dialogs} $out/dialogs
    cp -r ${./arch} $out/tests/arch
    cp -r ${./client} $out/tests/client
    cp ${./dialog.py} $out/tests/dialog.py
    cp ${./sound.sh} $out/tests/sound.sh
  '';
  machine = "machine = create_machine(${
    builtins.toJSON (image.start { share = files; })
  }, name=\"machine\")\n";
  check =
    name: scripts:
    pkgs.testers.runNixOSTest {
      inherit name;
      nodes = { };
      globalTimeout = 300;
      testScript =
        machine
        + lib.concatMapStrings builtins.readFile (
          [
            ./arch/start.py
            ./desktop.py
          ]
          ++ scripts
        );
    };
in
{
  arch = check "calypso-arch" [
    ./arch/setup.py
    ./arch/packages.py
    ./arch/opt.py
    ./arch/update.py
    ./arch/cleanup.py
    ./arch/remove.py
  ];
  arch-desktop = check "calypso-arch-desktop" [
    ./arch/desktop/setup.py
    ./sound.py
    ./arch/desktop/sound.py
    ./portal.py
    ./arch/desktop/dialogs.py
  ];
}
