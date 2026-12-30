# A disk with Arch, and the command that starts it as a virtual machine. Nothing is written to the disk itself.
{ pkgs, lib }:
let
  packages = import ./packages.nix { inherit pkgs; };
  kernel = pkgs.linux_latest;
  modules = lib.getOutput "modules" kernel;

  # The kmod of nixpkgs needs a library that is missing where vmTools loads modules.
  vmTools = pkgs.vmTools.override { inherit (pkgs.pkgsStatic) kmod; };

  disk = vmTools.runInLinuxVM (
    pkgs.runCommand "arch-disk" {
      preVM = vmTools.createEmptyImage {
        size = 12 * 1024;
        fullName = "arch";
      };
      memSize = 2048;
      inherit packages modules;
      packageNames = toString packages.packages;
      configuration = ./pacman.conf;
      backdoor = ./backdoor.sh;
      backdoorService = ./backdoor.service;
      setup = ./setup.sh;
      nativeBuildInputs = [
        pkgs.e2fsprogs
        pkgs.pacman
        pkgs.util-linux
      ];
    } (builtins.readFile ./install.sh)
  );

  init = pkgs.replaceVarsWith {
    src = ./init.sh;
    isExecutable = true;
    replacements = {
      path = "${pkgs.pkgsStatic.kmod}/bin:${pkgs.busybox}/bin";
      modules = pkgs.makeModulesClosure {
        kernel = modules;
        firmware = modules;
        rootModules = [
          "virtio_pci"
          "virtio_blk"
          "virtio_console"
          "ext4"
        ];
      };
    };
  };
  initrd = pkgs.makeInitrd {
    contents = [
      {
        object = "${pkgs.busybox}/bin/ash";
        symlink = "/bin/ash";
      }
      {
        object = init;
        symlink = "/init";
      }
    ];
  };
in
{
  inherit disk;
  # The machine can mount the directory with the name calypso.
  start =
    { share }:
    lib.concatStringsSep " " [
      "${pkgs.qemu_test}/bin/qemu-kvm"
      "-no-reboot -cpu max -smp 2 -m 2048"
      "-kernel ${kernel}/${kernel.target} -initrd ${initrd}/initrd"
      "-append 'console=ttyS0 panic=1'"
      "-drive file=${disk}/disk-image.qcow2,if=virtio,snapshot=on"
      "-device virtio-rng-pci -vga none -device virtio-gpu-pci"
      "-virtfs local,path=${share},security_model=none,mount_tag=calypso,readonly=on"
      "-nic user,model=virtio-net-pci,restrict=on"
    ];
}
