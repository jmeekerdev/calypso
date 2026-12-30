"""Uses the portal like toolkits do, and tells what comes back. Each line is a name and a value."""

import subprocess
import sys
from pathlib import Path

from gi.repository import Gio, GLib

NAME = "org.freedesktop.portal.Desktop"
PATH = "/org/freedesktop/portal/desktop"
LINK = "https://example.org/probe"


def portal(interface: str) -> Gio.DBusProxy:
    name = f"org.freedesktop.portal.{interface}"
    return Gio.DBusProxy.new_for_bus_sync(Gio.BusType.SESSION, Gio.DBusProxyFlags.NONE, None, NAME, PATH, name, None)


def ask(interface: str, method: str, *arguments: GLib.Variant) -> tuple[int, dict]:
    """Waits for the response, which comes as a signal of its own."""
    proxy, loop, responses = portal(interface), GLib.MainLoop(), []

    def respond(*signal: object) -> None:
        responses.append(signal[5].unpack())
        loop.quit()

    proxy.get_connection().signal_subscribe(
        NAME, "org.freedesktop.portal.Request", "Response", None, None, Gio.DBusSignalFlags.NONE, respond
    )
    proxy.call_sync(method, GLib.Variant.new_tuple(*arguments), Gio.DBusCallFlags.NONE, -1, None)
    GLib.timeout_add_seconds(20, loop.quit)
    loop.run()
    return responses[0] if responses else (-1, {})


def choose(method: str, options: dict[str, GLib.Variant]) -> tuple[int, Path | None]:
    text = GLib.Variant("s", "")
    code, results = ask("FileChooser", method, text, text, GLib.Variant("a{sv}", options))
    links = results.get("uris", [])
    return code, Path(GLib.filename_from_uri(links[0])[0]) if links else None


def main(action: str) -> None:
    print(f"owner={'yes' if portal('Settings').get_name_owner() else 'no'}")
    match action:
        case "open":
            code, path = choose("OpenFile", {})
            print(f"code={code}\npath={path}\ncontent={path.read_text() if path else ''}")
        case "save":
            code, path = choose("SaveFile", {"current_name": GLib.Variant("s", "new.txt")})
            print(f"code={code}\npath={path}")
            if path:
                path.write_text("written")
        case "link":
            print(f"code={subprocess.run(['xdg-open', LINK], check=False).returncode}")
    print("end=yes")


main(sys.argv[1])
