{
  config,
  lib,
  pkgs,
  utils,
  ...
}:
let
  inherit (lib) mkOption types;
  cfg = config.programs.calypso;

  permissions = [
    "network.client"
    "network.server"
    "network.hosts"
    "network.interfaces"
    "audio.playback"
    "microphone"
    "camera"
    "location"
    "screen.capture"
    "x11"
    "sandbox.inner"
    "gpu.graphics"
    "gpu.compute"
    "npu"
    "links.open"
    "terminal"
    "folder.current"
    "git.write"
    "tools.develop"
  ];

  application = types.submodule {
    options = {
      package = mkOption {
        type = types.package;
        description = "The package whose programs are isolated. It must not be installed in another way, too.";
      };
      permissions = mkOption {
        type = types.listOf (types.enum permissions);
        default = [ ];
        description = "All that the application may ever have.";
      };
      users = mkOption {
        type = types.listOf types.str;
        default = [ ];
        description = "Who has the application, or everyone if the list is empty.";
      };
      busNames = mkOption {
        type = types.listOf types.str;
        default = [ ];
        example = [ "org.mozilla.firefox" ];
        description = "Names on the message bus that the application may have with all names below them, in addition to those of its menu entries and services.";
      };
      folders = mkOption {
        type = types.listOf (types.strMatching "[^/].*");
        default = [ ];
        example = [ "Downloads" ];
        description = "Folders in the home of the user that the application may read and change, with everything in them. They cannot be symbolic links.";
      };
      readable = mkOption {
        type = types.listOf (types.strMatching "[^/].*");
        default = [ ];
        example = [ ".gitconfig" ];
        description = ''
          Files and folders in the home of the user that the application may read, but never change, with everything in them.
          They cannot be symbolic links, or overlap with folders. If a program replaces such a file, isolated applications see the new one from their next start.
        '';
      };
      sockets = mkOption {
        type = types.listOf (types.strMatching "[^/].*");
        default = [ ];
        example = [ "quickadapt/browser.sock" ];
        description = ''
          Sockets of the user that the application may use, by their paths in XDG_RUNTIME_DIR.
          Whoever listens there takes the application for the user, so this can be a way out of the isolation.
        '';
      };
      localPorts = mkOption {
        type = types.listOf (types.ints.between 1 65535);
        default = [ ];
        example = [ 3000 ];
        description = "TCP ports of servers on this machine that the application may reach with network.client. Without them, it reaches only other machines.";
      };
      hosts = mkOption {
        type = types.listOf (
          types.strMatching "(\\*\\.)?[a-z0-9_-]+(\\.[a-z0-9_-]+)*(:[1-9][0-9]{0,4})?|\\[[0-9a-f:]+](:[1-9][0-9]{0,4})?"
        );
        default = [ ];
        example = [
          "api.example.org"
          "*.example.org"
          "example.org:22"
        ];
        description = ''
          Other machines that the application may reach with network.hosts. It asks about all others.
          Without a port, a name stands for encrypted connections to port 443. Only these hosts may be in the local network.
        '';
      };
      tools = mkOption {
        type = types.listOf types.package;
        default = [ ];
        example = lib.literalExpression "[ pkgs.git pkgs.ripgrep ]";
        description = "Packages whose programs the application can run, inside its isolation. With tools.develop, it also has those of the development shell in which it is started.";
      };
    };
  };

  isolated = lib.mapAttrs (
    name: app:
    pkgs.runCommand "${name}-isolated" {
      nativeBuildInputs = [ cfg.package ];
      meta = lib.optionalAttrs (app.package.meta ? mainProgram) {
        inherit (app.package.meta) mainProgram;
      };
    } "calypso-wrap ${app.package} ${cfg.package}/bin/calypso-run $out"
  ) cfg.applications;

  # What programs need of the store, because they see nothing else there.
  closure = roots: "${pkgs.closureInfo { rootPaths = roots; }}/store-paths";

  # What settings in /etc need of the store. internal/applications/system.go says who sees which of them.
  settings =
    names:
    pkgs.writeText "calypso-settings" (
      lib.concatStringsSep "\n" (
        lib.filter (lib.hasPrefix builtins.storeDir) (
          lib.mapAttrsToList (_: file: "${file.source}") (
            lib.filterAttrs (
              path: file: file.enable && lib.any (name: path == name || lib.hasPrefix "${name}/" path) names
            ) config.environment.etc
          )
        )
      )
    );

  shared = pkgs.runCommand "calypso-shared" {
    installed = config.system.path;
    mime = pkgs.shared-mime-info;
    locales = config.i18n.glibcLocales;
  } (builtins.readFile ./shared.sh);

  # The links in /run that lead to the drivers have no option of their own.
  drivers = lib.optionals config.hardware.graphics.enable (
    lib.filter (lib.hasPrefix builtins.storeDir) (
      lib.concatMap (rules: lib.mapAttrsToList (_: rule: rule.argument) rules) (
        lib.attrValues config.systemd.tmpfiles.settings.graphics-driver
      )
    )
  );
  has = app: lib.any (permission: lib.elem permission app.permissions);

  develops = app: has app [ "tools.develop" ];
  toolsOf = app: map (tool: "${lib.getBin tool}") app.tools;

  policy = {
    shared = "${shared}";
    applications = lib.mapAttrsToList (name: app: {
      inherit name;
      package = "${app.package}";
      closure = closure (
        [
          app.package
          (settings [
            "fonts"
            "zoneinfo"
          ])
          shared
          # Programs start others with /bin/sh.
          config.environment.binsh
        ]
        ++ toolsOf app
        # Scripts begin with /usr/bin/env.
        ++ lib.optional (
          (app.tools != [ ] || develops app) && config.environment.usrbinenv != null
        ) config.environment.usrbinenv
        ++
          lib.optional
            (has app [
              "network.client"
              "network.server"
              "network.hosts"
            ])
            (settings [
              "ssl/certs"
              "ssl/trust-source"
            ])
        ++
          lib.optional
            (has app [
              "audio.playback"
              "microphone"
            ])
            (settings [
              "alsa"
              "asound.conf"
            ])
        ++ lib.optionals (has app [
          "gpu.graphics"
          "gpu.compute"
        ]) drivers
      );
      inherit (app)
        permissions
        users
        busNames
        folders
        readable
        sockets
        localPorts
        hosts
        ;
      tools = toolsOf app;
    }) cfg.applications;
  }
  // lib.optionalAttrs (lib.any develops (lib.attrValues cfg.applications)) {
    nixStore = "${lib.getBin config.nix.package}/bin/nix-store";
  }
  // lib.optionalAttrs sound.enable {
    soundServer = {
      path = "${sound.package}/bin/pipewire-pulse";
      closure = closure [
        sound.package
        (settings [ "pipewire" ])
      ];
    };
  };

  sound = config.services.pipewire;
  # Without these, isolated applications could record sound.
  soundRules = pkgs.runCommand "calypso-wireplumber-rules" { } ''
    install -D ${../rules/isolated.conf} $out/share/wireplumber/wireplumber.conf.d/isolated.conf
    install -D ${../rules/isolated-access.lua} $out/share/wireplumber/scripts/client/isolated-access.lua
  '';

  update = pkgs.writeShellApplication {
    name = "calypso-update";
    runtimeInputs = [
      config.systemd.package
      pkgs.coreutils
      pkgs.findutils
    ];
    text = builtins.readFile ./update.sh;
  };

  forEveryone = lib.filterAttrs (_: app: app.users == [ ]) cfg.applications;
  packagesOf =
    user:
    lib.attrValues (lib.filterAttrs (name: _: lib.elem user cfg.applications.${name}.users) isolated);
  # The user's message bus starts the portal with the first call.
  portalName = "local.calypso.Portal";
  portalActivation = pkgs.writeTextDir "share/dbus-1/services/${portalName}.service" ''
    [D-BUS Service]
    Name=${portalName}
    Exec=${pkgs.coreutils}/bin/false
    SystemdService=calypso-portal.service
  '';
  installed = map (p: "${p}") config.environment.systemPackages;
in
{
  options.programs.calypso = {
    enable = lib.mkEnableOption "Calypso, which isolates desktop applications";
    package = mkOption {
      type = types.package;
      description = "The package with Calypso itself.";
    };
    dialog = mkOption {
      type = types.str;
      default = "quickadapt-dialog";
      description = "The program that shows questions and the file picker. A name without a path is looked up where the user has programs.";
    };
    applications = mkOption {
      type = types.attrsOf application;
      default = { };
      description = "The applications that run isolated, by their names.";
    };
  };

  config = lib.mkIf cfg.enable {
    assertions = [
      {
        assertion = sound.enable -> sound.wireplumber.enable;
        message = "Calypso needs WirePlumber next to PipeWire, because its rules keep applications from recording.";
      }
      {
        assertion = config.boot.kernelPackages.kernelAtLeast "7.4";
        message = "Calypso needs Linux 7.4 or newer, whose Landlock can forbid namespaces. Set boot.kernelPackages = pkgs.linuxPackages_latest.";
      }
    ]
    ++ lib.mapAttrsToList (name: app: {
      assertion = app.localPorts == [ ] || has app [ "network.client" ];
      message = "The isolated application ${name} has localPorts, which need the permission network.client.";
    }) cfg.applications
    ++ lib.mapAttrsToList (name: app: {
      assertion =
        has app [ "network.interfaces" ]
        -> has app [
          "network.client"
          "network.server"
        ];
      message = "The isolated application ${name} has network.interfaces, which needs network.client or network.server.";
    }) cfg.applications
    ++ lib.mapAttrsToList (name: app: {
      assertion = app.hosts == [ ] || has app [ "network.hosts" ];
      message = "The isolated application ${name} has hosts, which need the permission network.hosts.";
    }) cfg.applications
    ++ lib.mapAttrsToList (name: app: {
      assertion =
        has app [ "network.hosts" ]
        -> !has app [
          "network.client"
          "network.server"
        ];
      message = "The isolated application ${name} has network.hosts, which does nothing next to network.client or network.server.";
    }) cfg.applications
    ++ lib.mapAttrsToList (name: app: {
      assertion = has app [ "git.write" ] -> has app [ "folder.current" ];
      message = "The isolated application ${name} has git.write, which needs folder.current.";
    }) cfg.applications
    ++ lib.mapAttrsToList (name: app: {
      assertion = develops app -> config.nix.enable;
      message = "The isolated application ${name} has tools.develop, which needs Nix on this machine.";
    }) cfg.applications
    ++ lib.mapAttrsToList (name: app: {
      assertion = !lib.elem "${app.package}" installed;
      message = "The package of the isolated application ${name} is also in environment.systemPackages, where it would run without isolation.";
    }) cfg.applications;

    environment.etc."calypso/policy.json".text = builtins.toJSON policy;
    environment.systemPackages = lib.attrValues (lib.intersectAttrs forEveryone isolated);
    users.users =
      lib.genAttrs (lib.unique (lib.concatMap (app: app.users) (lib.attrValues cfg.applications)))
        (user: {
          packages = packagesOf user;
        });

    services.pipewire.wireplumber.configPackages = [ soundRules ];
    services.dbus.packages = [ portalActivation ];
    systemd.user.services.calypso-portal = {
      description = "Answers isolated applications that ask for files, links and settings";
      # It starts other applications, which it finds where the user does.
      enableDefaultPath = false;
      serviceConfig = {
        Type = "dbus";
        BusName = portalName;
        ExecStart = utils.escapeSystemdExecArgs [
          "${cfg.package}/bin/calypso-portal"
          cfg.dialog
        ];
        # Those applications stay when it ends.
        KillMode = "process";
      };
    };

    # A switch restarts this whenever the version has changed.
    systemd.services.calypso-update = {
      description = "Restarts Calypso after an update, if no application is running";
      wantedBy = [ "multi-user.target" ];
      after = [ "calypsod.service" ];
      serviceConfig = {
        Type = "oneshot";
        RemainAfterExit = true;
        ExecStart = "${lib.getExe update} ${cfg.package}/bin/calypsod";
      };
    };
    # What a service says does not reach whoever switches.
    system.activationScripts.calypso = "${lib.getExe update} ${cfg.package}/bin/calypsod tell || true";

    systemd.services.calypsod = {
      description = "Starts isolated applications";
      wantedBy = [ "multi-user.target" ];
      # A restart ends all applications, with everything in them that has not been saved. See calypso-update.
      restartIfChanged = false;
      serviceConfig = {
        Type = "notify";
        ExecStart = "${cfg.package}/bin/calypsod";
        Restart = "on-failure";
        Delegate = true;
        DelegateSubgroup = "daemon";
        PrivateMounts = true;
        RuntimeDirectory = "calypso";
        RuntimeDirectoryMode = "0700";
        StateDirectory = "calypso";
        StateDirectoryMode = "0700";
        TasksMax = "infinity";
      };
    };
  };
}
