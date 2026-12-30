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
