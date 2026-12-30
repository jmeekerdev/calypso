# The packages of Arch as they were on one day. After a change of the date or the list, set the hash to lib.fakeHash, and build once for the new one.
{ pkgs }:
pkgs.runCommand "arch-packages" {
  archive = "https://archive.archlinux.org/repos/2026/12/29";
  packages = [
    "base"
    "firefox"
    "gnome-calculator"
    "nftables"
    "noto-fonts"
    "pipewire-alsa"
    "pipewire-pulse"
    "python"
    "sway"
    "tree"
    "wireplumber"
  ];
  configuration = ./pacman.conf;
  nativeBuildInputs = [
    pkgs.cacert
    pkgs.curl
    pkgs.pacman
  ];
  outputHashMode = "recursive";
  outputHash = "sha256-EateCIz3KdzFip7Xs8Fkv0WE8vSZPL3yP3Ce1SJrUTs=";
} (builtins.readFile ./download.sh)
