# Downloads packages with all that they need, and the lists of their repositories.
# shellcheck disable=SC2154 # packages.nix sets the variables.
mkdir -p root/var/lib/pacman/sync "$out"
for repository in core extra; do
  curl --fail --silent --show-error --location --retry 3 \
    "$archive/$repository/os/x86_64/$repository.db" --output "root/var/lib/pacman/sync/$repository.db"
done
# pacman replaces $repo itself.
sed "s|@server@|$archive/\$repo/os/x86_64|" "$configuration" >pacman.conf
read -ra names <<<"$packages"
pacman --config pacman.conf --root root --dbpath root/var/lib/pacman -Sp "${names[@]}" >addresses
xargs -P 8 -I '{}' curl --fail --silent --show-error --location --retry 5 --output-dir "$out" --remote-name '{}' <addresses
cp root/var/lib/pacman/sync/*.db "$out"
