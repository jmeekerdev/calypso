# Arch in a virtual machine. The desktop and the driver are those of the other tests.
{
  pkgs,
  lib,
  calypso,
}:
let
  image = import ./arch/image.nix { inherit pkgs lib; };
  files = pkgs.runCommand "calypso-files" { } ''
    mkdir -p $out/tests
    cp -r ${calypso}/bin $out/bin
    cp -r ${../arch} $out/arch
    cp -r ${../rules} $out/rules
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
    + builtins.readFile ./arch/cleanup.py;
}
