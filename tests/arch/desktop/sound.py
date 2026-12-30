with subtest("audio.playback also works for programs that know only ALSA"):
    in_session("(timeout 6 parecord --raw --device=speaker.monitor >/tmp/heard) & true")
    expect(probe("old play"), alsa="yes")
    assert int(machine.succeed("tr -d '\\0' </tmp/heard | wc -c")) > 0
