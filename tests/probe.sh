# Tells what an isolated application reaches. Each line is a name and a value.

try() {
  local name=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "$name=yes"; else echo "$name=no"; fi
}

connects() { (exec 3<>"/dev/tcp/127.0.0.1/$1"); }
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
try user-files cat /home/alice/secret
try machine-files cat /srv/secret
try build nix --extra-experimental-features nix-command store info --store daemon
try write-etc touch /etc/new
try write-store touch /nix/store/new
try namespaces unshare --user true
try environment mentions_user
try others sees_others
try connect connects 8080
try listen listens 8081
try graphics test -e /dev/dri/renderD128
try portal starts org.freedesktop.portal.Desktop
echo "portal-process=$(bus GetConnectionUnixProcessID s org.freedesktop.portal.Desktop 2>/dev/null | cut -d" " -f2)"
try documents starts org.freedesktop.portal.Documents
try real-name starts local.calypso.Portal
try socket says hub/declared.sock
try other-socket says hub/other.sock
try folder sh -c 'cat ~/shared/old && echo new >~/shared/part && mv ~/shared/part ~/shared/new'
try argument cat "${1:-/nonexistent}"
echo "end=yes"
