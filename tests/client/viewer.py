"""Looks at cameras and shared screens, and tells what comes back. Each line is a name and a value."""

import subprocess
import sys
import tempfile
from pathlib import Path

from gi.repository import GLib
from portal import ask, connect

NOTHING = GLib.Variant("a{sv}", {})


def sees(connection: int, *target: str) -> str:
    """Tells whether a picture arrives. Without a target, the session manager chooses."""
    with tempfile.NamedTemporaryFile() as picture:
        source = ["pipewiresrc", f"fd={connection}", "num-buffers=1", *target]
        command = [
            "timeout",
            "5",
            "gst-launch-1.0",
            "-q",
            *source,
            "!",
            "video/x-raw",
            "!",
            "filesink",
            f"location={picture.name}",
        ]
        subprocess.run(command, pass_fds=[connection], check=False)
        return "yes" if Path(picture.name).stat().st_size else "no"


def look() -> None:
    print(f"device={'yes' if Path('/dev/video0').exists() else 'no'}")
    try:
        connect("Camera", NOTHING)
        print("unasked=yes")
    except GLib.Error:
        print("unasked=no")
    code, _ = ask("Camera", "AccessCamera", NOTHING)
    print(f"code={code}")
    if code == 0:
        print(f"picture={sees(connect('Camera', NOTHING))}")


def watch(other: str) -> None:
    token = GLib.Variant("a{sv}", {"session_handle_token": GLib.Variant("s", "viewer")})
    _, results = ask("ScreenCast", "CreateSession", token)
    session = GLib.Variant("o", results["session_handle"])
    ask("ScreenCast", "SelectSources", session, NOTHING)
    code, results = ask("ScreenCast", "Start", session, GLib.Variant("s", ""), NOTHING)
    print(f"code={code}")
    if code == 0:
        node = results["streams"][0][0]
        print(f"picture={sees(connect('ScreenCast', session, NOTHING), f'path={node}')}")
        print(f"other={sees(connect('ScreenCast', session, NOTHING), f'path={other}')}")


try:
    look() if sys.argv[1] == "camera" else watch(sys.argv[2])
except GLib.Error as error:
    print(f"error={error.message}")
print("end=yes")
