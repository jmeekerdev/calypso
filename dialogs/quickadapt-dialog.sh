#!/bin/sh
# Shows one dialog. The program that asks says where it listens in DIALOG_SOCKET.
# The window has its title inside.
export RUST_LOG=warn NO_COLOR=1 QT_WAYLAND_DISABLE_WINDOWDECORATION=1
exec qs -p /usr/share/quickadapt/shell/Dialog.qml
