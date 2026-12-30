{ pkgs, lib, ... }:
let
  # The same program with other names, because permissions belong to an application.
  probe =
    name:
    pkgs.writeShellApplication {
      inherit name;
      runtimeInputs = [
        pkgs.coreutils
        pkgs.findutils
        pkgs.getent
        pkgs.gnugrep
        pkgs.iproute2
        pkgs.netcat
        pkgs.nix
        pkgs.systemd
        pkgs.util-linux
      ];
      bashOptions = [ ];
      text = builtins.readFile ./probe.sh;
    };

  # Asks its terminal questions, if it has one.
  console =
    name:
    pkgs.writeShellApplication {
      inherit name;
      runtimeInputs = [
        pkgs.coreutils
        pkgs.ncurses
      ];
      bashOptions = [ ];
      text = builtins.readFile ./console.sh;
    };
  # Uses the folder in which it is started.
  agent =
    name:
    pkgs.writeShellApplication {
      inherit name;
      runtimeInputs = [
        pkgs.coreutils
        pkgs.git
      ];
      bashOptions = [ ];
      text = builtins.readFile ./folder.sh;
    };
  # Looks for tools, and has none itself.
  worker =
    name:
    pkgs.writeShellApplication {
      inherit name;
      bashOptions = [ ];
      text = builtins.readFile ./tools.sh;
    };
  # Reaches other machines only through the proxy.
  fetcher =
    name:
    pkgs.writeShellApplication {
      inherit name;
      runtimeInputs = [
        pkgs.coreutils
        pkgs.curl
      ];
      bashOptions = [ ];
      text = builtins.readFile ./hosts.sh;
    };
  # Uses files of the user that it may not change.
  reader =
    name:
    pkgs.writeShellApplication {
      inherit name;
      runtimeInputs = [
        pkgs.coreutils
        pkgs.git
      ];
      bashOptions = [ ];
      text = builtins.readFile ./readable.sh;
    };
  typist = pkgs.writeShellScriptBin "typist" "exec ${lib.getExe pkgs.python3} ${./typist.py} \"$@\"";

  webServerCommand = "${lib.getExe pkgs.python3} -m http.server --bind 0.0.0.0 --directory /var/empty";
  webServer = port: {
    wantedBy = [ "multi-user.target" ];
    serviceConfig.ExecStart = "${webServerCommand} ${toString port}";
  };

  client = import ./client.nix { inherit pkgs lib; };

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
    imports = [ ./desktop.nix ];

    users.users.bob = {
      isNormalUser = true;
      password = "test";
    };

    programs.calypso.applications = {
      chooser.package = client "chooser" "chooser" { programs = [ pkgs.xdg-utils ]; };
      calculator.package = pkgs.gnome-calculator;
      probe.package = probe "probe";
      probe-permitted = {
        package = probe "probe-permitted";
        permissions = [
          "network.client"
          "network.server"
          "gpu.graphics"
        ];
        folders = [ "shared" ];
        sockets = [ "hub/declared.sock" ];
        localPorts = [ 8090 ];
      };
      probe-interfaces = {
        package = probe "probe-interfaces";
        permissions = [
          "network.client"
          "network.interfaces"
          "sandbox.inner"
        ];
      };
      console.package = console "console";
      console-permitted = {
        package = console "console-permitted";
        permissions = [ "terminal" ];
      };
      agent.package = agent "agent";
      agent-permitted = {
        package = agent "agent-permitted";
        permissions = [ "folder.current" ];
      };
      agent-git = {
        package = agent "agent-git";
        permissions = [
          "folder.current"
          "git.write"
        ];
      };
      worker.package = worker "worker";
      worker-tools = {
        package = worker "worker-tools";
        tools = [ pkgs.tree ];
      };
      worker-develops = {
        package = worker "worker-develops";
        permissions = [ "tools.develop" ];
      };
      fetcher.package = fetcher "fetcher";
      fetcher-hosts = {
        package = fetcher "fetcher-hosts";
        permissions = [ "network.hosts" ];
        hosts = [
          "listed.example:8080"
          "*.below.example:8080"
          "itself.example:8080"
        ];
      };
      reader.package = reader "reader";
      reader-permitted = {
        package = reader "reader-permitted";
        readable = [
          ".gitconfig"
          ".settings/shared"
          "notes"
        ];
      };
      probe-bob = {
        package = probe "probe-bob";
        users = [ "bob" ];
      };
    };

    environment.systemPackages = [
      browser
      typist
      pkgs.git
      pkgs.nftables
    ];
    # What the development shell of the test is made of.
    environment.variables = {
      SHELL_BASH = "${pkgs.bash}";
      SHELL_TOOL = "${pkgs.hello}";
      SHELL_NIX = "${pkgs.nix}";
    };
    environment.etc."devshell.nix".source = ./devshell.nix;
    time.timeZone = "America/Denver";
    networking.hostName = "secretive";
    networking.hosts = {
      "10.99.0.2" = [
        "listed.example"
        "a.below.example"
        "sneaky.example"
      ];
      "10.99.0.1" = [ "itself.example" ];
      "198.51.100.2" = [
        "asked.example"
        "other.example"
      ];
    };

    # Two sockets of the user that repeat whatever they hear.
    systemd.user.sockets = lib.genAttrs [ "declared" "other" ] (name: {
      wantedBy = [ "sockets.target" ];
      listenStreams = [ "%t/hub/${name}.sock" ];
      socketConfig.Accept = true;
    });
    systemd.user.services = lib.genAttrs [ "declared@" "other@" ] (_: {
      serviceConfig = {
        ExecStart = "${pkgs.coreutils}/bin/cat";
        StandardInput = "socket";
        StandardOutput = "socket";
      };
    });

    # Servers on the machine that an application could connect to, at all addresses.
    systemd.services.web = webServer 8080;
    systemd.services.declared-web = webServer 8090;
    # The same on what looks like another machine.
    systemd.services.elsewhere = lib.recursiveUpdate (webServer 8080) {
      path = [ pkgs.iproute2 ];
      preStart = builtins.readFile ./elsewhere.sh;
      serviceConfig.ExecStart = "${pkgs.iproute2}/bin/ip netns exec elsewhere ${webServerCommand} 8080";
    };
    systemd.tmpfiles.rules = [
      "d /srv/others 0755 root root -"
      "f /srv/secret 0644 root root - secret"
      "d /home/alice/shared 0700 alice users -"
      "f /home/alice/shared/old 0600 alice users - old"
      "f /home/alice/secret 0644 alice users - secret"
      "f /home/alice/picked 0600 alice users - picked"
      "f /home/alice/given 0600 alice users - given"
    ];

  };

  testScript =
    builtins.readFile ./desktop.py + builtins.readFile ./portal.py + builtins.readFile ./application.py;
}
