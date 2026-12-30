#!/bin/bash
# Builds a package for pacman with one program. The arguments are the package to create, its dependencies,
# and the files of the program, of which the first is started.
set -euo pipefail
package=$1
read -ra depends <<<"$2"
shift 2
name=$(basename "$package" -1-1-any.pkg.tar.gz)
root=$(mktemp -d)
{
  printf '%s\n' "pkgname = $name" 'pkgver = 1-1' "pkgdesc = $name" 'url = https://example.org'
  printf '%s\n' 'builddate = 1767052800' 'packager = nobody' 'size = 0' 'arch = any'
  printf 'depend = %s\n' "${depends[@]}"
} >"$root/.PKGINFO"
install -D -m 0644 -t "$root/usr/lib/$name" "$@"
case $1 in
*.py) interpreter=python3 ;;
*) interpreter=bash ;;
esac
printf '#!/bin/bash\nexec %s /usr/lib/%s/%s "$@"\n' "$interpreter" "$name" "$(basename "$1")" |
  install -D /dev/stdin "$root/usr/bin/$name"
cd "$root"
bsdtar -czf "$package" .PKGINFO usr
