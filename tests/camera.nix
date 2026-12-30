# A camera that shows a test picture.
{
  config,
  pkgs,
  lib,
  ...
}:
{
  boot.extraModulePackages = [ config.boot.kernelPackages.v4l2loopback ];
  boot.kernelModules = [ "v4l2loopback" ];
  boot.extraModprobeConfig = "options v4l2loopback devices=1 video_nr=0 card_label=camera";
  systemd.services.camera = {
    wantedBy = [ "multi-user.target" ];
    before = [ "getty@tty1.service" ];
    environment.GST_PLUGIN_SYSTEM_PATH_1_0 = lib.makeSearchPath "lib/gstreamer-1.0" [
      pkgs.gst_all_1.gstreamer.out
      pkgs.gst_all_1.gst-plugins-base
      pkgs.gst_all_1.gst-plugins-good
    ];
    serviceConfig = {
      ExecStart = "${pkgs.gst_all_1.gstreamer.bin}/bin/gst-launch-1.0 videotestsrc is-live=true ! video/x-raw,format=YUY2,width=320,height=240,framerate=10/1 ! v4l2sink device=/dev/video0";
      Restart = "on-failure";
    };
  };
  services.pipewire.enable = true;
}
