"""Plays a person at a terminal, whose shell starts the program on the command line. Prints what the person sees."""

import fcntl
import os
import pty
import signal
import struct
import sys
import termios


def resize(terminal: int, rows: int, columns: int) -> None:
    fcntl.ioctl(terminal, termios.TIOCSWINSZ, struct.pack("HHHH", rows, columns, 0, 0))


def cooked() -> bool:
    return bool(termios.tcgetattr(0)[3] & termios.ICANON)


def shell(command: list[str]) -> None:
    """Starts the program like a shell does, and continues it once when it stops."""
    signal.signal(signal.SIGTTOU, signal.SIG_IGN)
    sys.stdin.readline()  # The size is set by then.
    child = os.fork()
    if child == 0:
        os.setpgid(0, 0)
        os.tcsetpgrp(0, os.getpid())
        for number in [signal.SIGTTOU, signal.SIGTSTP]:  # They may have been ignored before.
            signal.signal(number, signal.SIG_DFL)
        os.execvp(command[0], command)
    while True:
        _, status = os.waitpid(child, os.WUNTRACED)
        os.tcsetpgrp(0, os.getpid())
        if not os.WIFSTOPPED(status):
            break
        print(f"shell-cooked={cooked()}", flush=True)
        os.tcsetpgrp(0, child)
        os.killpg(child, signal.SIGCONT)
    print(f"shell-status={os.waitstatus_to_exitcode(status)}")
    print(f"shell-restored={cooked()}", flush=True)


def person(terminal: int) -> None:
    def interrupt() -> None:
        os.write(terminal, b"\x03")

    # What to do once something appears.
    reactions = {
        "ready=yes": lambda: os.write(terminal, b"hello\r"),
        "continued=yes": lambda: resize(terminal, 40, 120),
        "resized=40 120": interrupt,
    }
    resize(terminal, 30, 100)
    os.write(terminal, b"\r")
    seen = ""
    while True:
        try:
            data = os.read(terminal, 4096)
        except OSError:
            break  # Nobody has the terminal anymore.
        if not data:
            break
        seen += data.decode(errors="replace")
        for text in [text for text in reactions if text in seen]:
            reactions.pop(text)()
    print(seen.replace("\r", ""))


signal.alarm(20)
process, terminal = pty.fork()
if process == 0:
    shell(sys.argv[1:])
else:
    person(terminal)
