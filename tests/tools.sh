# Tells which tools an isolated program finds. It uses only what bash itself can do, so that it brings none.

try() {
  local name=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "$name=yes"; else echo "$name=no"; fi
}

try configured tree --version
try project hello
echo "greeting=${GREETING:-}"
echo "secret=${SECRET:-}"
echo "user=$USER"
echo "home=$HOME"
echo "temporary=${TMPDIR:-}"
try env /usr/bin/env -i /bin/sh -c true
try nix nix-store --version
try build nix --extra-experimental-features nix-command store info --store daemon
echo "store=$(echo /nix/store/*)"
echo "end=yes"
