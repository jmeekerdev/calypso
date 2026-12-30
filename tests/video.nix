{ pkgs, lib, ... }:
let
  gstreamer = [
    pkgs.gst_all_1.gstreamer.out
    pkgs.gst_all_1.gst-plugins-base
    pkgs.gst_all_1.gst-plugins-good
    pkgs.pipewire
  ];
  environment.GST_PLUGIN_SYSTEM_PATH_1_0 = lib.makeSearchPath "lib/gstreamer-1.0" gstreamer;

  viewer =
    name:
    import ./client.nix { inherit pkgs lib; } name "viewer" {
      programs = [
        pkgs.coreutils
        pkgs.gst_all_1.gstreamer.bin
      ];
      inherit environment;
    };
in
{
  name = "calypso-video";
  # Whoever waits for a picture may wait forever.
  globalTimeout = 120;

  nodes.machine = {
    imports = [
      ./desktop.nix
      ./camera.nix
    ];

    environment.systemPackages = [ pkgs.mutter ];

    programs.calypso.applications =
      lib.genAttrs [ "phone" "refused" ] (name: {
        package = viewer name;
        permissions = [
          "camera"
          "screen.capture"
        ];
      })
      // {
        blind.package = viewer "blind";
      };
  };

  testScript =
    builtins.readFile ./desktop.py + builtins.readFile ./camera.py + builtins.readFile ./video.py;
}
