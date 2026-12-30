TOP = {"bin", "dev", "etc", "home", "lib", "lib64", "proc", "root", "run", "sbin", "sys", "tmp", "usr", "var"}

with subtest("the desktop itself sees what is hidden from applications"):
    outside = probe("/usr/bin/python /home/alice/look.py")
    expect(outside, program_sway="yes", program_tree="yes", library_hidden="yes", local="yes", packages="yes")
    expect(outside, user_files="yes", program_calypsod="yes")
    assert "firefox.desktop" in outside["menu"].split(), outside["menu"]

with subtest("an application sees only packages that it needs"):
    first = probe("python /home/alice/look.py")
    assert FIRST_ID <= int(first["uid"]) <= LAST_ID, first["uid"]
    expect(first, program_sh="yes", program_grep="yes", status="3")
    expect(first, program_sway="no", program_tree="no", program_firefox="no", program_calypsod="no")
    expect(first, program_backdoor="no", library_hidden="no", local="no", packages="no")
    expect(first, user_files="no", write="no", certificates="0")
    assert "firefox.desktop" not in first["menu"].split(), first["menu"]
    assert ".cache" not in first["menu"], first["menu"]
    assert set(first["root"].split()) <= TOP, first["root"]

with subtest("tools and permissions add packages"):
    second = probe("python-online /home/alice/look.py")
    expect(second, program_tree="yes", program_sway="no", library_hidden="no", local="no")
    assert int(second["certificates"]) > 50, second

with subtest("without knowing the packages, nothing starts"):
    assert "the package not-installed is not installed" in in_session("tree")
    description = machine.succeed("ls -d /var/lib/pacman/local/tree-*/desc").strip()
    machine.succeed(f"mv {description} /tmp/desc")
    assert "read which packages are installed" in in_session("python /home/alice/look.py")
    machine.succeed(f"mv /tmp/desc {description}")

with subtest("what is installed later is hidden from the next start"):
    machine.succeed("pacman -R --noconfirm tree && test ! -e /usr/local/bin/tree")
    assert "the package tree is not installed" in in_session("python-online /home/alice/look.py")
    expect(probe("python /home/alice/look.py"), end="yes")

with subtest("applications with windows work from the menu"):
    for program, name in {"org.gnome.Calculator": "Calculator", "firefox": "Firefox"}.items():
        machine.succeed(f"su - alice -c 'swaymsg exec gtk-launch {program}'")

        def shown(_last: bool, name: str = name) -> bool:
            return any(name in (window["name"] or "") for window in tree())

        retry(shown, 60)
    machine.fail("pgrep -u alice -f '^(/usr/lib/firefox/firefox|gnome-calculator|/usr/bin/gnome-calculator)'")
    machine.screenshot("windows")
