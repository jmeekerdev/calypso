# Firefox on NixOS

```nix
programs.calypso.applications.firefox = {
  package = pkgs.firefox.override {
    # Without this, Firefox looks for cameras in /dev, where isolated applications have none.
    extraPolicies.Preferences."media.webrtc.camera.allow-pipewire".Value = true;
  };
  permissions = [
    "network.client"
    "sandbox.inner"
    "gpu.graphics"
    "audio.playback"
    "microphone"
    "camera"
    "screen.capture"
  ];
  busNames = [ "org.mozilla.firefox" ];
};
```

- `sandbox.inner` lets Firefox isolate web pages from itself, as it does without Calypso.
- `busNames` lets a second start find the Firefox that runs. Without it, links from other programs end in "Firefox is already running, but is not responding".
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

## What is different

Downloads land in the application's own home, where other programs do not find them. That Firefox asks for a place each time, which would go through the file dialog of the portal, has not been tried.
