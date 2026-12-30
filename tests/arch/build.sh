# Builds a package from the unchanged PKGBUILD, with a repository made from the files instead of the one on the network.
# shellcheck disable=SC2154 # arch.nix sets the variables.
export HOME=$PWD GIT_CONFIG_GLOBAL=$PWD/gitconfig MAKEPKG_GIT_CONFIG=$PWD/gitconfig PKGDEST=$out
cp -r --no-preserve=mode "$source" repository
git config --global user.name nobody
git config --global user.email nobody@example.org
git config --global "url.file://$PWD/repository.insteadOf" "$address"
git -C repository init --quiet
git -C repository add --all
git -C repository commit --quiet --message test
mkdir "$out" arch
# Arch has its settings for building in the package of pacman.
bsdtar -xf "$packages"/pacman-[0-9]*.pkg.tar.zst -C arch etc/makepkg.conf
cp --no-preserve=mode "$source/$folder/PKGBUILD" .
for scriptlet in "$source/$folder"/*.install; do
  if [ -e "$scriptlet" ]; then cp --no-preserve=mode "$scriptlet" .; fi
done
# The fakeroot of nixpkgs loses the rights that install of coreutils sets.
mkdir programs
ln -s "$busybox/bin/busybox" programs/install
# The programs that it needs come from nixpkgs, so pacman does not know them.
PATH=$PWD/programs:$PATH makepkg --config arch/etc/makepkg.conf --nodeps
