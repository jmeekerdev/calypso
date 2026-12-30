# Firefox on NixOS

```nix
programs.calypso.applications.firefox = {
  package = pkgs.firefox.override {
    # Without this, Firefox looks for cameras in /dev, where isolated applications have none.
    extraPolicies.Preferences."media.webrtc.camera.allow-pipewire".Value = true;
  };
  permissions = [
    "network.client"
    "network.interfaces"
    "sandbox.inner"
    "gpu.graphics"
    "audio.playback"
    "microphone"
    "camera"
    "screen.capture"
  ];
  busNames = [ "org.mozilla.firefox" ];
  folders = [ "Downloads" ];
};
```

- `sandbox.inner` lets Firefox isolate web pages from itself, as it does without Calypso.
- `network.interfaces` lets video calls find the addresses of the machine, and Firefox notice another network at once. It also tells Firefox the hardware addresses of the network cards.
- `busNames` lets a second start find the Firefox that runs. Without it, links from other programs end in "Firefox is already running, but is not responding".
- Firefox asks before it opens a web link in another program. Other applications ask before they open one in Firefox, unless they have the permission `links.open`.
- `programs.firefox.enable` must be off, because it installs Firefox without isolation. Its settings can go into `extraPolicies`.

## quickAdapt's extension

Turn off `programs.quickadapt.firefox.nativeMessagingHost`, which installs Firefox as well, and add the helper and the socket here:

```nix
package = pkgs.firefox.override {
  nativeMessagingHosts = [ config.programs.quickadapt.package ];
  # and extraPolicies as above
};
sockets = [ "quickadapt/browser.sock" ];
```

The helper runs inside the isolation, and reaches only that socket. Helpers of other extensions, such as password managers, need the same: whatever they talk to outside must be a socket in `XDG_RUNTIME_DIR`.

## Moving an existing profile

Isolated Firefox starts with an empty profile. To give it the one from before, start it once, close every Firefox, and copy:

```sh
config=/var/lib/calypso/data/$(id -u)/firefox/.config
sudo cp -r ~/.config/mozilla "$config/mozilla.new"
sudo chown -hR --reference="$config" "$config/mozilla.new"
sudo mv -T "$config/mozilla" "$config/mozilla.old"
sudo mv -T "$config/mozilla.new" "$config/mozilla"
```

In fish, the first line is `set config /var/lib/calypso/data/(id -u)/firefox/.config`. Older installations have their profile in `~/.mozilla` instead. The original stays where it is, and so does the empty one, as `mozilla.old`.

## Downloads

With `folders = [ "Downloads" ]`, Firefox can read, change and delete everything in `~/Downloads`, and nothing else of yours. It finds the folder as its own `Downloads`, unless it already has files in one, which then stay where they are. The folder has to exist, and cannot be a symbolic link.

This also works if Firefox asks for a place each time, but only within that folder. Elsewhere it reports "Invalid Save Permissions" and leaves an empty file, because it needs to create a second file next to each download. Without `folders`, downloads stay in the application's own home.
