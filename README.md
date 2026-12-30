# Calypso

Calypso isolates desktop applications on Linux, in the way that phones do. Each application gets an account of its own, sees only its own data, and reaches the network, camera, microphone, screen or your files only as far as you allow.

It works on applications that your distribution has installed. There is no package format of its own.

**Status:** under construction, and not ready for daily use. On NixOS, simple graphical applications and Firefox run isolated. They can ask for files, open links, play sound, and use the microphone, camera and screen once you allow it.

- [docs/design.md](docs/design.md): how it works, and what is decided
- [docs/firefox.md](docs/firefox.md): Firefox on NixOS
- [docs/claude-code.md](docs/claude-code.md): Claude Code on NixOS
- [docs/plan.md](docs/plan.md): what comes next
- [docs/audit.md](docs/audit.md): known gaps

## Development

```
nix develop
go test -race ./...
golangci-lint run
nix build .#checks.x86_64-linux.{application,arch,firefox,sound,update,video}   # in virtual machines
```

## License

[MIT](LICENSE)
