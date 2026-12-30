OLD = machine.succeed("readlink -f /run/current-system").strip()


def daemon() -> str:
    """Returns the process of the daemon and its program."""
    process = machine.succeed("systemctl show --property MainPID --value calypsod").strip()
    return process + " " + machine.succeed(f"readlink /proc/{process}/exe").strip()


def switch(system: str) -> str:
    return machine.succeed(f"{system}/bin/switch-to-configuration test 2>&1")


def start_calculator() -> None:
    machine.succeed("su - alice -c 'swaymsg exec gnome-calculator'")
    machine.wait_until_succeeds("su - alice -c 'swaymsg -r -t get_tree' | grep org.gnome.Calculator", timeout=20)


machine.wait_for_unit("calypso-update.service")
user = "systemctl --user --machine=alice@"

with subtest("a start of the machine restarts nothing"):
    assert machine.succeed("systemctl show --property NRestarts --value calypsod").strip() == "0"
    machine.fail("journalctl -b -u calypsod | grep Stopp")

with subtest("without applications, an update restarts the daemon and the portal"):
    before = daemon()
    machine.succeed(f"{user} start calypso-portal")
    output = switch(f"{OLD}/specialisation/new")
    assert "calypso-new" in daemon() and "calypso-new" not in before, daemon()
    assert "Isolated applications" not in output, output
    machine.fail(f"{user} is-active calypso-portal")

with subtest("a running application survives an update, and the switch says what is left"):
    start_calculator()
    before = daemon()
    output = switch(OLD)
    assert "sudo systemctl restart calypso-update" in output, output
    assert daemon() == before
    assert any(w["app_id"] == "org.gnome.Calculator" for w in tree())

with subtest("what is left works once it is closed"):
    machine.succeed("""su - alice -c 'swaymsg "[app_id=org.gnome.Calculator] kill"'""")
    machine.wait_until_fails(f"ls -d {GROUPS}/app-*", timeout=20)
    machine.succeed("systemctl restart calypso-update")
    assert "calypso-new" not in daemon(), daemon()
    start_calculator()

with subtest("a switch without a new version changes nothing"):
    before = daemon()
    assert "Isolated applications" not in switch(OLD)
    assert daemon() == before
