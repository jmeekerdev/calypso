# The same package again is an update too.
UPDATE = "pacman -U --noconfirm /mnt/package/*.pkg.tar.zst 2>&1"
LEFT = "sudo systemctl restart calypso-update"


def daemon() -> str:
    """Returns the process of the daemon and its program, which is marked as deleted after an update."""
    process = machine.succeed("systemctl show --property MainPID --value calypsod").strip()
    return process + " " + machine.succeed(f"readlink /proc/{process}/exe").strip()


def close_applications() -> None:
    in_session("swaymsg '[app_id=.*] kill'")
    machine.wait_until_fails(f"ls -d {GROUPS}/app-*", timeout=20)


with subtest("a running application survives an update, and pacman says what is left"):
    machine.succeed(f"ls -d {GROUPS}/app-*")
    before = daemon()
    said = machine.succeed(UPDATE)
    assert LEFT in said, said
    assert daemon() == before + " (deleted)", daemon()

with subtest("what is left works once it is closed"):
    close_applications()
    machine.succeed("systemctl restart calypso-update")
    assert daemon().endswith("/usr/bin/calypsod"), daemon()
    expect(probe("python /home/alice/look.py"), end="yes")

with subtest("without applications, an update restarts the daemon and the portal"):
    portal = "systemctl --user --machine=alice@"
    machine.succeed(f"{portal} start calypso-portal")
    before = daemon()
    said = machine.succeed(UPDATE)
    assert LEFT not in said, said
    assert daemon().endswith("/usr/bin/calypsod") and daemon() != before, daemon()
    machine.fail(f"{portal} is-active calypso-portal")
    expect(probe("python /home/alice/look.py"), end="yes")
