#!/bin/bash
# Builds two packages for pacman that share a directory in /opt. The argument is the directory for them.
set -euo pipefail
source=$(dirname "$(readlink -f "$0")")

# build NAME DEPENDENCY DIRECTORY... packs parts of the current directory.
build() {
  sed "s/^pkgname = .*/pkgname = $1/; s/^depend = .*/depend = $2/" "$source/PKGINFO" >.PKGINFO
  bsdtar -czf "$target/$1-1-1-any.pkg.tar.gz" .PKGINFO "${@:3}"
}

target=$1
cd "$(mktemp -d)"
install -D "$source/program.sh" 'opt/vendor/the program/vendor-program'
install -m 0644 -t 'opt/vendor/the program' "$source/wait.py" "$source/../look.py"
install -D -m 0644 "$source/program.desktop" usr/share/applications/vendor-program.desktop
build vendor-program python opt usr

cd "$(mktemp -d)"
install -D -m 0644 "$source/wait.py" opt/vendor/other/secret
build vendor-other python opt
