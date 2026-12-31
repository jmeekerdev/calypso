OPT_PACKAGES = "/tmp/vendor-program-1-1-any.pkg.tar.gz /tmp/vendor-other-1-1-any.pkg.tar.gz"
PROGRAM = "/opt/vendor/the program"
OTHERS = {"/opt/manual/secret", "/opt/vendor/other/secret"}


def in_opt(command: str) -> set[str]:
    """Returns the files that a program sees in /opt. One of the directories has a space in its name."""
    return set(probe(command)["opt"].replace("the program", "the%program").split())


OWN = {f"{PROGRAM}/{name}".replace(" ", "%") for name in ["look.py", "vendor-program", "wait.py"]}

with subtest("without isolation, a program in /opt sees everything there"):
    machine.succeed("install -D -m 0644 /dev/null /opt/manual/secret")
    machine.succeed(f"pacman -U --noconfirm {OPT_PACKAGES}")
    assert in_opt(f"'{PROGRAM}/vendor-program'") == OWN | OTHERS

with subtest("a program in /opt gets a command, and sees only its own package there"):
    seen = probe("vendor-program")
    assert FIRST_ID <= int(seen["uid"]) <= LAST_ID, seen["uid"]
    expect(seen, program_sway="no", library_hidden="no", local="no", write="no", user_files="no")
    assert in_opt("vendor-program") == OWN

with subtest("other applications have no /opt at all"):
    assert "opt" not in probe("python /home/alice/look.py")["root"].split()

with subtest("its menu entry starts it isolated"):
    in_session("gtk-launch vendor-program")
    waits = f"pgrep -f {shlex.quote(f'^/usr/bin/python3 {PROGRAM}/wait.py$')}"
    pid = machine.wait_until_succeeds(waits, timeout=20).strip()
    assert isolated([int(machine.succeed(f"stat -c %u /proc/{pid}"))])
    machine.succeed(f"kill {pid}")
