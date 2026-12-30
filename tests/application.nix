{ pkgs, lib, ... }:
let
  # The same program with other names, because permissions belong to an application.
  probe =
    name:
    pkgs.writeShellApplication {
      inherit name;
      runtimeInputs = [
        pkgs.coreutils
        pkgs.gnugrep
        pkgs.netcat
        pkgs.nix
        pkgs.systemd
        pkgs.util-linux
      ];
      bashOptions = [ ];
      text = builtins.readFile ./probe.sh;
    };

  # Uses the portal with the library that GTK has.
  chooser = pkgs.writeShellApplication {
    name = "chooser";
    runtimeInputs = [
      (pkgs.python3.withPackages (python: [ python.pygobject3 ]))
      pkgs.xdg-utils
    ];
    runtimeEnv.GI_TYPELIB_PATH = lib.makeSearchPath "lib/girepository-1.0" [
      pkgs.glib.out
      pkgs.gobject-introspection-unwrapped
    ];
    text = "exec python3 ${./chooser.py} \"$@\"";
  };

  dialog = pkgs.writeShellScript "dialog" "exec ${lib.getExe pkgs.python3} ${./dialog.py}";

  # Opens links without isolation, and only writes down which.
  browser = pkgs.makeDesktopItem {
    name = "browser";
    desktopName = "Browser";
    exec = "${pkgs.writeShellScript "browser" "echo \"$1\" >/tmp/opened"} %u";
    mimeTypes = [ "x-scheme-handler/https" ];
  };
in
{
  name = "calypso-application";

  nodes.machine = {
    # Landlock's rules about namespaces are not in the default kernel.
    boot.kernelPackages = pkgs.linuxPackages_latest;

    users.users = lib.genAttrs [ "alice" "bob" ] (_: {
      isNormalUser = true;
      password = "test";
    });
    services.getty.autologinUser = "alice";

    programs.calypso = {
      enable = true;
      dialog = "${dialog}";
      applications = {
        chooser.package = chooser;
        calculator.package = pkgs.gnome-calculator;
        probe.package = probe "probe";
        probe-permitted = {
          package = probe "probe-permitted";
          permissions = [
            "network.client"
            "network.server"
            "gpu.graphics"
          ];
        };
        probe-bob = {
          package = probe "probe-bob";
          users = [ "bob" ];
        };
      };
    };

    environment.systemPackages = [ browser ];
    programs.sway.enable = true;
    environment.variables = {
      SWAYSOCK = "/tmp/sway.sock";
      WLR_RENDERER = "pixman";
    };
    environment.etc."sway/config".text = lib.mkForce "include /etc/sway/config.d/*";
    programs.bash.loginShellInit = ''
      if [ "$(tty)" = /dev/tty1 ]; then exec sway; fi
    '';

    # Something on the machine that an application could connect to.
    systemd.services.web = {
      wantedBy = [ "multi-user.target" ];
      serviceConfig.ExecStart = "${lib.getExe pkgs.python3} -m http.server --bind 127.0.0.1 --directory /var/empty 8080";
    };
    systemd.tmpfiles.rules = [
      "f /srv/secret 0644 root root - secret"
      "f /home/alice/secret 0644 alice users - secret"
      "f /home/alice/picked 0600 alice users - picked"
      "f /home/alice/given 0600 alice users - given"
    ];

    virtualisation.memorySize = 2048;
    virtualisation.qemu.options = [ "-vga none -device virtio-gpu-pci" ];
  };

  testScript = builtins.readFile ./application.py;
}
