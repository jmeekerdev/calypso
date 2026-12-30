machine.succeed("rm /tmp/python-online-1-1-any.pkg.tar.gz && bash /mnt/tests/arch/desktop/prepare.sh /mnt/tests")
# Whatever ran before the installation does not know the new rules and devices.
in_session("systemctl --user stop pipewire-pulse.socket pipewire.socket pipewire-pulse pipewire wireplumber")
new_login()
in_session("systemctl --user start pipewire.socket pipewire-pulse.socket")
