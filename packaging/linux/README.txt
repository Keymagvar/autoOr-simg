autoOr-simg for Linux
=====================

Photo scenery for X-Plane 12, built around your aircraft while you fly.

Start it from this folder:

    ./autoOr-simg run

Then open http://127.0.0.1:5000, choose your X-Plane folder and a disk limit,
press Save and Run, and start X-Plane. If X-Plane was already open the first
time, restart it once so that it sees the new scenery packs.

Nothing else has to be installed: no FUSE and no scenery packs. X-Plane's
Global Scenery must be installed for the area you fly in.

Optional: ./install.sh copies the program to ~/.local/opt/autoOr-simg, adds
the command autoOr-simg to ~/.local/bin and a launcher to the menu. It does
not need root.

AppImage: the same program in one file.

    chmod +x autoOr-simg-x86_64.AppImage
    ./autoOr-simg-x86_64.AppImage

If it does not start because FUSE 2 is missing (only the AppImage container
uses it), run:

    ./autoOr-simg-x86_64.AppImage --appimage-extract-and-run run

Tray icon: needs GTK 3 and an AppIndicator library, which desktop systems
have. GNOME shows it only with the AppIndicator extension. Without a desktop
session the icon is left out.

Settings: ~/.autoortho
