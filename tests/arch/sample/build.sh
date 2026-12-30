#!/bin/bash
# Builds a package for pacman from the files next to this script. The argument is the package to create.
set -euo pipefail
source=$(dirname "$(readlink -f "$0")")
root=$(mktemp -d)
install -D -m 0644 "$source/PKGINFO" "$root/.PKGINFO"
mkdir -p "$root/usr/bin"
ln -s python "$root/usr/bin/python-online"
install -D "$source/hidden.sh" "$root/usr/lib/python-online/hidden"
install -D -m 0644 "$source/wait.py" "$root/usr/share/python-online/wait.py"
install -D -m 0644 "$source/menu.desktop" "$root/usr/share/applications/python-online.desktop"
install -D -m 0644 "$source/menu.desktop" "$root/etc/xdg/autostart/python-online.desktop"
install -D -m 0644 "$source/bus.service" "$root/usr/share/dbus-1/services/org.example.Python.service"
install -D -m 0644 "$source/hidden.service" "$root/usr/share/dbus-1/services/org.example.Hidden.service"
install -D -m 0644 "$source/user.service" "$root/usr/lib/systemd/user/python-online.service"
cd "$root"
bsdtar -czf "$1" .PKGINFO etc usr
