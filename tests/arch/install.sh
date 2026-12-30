# Installs Arch on an empty disk, like its own installer. It runs as root in a virtual machine.
# shellcheck disable=SC2154 # image.nix sets the variables.
mkfs.ext4 -q -L arch /dev/vda
mkdir /mnt
mount /dev/vda /mnt
mkdir -p /mnt/{dev,proc,sys,run,etc} /mnt/var/{cache/pacman/pkg,lib/pacman/sync,log}
mount --rbind /dev /mnt/dev
mount -t proc none /mnt/proc
mount -t sysfs none /mnt/sys
mount -t tmpfs none /mnt/run

cp "$packages"/*.db /mnt/var/lib/pacman/sync/
sed "s|@server@|file://$packages|" "$configuration" >pacman.conf
read -ra names <<<"$packageNames"
# Scripts of the packages expect the environment of Arch. pacman itself goes on when one of them fails.
env -i HOME=/root PATH="$PATH:/usr/bin" pacman --config pacman.conf --root /mnt --cachedir "$packages" --noconfirm --noprogressbar -S "${names[@]}" 2>&1 | tee installed
if grep 'command failed to execute' installed; then exit 1; fi

# The kernel comes from nixpkgs, because that of Arch is still older than 7.4.
mkdir -p /mnt/usr/lib/modules
cp -r --no-preserve=ownership "$modules"/lib/modules/* /mnt/usr/lib/modules/
chmod -R u+w /mnt/usr/lib/modules

install -m 0755 "$backdoor" /mnt/usr/local/bin/backdoor
install -m 0644 "$backdoorService" /mnt/etc/systemd/system/backdoor.service
env -i HOME=/root PATH=/usr/bin "$(type -P chroot)" /mnt /usr/bin/bash -euxc "$(cat "$setup")"
umount -R /mnt
