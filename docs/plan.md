# Plan

Each step ends with something that works and is tested.

## 1. One application on NixOS (done)

GNOME's calculator runs isolated in a NixOS VM test with sway, next to probes that try what they should not reach (`tests/`). `nix build .#checks.x86_64-linux.application` runs it. Left for later steps:

- Test with niri, which is the desktop for daily use.
- The answers about permissions, and revoking them, have unit tests only.

## 2. Portals and files

- `calypso-portal` runs next to the present portals (see the first open question).
- The dialogs in `dialogs/` are written for quickAdapt's shell and import parts of it. They belong either there or here.
- `layout.Dialog`, `layout.Application`, `/usr/bin` and `/usr/share` are still fixed paths in several places.
- The NixOS package does not contain `calypso-portal` yet.

## 3. Sound, camera and screen

- Install `rules/` through NixOS's WirePlumber options, and check them against its version.
- `/usr/bin/pipewire-pulse` in `applications/sound.go` needs a path from the policy.
- `dialogs/Permission.qml` and `rules/isolated-access.lua` already know the camera.
- quickAdapt's indicator misses the camera and shared screens. The fix is in `~/devel/compnix/.bridge/quickadapt-indicator.patch`, not yet in that repository.

## 4. Firefox every day

- quickAdapt's Firefox extension talks to its daemon through a native messaging host. Isolation breaks that, so decide how it gets through.
- Bring an existing profile into the application's data, on request.
- Isolation needs the Landlock of Linux 7.4, even without `sandbox.inner`, and the NixOS module refuses older kernels. Decide whether they should be supported.
- Firefox needs `media.webrtc.camera.allow-pipewire`, and Chromium `--enable-features=WebRtcPipeWireCamera`, for the camera.

## 5. Hardening

Applications can read all of `/etc` that everyone can, such as `/etc/nixos` and the names of users in `/etc/subuid`. Decide what to hide.

The order of `audit.md`, together with tests that attack:

1. An allowlist of system calls instead of a list of forbidden ones.
2. Only local and internet sockets, unless a permission says otherwise.
3. No connections to servers on the machine itself with `network.client`.
4. Fuzzing the message bus filter, the protocols and the portal.

Better before step 4 than after, if Firefox takes longer.

## 6. A second distribution

Arch or Fedora. Programs are then in `/usr/bin`, and package updates must not undo the isolation.

## Later

X11 applications (the path of `xwayland-satellite` is still fixed, and `packages/x11/satellite.patch` in compnix fixes windows that stay invisible, and belongs upstream), a command to view and remove data, revoking while an application runs, location, microVMs for high risks, isolated workspaces for development.

## Open questions

1. **Portals:** both `calypso-portal` and `xdg-desktop-portal` want the name `org.freedesktop.portal.Desktop`. Recommended: ours takes a name of its own, and the message bus filter leads isolated applications to it, so everything else on the desktop stays as it is. Untested.
2. **Microphone question:** the rules for WirePlumber ask through the permission store, whose name `xdg-permission-store` already has. This needs another way, or a name of our own.
3. **License:** none has been chosen. One is needed before publishing.
