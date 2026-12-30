# Calypso

Isolates desktop applications on any Linux distribution. Read `docs/design.md` and `docs/plan.md` first, and keep them current.

## Commands

Run these inside `nix develop`, because Go is not installed on the machine:

- `go test -race ./...`
- `golangci-lint run` (cyclomatic complexity up to 12, US spelling)
- `nix build .#checks.x86_64-linux.application -L`, and the same with `arch`, `arch-desktop`, `firefox`, `sound`, `update` and `video` (VM tests, about half a minute each, and they can run side by side; Nix sees new files only after `git add`)
- `go test ./internal/busfilter -run '^$' -fuzz '^FuzzConversations$' -fuzztime 1m` (after changes to code that reads what others send; `grep -r 'func Fuzz' internal` lists all targets)
- `CGO_ENABLED=0 go build -o bin/ ./cmd/...`

## Rules

- The user makes the decisions. Ask about those listed as open in `docs/plan.md` instead of settling them silently.
- Low maintenance decides between designs. No patched programs, kernels or packages of our own.
- Go standard library only.
- Deny by default: an application gets only what is absolutely necessary, configured, or chosen by the user when asked.
- Fail closed: if a step of the isolation fails, the application does not start.
- Every permission needs a test that shows what happens without it.
- Tests that need root, a desktop or a changed system run in a NixOS VM test, never on the user's machine. Test scripts are files of their own, which the .nix files import. Stop leftover test machines.
- Never change `/etc/nixos` or switch the system. Give the user the commands.
- Comments of one or two lines, in plain words.

## Origin

The code was extracted on 2026-12-29 from `~/devel/compnix`, commit `b0c5be7`, an operating system that is no longer developed. It still has the rest of the original: the launcher, VM tests, probes and the design. Treat it as read-only reference. `docs/plan.md` says which files matter.
