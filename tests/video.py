import re

# Offers a screen in the way of GNOME, which niri has, too. The desktop of this test does not.
in_session(
    "(mutter --headless --no-x11 --virtual-monitor 640x480 --wayland-display=shared >/tmp/mutter 2>&1) &"
    "systemctl --user start wireplumber; timeout 15 sh -c '"
    "until busctl --user status org.gnome.Mutter.ScreenCast; do sleep 0.2; done >/dev/null 2>&1;"
    "until pw-cli ls Node | grep -q Video/Source; do sleep 0.2; done'; pw-cli ls Node; cat /tmp/mutter"
)
nodes = re.split(r"^\s*id (\d+),", in_session("pw-cli ls Node"), flags=re.MULTILINE)
camera = next(number for number, about in zip(nodes[1::2], nodes[2::2]) if "Video/Source" in about)

with subtest("without the permissions there is neither a camera nor a screen"):
    machine.succeed("test -e /dev/video0; rm -f /tmp/question; echo nobody >/tmp/answer")
    expect(probe("blind camera"), device="no", unasked="no", code="1")
    assert "may not share" in probe(f"blind screen {camera}")["error"]
    machine.fail("test -e /tmp/question")

with subtest("a refused camera stays off"):
    answer({"allow": False})
    expect(probe("refused camera"), device="no", unasked="no", code="1")
    question = json.loads(machine.succeed("cat /tmp/question"))
    assert question["application"] == "refused" and question["permission"] == "camera", question
    machine.succeed("rm /tmp/question")
    expect(probe("refused camera"), unasked="no", code="1")
    machine.fail("test -e /tmp/question")

with subtest("an allowed camera shows pictures, and does not ask again"):
    answer({"allow": True})
    expect(probe("phone camera"), device="no", unasked="no", code="0", picture="yes")
    machine.succeed("rm /tmp/question")
    expect(probe("phone camera"), device="no", unasked="yes", code="0", picture="yes")
    machine.fail("test -e /tmp/question")

with subtest("a screen is shared only once somebody has chosen it"):
    machine.succeed("echo nobody >/tmp/answer")
    assert probe(f"phone screen {camera}")["code"] != "0"
    question = json.loads(machine.succeed("cat /tmp/question"))
    assert question["application"] == "phone" and question["sources"], question

with subtest("a shared screen shows nothing else"):
    answer({"ids": [question["sources"][0]["id"]]})
    expect(probe(f"phone screen {camera}"), code="0", picture="yes", other="no")
