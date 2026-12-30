{ pkgs, lib, ... }:
let
  pages = pkgs.runCommand "pages" { } ''
    cp -r ${./firefox/pages} $out && chmod +w $out && seq 1 40000 >$out/report.txt
  '';
  extension = pkgs.runCommand "reporter.xpi" { nativeBuildInputs = [ pkgs.zip ]; } ''
    cd ${./firefox} && zip -q $out manifest.json background.js
  '';
  host = pkgs.writeTextDir "lib/mozilla/native-messaging-hosts/reporter.json" (
    builtins.toJSON {
      name = "reporter";
      description = "Passes messages on";
      path = pkgs.writeShellScript "reporter" "exec ${lib.getExe pkgs.python3} ${./firefox/host.py}";
      type = "stdio";
      allowed_extensions = [ "reporter@test" ];
    }
  );
  certificate = pkgs.runCommand "certificate" {
    nativeBuildInputs = [ pkgs.openssl ];
  } (builtins.readFile ./firefox/certificate.sh);
  # Only this edition accepts extensions that Mozilla has not signed.
  firefox = pkgs.firefox-esr.override {
    nativeMessagingHosts = [ host ];
    extraPolicies = {
      DisableTelemetry = true;
      OverrideFirstRunPage = "";
      ExtensionSettings."reporter@test" = {
        installation_mode = "force_installed";
        install_url = "file://${extension}";
      };
      Permissions.Notifications.Allow = [ "http://127.0.0.1:8080" ];
      # Without this, it looks for cameras in /dev, where there are none.
      Preferences."browser.download.useDownloadDir".Value = false;
      Preferences."media.webrtc.camera.allow-pipewire".Value = true;
      Preferences."media.navigator.permission.disabled".Value = true;
      Preferences."xpinstall.signatures.required" = {
        Value = false;
        Status = "locked";
      };
    };
  };
in
{
  name = "calypso-firefox";

  nodes.machine = {
    imports = [
      ./desktop.nix
      ./camera.nix
    ];
    virtualisation.memorySize = lib.mkForce 4096;
    virtualisation.cores = 2;

    programs.calypso.applications.firefox = {
      package = firefox;
      permissions = [
        "camera"
        "network.client"
        "network.interfaces"
        "sandbox.inner"
      ];
      # A second start looks for the first one there.
      busNames = [ "org.mozilla.firefox" ];
      # Firefox needs to create a second file next to each that it downloads.
      folders = [ "Downloads" ];
      sockets = [ "hub/browser.sock" ];
      localPorts = [
        8080
        8443
      ];
    };

    environment.systemPackages = [ pkgs.mako ];

    systemd.user.sockets.hub = {
      wantedBy = [ "sockets.target" ];
      listenStreams = [ "%t/hub/browser.sock" ];
      socketConfig.Accept = true;
    };
    systemd.user.services."hub@".serviceConfig = {
      ExecStart = "${pkgs.coreutils}/bin/tee -a /tmp/heard";
      StandardInput = "socket";
      StandardOutput = "null";
    };

    systemd.tmpfiles.rules = [
      "d /home/alice/Downloads 0755 alice users -"
      "C /home/alice/local.html 0600 alice users - ${./firefox/pages/local.html}"
    ];

    # A profile from the time before isolation, which opens a page of its own.
    environment.etc."before/firefox/profiles.ini".source = ./firefox/profiles.ini;
    environment.etc."before/firefox/old/user.js".source = ./firefox/user.js;
    environment.etc."report.txt".source = "${pages}/report.txt";
    environment.etc."import.sh".source = ./firefox/import.sh;
    security.sudo.wheelNeedsPassword = false;
    users.users.alice.extraGroups = [ "wheel" ];

    security.pki.certificateFiles = [ "${certificate}/authority.pem" ];
    systemd.services.secure = {
      wantedBy = [ "multi-user.target" ];
      serviceConfig = {
        WorkingDirectory = pages;
        ExecStart = "${lib.getExe pkgs.python3} ${./firefox/secure.py} ${certificate}";
      };
    };

    systemd.services.web = {
      wantedBy = [ "multi-user.target" ];
      serviceConfig.ExecStart = "${lib.getExe pkgs.python3} -m http.server --bind 127.0.0.1 --directory ${pages} 8080";
    };
  };

  testScript =
    builtins.readFile ./desktop.py + builtins.readFile ./camera.py + builtins.readFile ./firefox.py;
}
