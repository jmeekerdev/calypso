# The driver ends only machines that it knows, and would wait for this one.
driver.machines_qemu.append(machine)
machine.start()
machine.wait_for_unit("multi-user.target")
machine.succeed("mount -t 9p -o trans=virtio,ro calypso /mnt && bash /mnt/tests/arch/prepare.sh /mnt")
