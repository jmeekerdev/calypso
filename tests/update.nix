{ pkgs, ... }:
{
  name = "calypso-update";

  nodes.machine =
    { config, ... }:
    {
      imports = [ ./desktop.nix ];
      programs.calypso.applications.calculator.package = pkgs.gnome-calculator;

      # The same programs at another place stand for a new version.
      specialisation.new.configuration.programs.calypso.package =
        pkgs.runCommand "calypso-new" { }
          "cp -r ${config.programs.calypso.package} $out";
    };

  testScript = builtins.readFile ./desktop.py + builtins.readFile ./update.py;
}
