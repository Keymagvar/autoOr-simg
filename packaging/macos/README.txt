autoOr-simg for macOS
=====================

Photo scenery for X-Plane 12, built around your aircraft while you fly.

This build has not been tested on a real Mac.

Open autoOr-simg.app, or start the program from a terminal:

    ./autoOr-simg run

The app is not notarized, so macOS blocks it the first time. Right-click it
and choose Open, or run:

    xattr -dr com.apple.quarantine autoOr-simg.app

Then open http://127.0.0.1:5000, choose your X-Plane folder and a disk limit,
press Save and Run, and start X-Plane. If X-Plane was already open the first
time, restart it once so that it sees the new scenery packs.

Nothing else has to be installed: no macFUSE and no scenery packs. X-Plane's
Global Scenery must be installed for the area you fly in.

It runs as a menu-bar icon without a Dock icon. The X-Plane plugin is not
available on macOS.

Settings: ~/.autoortho
