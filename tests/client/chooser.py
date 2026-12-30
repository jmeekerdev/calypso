"""Uses the portal like toolkits do, and tells what comes back. Each line is a name and a value."""

import subprocess
import sys
from pathlib import Path

from gi.repository import GLib
from portal import ask, portal

LINK = "https://example.org/probe"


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
