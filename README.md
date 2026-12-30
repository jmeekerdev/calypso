# Calypso

Calypso isolates desktop applications on Linux, in the way that phones do. Each application gets an account of its own, sees only its own data, and reaches the network, camera, microphone, screen or your files only as far as you allow.

It works on applications that your distribution has installed. There is no package format of its own.

**Status:** under construction, and not usable yet. The parts that confine programs, filter the message bus, lend files and answer portals work and are tested. The daemon that ties them together on an ordinary distribution is the next step. NixOS comes first.

- [docs/design.md](docs/design.md): how it works, and what is decided
- [docs/plan.md](docs/plan.md): what comes next
- [docs/audit.md](docs/audit.md): known gaps

## Development

```
nix develop
go test -race ./...
golangci-lint run
```
