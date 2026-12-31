# Plan

Each step ends with something that works and is tested.

## 1. One application on NixOS (done)

GNOME's calculator runs isolated in a NixOS VM test with sway, next to probes that try what they should not reach (`tests/`). `nix build .#checks.x86_64-linux.application` runs it. Left for later steps:

- The VM tests use sway. niri, the desktop for daily use, has only been tried by hand (see step 3).
- The answers about permissions, and revoking them, have unit tests only.

## 2. Portals and files (done)

`calypso-portal` runs next to the desktop's own portal. The VM test covers picking and saving files, links, and that applications reach no other portal. It uses a stand-in for the dialogs. The real ones are in quickAdapt (`quickadapt-dialog`), and were tried once in a VM with sway. Left for later:

- Applications are always dark with quickAdapt, because the portal reads `~/.config/appearance`, which quickAdapt does not write. The desktop's own portal could tell instead.
- Notifications, and opening files with other applications, have unit tests only.
- Input methods (Fcitx, IBus) have portals of their own, which applications cannot reach.

## 3. Sound, camera and screen (done)

The VM tests `sound` and `video` cover playing, recording, the microphone question, a camera and a shared screen, each also without its permission. Devices, camera and dialogs are stand-ins. The screen is one of GNOME's `mutter`, because niri refuses to draw without a graphics card.

Tried by hand on 2026-12-29 with niri 26.04 and quickAdapt's dialogs: GNOME's calculator, camera and sound recorder, and `tests/client/viewer.py` with a screen and a window. quickAdapt's indicator showed the camera and the microphone in use. niri shares pictures only in the memory of the graphics card, so a program must accept that.

Left for later:

- If a desktop lists its screens but not its windows, an application that wants both gets no dialog. It should offer what there is.

## 4. Firefox every day (done)

`docs/firefox.md` has the configuration. The VM test `firefox` covers pages, Firefox's own isolation of them, an extension with a helper, links and files while it runs, the camera, downloads, and moving a profile. It uses the ESR edition, which accepts an unsigned extension.

Tried by hand on 2026-12-29 with Firefox 162 and quickAdapt: the moved profile, the extension in both directions, links from other programs, downloads to `~/Downloads`, and the questions for microphone, camera and screen.

Left for later:

- Firefox can save only in the folders that the configuration lends it, because it creates a second file next to each download. Saving anywhere else would need a temporary folder for each file.
- Chromium needs `--enable-features=WebRtcPipeWireCamera` for the camera, and has not been tried.

## 5. Hardening (done)

The rule is to deny by default (see `design.md`): only what is absolutely necessary, configured, or chosen by the user when asked.

Done: everything that an application gets without a permission is listed in `design.md` with a reason. `/etc`, `/nix/store`, `/proc` and `/sys` now start empty and get only named entries, the name and ID of the machine are hidden, and web links always ask without `links.open`. It passed its trial on a real machine, after certificate authorities had been missing at first: what is hidden can break things that no VM test covers yet.

Also done: an allowlist of system calls instead of a list of forbidden ones. A test tries about 50 dangerous calls, and the VM tests print what real applications were refused. The filter was also tried alone on a real AMD card with OpenGL, Vulkan, Firefox, Node.js, Python and ffmpeg.

Also done: a list of allowed sockets, which leaves local ones, TCP and UDP, and netlink for addresses and routes with a permission. A test tries about 30 others.

Also done: a firewall rule keeps applications with `network.client` away from servers on the machine itself, except for ports in `localPorts`. The user chose it over a network namespace and systemd's `IPAddressDeny=`; the reasons are in `design.md`.

The system calls, sockets and firewall rule have passed their trial on a real machine with Firefox: camera, microphone, screen sharing, video, a download and changing networks.

Also done: applications no longer see the connections of others in `/proc/net`, and network cards with their hardware addresses only with the new permission `network.interfaces`. The user chose both. They have passed their trial on a real machine with a video call in Firefox, also while changing networks.

Also done: fuzzing the message bus filter, the protocols, the portal and the requests to the daemon. What it and the review for it found is listed in `design.md` under "Hostile input", and is fixed. It has passed its trial on a real machine with a file dialog and a notification.

The trial found that no notification of Firefox arrived. `libnotify` went to the service of the desktop, which is hidden, and now `NOTIFY_FORCE_PORTAL` leads it to our portal, for all applications. The VM test `firefox` covers it.

The notification then arrived on a real machine, too, and with that step 5 is finished.

## 6. Agents in a terminal (done)

Programs like Claude Code, which read and change a project and run commands there. Decided by the user on 2026-12-29:

- **First agent:** Claude Code.
- **Folder:** always the one in which the agent is started, without a question.
- **Tools:** packages named in the configuration, and those of the `nix develop` shell in which the agent is started. It cannot use Nix itself, whose builds run outside the isolation.
- **Network:** host names in the configuration, and a question for any other. This needs a proxy of ours, and programs that ignore proxy settings get no network.

Parts, each with its own tests:

1. **Done:** a terminal, with the new permission `terminal`: input, size, keys such as Ctrl+C, and stopping. The program gets a terminal of its own, never that of the user, into which it could type. The VM test `application` covers it.
2. **Done:** the current folder, lent for one start only, with the new permission `folder.current`. The home itself, what contains it, and folders with settings or secrets are refused. Decided by the user on 2026-12-30: the folder has its real path inside, and all of `.git` is read-only unless the application has `git.write`, because protecting only hooks and configuration can be bypassed. `design.md` has the reasons and what is still possible. The VM test `application` covers it.
3. **Done:** tools from the option `tools`, and with the new permission `tools.develop` those of the `nix develop` shell in which the agent is started, with the variables that the shell defines. The VM test `application` covers it with a real `nix develop`.
4. **Done:** the proxy with its list and its questions, with the new permission `network.hosts` and the option `hosts`. Decided by the user on 2026-12-30: the dialog offers no, until it ends, and always. What is always allowed counts for the application in every folder. Hosts in the local network need the configuration. The VM test `application` covers it with a stand-in for the dialog, and the real one is `Host.qml` in quickAdapt.
5. Claude Code every day. `docs/claude-code.md` has the configuration.
   - **Done:** files of the user that an application may only read, with the new option `readable`. The VM test `application` covers it.
   - **Done:** the real Claude Code 2.1.358, tried by hand in a VM with a stand-in for its server: questions about hosts, the user's instructions, a status line, commands, and commits. The kernel refused none of its system calls. This is not part of the checks, because its license is not free and it changes often.
   - **Done:** sessions in quickAdapt's bar, through a socket that only takes events. The window is known by `calypso-run`, which passes the connection on.
   - **Done:** on the user's machine on 2026-12-30: a session of the isolated Claude Code, signing in, the questions about hosts, and running the tests of Calypso with the tools of its `nix develop` shell. Two packages fail in there, as they should: `internal/firewall` needs namespaces, and a test of `internal/proxy` lists the network cards.
   - **Done:** also on the user's machine: a commit with the user's name, and the session in quickAdapt's bar. Plugins of the claude.ai account asked for seven hosts, until two settings turned them off.

   Decided by the user on 2026-12-30: files are read-only and named in the configuration, Claude Code has a sign-in of its own, and quickAdapt shows isolated sessions.

Not solved by this: a project has other files that the user runs later without isolation, such as `.envrc`, `flake.nix` or a `Makefile`. Look at what an agent has changed before running it.

## 7. A second distribution

Arch. All parts are done, and trying it on a real machine waits for its kernel. Decided by the user on 2026-12-30, together with these:

- An application sees only the packages in `/usr` that it depends on.
- Starters, menu entries and D-Bus services go to `/usr/local`, which comes before `/usr`. The files of pacman stay as they are, so updates cannot undo the isolation.
- The configuration is one JSON file for each application in `/etc/calypso`, with the option names of the NixOS module.
- All tests run in a VM, because there is no machine with Arch to try it on.

**Waiting for Arch:** its kernel was 7.3.11 on 2026-12-30, also in testing, and Calypso needs 7.4. The VM uses the kernel of nixpkgs until then.

1. **Done:** the view of `/usr`, with the new policy field `packages`. The VM test `arch` starts Python, a calculator and Firefox on a real Arch, with a policy written by hand at first.
2. **Done:** `calypso-setup` reads `/etc/calypso/applications/<name>.json`, and creates the policy and everything in `/usr/local`. A hook of pacman runs it after every change of packages. The VM test shows all ways in which a package can start, with and without it.
3. **Done:** `arch/PKGBUILD` builds the package `calypso-git` from the repository on GitHub, because there are no releases yet. The VM test builds it from the unchanged file, but with Go and `makepkg` of nixpkgs, then updates and removes it. It is not in the AUR, and nobody has built it on a real Arch so far.
4. **Done:** sound, the portal and questions. The dialogs are the package `quickadapt-dialog-git`, whose PKGBUILD is in quickAdapt's repository. The VM test `arch-desktop` builds a fixed version of it, and presses keys in the real dialogs. The camera, sharing the screen and questions about hosts have not been tried on Arch.
5. **Done:** programs in `/opt`, where many packages of the AUR are. An application sees only what its packages have there. The VM test uses a small package made for it, so no real one, such as a browser or something with Electron, has been tried.

## Later

X11 applications (the path of `xwayland-satellite` is still fixed, and `packages/x11/satellite.patch` in compnix fixes windows that stay invisible, and belongs upstream), a command to view and remove data and answers, revoking while an application runs, location, microVMs for high risks.

## Open questions

None at the moment. The license is MIT, decided by the user on 2026-12-30.
