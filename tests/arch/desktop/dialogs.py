# From here on, the real dialogs ask, and somebody presses keys.
def dialog_open(_last: bool = False) -> bool:
    return any(window["app_id"] == "desktop-dialog" for window in tree())


def ask(command: str, picture: str, keys: str) -> dict[str, str]:
    """Starts a program, presses keys in the dialog that appears, and returns what the program tells."""
    machine.succeed("rm -f /tmp/told")
    in_session(f"({command}) >/tmp/told 2>&1 & true")
    retry(dialog_open, 20)
    # The dialog ignores answers at first, so that nobody gives one by accident.
    machine.sleep(1)
    machine.screenshot(picture)
    in_session(f"wtype {keys}")
    machine.wait_until_succeeds("grep -qx end=yes /tmp/told", timeout=20)
    retry(lambda _last: not dialog_open(), 10)
    return dict(line.split("=", 1) for line in machine.succeed("cat /tmp/told").splitlines() if "=" in line)


with subtest("without a program for dialogs, every question counts as refused"):
    machine.succeed("rm /usr/local/bin/quickadapt-dialog")
    expect(probe("asker record"), native="no", pulse="no")
    expect(probe("chooser open"), content="", path="None")

with subtest("the package with the dialogs needs only packages of Arch"):
    machine.succeed("pacman -U --noconfirm /mnt/dialogs/*.pkg.tar.zst")

with subtest("a closed dialog allows nothing"):
    expect(ask("asker record", "microphone", "-k Escape"), native="no", pulse="no")

with subtest("whoever allows the microphone in the dialog is heard"):
    expect(ask("asker record", "microphone-again", "-k Right -k Return"), native="yes", pulse="yes")
    expect(probe("asker record"), native="yes", pulse="yes")
    assert not dialog_open()

with subtest("a file picked in the dialog is lent"):
    expect(ask("chooser open", "files", "p -k Return"), code="0", content="picked")

with subtest("a link opens in the application that is chosen in the dialog"):
    machine.succeed("rm -f /tmp/opened")
    expect(ask("chooser link 4", "link", "-k Return"), code="0")
    machine.wait_until_succeeds("grep -x https://example.org/probe /tmp/opened", timeout=10)

with subtest("a link never starts a browser without isolation"):
    # Firefox is now the only one, and its package has an entry of its own that would do so.
    machine.succeed("rm /usr/local/share/applications/browser.desktop")
    expect(ask("chooser link 4", "link-firefox", "-k Return"), code="0")
    machine.wait_until_succeeds(f"ls -d {GROUPS}/app-firefox-*", timeout=20)
    machine.fail("pgrep -u alice -f '^/usr/lib/firefox/firefox'")
