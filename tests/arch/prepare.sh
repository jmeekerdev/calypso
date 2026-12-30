# Installs Calypso, and links programs to it, which a tool will do later. The argument is the directory with all files.
set -e
bash "$1/arch/install.sh" "$1/bin" /
for name in python:python python-online:python-online gnome-calculator:calculator firefox:firefox missing:missing; do
  mkdir -p "/var/lib/calypso/packages/${name#*:}/bin"
  ln -s "/usr/bin/${name%:*}" "/var/lib/calypso/packages/${name#*:}/bin/"
  ln -s /usr/bin/calypso-run "/usr/local/bin/${name%:*}"
done
# The same program with another name.
ln -s python /usr/bin/python-online
install -D -m 0644 "$1/tests/arch/policy.json" /etc/calypso/policy.json
install -m 0755 -o alice "$1/tests/arch/look.py" /home/alice/look.py
echo secret | install -m 0644 -o alice /dev/stdin /home/alice/secret
systemctl daemon-reload
systemctl enable --now calypsod.service
