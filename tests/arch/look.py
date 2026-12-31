"""Tells what an isolated program sees of Arch. Each line is a name and a value."""

import os
import shutil
import ssl
import subprocess


def reads(path: str) -> str:
    try:
        with open(path, "rb") as file:
            file.read(1)
    except OSError:
        return "no"
    return "yes"


print(f"uid={os.getuid()}")
print(f"root={' '.join(sorted(os.listdir('/')))}")
print(f"etc={' '.join(sorted(os.listdir('/etc')))}")
print(f"menu={' '.join(sorted(os.listdir('/usr/share/applications')))}")
for name in ["sh", "grep", "sway", "tree", "firefox", "backdoor", "calypsod"]:
    print(f"program-{name}={'yes' if shutil.which(name) else 'no'}")
print(f"library-hidden={reads('/usr/lib/libgtk-4.so.1')}")
print(f"local={'yes' if os.path.lexists('/usr/local') else 'no'}")
print(f"packages={'yes' if os.path.lexists('/var/lib/pacman') else 'no'}")
print(f"opt={' '.join(sorted(os.path.join(top, name) for top, _, names in os.walk('/opt') for name in names))}")
print(f"user-files={reads('/home/alice/secret')}")
print(f"font={reads('/etc/fonts/fonts.conf')}")
print(f"certificates={ssl.create_default_context().cert_store_stats()['x509_ca']}")
print(f"vulkan={'yes' if os.path.isdir('/usr/share/vulkan/icd.d') else 'no'}")
try:
    with open("/usr/new", "w"):
        print("write=yes")
except OSError:
    print("write=no")
print(f"status={subprocess.run(['sh', '-c', 'exit 3'], check=False).returncode}")
print("end=yes")
