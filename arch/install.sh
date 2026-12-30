#!/bin/bash
# Puts everything that belongs to Calypso on Arch below a directory. The arguments are the one with the programs, and the target.
set -euo pipefail
programs=$1
target=$2
source=$(dirname "$(readlink -f "$0")")

install -D -t "$target/usr/bin" "$programs"/calypso{d,-run,-portal,-setup}
install -D -m 0644 -t "$target/usr/lib/systemd/system" "$source"/calypso{d,-update}.service
install -D -m 0644 -t "$target/usr/lib/systemd/user" "$source/calypso-portal.service"
install -D -m 0644 -t "$target/usr/share/dbus-1/services" "$source/local.calypso.Portal.service"
install -D -m 0644 -t "$target/usr/share/wireplumber/wireplumber.conf.d" "$source/../rules/isolated.conf"
install -D -m 0644 -t "$target/usr/share/wireplumber/scripts/client" "$source/../rules/isolated-access.lua"
install -D -m 0644 -t "$target/usr/share/libalpm/hooks" "$source"/calypso-{setup,update}.hook
install -D "$source/../nix/update.sh" "$target/usr/lib/calypso/update"
install -d "$target/etc/calypso/applications"
