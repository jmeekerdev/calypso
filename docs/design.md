# Design

## Decided

- **Name:** Calypso, from the Greek for "to conceal". She kept Odysseus on an island that he could not leave without permission.
- **What it isolates:** applications that the distribution has installed. There is no format or repository of our own.
- **First system:** NixOS, with niri and quickAdapt. The second one is Arch, which has only been tried in a virtual machine.
- **Language:** Go, with the standard library only.
- **UIDs:** applications get 2013265920 to 2014314495. This is above what systemd reserves for containers and NixOS for subordinate IDs, and below what systemd reserves for foreign images.
- **Portal:** ours is `local.calypso.Portal` on the message bus. The filter leads isolated applications there from the public name, and everything else keeps the portal of the desktop.
- **Dialogs:** they belong to quickAdapt, whose look they have. Calypso starts whatever program `programs.calypso.dialog` names, and talks to it in lines of JSON.
- **Microphone:** our rules for WirePlumber put the question into metadata of PipeWire with the name `calypso`, which isolated applications cannot see. `calypso-run` watches it for its application, and lets the portal ask. The permission store of the desktop has no part in it.
- **Sockets of the user:** the configuration can name sockets in `XDG_RUNTIME_DIR` for an application. `calypso-run` passes on what is said there, but no open files. This is how extensions of a browser reach programs outside, instead of a portal that starts helpers without isolation.
- **Kernel:** Linux 7.4 or newer, without a fallback for older ones.
- **Deny by default:** an application gets nothing unless it cannot run without it, the configuration allows it, or its user does when asked. Whatever every application gets needs a reason written down here.
- **Maintenance comes first:** no patched programs and no kernel of our own.

## The parts

| Part | Runs as | Does |
|---|---|---|
| `calypsod` | root, under systemd | starts applications, keeps data and answers, lends files |
| `calypso-run` | the user, once per application | stands in place of the real program, connects it with desktop, message bus and sound, and is its proxy |
| `calypso-portal` | the user, in the background | answers portals: files, links, notifications, camera, microphone, screen |
| rules for WirePlumber | with the sound server | show each application only the sound and video that it may use |
| dialogs | the user, one at a time | ask questions and pick files. Another program shows them, such as `quickadapt-dialog` |
| `calypso-wrap` | while the distribution builds packages | replaces a package with one whose programs, menu entries and D-Bus services lead to `calypso-run` |

`internal/` has a package for each task:

- `confine`: namespaces, the view of files, Landlock, system call filter, capabilities
- `applications`: the daemon's server. `application` is its protocol and client.
- `mounts`: mounting and lending files, without FUSE
- `peer`: who is at the other end of a socket, told by the kernel
- `busfilter`, `dbus`: the filter for the message bus
- `wayland`, `pipewire`: connections that are marked as isolated
- `portal`, `menu`, `picker`, `dialog`: portals and their questions
- `sockets`: connections of applications to sockets outside
- `proxy`, `hosts`: the way to allowed hosts, and how their names are compared
- `terminal`: terminals of applications, and their connection with that of the user
- `policy`: applications and permissions
- `accounts`: the users of the machine, and whose session a process belongs to
- `process`: starting applications in control groups of their own
- `wrap`: replacing packages
- `devshell`: what the shell of `nix develop` offers
- `pacman`: which files belong to packages that an application does not need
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
- Its own home, `/home/user`, and what the next section lists.
- Files that the user picks in the dialog or names on the command line, at `/run/open`. Files on the command line are also lent to copies that already run, because many programs only pass them on. The user's own process opens each one, so nothing can be lent that the user cannot reach.
- Those sockets of the user that the configuration names, at `/run/sockets`. Its runtime directory only has links to them, because the application could prepare that directory to lead root elsewhere.
- Names on the message bus: those of its menu entries and services, and those in `busNames`.
- Those folders in the user's home that the configuration names, which it can read and change. They are lent like picked files. Files that it saves there are not lent once more, because it could not replace them then.
- Those files and folders in the user's home that `readable` names, which it can read but never change, not even if the user picks one of them in a dialog. It finds them at the same place in its own home. If it already has something there, that stays, and the log says so. `readable` and `folders` cannot overlap.
- One portal, ours. That of the desktop would take it for a program without isolation, and open files and links for it unasked.
- Wayland through the security context protocol, so it cannot read the screen or the keyboard of others. A desktop without that protocol gets no isolated applications.

## What every application gets

Without a permission, the configuration or a question. Everything else is hidden, and so is whatever a new version of the system or the kernel adds.

| What | Why |
|---|---|
| On NixOS, its package with all that this refers to in `/nix/store`, and `/bin/sh` | Nothing starts without them. The rest of the store shows what is installed and how the machine is set up, including nearly all of `/etc`. |
| On Arch, its packages with all that they depend on in `/usr` and `/opt`, and the group `base` | The same. Packages do not say what they need of `base`, which every machine has. See below. |
| `/etc`: `fonts`, `localtime`, `zoneinfo`, `ld.so.cache` | Text, local time and finding libraries. |
| `/etc`: `passwd`, `group`, `machine-id`, and without a network `hosts` and `nsswitch.conf`, all made for it | Programs expect them. They name only the application's own account, and the ID is not that of the machine. |
| Icons, sounds, file types and languages of the system | The look. Icons of other applications are left out. |
| `/proc`: its own processes, processor, memory, load, version, and a few settings | Runtimes and libraries read them. |
| `/sys/devices/system/cpu` | Programs choose their number of threads by it. |
| `/dev`: `null`, `zero`, `full`, `random`, `urandom`, `tty`, terminals and memory of its own | They give access to nothing. |
| Language, look and desktop from the environment | The same as with icons. Other variables may hold secrets. |
| A window, through the security context of Wayland | That is what applications are for. |
| Our portal: file dialog, files and links to open | The user decides each time. |
| Our portal: light or dark, whether it may use the network | Toolkits ask for them, and they tell nothing else. |
| About 270 of the kernel's 380 system calls | Listed by name in `confine`. See below. |
| Local and internet sockets, the latter only for TCP and UDP | Its connections to display, sound and message bus, and between its own processes. Without a network permission, the internet ones reach only itself. |
| Notifications, up to 50 | The user's decision: they carry the real name of the application, and cannot do anything. |

Permissions add to that:

- `network.client` and `network.server`: name servers, `hosts`, certificates and the like in `/etc`.
- `network.hosts`: certificates in `/etc`, and a proxy that leads to allowed hosts only. See below.
- `network.interfaces`: addresses of the network cards and changes of the network, from the kernel (netlink and `ioctl`). See below.
- `audio.playback` and `microphone`: the settings for ALSA.
- `gpu.graphics` and `gpu.compute`: the drivers, and seven files in `/sys` by which they recognize the card. Without the permission, there is no OpenGL at all, not even one that draws with the processor.
- `links.open`: web links open without a question.
- `terminal`: input, and a terminal of its own. See below.
- `folder.current` and `git.write`: the folder in which it is started. See below.
- `tools.develop`: the tools of the development shell in which it is started. See below.

Files in `/etc` are shown one by one. If a program replaces `resolv.conf` instead of writing to it, running applications keep the old name servers. The one on NixOS writes to it.

## System calls

A list names the calls that applications may use, and to them the kernel does not have any others. Whatever a new kernel adds is therefore refused, and programs do without it as they do on older kernels. `sandbox.inner` adds two calls, `unshare` and `chroot`.

- The list began as Docker's. Left out are calls for servers, debuggers and old programs, such as `io_uring`, `ptrace`, the older kind of asynchronous files, and message queues.
- The kernel logs what it refuses. If an application fails, `journalctl -k -g type=1326` shows its name (`comm`) and the number of the call (`syscall`). Not every line is a problem: Node.js asks for `io_uring`, and Firefox for disk quotas, and both do without.
- `ioctl` is allowed with any argument, except for requests about network cards, which need `network.interfaces`. What it can do depends on the devices, and applications see only harmless ones, and the graphics card with `gpu.*`.
- **Why not eBPF:** seccomp accepts only the older kind of BPF. The security hooks for eBPF check operations instead of calls, must be enabled when the machine starts, and need a compiler and a loader. A seccomp filter needs nothing that stays loaded, and no program can remove it.

The same filter has a list of sockets, by family, type and protocol. The kernel answers for all others as if it lacked them:

- Kinds that programs rarely need, but whose code in the kernel has often had holes: raw packets, Bluetooth, virtual machines, and the kernel's cryptography.
- Internet protocols other than TCP and UDP, such as SCTP and Multipath TCP. Landlock does not check them, so they would get around the network permissions. `ping` does not work either.
- All of netlink but addresses and routes, and that only with `network.interfaces`. The rest includes the firewall, the connections of others, and events of devices.

## Servers on the same machine

With `network.client`, applications reach other machines, but not the servers on this one, which often trust whoever connects. Exceptions are the TCP ports in `localPorts`, and name servers at port 53.

- The daemon puts a table into nftables that refuses such connections from the UIDs of applications, at every address of the machine. `nft list table inet calypso` shows it. Without it, the daemon does not start.
- The table belongs to the daemon, so nothing else can change it, not even `nft flush ruleset`. If the daemon crashes, the table stays until the next one replaces it.
- Applications do not reach each other in this way either, or themselves, except at ports in `localPorts`. Other programs do reach an application with `network.server`.
- `localPorts` counts from the next start of the application, also for its copies that already run.
- **Still reachable:** the local network, and with it containers and virtual machines that have addresses of their own. What a server announces to the whole local network can also be heard.
- **Why not a network namespace:** it would also hide network cards and connections of others, but it needs forwarding, name servers and the same rules as well, and applications would no longer notice another network.
- **Why not `IPAddressDeny=` of systemd:** it knows only fixed addresses, so servers stay reachable at the address in the local network. It would also keep applications without a network from talking to themselves.

## What applications see of the network

- **Connections of others:** hidden from all applications, with all else in `/proc/net`. The kernel shows these files anew for each process, so nothing can be put over them. Instead, all applications are in the group 2014314496, and the daemon gives the machine's files to this group and takes its rights away. Everyone else can read them as before.
- The daemon repeats this at each start of an application. If a kernel module adds a file later, applications that already run can read it.
- Applications cannot leave the group, not even in a user namespace of their own.
- **Network cards:** only with `network.interfaces`. Browsers need it for video calls (WebRTC), and to notice at once that the network has changed. Without it, Firefox still opens pages.
- `network.interfaces` also tells the hardware addresses of the cards and of devices nearby, because the kernel does not separate them from the rest.
- **Still visible:** the machine's own address of each connection. An IPv6 address can contain the hardware address, unless the system makes private ones.

## Allowed hosts

With the permission `network.hosts`, a program reaches only hosts that the configuration names in `hosts`, and others once the user agrees. It cannot be combined with `network.client` or `network.server`.

- **How:** the program has a network of its own, with nothing in it but a socket at `127.0.0.1:3128`. `calypso-run` listens there from outside, as an HTTP proxy. The usual variables, such as `https_proxy`, lead programs to it. Those that ignore them have no network.
- **Names:** `example.org` stands for port 443, `example.org:22` for another one, and `*.example.org` for everything below. Connections without encryption use port 80, and so need `example.org:80`.
- **The question** has three answers. "Until it ends" and "Don't allow" count until the program ends, and so does closing the window as a no. "Always" is remembered for this application, in whatever folder it is started. Questions come one after the other.
- **The local network** is reachable only for hosts in the configuration. If the user allows another name and it leads there, the connection is refused, because the question cannot show where a name leads. Networks that the machine is directly connected to count as local, and so do those of containers.
- **The machine itself** is never reachable in this way, not even if the configuration names it. The proxy has the rights of the user, so the firewall rule does not apply to it. It checks the address itself, at the moment when it connects.
- **Nothing is looked up before a host is allowed**, because the name alone could carry something to a stranger's name server.
- With encryption, the proxy sees only the name of the host, and does not look inside.
- **Still possible:** an allowed host gets whatever the program sends. Sites where anyone can write, such as `github.com`, can receive secrets of the project. Large providers also serve many names at the same address, and the proxy cannot tell which one is asked for inside an encrypted connection.
- There is no command yet to take back "Always". The answers are in `/var/lib/calypso/permissions`, which only root can change.

## Programs in a terminal

Without the permission `terminal`, a program that is started in a terminal can only write there, and its input is empty. With it:

- The program gets a terminal of its own, which it creates inside its isolation. `calypso-run` holds the other end, and copies keys and output between it and the user's terminal. The program never has the user's terminal open, so it cannot type commands into the shell.
- Keys like Ctrl+C belong to the terminal of the program. A new size of the window is passed on.
- If the main process stops itself, as many full-screen programs do with Ctrl+Z, the shell gets its terminal back, and `fg` continues the program. Programs that leave Ctrl+Z to the kernel do not stop, because no shell inside could continue them.
- If the output goes elsewhere, such as to a pager, there is no terminal, and the keys are left to the other program. Input from a file or another program is always passed on.
- **Still possible:** whatever a program writes reaches the user's terminal, also without the permission. Terminals obey some of it, such as changing the title or the clipboard, and may answer requests, for example to read the clipboard. The settings of the terminal decide about that.

## The current folder

With the permission `folder.current`, a program gets the folder in which it is started, with everything in it, for that start only. It starts there. Without the permission, it starts in its own home and does not see the folder.

- **The path is the real one**, unlike that of picked files, so that build folders and messages are right on both sides. The program learns the user's name from it, but sees nothing beside the folder.
- **Refused:** the home and what contains it, hidden folders directly in the home such as `~/.ssh` and `~/.config`, folders of the system, those at the top such as `/tmp`, those of other users, and anything in `.git`. The program does not start then.
- **`.git` is read-only.** Hooks and configuration alone would not be enough, although they are what names programs for the user's own Git to run: a new file `.git/commondir` leads to another configuration, and an entry in the index makes `git status` look into a second repository with its own. Both were tried. The same holds if `.git` is a file, as in a worktree, and a link is refused.
- With `git.write` the program can commit, and so also make the user's own Git run something without isolation. Only trusted programs should have it.
- **Still possible without `git.write`:** a program can create a repository where there was none, also in a subfolder, and replace the `.git` files of submodules. Git obeys the configuration there as soon as the user runs it in that place, or for submodules already in the project itself. If a program is started in a subfolder of a repository, it does not see the repository, and Git does not work there.
- A folder in `folders` that contains the project is lent as a whole, with a writable `.git`.

## Tools

A program sees only its own package in `/nix/store`. An agent also needs a compiler, tests and the like:

- **`tools`** in the configuration lists packages whose programs it finds.
- **`tools.develop`** adds everything that belongs to the `nix develop` shell in which the program is started, for that start only. Its programs come before those of `tools`. Without such a shell, nothing is added.
- With either of them, `/usr/bin/env` works, with which many scripts begin.

How the shell is found: `nix develop` names a file in the store in `NIX_GCROOT`, which describes the shell and refers to all that it needs. `calypso-run` passes on only this path. The daemon accepts no path outside the store and no link, and asks `nix-store` for the rest, which runs as the user.

- **Variables** come from that file, and not from the user's environment, where secrets may be. So what a `shellHook` or `.envrc` sets does not arrive, and neither do changes made by hand in the shell. Those that the isolation sets itself, such as `HOME`, stay as they are.
- **Nix cannot be used inside**, even if it is among the tools, because its daemon is out of reach. It would build and start things outside the isolation. If an agent changes `flake.nix`, the user has to start the shell again, and should look at the change first: `nix develop` runs what is written there without isolation.
- `nix-shell` and direnv do not set `NIX_GCROOT`, so their tools are not found.
- If the shell cannot be read, the program does not start.

## Hostile input

Everything that reads what an application says can be attacked through it. These parts matter most: the filter for the message bus and the portal run with all rights of the user, and the daemon with those of root.

- **Fuzz targets** exist for names of hosts, messages and streams of the bus, the filter (raw messages and whole conversations), all methods of the portal, requests to the daemon, and the answers of PipeWire and the desktop. `go test` runs their samples each time, and `-fuzz` searches for new ones. The tests for the filter have their own list of what may pass, so a new method has to be added in both places.
- **The filter refuses what it cannot read**, instead of leaving it to the bus. It redirects signals to our portal like calls, because those for the public name would reach the portal of the desktop.
- **A message has at most about a million values.** Nested structures take no space in a message, so 1 MiB of them became more than 150 MiB in memory. The limit leaves room for a picture of 1 MiB in a notification.
- **A strange message or a crash concerns only its sender.** The portal answers values that it refuses with an error and stays on the bus. It logs crashes and goes on, like the daemon.
- **The daemon stays when it cannot accept a connection**, for example without free files, because its end would be that of all applications. Each account can have 400 connections.

An application can still use up memory and processor time itself. Nothing limits that so far.

## On NixOS

```nix
programs.calypso = {
  enable = true;
  applications.calculator = {
    package = pkgs.gnome-calculator;
    permissions = [ "gpu.graphics" ];
  };
};
```

- The module writes `/etc/calypso/policy.json`. The daemon reads it at each start of an application, so changes need no restart.
- An update restarts the daemon only if no application is running, because that would end them all. Otherwise the switch says so, and `sudo systemctl restart calypso-update` does it later. Until then, a policy with new options starts nothing.
- The message bus starts `calypso-portal` as a user service with the first call. Without a program for dialogs, every question counts as refused.
- An empty file `flatpak-info` in the runtime directory leads `xdg-open` to the portal, on every distribution.
- With PipeWire, the module adds the rules to WirePlumber, and refuses to build without that. They take effect once WirePlumber starts again, such as with the next login.
- D-Bus services that start something outside `bin` are left out, because they would not be isolated. A menu entry like that stops the build. A program elsewhere in the package counts as the one in `bin` with the same name.
- The build also stops if the package is in `environment.systemPackages` as well, or if the kernel is older than 7.4. A second copy in a user's own packages goes unnoticed.
- X11 needs parts of a later step, and only Firefox has tried `sandbox.inner`. Files and links need no permission, because the user decides each time. With `links.open`, web links open at once.

## On Arch

All programs share `/usr` there. The policy names the packages of an application, and the daemon asks the database of pacman at each start which others they depend on.

- **How others are hidden:** an overlay lies over `/usr`, with a mark for each file of another package that makes it look removed. Nothing is copied, and a start takes less than a fifth of a second in the VM.
- **In `/opt`**, it is the other way around: only directories that belong to the needed packages alone are shown, and from directories that they share with others only their own files. What belongs to no package stays hidden, because people put anything there. Applications without packages there have no `/opt` at all.
- **If the database cannot be read**, or a package is not installed, the application does not start.
- **Drivers** of graphics cards come with `gpu.*`, because no package depends on the one that fits the card.
- **Still visible:** files in `/usr` that belong to no package, such as caches. `/usr/local` and lists of all menu entries are hidden. The dependencies are generous: Firefox alone has 255 packages with about 900 programs, all of which stay inside the isolation.
- **ALSA:** `pipewire-alsa` comes with `audio.playback` and `microphone`, because programs that know only ALSA do not depend on it, and would be silent.
- **Optional dependencies are hidden**, unless the policy names them.
- **While packages change**, a running application keeps the files that it has used, and sees new ones otherwise, also those of new packages. It should be started again after an update, as without isolation.

**The configuration** is one file for each application, such as `/etc/calypso/applications/firefox.json`:

```json
{ "package": "firefox", "permissions": ["network.client", "sandbox.inner"], "folders": ["Downloads"] }
```

The options are those of the NixOS module. `package` and `tools` are names of packages, and `tools.develop` does not work. `sudo calypso-setup` brings changes into effect, and pacman runs it after every change of packages, so an application can be configured before it is installed.

- **It never changes files of pacman.** Starters, menu entries and D-Bus services go to `/usr/local`, where the desktop looks first. Its files are recognized by their first line or target. Files of others stay, and it reports them, because the application may then run without isolation.
- **Programs in `/opt`** are found through the links in `/usr/bin`, also if they have another name there. One that only a menu entry or a D-Bus service starts gets a command of its own in `/usr/local/bin`, unless another program has that name already.
- **What it cannot lead to the starter starts nothing anymore:** D-Bus services with another program, menu entries with other commands, and all user services of systemd in the package. It says so once.
- **Entries in `/etc/xdg/autostart`** have no place that comes first for everyone. It only warns about them each time.
- **A mistake in any file changes nothing.** Everything stays as it was before.
- **If another program than WirePlumber manages sound**, applications with sound do not start, because nothing would keep them from recording.
- **With `users`**, everyone else cannot start the application at all, because `/usr/local` is the same for all.
- **Only files of the package itself are replaced.** Another package with a menu entry for `/usr/bin/firefox` would start it without isolation.

New D-Bus and systemd services take effect with the next login.

**The package** is `calypso-git`, and `docs/arch.md` says how to install it.

- **An update** restarts the daemon only if no application is running, as on NixOS. Otherwise pacman says what is left to do.
- **Removing it** first runs `calypso-setup remove`, which takes back everything in `/usr/local` and the policy, because the links would lead nowhere. Applications then start without isolation. The configuration, the data and the answers stay.
- **Applications that are running** survive the removal, and so do the daemon and its firewall rule until the machine restarts. Otherwise both end at once.

`docs/plan.md` has what is still missing.

## Permissions

The policy of the machine sets the limit, and each person decides within it. Answers are kept where no application can change them.

| Without a question | Ask on first use | Not working yet |
|---|---|---|
| `network.client`, `network.server`, `network.hosts` for hosts in the configuration, `network.interfaces`, `audio.playback`, `gpu.graphics`, `gpu.compute`, `x11`, `sandbox.inner`, `links.open`, `terminal`, `folder.current`, `git.write` | `microphone`, `camera`, `screen.capture`, `network.hosts` for all others | `location`, `npu` |

Sharing the screen asks every time, because someone has to choose what to share.

## What it does not protect from

- Programs that run without isolation, such as terminals and everything started from them. They have all rights of the user, and can change the answers.
- The user, who can always start the real program directly.
- Whoever listens at a socket that the configuration names. They take the application for the user.
- Mistakes in the kernel that an application can reach. See `audit.md`.
