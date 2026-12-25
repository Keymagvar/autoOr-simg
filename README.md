<p align="center">
  <img src="docs/logo.png" alt="autoOr-simg logo" width="130">
</p>

<h1 align="center">autoOr-simg</h1>

<p align="center">
  <b>Photo scenery for X-Plane 12, built around your aircraft while you fly.</b><br>
  No scenery packs to download, no virtual drive, one disk limit it never passes.
</p>

<p align="center">
  <a href="https://github.com/Keymagvar/autoOr-simg/actions/workflows/test.yml"><img src="https://github.com/Keymagvar/autoOr-simg/actions/workflows/test.yml/badge.svg" alt="Tests"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache%202.0-blue.svg" alt="License: Apache 2.0"></a>
  <img src="https://img.shields.io/badge/X--Plane-12-1f6feb" alt="X-Plane 12">
  <img src="https://img.shields.io/badge/go-1.27%2B-00ADD8?logo=go&logoColor=white" alt="Go 1.27+">
  <img src="https://img.shields.io/badge/languages-10-2ea44f" alt="10 languages">
</p>

![A business jet over Japan with Mount Fuji ahead](docs/img/fuji.jpg)

<p align="center"><sub>Nagoya to Tokyo, 24 December 2026. The photo ground was built around the aircraft in the same session.</sub></p>

autoOr-simg follows the aircraft, takes X-Plane's own terrain mesh, lays satellite
photos over it and writes the result as ordinary scenery files, before X-Plane
loads them. You pick a place on the map and fly.

**[Quick start](#quick-start)** ·
[Why use it](#why-use-it) ·
[Screenshots](#from-the-test-flights) ·
[Dashboard](#the-dashboard) ·
[How it works](#how-it-works) ·
[Test flights](#test-flights) ·
[History](#history) ·
[Status](#status)

## Why use it

**Nothing to prepare**

- No region downloads. Terrain comes from the Global Scenery you already have; photos are fetched as needed.
- No FUSE, WinFsp or macFUSE. X-Plane reads real `.dsf`, `.ter` and `.dds` files.
- X-Plane's roads, forests, buildings and water stay.

**Sharp where you look**

- The closest ground is built first, then what lies ahead, then the sides, then behind.
- Automatic detail: airports and towns get sharper photos than fields and forest, and nothing is built sharper than X-Plane can show from your height and distance.
- With a flight plan loaded, the ground along your climb and descent is sharpened before you get there.

**Small on disk**

- One limit covers photos and scenery together. Space is reserved before each write, so the limit holds.
- Scenery behind you shrinks first. After that, the places you have not visited for longest go.
- Everything pauses when the drive runs low.

**Made for flying**

- Dashboard in the browser, in 10 languages, with a live map and progress for each zoom level.
- Reloads X-Plane's scenery only when enough video memory is free.
- Brightness, contrast, saturation and warmth sliders with a before/after preview.
- Seven imagery sources, switchable from a list.
- An X-Plane plugin that installs with one button (Linux, test version).

## From the test flights

All taken on the flight from Nagoya to Tokyo.

| | |
|:---:|:---:|
| ![Jet low over oil tanks and a wooded shoreline](docs/img/refinery.jpg) | ![Jet over dense suburbs with a river](docs/img/suburbs.jpg) |
| Oil tanks on the shore, low and sharp | Dense suburbs, fields and a river |
| ![Jet over wooded hills and a city on a river](docs/img/hills.jpg) | ![View from the cockpit over snowy mountains to Mount Fuji](docs/img/fuji-cockpit.jpg) |
| Wooded hills around a river city | Snow on the mountains, with Fuji ahead |

## Quick start

You need X-Plane 12 with Global Scenery installed for the area you fly in, and an
internet connection. Live mode is developed and flown on Linux; see [Status](#status)
for Windows and macOS.

**1. Download** the latest version from [Releases](https://github.com/Keymagvar/autoOr-simg/releases).

| System | File | Start it with |
|---|---|---|
| Linux, one file | `autoOr-simg-x86_64.AppImage` | Double-click, or `./autoOr-simg-x86_64.AppImage run` |
| Linux, folder | `autoOr-simg-linux-amd64.tar.gz` | `./autoOr-simg run`, or `./install.sh` for a menu entry |
| Windows | `autoOr-simg-windows-amd64.zip` | `autoOr-simg.exe run`, or `install.ps1` for shortcuts |

**2. Set it up once.** Open <http://127.0.0.1:5000>, press **Find X-Plane**, choose a
disk limit, then **Save** and **Run**.

**3. Start X-Plane** and load a flight. The dashboard shows *X-Plane connected* and the
squares around you turn green. If X-Plane was already open the first time, restart it
once so that it sees the new scenery packs.

To have your departure airport ready before X-Plane starts:

```bash
./autoOr-simg run --at 34.86,136.81
```

To watch it work without X-Plane, fly a simulated line (latitude, longitude, track, knots):

```bash
./autoOr-simg run --simulate 35.60,139.55,60,250
```

### Build from source

```bash
# Debian, Ubuntu (plus Go 1.27.3 or newer from go.dev)
sudo apt install gcc libturbojpeg0-dev libayatana-appindicator3-dev
# Arch
sudo pacman -S go gcc libjpeg-turbo libayatana-appindicator
```

```bash
git clone https://github.com/Keymagvar/autoOr-simg.git
cd autoOr-simg
go build -o autoOr-simg ./cmd/autoortho
./autoOr-simg run
```

## The dashboard

![Dashboard with the map, flight data, texture progress, settings and disk use](docs/img/dashboard.jpg)

One page shows the flight, the settings and the log. The purple line is the flight
plan, the blue frame is the area X-Plane has loaded, and the inset shows how sharp the
15 km around you are.

### Flight plans

Load an `.fms` plan from X-Plane's folder or upload one. A band of 12 km on each side
of the route is built in advance, and the climb and descent get the detail they will
need at the height you will have there.

### Photo colours

![Colour panel with the photo before and after, and four sliders](docs/img/photo-colours.jpg)

The preview uses photos you have already downloaded. Existing textures are rebuilt in
the new colours, mostly without downloading again.

### Ten languages

English, Español, Русский, Português, Ελληνικά, العربية (right to left), 中文, Français,
Italiano, Deutsch. A test fails if any text is missing in any language.

<p align="center"><img src="docs/img/languages.jpg" alt="The flight panel in English, Spanish, Russian, Greek, Chinese and Arabic" width="760"></p>

### Small things

- Natalia, the pilot in the corner, follows your pointer with her eyes and has four outfits.
- Light and dark theme, and your own background picture.
- Demo mode hides your user name, for screenshots and streams.
- Tray icon to open, stop, restart or shut down.
- The page reloads itself after an update, so old settings cannot overwrite new ones.

### Imagery sources

| Code | Source | Coverage |
|---|---|---|
| `BI` | Bing | World |
| `ARC` | Esri World Imagery | World |
| `GO2` | Google | World |
| `EOX` | Sentinel-2 cloudless | World, low zoom |
| `FIREFLY` | Esri Firefly | World, muted colours |
| `NAIP` | NAIP | USA |
| `USGS` | USGS Imagery | USA |

Sharpness and cloud cover differ by place. Around Kursk, for example, Esri was clear at
zoom 18 where Bing had clouds over the runway.

## How it works

```mermaid
flowchart LR
  XP[X-Plane 12] -- position over UDP --> M[Live manager]
  P[Flight plan] --> M
  GS[Global Scenery mesh] --> D[Cut mesh along<br>texture borders]
  M --> D
  M -- nearest first --> F[Download photos]
  F --> T[Colour, compress,<br>only the detail needed]
  D --> S[(Scenery packs)]
  T --> S
  S -- ordinary files --> XP
```

1. The world is split into 1° squares. X-Plane keeps about 4 × 3 of them loaded; autoOr-simg works on those and the ones beyond.
2. For each square it reads X-Plane's own mesh, cuts the triangles along the photo borders and writes a new scenery file. It takes seconds and downloads nothing.
3. Every texture starts as a grey placeholder. Photos replace them, most important first.
4. X-Plane opens a texture again each time it needs a sharper level, and finds the better file there.

[DESIGN.md](DESIGN.md) has the details and the reasons behind them.

### What automatic detail saves

30 squares around Samara, complete:

| | Textures | Disk |
|---|---:|---:|
| Zoom 18 everywhere | 103,102 | 75 GB |
| Automatic detail | 10,918 | 4–6 GB |

## Test flights

Changes are flown in X-Plane 12.4.4, not only unit-tested. A
[Lua autopilot](flight_test/autoor_pilot.lua) flies a Legacy 650 from
take-off to landing, while a recorder logs position, frame time, memory
and texture progress.

| | Dresden – Brno | Nagoya – Tokyo Haneda |
|---|---:|---:|
| Touchdown | 164 ft/min | 274 ft/min |
| Off the centreline | 2.1 m | 2 m |

On the Tokyo flight:

- All 23 textures within 12 km of the runway were sharp 18 minutes before touchdown.
- 567 textures were sharpened in flight. One was late, 18 km away. None failed.
- About 100 fps on average, with 45 seconds in total holding a stutter of 50 ms or more.
- Disk use ended near 33 GB of a 70 GB limit.

<sub>Intel i5-13600KF, RTX 4070 Ti 12 GB, 32 GB RAM, Linux.</sub>

### Run the tests

```bash
go test ./...
```

```bash
flight_test/run_sims.sh
```

The first runs the Go tests: mesh, DSF, textures, disk limit, flight plans, dashboard
and translations. The second flies the autopilot through 23 simulated situations, from
crosswind to a knocked flap lever; it needs `luajit`. All 23 land on both routes.

## History

| | |
|---|---|
| **16 Nov 2026** | First version: a Go port of an existing FUSE streamer, with a browser dashboard. It served textures through a virtual drive and needed prebuilt scenery packs. |
| **17 Nov** | v0.1.1, with AppImage, Windows build and automated tests. |
| **22 Dec** | The virtual drive and the packs are removed. Live mode builds the scenery itself. Sharper airports, all imagery sources and the plugin follow the same day. |
| **24 Dec** | First autopilot flight, Dresden to Brno. One disk limit, sharpening along the flight plan and photo colours. Flight from Nagoya to Tokyo. |
| **25 Dec** | **v2.0.0**, the first release with live mode. Fixes from the Tokyo flight, and every dashboard text in all ten languages. |

## Status

Early, and used on real flights by its author.

| | |
|---|---|
| **Linux** | Developed and flown here. |
| **Windows** | Compiles. Live mode has not been flown. Old textures are deleted instead of shrunk. |
| **macOS** | Not tested. |
| **X-Plane plugin** | Linux only. Records how X-Plane loads; does not change anything yet. |

Known limits:

- X-Plane lowers texture sharpness when it counts too little video memory. This also happens with its own terrain.
- Scenery add-ons that draw their own ground polygons cover the photos.
- The disk limit has been tested in simulated flights, but no real flight has reached it yet.
- A loaded flight plan is forgotten when the app restarts.

Planned: SimBrief import, and holding X-Plane's loading screen until the start area is sharp.

## Contributing

Bug reports are most useful with the log from the dashboard and X-Plane's `Log.txt`.
Turn on demo mode before taking screenshots. For code, run `go vet ./...` and
`go test ./...` first.

Yes, I use Claude Code, sue me.

## License

[Apache 2.0](LICENSE). Notices for reused work are in [NOTICE](NOTICE). Imagery belongs to its
providers and is subject to their terms. X-Plane is a trademark of Laminar Research; this
project is independent of it.
