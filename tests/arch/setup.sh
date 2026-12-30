# Sets up the installed system, from inside.
systemctl enable backdoor.service
# That console belongs to the test driver.
systemctl mask serial-getty@hvc0.service
systemctl set-default multi-user.target
useradd --create-home alice
echo alice:test | chpasswd
mkdir -p /etc/systemd/system/getty@tty1.service.d
tee /etc/systemd/system/getty@tty1.service.d/login.conf <<'END'
[Service]
ExecStart=
ExecStart=-/usr/bin/agetty --autologin alice --noclear %I linux
END
tee /home/alice/.bash_profile <<'END'
export SWAYSOCK=/tmp/sway.sock WLR_RENDERER=pixman
if [ "$(tty)" = /dev/tty1 ]; then exec sway; fi
END
