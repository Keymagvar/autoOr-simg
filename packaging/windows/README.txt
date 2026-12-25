autoOr-simg for Windows
=======================

Photo scenery for X-Plane 12, built around your aircraft while you fly.

Start it from this folder:

    autoOr-simg.exe run

Then open http://127.0.0.1:5000, choose your X-Plane folder and a disk limit,
press Save and Run, and start X-Plane. If X-Plane was already open the first
time, restart it once so that it sees the new scenery packs.

Nothing else has to be installed: no WinFsp and no scenery packs. X-Plane's
Global Scenery must be installed for the area you fly in.

Optional: install.ps1 (right-click, Run with PowerShell) copies the program to
%LOCALAPPDATA%\Programs\autoOr-simg and adds shortcuts to the Start menu and
the desktop. It does not need administrator rights.

State of this build: live mode has not been flown on Windows yet. It uses
slower image code than the Linux build. Old textures are deleted instead of
made smaller, and the X-Plane plugin is not available.

Settings: .autoortho in your user folder
