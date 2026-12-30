with subtest("a mistake in the configuration changes nothing"):
    before = machine.succeed("find /usr/local /etc/calypso/policy.json | sort; cat /etc/calypso/policy.json")
    machine.succeed("echo '{ \"packages\": [] }' >/etc/calypso/applications/wrong.json")
    assert "wrong.json" in machine.fail("calypso-setup 2>&1")
    machine.succeed("rm /etc/calypso/applications/wrong.json")
    assert before == machine.succeed("find /usr/local /etc/calypso/policy.json | sort; cat /etc/calypso/policy.json")

with subtest("without a configuration, everything is as before"):
    assert in_session("type -P python").strip() == "/usr/local/bin/python"
    machine.succeed("mv /etc/calypso/applications /tmp/ && calypso-setup")
    assert in_session("type -P python").strip() == "/usr/bin/python"
    machine.succeed("test -e /usr/local/bin/backdoor")
    machine.fail("find /usr/local -lname '*calypso*' | grep .")
    machine.fail("grep -r calypso-setup /usr/local")
    machine.succeed("mv /tmp/applications /etc/calypso/ && calypso-setup")
