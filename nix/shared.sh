# Copies icons, sounds and descriptions of terminals. Links would lead to the packages, which tell what is installed.
# shellcheck disable=SC2154 # The module sets the variables.
mkdir -p "$out/share" "$out/lib/locale"
for name in icons sounds terminfo themes; do
  if [ -d "$installed/share/$name" ]; then
    cp -rL --no-preserve=mode "$installed/share/$name" "$out/share/"
  fi
done
# Programs bring their own icons. The cache would still list those of others.
rm -rf "$out"/share/icons/{hicolor,locolor}/*/apps "$out/share/icons/hicolor/icon-theme.cache"
ln -s "$mime/share/mime" "$out/share/mime"
ln -s "$locales/lib/locale/locale-archive" "$out/lib/locale/locale-archive"
