"""Stands in for the program that shows dialogs. It keeps the question, and gives the answer that the test has prepared."""

import os
import socket
from pathlib import Path

with socket.socket(socket.AF_UNIX) as connection:
    connection.connect(os.environ["DIALOG_SOCKET"])
    lines = connection.makefile("rw")
    Path("/tmp/question").write_text(lines.readline())
    lines.write(Path("/tmp/answer").read_text().strip() + "\n")
    lines.flush()
    lines.readline()  # Until the window is closed.
