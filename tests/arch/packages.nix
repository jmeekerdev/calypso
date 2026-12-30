# The packages of Arch as they were on one day. After a change of the date or the list, set the hash to lib.fakeHash, and build once for the new one.
{ pkgs }:
pkgs.runCommand "arch-packages" {
  archive = "https://archive.archlinux.org/repos/2026/12/29";
  packages = [
    "alsa-utils"
    "base"
    "firefox"
    "gnome-calculator"
    "nftables"
    "noto-fonts"
    "pipewire-alsa"
    "pipewire-pulse"
    "python"
    "python-gobject"
    "quickshell"
    "inter-font"
    "ttf-material-symbols-variable"
    "sway"
    "tree"
    "wireplumber"
    "wtype"
    "xdg-utils"
  ];
  configuration = ./pacman.conf;
  nativeBuildInputs = [
    pkgs.cacert
    pkgs.curl
    pkgs.pacman
  ];
  outputHashMode = "recursive";
  outputHash = "sha256-CyUJ1n8rTCNFKzz81vH1Et3Odg1hTkCuMRj3zFPc7I0=";
} (builtins.readFile ./download.sh)
