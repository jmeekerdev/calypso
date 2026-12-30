#!/bin/ash
# Finds the disk and hands over to systemd.
set -e
export PATH=@path@
mount -t devtmpfs none /dev
mount -t proc none /proc
mount -t sysfs none /sys
for module in virtio_pci virtio_blk virtio_console ext4; do
  modprobe -d @modules@ "$module"
done
until [ -b /dev/vda ]; do sleep 0.1; done
mkdir /disk
mount -t ext4 /dev/vda /disk
mount --move /dev /disk/dev
mount --move /proc /disk/proc
mount --move /sys /disk/sys
exec switch_root /disk /usr/lib/systemd/systemd
