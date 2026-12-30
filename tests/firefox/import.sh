# Gives isolated Firefox the profiles of the user who calls this. docs/firefox.md has the same commands.
set -e
config=/var/lib/calypso/data/$(id -u)/firefox/.config
sudo cp -r ~/.config/mozilla "$config/mozilla.new"
sudo chown -hR --reference="$config" "$config/mozilla.new"
sudo mv -T "$config/mozilla" "$config/mozilla.old"
sudo mv -T "$config/mozilla.new" "$config/mozilla"
