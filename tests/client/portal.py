"""Calls the portal like toolkits do."""

from gi.repository import Gio, GLib

NAME = "org.freedesktop.portal.Desktop"
PATH = "/org/freedesktop/portal/desktop"
# Sessions belong to a connection, which must stay open.
BUS = Gio.bus_get_sync(Gio.BusType.SESSION)


def portal(interface: str) -> Gio.DBusProxy:
    name = f"org.freedesktop.portal.{interface}"
    return Gio.DBusProxy.new_sync(BUS, Gio.DBusProxyFlags.NONE, None, NAME, PATH, name, None)


def ask(interface: str, method: str, *arguments: GLib.Variant) -> tuple[int, dict]:
    """Waits for the response, which comes as a signal of its own."""
    proxy, loop, responses = portal(interface), GLib.MainLoop(), []

    def respond(*signal: object) -> None:
        responses.append(signal[5].unpack())
        loop.quit()

    connection = proxy.get_connection()
    subscription = connection.signal_subscribe(
        NAME, "org.freedesktop.portal.Request", "Response", None, None, Gio.DBusSignalFlags.NONE, respond
    )
    proxy.call_sync(method, GLib.Variant.new_tuple(*arguments), Gio.DBusCallFlags.NONE, -1, None)
    timer = GLib.timeout_add_seconds(20, loop.quit)
    loop.run()
    connection.signal_unsubscribe(subscription)
    if not responses:
        return -1, {}
    GLib.source_remove(timer)
    return responses[0]


def connect(interface: str, *arguments: GLib.Variant) -> int:
    """Returns a connection to PipeWire."""
    _, files = portal(interface).call_with_unix_fd_list_sync(
        "OpenPipeWireRemote", GLib.Variant.new_tuple(*arguments), Gio.DBusCallFlags.NONE, -1, None, None
    )
    return files.get(0)
