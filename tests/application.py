machine.wait_for_unit("web.service")

with subtest("the desktop itself reaches what is hidden from applications"):
    in_session(
        "cat /home/alice/secret /srv/secret && nix --extra-experimental-features nix-command store info --store daemon"
    )
    assert machine.succeed("cat /tmp/ended").strip() == "0"

with subtest("an application without permissions reaches only its own data"):
    first = probe("probe")
    assert FIRST_ID <= int(first["uid"]) <= LAST_ID, first["uid"]
    expect(first, home="/home/user", nix="store .[!.]*", data="", save="yes")
    expect(first, user_files="no", machine_files="no", build="no")
    expect(first, write_etc="no", write_store="no", namespaces="no")
    expect(first, environment="no", others="no")
    expect(first, connect="no", listen="yes", graphics="no", argument="no")
    assert "srv" not in first["root"].split(), first["root"]
    assert "calypso.sock" not in first["run"].split(), first["run"]

with subtest("isolated applications reach only our portal"):
    expect(first, portal="yes", documents="no", real_name="no")
    program = machine.succeed(f"readlink /proc/{first['portal-process']}/exe")
    assert "calypso-portal" in program, program

with subtest("the file picker lends what the user picks, and nothing else"):
    answer({"pick": ["/home/alice/picked"]})
    opened = probe("chooser open")
    expect(opened, owner="yes", code="0", content="picked")
    assert opened["path"].startswith("/run/open/"), opened
    assert json.loads(machine.succeed("cat /tmp/question"))["application"] == "chooser"
    machine.succeed("echo nobody >/tmp/answer")
    expect(probe("chooser open"), content="", path="None")

with subtest("a new file belongs to the user"):
    answer({"save": "new.txt"})
    expect(probe("chooser save"), code="0")
    assert machine.succeed("stat -c %U /home/alice/new.txt && cat /home/alice/new.txt") == "alice\nwritten"

with subtest("links open outside, after a question to applications without network"):
    answer({"id": "browser.desktop"})
    expect(probe("chooser link"), code="0")
    machine.wait_until_succeeds("grep -x https://example.org/probe /tmp/opened")
    question = json.loads(machine.succeed("cat /tmp/question"))
    assert question["target"] == "https://example.org/probe", question

with subtest("other programs still have the portal of the desktop"):
    bus = "busctl --user call org.freedesktop.DBus / org.freedesktop.DBus"
    name = "org.freedesktop.portal.Desktop"
    process = in_session(f"{bus} StartServiceByName su {name} 0 && {bus} GetConnectionUnixProcessID s {name}").split()[
        -1
    ]
    assert "xdg-desktop-portal" in machine.succeed(f"readlink /proc/{process}/exe")

with subtest("data stays, and belongs to one application"):
    second = probe("probe")
    assert second["uid"] == first["uid"] and second["data"], second
    permitted = probe("probe-permitted")
    assert permitted["uid"] != first["uid"] and not permitted["data"], permitted

with subtest("permissions add the network and the graphics card"):
    expect(permitted, connect="yes", listen="yes", graphics="yes")

with subtest("an application reaches only those sockets of the user that are declared"):
    machine.succeed("test -S /run/user/1000/hub/declared.sock && test -S /run/user/1000/hub/other.sock")
    expect(first, socket="no", other_socket="no")
    expect(permitted, socket="yes", other_socket="no")

with subtest("an application reaches only those folders of the user that are declared"):
    expect(first, folder="no")
    expect(permitted, folder="yes", user_files="no")
    assert machine.succeed("stat -c %U /home/alice/shared/new && ls /home/alice/shared") == "alice\nnew\nold\n"

with subtest("a file on the command line is lent"):
    expect(probe("probe /home/alice/given"), argument="yes", user_files="no")

with subtest("only the user of a session starts applications, and only their own"):
    status, output = machine.execute("su - alice -c probe 2>&1")
    assert status == 126 and "session" in output, output
    starter = machine.succeed("readlink /run/current-system/sw/bin/probe").strip()
    machine.succeed("readlink -f /run/current-system/sw/bin/probe | grep calypso-run")
    machine.fail("test -e /run/current-system/sw/bin/probe-bob")
    output = in_session(f"bash -c 'exec -a probe-bob $(readlink -f {starter})'")
    assert "alice has no application probe-bob" in output, output

with subtest("a graphical application runs isolated"):
    machine.succeed("su - alice -c 'swaymsg exec gnome-calculator'")
    machine.wait_until_succeeds("su - alice -c 'swaymsg -r -t get_tree' | grep org.gnome.Calculator")
    window = next(w for w in tree() if w["app_id"] == "org.gnome.Calculator")
    assert window["sandbox_app_id"] == "calculator", window
    uids = machine.succeed(f"cd /proc && stat -c %u $(cat {GROUPS}/app-calculator-*/cgroup.procs)").split()
    assert uids and all(FIRST_ID <= int(uid) <= LAST_ID for uid in uids), uids
    machine.sleep(2)
    machine.screenshot("calculator")

with subtest("nothing is left when it ends"):
    machine.succeed("""su - alice -c 'swaymsg "[app_id=org.gnome.Calculator] kill"'""")
    machine.wait_until_fails(f"ls -d {GROUPS}/app-*")
    machine.succeed("systemctl is-active calypsod.service")

with subtest("a damaged policy starts nothing"):
    machine.succeed("rm /etc/calypso/policy.json && echo '{' >/etc/calypso/policy.json")
    assert "uid=" not in in_session("probe")

print(machine.succeed("journalctl -b -u calypsod --no-pager"))
