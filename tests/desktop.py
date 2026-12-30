import json
import re
import shlex

GROUPS = "/sys/fs/cgroup/system.slice/calypsod.service"
FIRST_ID, LAST_ID = 0x78000000, 0x780FFFFF


def in_session(command: str) -> str:
    """Runs a command as a child of the desktop, and returns its output."""
    script = f"{{ {command}; }} >/tmp/output 2>&1; echo $? >/tmp/ended"
    machine.succeed("rm -f /tmp/output /tmp/ended")
    # The desktop would split the command at some characters, so it only gets the name of a file.
    machine.succeed(f"echo {shlex.quote(script)} >/tmp/command")
    machine.succeed("su - alice -c 'swaymsg exec bash /tmp/command'")
    machine.wait_for_file("/tmp/ended", timeout=40)
    output = machine.succeed("cat /tmp/output")
    machine.log(output)
    return output


def probe(command: str) -> dict[str, str]:
    lines = in_session(command).splitlines()
    result = dict(line.split("=", 1) for line in lines if "=" in line)
    assert result.get("end") == "yes", f"{command} did not finish: {lines}"
    return result


def expect(result: dict[str, str], **wanted: str) -> None:
    for key, value in wanted.items():
        name = key.replace("_", "-")
        assert result[name] == value, f"{name} is {result[name]!r}, not {value!r}"


def answer(content: dict) -> None:
    """Prepares what the user will do in the next dialog."""
    machine.succeed(f"rm -f /tmp/question && echo {shlex.quote(json.dumps(content))} >/tmp/answer")


def windows(node: dict) -> list[dict]:
    children = node.get("nodes", []) + node.get("floating_nodes", [])
    own = [node] if node.get("pid") else []
    return own + [window for child in children for window in windows(child)]


def tree() -> list[dict]:
    return windows(json.loads(machine.succeed("su - alice -c 'swaymsg -r -t get_tree'")))


machine.wait_for_unit("calypsod.service")
machine.wait_for_file("/tmp/sway.sock")


def refused_calls():
    """Returns which programs asked the kernel for system calls that are not allowed."""
    lines = machine.succeed("journalctl -b -k -o cat --no-pager").splitlines()
    calls = [dict(re.findall(r'(\w+)="?([^" ]+)', line)) for line in lines if "type=1326" in line]
    return {(call["comm"], int(call["syscall"])) for call in calls}
