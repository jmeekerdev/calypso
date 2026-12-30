REMOVE = "pacman -R --noconfirm calypso-git 2>&1"

with subtest("removing Calypso leaves no link that leads nowhere"):
    assert in_session("type -P python").strip() == "/usr/local/bin/python"
    machine.succeed("su - alice -c 'swaymsg exec gtk-launch org.gnome.Calculator'")
    machine.wait_until_succeeds(f"ls -d {GROUPS}/app-*", timeout=20)
    said = machine.succeed(REMOVE)
    assert "without isolation" in said and "still running" in said, said
    assert in_session("type -P python").strip() == "/usr/bin/python"
    machine.succeed("test -e /usr/local/bin/backdoor")
    machine.fail("find /usr/local -lname '*calypso*' | grep .")
    machine.fail("grep -r calypso-setup /usr/local")
    machine.fail("test -e /etc/calypso/policy.json")
    machine.succeed("test -e /etc/calypso/applications/python.json && ls /var/lib/calypso/data")

with subtest("a running application survives that too"):
    machine.succeed(f"systemctl is-active calypsod && ls -d {GROUPS}/app-*")
    machine.succeed("nft list table inet calypso")
    assert "enabled" not in machine.execute("systemctl is-enabled calypsod")[1]

with subtest("without applications, the daemon ends as well"):
    machine.succeed("systemctl stop calypsod && nft list table inet calypso")
    machine.succeed(f"{UPDATE} && systemctl enable --now calypsod")
    assert in_session("type -P python").strip() == "/usr/local/bin/python"
    said = machine.succeed(REMOVE)
    assert "still running" not in said, said
    machine.fail("systemctl is-active calypsod")
    machine.fail("nft list table inet calypso")
    machine.fail("ls -d /run/calypso*")
