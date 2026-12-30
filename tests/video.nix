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

  nodes.machine =
    { config, ... }:
    {
      imports = [ ./desktop.nix ];

      # A camera that shows a test picture.
      boot.extraModulePackages = [ config.boot.kernelPackages.v4l2loopback ];
      boot.kernelModules = [ "v4l2loopback" ];
      boot.extraModprobeConfig = "options v4l2loopback devices=1 video_nr=0 card_label=camera";
      systemd.services.camera = {
        wantedBy = [ "multi-user.target" ];
        before = [ "getty@tty1.service" ];
        inherit environment;
        serviceConfig = {
          ExecStart = "${pkgs.gst_all_1.gstreamer.bin}/bin/gst-launch-1.0 videotestsrc is-live=true ! video/x-raw,format=YUY2,width=320,height=240,framerate=10/1 ! v4l2sink device=/dev/video0";
          Restart = "on-failure";
        };
      };

      services.pipewire.enable = true;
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

  testScript = builtins.readFile ./desktop.py + builtins.readFile ./video.py;
}
