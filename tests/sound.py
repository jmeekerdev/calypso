in_session(
    "systemctl --user start wireplumber; timeout 10 sh -c 'until wpctl status | grep -q speaker; do sleep 0.2; done'; wpctl status"
)

with subtest("the desktop itself plays, records and hears others"):
    in_session("pw-cli ls Node; wpctl status; journalctl --user -b -u wireplumber --no-pager")
    in_session("timeout 3 parecord --raw --device=microphone >/tmp/recorded; timeout 3 pw-metadata -n calypso")
    assert int(machine.succeed("stat -c %s /tmp/recorded")) > 0

with subtest("without permissions there is no sound"):
    expect(probe("silent play"), native="no", pulse="no", alsa="no")
    expect(probe("silent record"), native="no", pulse="no")

with subtest("audio.playback plays"):
    in_session("(timeout 12 parecord --raw --device=speaker.monitor >/tmp/heard) & true")
    expect(probe("player play"), native="yes", pulse="yes", alsa="yes")
    assert int(machine.succeed("tr -d '\\0' </tmp/heard | wc -c")) > 0

with subtest("audio.playback does not record"):
    expect(probe("player record"), native="no", pulse="no")

with subtest("nobody listens to other programs, or sees questions"):
    for name in ["player", "recorder"]:
        spied = probe(f"{name} spy")
        expect(spied, speaker="no", monitor="no", questions="no")

with subtest("a closed question allows nothing, and comes again the next time"):
    machine.succeed("rm -f /tmp/question; echo nobody >/tmp/answer")
    expect(probe("recorder record"), native="no", pulse="no")
    question = json.loads(machine.succeed("cat /tmp/question"))
    assert question["application"] == "recorder" and question["permission"] == "microphone", question

with subtest("who may record does so at once, and is not asked again"):
    answer({"allow": True})
    expect(probe("recorder record"), native="yes", pulse="yes")
    machine.succeed("rm /tmp/question")
    expect(probe("recorder record"), native="yes", pulse="yes")
    machine.fail("test -e /tmp/question")

with subtest("a refusal lasts, and counts for one application"):
    answer({"allow": False})
    expect(probe("refused record"), native="no", pulse="no")
    machine.succeed("rm /tmp/question")
    expect(probe("refused record"), native="no", pulse="no")
    machine.fail("test -e /tmp/question")

print("refused calls:", refused_calls())
