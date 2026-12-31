# Installs the package of Calypso and isolates applications. The argument is the directory with all files.
set -e
pacman -U --noconfirm "$1"/package/*.pkg.tar.zst 2>&1 | tee /tmp/installed
install -D -m 0644 -t /etc/calypso/applications "$1"/tests/arch/applications/*
install -m 0755 -o alice "$1/tests/arch/look.py" /home/alice/look.py
echo secret | install -m 0644 -o alice /dev/stdin /home/alice/secret
systemctl enable --now calypsod.service
calypso-setup 2>&1 | tee /tmp/setup
bash "$1/tests/arch/sample/build.sh" /tmp/python-online-1-1-any.pkg.tar.gz
bash "$1/tests/arch/sample/opt.sh" /tmp
