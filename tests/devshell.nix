# A development shell without nixpkgs, which the test machine cannot download.
let
  package = name: builtins.storePath (builtins.getEnv name);
in
derivation {
  name = "project";
  outputs = [ "out" ];
  system = builtins.currentSystem;
  builder = "${package "SHELL_BASH"}/bin/bash";
  PATH = "${package "SHELL_TOOL"}/bin:${package "SHELL_NIX"}/bin";
  GREETING = "hello";
}
