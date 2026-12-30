def browse(address: str, output: str) -> None:
    """Opens a page as other programs do, by starting the browser once more."""
    machine.succeed(f"su - alice -c 'swaymsg exec \"firefox-esr {address} >/tmp/{output} 2>&1\"'")


def shown(title: str) -> dict:
    """Returns the window with a page."""
    try:
        machine.wait_until_succeeds(f"su - alice -c 'swaymsg -r -t get_tree' | grep '{title}'", timeout=25)
    finally:
        machine.screenshot(title.split()[0])
    return next(w for w in tree() if title in (w["name"] or ""))


def runs_once() -> None:
    machine.wait_until_succeeds(f"[ $(ls -d {GROUPS}/app-* | wc -l) = 1 ]", timeout=10)


machine.wait_for_unit("web.service")
wait_for_camera()

with subtest("a page is shown"):
    browse("http://127.0.0.1:8080/first.html", "first")
    assert shown("first page")["sandbox_app_id"] == "firefox"

with subtest("pages are isolated from the browser as well"):
    namespaces = machine.succeed(f"cd /proc && readlink $(sed 's|$|/ns/user|' {GROUPS}/app-firefox-*/cgroup.procs)")
    assert len(set(namespaces.split())) > 1, namespaces

with subtest("the extension reaches the socket of the user"):
    machine.wait_until_succeeds("grep 'first page' /tmp/heard", timeout=20)

with subtest("a link from another program opens in the browser that runs"):
    browse("http://127.0.0.1:8080/second.html", "second")
    shown("second page")
    runs_once()

with subtest("so does a file"):
    browse("/home/alice/local.html", "local")
    shown("local page")
    runs_once()
    machine.fail("grep -r local.html /var/lib/calypso/permissions")

with subtest("the browser trusts those authorities that the machine trusts"):
    machine.wait_for_open_port(8443)
    browse("https://127.0.0.1:8443/secure.html", "secure")
    shown("secure page")

with subtest("the camera asks, and then shows pictures"):
    answer({"allow": True})
    browse("http://127.0.0.1:8080/camera.html", "camera")
    title = shown("camera ")["name"]
    assert "320x240" in title, title
    question = json.loads(machine.succeed("cat /tmp/question"))
    assert question["application"] == "Firefox ESR" and question["permission"] == "camera", question

with subtest("a page shows a notification under the name of the browser"):
    in_session("systemd-run --user --collect mako")
    machine.wait_until_succeeds("pgrep mako", timeout=10)
    browse("http://127.0.0.1:8080/notification.html", "notification")
    shown("notification shown")
    listed = in_session("makoctl list")
    assert "Hello from a page" in listed and "Firefox ESR" in listed, listed
    in_session("makoctl invoke")
    shown("notification clicked")
    in_session("makoctl dismiss --all")

with subtest("video calls find the addresses of the machine"):
    browse("http://127.0.0.1:8080/call.html", "call")
    title = shown("call ")["name"]
    assert "192.168.1.1" in title, title

with subtest("a download goes to the folder that Firefox has, after it has asked"):
    answer({"save": "report.txt"})
    browse("http://127.0.0.1:8080/download.html", "download")
    machine.wait_until_succeeds("cmp /home/alice/Downloads/report.txt /etc/report.txt", timeout=12)
    question = json.loads(machine.succeed("cat /tmp/question"))
    assert question["folder"] == "/home/alice/Downloads", question
    assert (
        machine.succeed("stat -c %U /home/alice/Downloads/report.txt && ls /home/alice/Downloads")
        == "alice\nreport.txt\n"
    )

with subtest("a profile from before moves in"):
    machine.succeed("""su - alice -c 'swaymsg "[app_id=firefox.*] kill"'""")
    machine.wait_until_fails(f"ls -d {GROUPS}/app-*", timeout=20)
    machine.succeed("su - alice -c 'mkdir -p .config && cp -rL /etc/before .config/mozilla && bash /etc/import.sh'")
    browse("", "old")
    shown("old page")
    machine.succeed("test -e /home/alice/.config/mozilla/firefox/old/user.js")

with subtest("the browser notices when the network is gone and back"):
    browse("http://127.0.0.1:8080/online.html", "online")
    shown("network at first")
    machine.succeed("ip link set eth0 down && ip link set eth1 down")
    shown("network gone")
    machine.succeed("ip link set eth0 up && ip link set eth1 up")
    shown("network back")

print("refused calls:", refused_calls())
