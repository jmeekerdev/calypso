# The driver ends only machines that it knows, and would wait for this one.
driver.machines_qemu.append(machine)
machine.start()
machine.wait_for_unit("multi-user.target")
machine.succeed("mount -t 9p -o trans=virtio,ro calypso /mnt && bash /mnt/tests/arch/prepare.sh /mnt")


def new_login() -> None:
    """Brings changes of services to the message bus and to systemd, as the next login does."""
    in_session(
        "systemctl --user daemon-reload; busctl --user call org.freedesktop.DBus / org.freedesktop.DBus ReloadConfig"
    )
