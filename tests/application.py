for port in [8080, 8090]:
    machine.wait_for_open_port(port)
machine.wait_for_open_port(8080, "10.99.0.2")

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
    expect(first, connect="no", own_address="no", declared_port="no", elsewhere="no")
    expect(first, listen="yes", graphics="no", argument="no")
    assert "srv" not in first["root"].split(), first["root"]
    assert "calypso.sock" not in first["run"].split(), first["run"]

with subtest("an application learns little about the machine"):
    installed = machine.succeed("ls /nix/store").split()
    seen = first["store"].split()
    assert any("coreutils" in name for name in seen), seen
    assert len(seen) < len(installed) / 2, f"{len(seen)} of {len(installed)}"
    for secret in ["-sway-", "-calypso-0", "-nixos-system-", "-unit-", "-mesa-", "-etc-alsa"]:
        assert any(secret in name for name in installed), f"{secret} tests nothing"
        assert not any(secret in name for name in seen), f"{secret} is in {seen}"
    basic = {"fonts", "group", "hosts", "localtime", "machine-id", "nsswitch.conf", "passwd", "zoneinfo"}
    assert set(first["etc"].split()) == basic, first["etc"]
    host, number = first["machine"].split()
    assert host == "localhost" and number != machine.succeed("cat /etc/machine-id").strip(), first["machine"]
    expect(first, zone="/etc/zoneinfo/America/Denver", zone_data="yes", fonts="yes", shell="yes", names="yes")
    expect(first, drivers="no", certificates="no")

with subtest("an application learns little about the kernel and the devices"):
    facts = {"cpuinfo", "filesystems", "loadavg", "meminfo", "mounts", "net", "self", "stat", "sys", "thread-self"}
    facts |= {"uptime", "version"}
    assert set(first["proc"].split()) <= facts and "meminfo" in first["proc"], first["proc"]
    assert first["sys"].strip() == "", first["sys"]
    expect(first, tools="yes", icons="yes", app_icons="no")
    expect(first, cpus="yes", processes="yes", kernel_setting="yes", boot="no", write_proc="no")
    machine.succeed("test -s /proc/cmdline && test -e /sys/class/net/eth1/address")

with subtest("the log names a refused system call"):
    assert ("unshare", 272) in refused_calls(), refused_calls()

with subtest("isolated applications reach only our portal"):
    expect(first, portal="yes", documents="no", real_name="no")
    program = machine.succeed(f"readlink /proc/{first['portal-process']}/exe")
    assert "calypso-portal" in program, program

with subtest("a strange call does not end the portal"):
    assert "too many values" in first["crowded"], first["crowded"]
    assert first["portal-after"] == first["portal-process"], first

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
    expect(permitted, elsewhere="yes", listen="yes", graphics="yes", drivers="yes", names="yes", certificates="yes")
    assert "/sys/dev/char/226:128" in permitted["sys"] and "/vendor" in permitted["sys"], permitted["sys"]
    assert "card" not in permitted["sys"] and "net" not in permitted["sys"], permitted["sys"]
    assert {"resolv.conf", "ssl"} <= set(permitted["etc"].split()), permitted["etc"]
    assert not {"nixos", "static", "subuid", "alsa"} & set(permitted["etc"].split()), permitted["etc"]

with subtest("an application reaches only those servers on the machine that are declared"):
    in_session("bash -c 'exec 3<>/dev/tcp/127.0.0.1/8080 4<>/dev/tcp/10.99.0.1/8080'")
    assert machine.succeed("cat /tmp/ended").strip() == "0"
    expect(permitted, connect="no", own_address="no", declared_port="yes")

with subtest("an application with a network does not see that of others"):
    hidden = {"connections": "no", "connections_of_child": "no", "connections_of_inner": "no", "network_files": "0"}
    expect(permitted, interfaces="0", **hidden)
    aware = probe("probe-interfaces")
    expect(aware, inner="yes", **hidden)
    assert int(aware["interfaces"]) >= 3, aware["interfaces"]
    in_session("cat /proc/net/tcp /proc/net/arp /proc/net/dev && ls /proc/net/stat")
    assert machine.succeed("cat /tmp/ended").strip() == "0"

with subtest("the rules survive when others remove theirs"):
    machine.succeed("nft flush ruleset && nft list table inet calypso")
    machine.fail("nft delete table inet calypso")
    expect(probe("probe-permitted"), connect="no", own_address="no", declared_port="yes")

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

with subtest("only files in the configuration can be read, and never changed"):
    in_session(
        "mkdir ~/notes ~/.settings && echo old >~/notes/old && echo shared >~/.settings/shared"
        " && git config --global user.name alice"
    )
    expect(probe("reader"), name="", note="", add="no", beside="no")
    refused = {"configure": "no", "write": "no", "add": "no", "rights": "no"}
    expect(probe("reader-permitted"), name="alice", note="old", beside="yes", **refused)
    # Not even if the user names one on the command line, for which others may change it.
    named = probe("reader-permitted ~/notes/old")
    expect(named, argument="old", write_argument="no", **refused)
    expect(probe("reader ~/notes/old"), argument="old", write_argument="yes")
    assert machine.succeed("cat /home/alice/notes/old && ls /home/alice/notes") == "changed\nold\n"
    assert machine.succeed("cat /home/alice/.gitconfig").split() == ["[user]", "name", "=", "alice"]
    machine.succeed("rm /home/alice/.gitconfig")

with subtest("without the permission, the current folder stays outside"):
    commit = "git -c user.name=alice -c user.email=alice@example.org commit -qm"
    in_session(
        "mkdir ~/project ~/plain ~/linked ~/tree && echo own >~/neighbor && echo hello | tee ~/project/note ~/plain/note"
        f" && cd ~/project && git init -q && git add note && {commit} first"
        " && ln -s ../project/.git ~/linked/.git && git worktree add -q ~/tree/work"
        " && ln -s project ~/shortcut"
    )
    assert machine.succeed("cat /tmp/ended").strip() == "0"
    denied = probe("cd ~/project && agent note")
    expect(denied, where="/home/user", note="", argument="hello", project="no", neighbor="no")

with subtest("with the permission, an application has the folder at its real path, and nothing beside it"):
    agent = probe("cd ~/shortcut && agent-permitted note")
    expect(agent, where="/home/alice/project", note="hello", argument="hello", project="yes", beside="project")
    expect(agent, neighbor="no", write_beside="no", write="yes", run="yes")
    assert machine.succeed("stat -c %U /home/alice/project/new && cat /home/alice/project/new") == "alice\nchanged\n"
    expect(probe("cd ~/plain && agent-permitted ~/neighbor"), project="no", note="hello", argument="own")

with subtest("Git can be read, but not changed"):
    protected = {"configure": "no", "hook": "no", "lead_elsewhere": "no", "replace": "no", "overwrite": "no"}
    expect(agent, status="?? new", commit="no", **protected)
    expect(probe("cd ~/tree/work && agent-permitted"), commit="no", **protected)
    machine.succeed("grep -q /home/alice/project /home/alice/tree/work/.git")

with subtest("with another permission, an application commits"):
    expect(probe("cd ~/project && agent-git commit"), commit="yes")
    authors = in_session("cd ~/project && git log --format=%an")
    assert authors.split() == ["agent", "alice"], authors

with subtest("folders with more than work are refused"):
    for folder, reason in {
        "~": "everything that you have",
        "/": "everything that you have",
        "~/.config": "settings and secrets",
        "~/project/.git": "belongs to Git",
        "/etc/calypso": "belongs to the system",
        "/srv/others": "not a folder of yours",
        "~/linked": "cannot be used",
    }.items():
        output = in_session(f"mkdir -p ~/.config && cd {folder} && agent-permitted")
        assert reason in output and "where=" not in output, f"{folder}: {output}"
        assert machine.succeed("cat /tmp/ended").strip() == "126"
        assert "where=/home/user" in in_session(f"cd {folder} && agent"), folder

with subtest("without the permission, there is no proxy"):
    machine.wait_for_open_port(8080, "198.51.100.2")
    alone = probe("fetcher listed.example asked.example")
    expect(alone, proxy="", listed_example="000 000", asked_example="000 000", direct="no", own="yes")

with subtest("the proxy leads to listed hosts, and to nothing else without a question"):
    machine.succeed("rm -f /tmp/question")
    listed = probe("fetcher-hosts listed.example a.below.example itself.example 127.0.0.1 10.99.0.2")
    expect(listed, proxy="http://127.0.0.1:3128", listed_example="200 200", a_below_example="200 200")
    expect(listed, itself_example="403 403", direct="no", own="yes", resolves="no")
    assert listed["127-0-0-1"] == "403 403" and listed["10-99-0-2"] == "403 403", listed
    machine.fail("test -e /tmp/question")

with subtest("other hosts need an answer, which lasts as long as the user wants"):
    answer({"answer": "no"})
    expect(probe("fetcher-hosts asked.example"), asked_example="403 403")
    question = json.loads(machine.succeed("cat /tmp/question"))
    assert question == {"kind": "host", "application": "fetcher-hosts", "icon": "", "host": "asked.example:8080"}, (
        question
    )
    answer({"answer": "now"})
    expect(probe("fetcher-hosts asked.example"), asked_example="200 200")
    answer({"answer": "always"})
    expect(probe("fetcher-hosts asked.example"), asked_example="200 200")
    machine.succeed("test -e /tmp/question")
    answer({"answer": "no"})
    expect(probe("fetcher-hosts asked.example other.example"), asked_example="200 200", other_example="403 403")

with subtest("an answer does not open the local network"):
    answer({"answer": "now"})
    expect(probe("fetcher-hosts sneaky.example"), sneaky_example="403 403")
    machine.succeed("grep sneaky.example /tmp/question")

with subtest("without tools, an application has only its own programs"):
    develop = "SECRET=secret nix --extra-experimental-features nix-command develop --offline -f /etc/devshell.nix -c"
    in_session(f"{develop} sh -c 'hello && nix-store --version && test $GREETING$SECRET = hellosecret'")
    assert machine.succeed("cat /tmp/ended").strip() == "0"
    nothing = {
        "configured": "no",
        "project": "no",
        "greeting": "",
        "secret": "",
        "env": "no",
        "nix": "no",
        "build": "no",
    }
    expect(probe(f"{develop} worker"), **nothing)

with subtest("an application has the tools of the configuration"):
    expect(probe(f"{develop} worker-tools"), **{**nothing, "configured": "yes", "env": "yes"})

with subtest("with the permission, an application has the tools of the development shell, but cannot use Nix"):
    develops = probe(f"{develop} worker-develops")
    expect(develops, **{**nothing, "project": "yes", "greeting": "hello", "env": "yes", "nix": "yes"})
    expect(develops, user="user", home="/home/user", temporary="")
    for secret in ["-sway-", "-nixos-system-", "-unit-"]:
        assert secret not in develops["store"], develops["store"]
    expect(probe("SECRET=secret worker-develops"), **{**nothing, "env": "yes"})

with subtest("a wrong development shell stops the start"):
    in_session("mkdir -p ~/store && ln -sf /etc/shadow ~/store/shadow && nix-store --add ~/store/shadow >~/store/link")
    link = machine.succeed("cat /home/alice/store/link").strip()
    machine.succeed(f"test -L {link}")
    for root in ["/etc/shadow", link, "/run/current-system"]:
        output = in_session(f"NIX_GCROOT={root} worker-develops")
        assert "nix develop" in output and "end=yes" not in output and "root:" not in output, output
        assert machine.succeed("cat /tmp/ended").strip() == "126"

with subtest("an application without the permission has neither a terminal nor input"):
    plain = probe("TERM=xterm typist console")
    expect(plain, streams="", controlling="no", described="no", typed="", terminals="ptmx")
    expect(plain, shell_status="0", shell_restored="True")
    assert probe("echo secret | console read; echo end=yes")["read"] == ""

with subtest("with the permission, it has a terminal of its own"):
    console = probe("TERM=xterm typist console-permitted")
    expect(console, streams="012", controlling="yes", own="yes", described="yes")
    expect(console, name="/dev/pts/0", terminals="0 ptmx", size="30 100", typed="hello")

with subtest("keys, size and stopping work as in any terminal"):
    expect(console, shell_cooked="True", continued="yes", resized="40 120", interrupted="yes")
    expect(console, shell_status="3", shell_restored="True")

with subtest("with the permission, it reads from other programs"):
    piped = probe("echo hello | console-permitted read; echo status=$?; echo end=yes")
    expect(piped, read="hello", streams="", status="4")
    paged = probe("TERM=xterm typist sh -c 'console-permitted read </dev/tty | cat; echo end=yes'")
    expect(paged, read="", streams="")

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

print("refused calls:", refused_calls())
print(machine.succeed("journalctl -b -u calypsod --no-pager"))
