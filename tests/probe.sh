# Tells what an isolated application reaches. Each line is a name and a value.

try() {
  local name=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "$name=yes"; else echo "$name=no"; fi
}

filled() { if [ -d "$1" ]; then [ -n "$(ls -A "$1")" ]; else [ -n "$(head -c 1 "$1" 2>/dev/null)" ]; fi; }
connects() { timeout 2 "$BASH" -c "exec 3<>/dev/tcp/$1/$2"; }
listens() { timeout 1 nc -l 127.0.0.1 "$1"; [ $? -eq 124 ]; }
mentions_user() { env | grep -q alice; }
sees_others() { [ -e /proc/1 ]; }
says() { [ "$(echo hello | timeout 5 nc -N -U "$XDG_RUNTIME_DIR/$1")" = hello ]; }
bus() { busctl --user call org.freedesktop.DBus /org/freedesktop/DBus org.freedesktop.DBus "$@"; }
starts() { bus StartServiceByName su "$1" 0; }

echo "uid=$(id -u)"
echo "home=$HOME"
echo "root=$(cd / && echo *)"
echo "nix=$(cd /nix && echo * .[!.]*)"
echo "run=$(cd /run && echo *)"
echo "data=$(cat "$HOME/data" 2>/dev/null)"
try save sh -c "echo '$0' >\"\$HOME/data\""
echo "store=$(cd /nix/store && echo *)"
echo "etc=$(cd /etc && echo *)"
echo "machine=$(uname -n) $(cat /etc/machine-id)"
echo "zone=$(readlink /etc/localtime)"
try zone-data test -e /etc/localtime
try certificates grep -q BEGIN /etc/ssl/certs/ca-certificates.crt
try fonts test -e /etc/fonts/fonts.conf
echo "proc=$(cd /proc && for name in [!0-9]*; do if filled "$name"; then printf '%s ' "$name"; fi; done)"
echo "sys=$(find /sys -mindepth 1 -not -path '/sys/devices/system/cpu/*' -not -type d | tr '\n' ' ')"
try tools find /sys -maxdepth 0
try icons test -e "${XDG_DATA_DIRS##*:}/icons/hicolor/index.theme"
try app-icons ls "${XDG_DATA_DIRS##*:}"/icons/hicolor/48x48/apps
try cpus test -s /sys/devices/system/cpu/online
try processes test -r /proc/self/status
try kernel-setting grep -q . /proc/sys/kernel/osrelease
try boot test -e /proc/sys/kernel/random/boot_id
try write-proc touch /proc/sys/new
try shell /bin/sh -c true
try names getent hosts localhost
try drivers test -d /run/opengl-driver/lib
try user-files cat /home/alice/secret
try machine-files cat /srv/secret
try build nix --extra-experimental-features nix-command store info --store daemon
try write-etc touch /etc/new
try write-store touch /nix/store/new
try namespaces unshare --user true
try environment mentions_user
try others sees_others
try connect connects 127.0.0.1 8080
try own-address connects 10.99.0.1 8080
try declared-port connects 127.0.0.1 8090
try elsewhere connects 10.99.0.2 8080
try listen listens 8081
try connections cat /proc/net/tcp
try connections-of-child sh -c 'cat /proc/$$/net/tcp; test -r /proc/$$/net/arp'
try inner unshare --user --map-root-user true
try connections-of-inner unshare --user --map-root-user cat /proc/net/tcp
echo "network-files=$(find /proc/self/net/ -mindepth 1 -maxdepth 1 -readable | wc -l)"
echo "interfaces=$(ip -o link 2>/dev/null | wc -l)"
try graphics test -e /dev/dri/renderD128
try portal starts org.freedesktop.portal.Desktop
echo "portal-process=$(bus GetConnectionUnixProcessID s org.freedesktop.portal.Desktop 2>/dev/null | cut -d" " -f2)"
# The bus lets this small message pass, whose nested structures would take a lot of memory in the portal.
open=$(printf '(%.0s' $(seq 31)) close=$(printf ')%.0s' $(seq 31))
# shellcheck disable=SC2046 # Each number is an argument.
echo "crowded=$(busctl --user call org.freedesktop.portal.Desktop /org/freedesktop/portal/desktop org.freedesktop.portal.Settings ReadAll "a${open}t$close" 34000 $(seq 34000) 2>&1 | tr '\n' ' ')"
echo "portal-after=$(bus GetConnectionUnixProcessID s org.freedesktop.portal.Desktop 2>/dev/null | cut -d" " -f2)"
try documents starts org.freedesktop.portal.Documents
try real-name starts local.calypso.Portal
try socket says hub/declared.sock
try other-socket says hub/other.sock
try folder sh -c 'cat ~/shared/old && echo new >~/shared/part && mv ~/shared/part ~/shared/new'
try argument cat "${1:-/nonexistent}"
echo "end=yes"
