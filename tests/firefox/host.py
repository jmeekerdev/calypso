"""Passes messages of the extension on to a socket of the user, one in each line."""

import os
import socket
import struct
import sys

with socket.socket(socket.AF_UNIX) as hub:
    hub.connect(os.environ["XDG_RUNTIME_DIR"] + "/hub/browser.sock")
    while header := sys.stdin.buffer.read(4):
        hub.sendall(sys.stdin.buffer.read(struct.unpack("=I", header)[0]) + b"\n")
