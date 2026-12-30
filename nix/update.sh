#!/bin/bash
# Brings a new version of the daemon into use, unless that would end applications. The first argument is that version.
# With "tell" as the second one, it only says what is left to do.
set -euo pipefail
new=$1
action=${2:-restart}

process=$(systemctl show --property MainPID --value calypsod.service)
if [ "$process" = 0 ] || [ "$(readlink "/proc/$process/exe")" = "$new" ]; then
  exit 0
fi

group=/sys/fs/cgroup$(systemctl show --property ControlGroup --value calypsod.service)
if [ -n "$(find "$group" -maxdepth 1 -name 'app-*' -print -quit)" ]; then
  echo "Isolated applications are running, so Calypso stays at its old version, which may refuse to start more of them."
  echo "Close them, and run: sudo systemctl restart calypso-update"
  exit 0
fi

if [ "$action" = tell ]; then
  exit 0
fi
systemctl restart calypsod.service
# The portal belongs to each user, and starts again with the next call.
for directory in /run/user/*; do
  user=$(basename "$directory")
  if systemctl is-active --quiet "user@$user.service"; then
    systemctl --user --machine="$user@" daemon-reload
    systemctl --user --machine="$user@" stop calypso-portal.service
  fi
done
