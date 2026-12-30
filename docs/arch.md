# Calypso on Arch Linux

**Not ready yet:** Calypso needs Linux 7.4, and Arch had 7.3.11 on 2026-12-30. So far it has only run in a virtual machine with another kernel.

## Install

```
git clone https://github.com/jmeekerdev/calypso.git
cd calypso/arch
makepkg -si
sudo systemctl enable --now calypsod
```

Questions, such as those for the microphone, need a program that shows them. Without one, they count as refused:

```
git clone https://github.com/jmeekerdev/quickadapt.git
cd quickadapt/arch/quickadapt-dialog
makepkg -si
```

Its windows should float. The package has a rule for niri in `/usr/share/quickadapt-dialog/niri/dialog.kdl`. For sway, it is `for_window [app_id="desktop-dialog"] floating enable`.

Log in again if WirePlumber was already running, so that it reads the rules for sound.

## Isolate an application

Create a file for it, such as `/etc/calypso/applications/firefox.json`:

```json
{ "package": "firefox", "permissions": ["network.client", "sandbox.inner"], "folders": ["Downloads"] }
```

Then run `sudo calypso-setup`. It says what it could not isolate. pacman runs it again after every change of packages. [design.md](design.md#on-arch) has the details and the limits.

## Update

Run `makepkg -si` again in the same directory. If isolated applications are running, Calypso stays at its old version. Close them, and run `sudo systemctl restart calypso-update`.

## Remove

`sudo pacman -R calypso-git` also removes everything that leads applications to Calypso, so they start **without isolation** again. Your configuration stays in `/etc/calypso`, and the data of the applications in `/var/lib/calypso`.
