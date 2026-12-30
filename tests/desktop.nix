# A machine whose user is at a desktop. It has what all tests need.
{ pkgs, lib, ... }:
{
  # Landlock's rules about namespaces are not in the default kernel.
  boot.kernelPackages = pkgs.linuxPackages_latest;

  users.users.alice = {
    isNormalUser = true;
    password = "test";
  };
  services.getty.autologinUser = "alice";

  programs.calypso = {
    enable = true;
    dialog = "${pkgs.writeShellScript "dialog" "exec ${lib.getExe pkgs.python3} ${./dialog.py}"}";
  };

  programs.sway.enable = true;
  environment.variables = {
    SWAYSOCK = "/tmp/sway.sock";
    WLR_RENDERER = "pixman";
  };
  environment.etc."sway/config".text = lib.mkForce "include /etc/sway/config.d/*";
  programs.bash.loginShellInit = ''
    if [ "$(tty)" = /dev/tty1 ]; then exec sway; fi
  '';

  virtualisation.memorySize = 2048;
  virtualisation.qemu.options = [ "-vga none -device virtio-gpu-pci" ];
}
