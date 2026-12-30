# Plan

Each step ends with something that works and is tested.

## 1. One application on NixOS

A small graphical program runs isolated in a NixOS VM test.

- **Daemon:** write `cmd/calypsod`. In compnix, `cmd/init/applications.go` shows the wiring. `internal/process/{launcher,application,cgroup,reaper,owners}.go` start programs, but also carry what only services need.
- **systemd:** the daemon gets `Delegate=yes`, and a control group for each application below its own. PID 1 no longer has to collect processes, so the reaper can become simpler.
- **Who asks:** take the person from `user-UID.slice` in the control group of the process, which only root can change. Isolated applications must not be recognized as people.
- **Accounts:** read users and groups from the system, instead of from the policy.
- **Programs:** `/applications/NAME/usr` and the overlay over `/usr` come from the old system. On NixOS a program is a path in `/nix/store`, so the policy should name that path. Then `Layers` can go.
- **View:** `mounts.Bind` leaves out filesystems mounted below `/`. Check that `/nix/store` appears. Add `/run/current-system` and `/run/opengl-driver`, which are hidden with `/run`.
- **Hide `/nix/var`:** the socket of the Nix daemon is there and open to everyone, so an application could otherwise ask it to build. Test this.
- **NixOS module:** `programs.calypso.applications.NAME = { package; permissions; }` replaces the package with one whose programs lead to `calypso-run`, including its menu and D-Bus entries.

## 2. Portals and files

- `calypso-portal` runs next to the present portals (see the first open question).
- The dialogs in `dialogs/` are written for quickAdapt's shell and import parts of it. They belong either there or here.
- `layout.Dialog`, `/usr/bin` and `/usr/share` are still fixed paths in several places.

## 3. Sound, camera and screen

- Install `rules/` through NixOS's WirePlumber options, and check them against its version.
- `/usr/bin/pipewire-pulse` in `applications/sound.go` needs a path from the policy.
- `dialogs/Permission.qml` and `rules/isolated-access.lua` already know the camera.
- quickAdapt's indicator misses the camera and shared screens. The fix is in `~/devel/compnix/.bridge/quickadapt-indicator.patch`, not yet in that repository.

## 4. Firefox every day

- quickAdapt's Firefox extension talks to its daemon through a native messaging host. Isolation breaks that, so decide how it gets through.
- Bring an existing profile into the application's data, on request.
- `sandbox.inner` needs a recent Landlock. Decide what happens on older kernels.
- Firefox needs `media.webrtc.camera.allow-pipewire`, and Chromium `--enable-features=WebRtcPipeWireCamera`, for the camera.

## 5. Hardening

The order of `audit.md`, together with tests that attack:

1. An allowlist of system calls instead of a list of forbidden ones.
2. Only local and internet sockets, unless a permission says otherwise.
3. No connections to servers on the machine itself with `network.client`.
4. Fuzzing the message bus filter, the protocols and the portal.

Better before step 4 than after, if Firefox takes longer.

## 6. A second distribution

Arch or Fedora. Programs are then in `/usr/bin`, and package updates must not undo the isolation.

## Later

X11 applications (`packages/x11/satellite.patch` in compnix fixes windows that stay invisible, and belongs upstream), a command to view and remove data, revoking while an application runs, location, microVMs for high risks, isolated workspaces for development.

## Open questions

1. **Portals:** both `calypso-portal` and `xdg-desktop-portal` want the name `org.freedesktop.portal.Desktop`. Recommended: ours takes a name of its own, and the message bus filter leads isolated applications to it, so everything else on the desktop stays as it is. Untested.
2. **Microphone question:** the rules for WirePlumber ask through the permission store, whose name `xdg-permission-store` already has. This needs another way, or a name of our own.
3. **UIDs of applications:** they start at 1048576, which other tools for containers may also use. Check what systemd and NixOS reserve before data exists.
4. **License:** none has been chosen. One is needed before publishing.
