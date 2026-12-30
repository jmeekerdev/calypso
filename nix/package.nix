{ lib, buildGoModule }:
buildGoModule {
  pname = "calypso";
  version = "0-unstable";
  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../go.mod
      ../cmd
      ../internal
    ];
  };
  vendorHash = null;
  subPackages = [
    "cmd/calypso-portal"
    "cmd/calypsod"
    "cmd/calypso-run"
    "cmd/calypso-setup"
    "cmd/calypso-wrap"
  ];
  env.CGO_ENABLED = 0;
  # Some tests depend on the kernel of the machine that builds. They run in the development shell.
  doCheck = false;
  meta = {
    description = "Isolates desktop applications";
    platforms = [ "x86_64-linux" ];
  };
}
