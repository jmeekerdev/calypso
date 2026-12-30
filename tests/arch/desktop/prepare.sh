# Installs programs that use sound and the portal, and what stands in for dialogs and a browser. The argument is the directory with all tests.
set -e
here=$1/arch/desktop
sound='alsa-utils libpulse pipewire-audio'
for name in silent player recorder refused asker; do
  bash "$here/package.sh" "/tmp/$name-1-1-any.pkg.tar.gz" "$sound" "$1/sound.sh"
done
# Like most programs, this one does not say that it needs PipeWire.
bash "$here/package.sh" /tmp/old-1-1-any.pkg.tar.gz alsa-utils "$1/sound.sh"
bash "$here/package.sh" /tmp/chooser-1-1-any.pkg.tar.gz 'python-gobject xdg-utils' "$1"/client/{chooser,portal}.py
install -m 0644 -t /etc/calypso/applications "$here"/applications/*
install -D -m 0644 -t /etc/pipewire/pipewire.conf.d "$here/devices.conf"
install -m 0644 -t /usr/local/lib "$1/dialog.py"
install "$here/dialog.sh" /usr/local/bin/quickadapt-dialog
install "$here/browser.sh" /usr/local/bin/browser
install -D -m 0644 -t /usr/local/share/applications "$here/browser.desktop"
echo picked | install -m 0644 -o alice /dev/stdin /home/alice/picked
pacman -U --noconfirm /tmp/*-1-1-any.pkg.tar.gz
