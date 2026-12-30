"""Looks at cameras and shared screens, and tells what comes back. Each line is a name and a value."""

import subprocess
import sys
from pathlib import Path

from gi.repository import GLib
from portal import ask, connect

NOTHING = GLib.Variant("a{sv}", {})
# niri has pictures only in the memory of the graphics card. These are plain rows of pixels, or whatever the driver prefers.
GRAPHICS = "XR24,AR24,XR24:0x00ffffffffffffff,AR24:0x00ffffffffffffff"
KINDS = {"screen": 1, "window": 2}


def sees(connection: int, *target: str) -> str:
    """Tells whether a picture arrives. Without a target, the session manager chooses."""
    source = ["pipewiresrc", f"fd={connection}", "num-buffers=1", *target]
    kinds = f"video/x-raw;video/x-raw(memory:DMABuf),format=DMA_DRM,drm-format={{{GRAPHICS}}}"
    command = ["timeout", "5", "gst-launch-1.0", "-q", *source, "!", kinds, "!", "fakesink"]
    return "yes" if subprocess.run(command, pass_fds=[connection], check=False).returncode == 0 else "no"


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


def watch(kind: str, other: str) -> None:
    token = GLib.Variant("a{sv}", {"session_handle_token": GLib.Variant("s", "viewer")})
    _, results = ask("ScreenCast", "CreateSession", token)
    session = GLib.Variant("o", results["session_handle"])
    ask(
        "ScreenCast",
        "SelectSources",
        session,
        GLib.Variant("a{sv}", {"types": GLib.Variant("u", KINDS[kind])}),
    )
    code, results = ask("ScreenCast", "Start", session, GLib.Variant("s", ""), NOTHING)
    print(f"code={code}")
    if code == 0:
        node = results["streams"][0][0]
        print(f"picture={sees(connect('ScreenCast', session, NOTHING), f'path={node}')}")
        print(f"other={sees(connect('ScreenCast', session, NOTHING), f'path={other}')}")


try:
    look() if sys.argv[1] == "camera" else watch(*sys.argv[1:])
except GLib.Error as error:
    print(f"error={error.message}")
print("end=yes")
