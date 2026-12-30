# Design

## Decided

- **Name:** Calypso, from the Greek for "to conceal". She kept Odysseus on an island that he could not leave without permission.
- **What it isolates:** applications that the distribution has installed. There is no format or repository of our own.
- **First system:** NixOS, with niri and quickAdapt. Others follow once this works every day.
- **Language:** Go, with the standard library only.
- **Maintenance comes first:** no patched programs and no kernel of our own.

## The parts

| Part | Runs as | Does |
|---|---|---|
| `calypsod` (planned) | root, under systemd | starts applications, keeps data and answers, lends files |
| `calypso-run` | the user, once per application | stands in place of the real program, connects it with desktop, message bus and sound |
| `calypso-portal` | the user, in the background | answers portals: files, links, notifications, camera, microphone, screen |
| rules for WirePlumber | with the sound server | show each application only the sound and video that it may use |
| dialogs | the user, one at a time | ask questions and pick files |

`internal/` has a package for each task:

- `confine`: namespaces, the view of files, Landlock, system call filter, capabilities
- `applications`: the daemon's server. `application` is its protocol and client.
- `mounts`: mounting and lending files, without FUSE
- `peer`: who is at the other end of a socket, told by the kernel
- `busfilter`, `dbus`: the filter for the message bus
- `wayland`, `pipewire`: connections that are marked as isolated
- `portal`, `menu`, `picker`, `dialog`: portals and their questions
- `policy`: applications and permissions
- `layout`: all paths

## How an application starts

1. The user starts `firefox`, which is really `calypso-run`.
2. It asks the daemon over a socket. The kernel tells the daemon who asks.
3. The daemon finds the application in the policy, together with the answers of this person, and creates sockets for display, message bus and sound.
4. `calypso-run` hands these sockets to the desktop, to its own filter for D-Bus, and to PipeWire.
5. The daemon starts a copy of itself in new namespaces. The copy builds the view of files, changes to the application's account, gives up all rights and becomes the program.
6. Output, signals and exit status pass through `calypso-run`. The application ends with it.

## What an application gets

- An account (UID) for each person who uses it. The owner of its data directory is the record of that number.
- Its own home, `/home/user`, and the programs of the system. No other data, and nothing of other applications.
- Files that the user picks in the dialog or names on the command line, at `/run/open`. The user's own process opens each one, so nothing can be lent that the user cannot reach.
- Wayland through the security context protocol, so it cannot read the screen or the keyboard of others. A desktop without that protocol gets no isolated applications.

## Permissions

The policy of the machine sets the limit, and each person decides within it. Answers are kept where no application can change them.

| Without a question | Ask on first use | Not working yet |
|---|---|---|
| `network.client`, `network.server`, `audio.playback`, `gpu.graphics`, `gpu.compute`, `x11`, `sandbox.inner` | `microphone`, `camera`, `screen.capture` | `location`, `npu` |

Sharing the screen asks every time, because someone has to choose what to share.

## What it does not protect from

- Programs that run without isolation, such as terminals and everything started from them. They have all rights of the user, and can change the answers.
- The user, who can always start the real program directly.
- Mistakes in the kernel that an application can reach. See `audit.md`.
