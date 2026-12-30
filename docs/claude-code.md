# Claude Code on NixOS

```nix
programs.calypso.applications.claude = {
  # Another name, so that the usual one stays for work that needs Nix.
  package = pkgs.runCommand "claude-isolated" { meta.mainProgram = "claude-isolated"; } ''
    mkdir -p $out/bin
    ln -s ${pkgs.claude-code}/bin/claude $out/bin/claude-isolated
  '';
  permissions = [
    "terminal"
    "folder.current"
    "git.write"
    "tools.develop"
    "network.hosts"
  ];
  hosts = [
    "api.anthropic.com"
    "platform.claude.com"
  ];
  tools = [
    pkgs.bashInteractive
    pkgs.coreutils
    pkgs.curl
    pkgs.diffutils
    pkgs.findutils
    pkgs.gawk
    pkgs.git
    pkgs.gnugrep
    pkgs.gnused
    pkgs.jq
  ];
  readable = [
    ".gitconfig"
    ".claude/CLAUDE.md"
  ];
};
```

Start `claude-isolated` in the folder of a project, or in its `nix develop` shell.

- **`bashInteractive` is necessary.** Without it, Claude Code finds no shell and cannot run any command.
- `git.write` lets it commit. It also lets it change what the user's own Git runs, see `design.md`. Without it, Claude Code can still read the history.
- Without `.gitconfig` in `readable`, Git does not know who commits, and refuses.
- It has no Nix, so it cannot build packages or run VM tests. Its own sandbox for commands does not work either, because it needs namespaces. All of Claude Code is isolated instead.

## Signing in

It has a home of its own, and so a sign-in of its own, which counts for all projects. The usual one in `~/.claude/.credentials.json` stays hidden. At the first start, open the address that it shows in your browser, and paste the code from there.

The hosts above are those that it asks for at the first start. It also asks for others:

| Host | What for |
|---|---|
| `raw.githubusercontent.com` | Release notes |
| `downloads.claude.ai` | Downloads of Claude Code itself |
| `github.com` | Plugins. Anyone can write there, so think before you allow it always. |

It works without them. Claude Code names more hosts in its [documentation](https://code.claude.com/docs/en/network-config).

## Settings

- Files in `readable` are the user's own, and Claude Code cannot change them. An editor often replaces a file instead of writing to it, and then the new one arrives with the next start.
- It has a `settings.json` of its own, which `/config` changes. The usual one can be in `readable` instead, if there is none inside yet, but then Claude Code cannot save settings. Commands in it, such as those of hooks and the status line, run inside: they need their programs in `tools`, and paths like `~/.claude/statusline-command.sh`, because the home inside is `/home/user`. Such scripts must be in `readable` as well.
- If Claude Code already has a file of its own at the same place inside, that one stays, and the log of `calypsod` says so.
- After signing in, it also loads the plugins and connectors of the claude.ai account, and Calypso asks about the host of each of their servers. Two settings keep them out. Type this once in the isolated session, and start it again:

  ```
  ! f=~/.claude/settings.json; jq '. + {syncClaudeAiPlugins: false, disableClaudeAiConnectors: true}' $f >$f.new && mv $f.new $f
  ```
- Do not lend all of `~/.claude` with `folders`. An agent could add a hook there, which the usual Claude Code would run without isolation.

## quickAdapt

Its bar also shows isolated sessions, if the hook reaches the socket made for it:

```nix
sockets = [ "quickadapt/claude.sock" ];
tools = [ config.programs.quickadapt.package ]; # and those above
```

Then type this once in the isolated session, and start it again. It adds the hooks to the settings inside, and leaves the usual ones alone:

```
! quickadapt-claude-hooks quickadaptd
```

If the usual `settings.json` is in `readable` instead, run the same command outside, because its hooks must name `quickadaptd` without a path. Without hooks, the bar shows only a terminal.

Never add `quickadapt/daemon.sock`: it tells the titles of all windows, and takes commands for the browser and the machine.
