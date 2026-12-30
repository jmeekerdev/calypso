{ pkgs, lib, ... }:
let
  # The same program with other names, because permissions belong to an application.
  probe =
    name:
    pkgs.writeShellApplication {
      inherit name;
      runtimeInputs = [
        pkgs.alsa-utils
        pkgs.coreutils
        pkgs.gnugrep
        pkgs.pipewire
        pkgs.pulseaudio
        pkgs.wireplumber
      ];
      bashOptions = [ ];
      text = builtins.readFile ./sound.sh;
    };

  # Devices that exist only in PipeWire. Nothing depends on the hardware of the test machine.
  device = name: class: {
    factory = "adapter";
    args = {
      "factory.name" = "support.null-audio-sink";
      "node.name" = name;
      "node.description" = name;
      "media.class" = class;
      "audio.position" = [ "MONO" ];
      "object.linger" = true;
      "monitor.passthrough" = true;
    };
  };
in
{
  name = "calypso-sound";
  # Whoever waits for sound may wait forever.
  globalTimeout = 120;

  nodes.machine = {
    imports = [ ./desktop.nix ];

    services.pipewire = {
      enable = true;
      pulse.enable = true;
      extraConfig.pipewire."10-devices"."context.objects" = [
        (device "speaker" "Audio/Sink")
        (device "microphone" "Audio/Source/Virtual")
      ];
    };

    programs.calypso.applications = {
      silent.package = probe "silent";
      player = {
        package = probe "player";
        permissions = [ "audio.playback" ];
      };
    }
    // lib.genAttrs [ "recorder" "refused" ] (name: {
      package = probe name;
      permissions = [
        "audio.playback"
        "microphone"
      ];
    });
    environment.systemPackages = [ pkgs.pulseaudio ];
  };

  testScript = builtins.readFile ./desktop.py + builtins.readFile ./sound.py;
}
