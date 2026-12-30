# Programs that use the portal with the library that GTK has.
{ pkgs, lib }:
name: script: more:
pkgs.writeShellApplication {
  inherit name;
  runtimeInputs = [
    (pkgs.python3.withPackages (python: [ python.pygobject3 ]))
  ]
  ++ more.programs or [ ];
  runtimeEnv = {
    GI_TYPELIB_PATH = lib.makeSearchPath "lib/girepository-1.0" [
      pkgs.glib.out
      pkgs.gobject-introspection-unwrapped
    ];
  }
  // more.environment or { };
  text = "exec python3 ${./client}/${script}.py \"$@\"";
}
