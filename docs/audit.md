# Audit of the isolation

From the audit of the operating system that Calypso comes from, made on 2026-12-29. It was a reading of the code, not an attempt to break it. Where it says init, the daemon now does that work. Paths under `packages/` and `internal/vm` are in the compnix repository.

## Verdict

The application sandbox is the strongest part of the project, and structurally closer to Android than to Flatpak. Its weak side is the kernel attack surface it leaves open, and the fact that nothing has attacked it yet.

## What is done well

- **Isolation is the default.** Every package with a menu entry is isolated, a link to the starter replaces its programs, and the image is refused if something would bypass that.
- **Each application has its own UID per person.** Ordinary file permissions back up the namespaces, and even the user cannot read application data without sudo.
- **File lending cannot grant more than the user has.** The user's own process opens the file, and init remounts it with an ID mapping (`internal/mounts/lend.go`). No FUSE is involved.
- **Callers are identified by the kernel.** `internal/peer` uses the socket's credentials plus a pidfd, so a process ID cannot be reused to impersonate.
- **Permissions come from the configuration.** An application cannot declare its own, and a gained permission shows in the diff.
- **It fails closed.** If a Landlock or seccomp step fails, the application does not start.
- **The mediators are written in Go.** A parsing mistake leads to a panic or a logic error, not to memory corruption.
- **`sandbox.inner` is restricted.** Landlock leaves a browser only the namespaces and capabilities it needs to isolate web pages.

## Gaps, most important first

1. **Solved: the system call filter was a short denylist, the same for every application.** It is an allowlist now (see `design.md`), and `ioctl` is filtered only for requests about network cards.
   - `internal/confine/syscalls_amd64.go` denies about 40 calls, so anything a new kernel adds is allowed.
   - It already shows drift: `open_tree` and `mount_setattr` are denied, but the newer `open_tree_attr` is not.
   - `ioctl` is unfiltered.
   - Recommendation: an allowlist for applications, varied by permission. This is the largest single improvement.

2. **Solved: socket families were not restricted, apart from Multipath TCP.** A list allows local sockets, TCP and UDP (see `design.md`).
   - The laptop kernel enables `CRYPTO_USER_API`, packet sockets and Bluetooth (`packages/kernel/framework-13-amd-ai-300.config`).
   - The design doc says the kernel's crypto interface for programs should stay out, yet every application can open those sockets on the laptop.
   - Applications with `network.client` will probably reach Bluetooth sockets once BlueZ lands. This is unconfirmed.
   - Recommendation: allow only local and internet sockets unless a permission says otherwise.

3. **`network.client` shares the machine's network.** Solved for servers on the machine itself and for what `/proc/net` and netlink show; the local network remains.
   - The application reaches every service on localhost and the whole local network. The design doc lists this as known.
   - Recommendation: a firewall rule that drops loopback traffic from application UIDs closes most of it cheaply.

4. **The mediators are untested against hostile input.** Solved: each has a fuzz target, see `design.md`.
   - The VM tests confirm the intended denials: other users' files, mounting, new namespaces and network.
   - No fuzz test covers the D-Bus filter, the PipeWire connection, the Wayland context or the application protocol.
   - The D-Bus filter runs as the user, so a logic error there is an escape to the full account.
   - The application socket in PID 1 is open to everyone.

5. **Most real risk sits outside the sandbox.**
   - Terminals, Nautilus and everything started from a shell run with the user's full rights and can change that user's permission answers.
   - For a developer, that includes build scripts and package installers.
   - The isolated development workspaces listed under "Later" would address more of the actual exposure than further hardening of applications.

6. **`gpu.graphics` exposes the graphics driver.**
   - Both browsers get it, and it is one of the largest kernel surfaces.
   - This is unavoidable for a daily machine until the microVM option exists.

## Smaller points

- Solved: all of `/sys` was visible read-only, which helps fingerprinting and exploit preparation.
- No process namespace was found for applications (`Spec.Namespaces` in `internal/confine/spec.go`), although the Chromium section of the design doc says each start has its own process numbers.
- No kernel settings such as `kptr_restrict` were found being set at boot.
- The `sandbox.inner` protection rests on new Landlock rules whose semantics could not be confirmed. It deserves its own escape test.

