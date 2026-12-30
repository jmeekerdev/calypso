PACKAGE = "/tmp/python-online-1-1-any.pkg.tar.gz"
# The sample never answers, so there is nothing to wait for.
START = "busctl --user --timeout=1 call org.freedesktop.DBus /org/freedesktop/DBus org.freedesktop.DBus StartServiceByName su"


def waiting(kind: str) -> list[int]:
    """Returns the users as which the sample package runs, or nothing if it has not started after two seconds."""
    pattern = shlex.quote(f"^/usr/bin/python-online .*wait.py ?{kind}$")
    pids = machine.execute(f"for i in {{1..20}}; do pgrep -f {pattern} && break; sleep 0.1; done")[1].split()
    users = [int(machine.succeed(f"stat -c %u /proc/{pid}")) for pid in pids]
    machine.execute(f"pkill -f {pattern}")
    return users


def new_login() -> None:
    """Brings changes of services to the message bus and to systemd, as the next login does."""
    in_session(
        "systemctl --user daemon-reload; busctl --user call org.freedesktop.DBus / org.freedesktop.DBus ReloadConfig"
    )


def isolated(users: list[int]) -> bool:
    return bool(users) and all(FIRST_ID <= user <= LAST_ID for user in users)


ALICE = int(machine.succeed("id -u alice"))

with subtest("the tool tells what is missing"):
    said = machine.succeed("cat /tmp/setup")
    assert "python-online is left out, because the package python-online is not installed" in said, said
    assert "tree cannot start, because the package not-installed is not installed" in said, said
    assert "gnome-calculator-search-provider" in said, said

with subtest("without isolation, a package can start in many ways"):
    machine.succeed("mv /usr/share/libalpm/hooks/calypso-setup.hook /tmp/")
    machine.succeed(f"pacman -U --noconfirm {PACKAGE}")
    new_login()
    in_session(f"{START} org.example.Python 0")
    assert waiting("unit") == [ALICE]
    in_session(f"{START} org.example.Hidden 0")
    assert waiting("hidden") == [ALICE]
    in_session("gtk-launch python-online")
    assert waiting("") == [ALICE]
    machine.succeed("pacman -R --noconfirm python-online && mv /tmp/calypso-setup.hook /usr/share/libalpm/hooks/")

with subtest("pacman isolates a package as soon as it is installed"):
    said = machine.succeed(f"pacman -U --noconfirm {PACKAGE} 2>&1")
    assert "Isolating applications" in said and "/etc/xdg/autostart/python-online.desktop" in said, said
    new_login()
    in_session(f"{START} org.example.Python 0")
    assert isolated(waiting("bus"))
    in_session(f"{START} org.example.Hidden 0")
    assert waiting("hidden") == []
    assert "python-online" in in_session("systemctl --user start python-online.service")
    assert waiting("unit") == []
    in_session("gtk-launch python-online")
    assert isolated(waiting(""))
