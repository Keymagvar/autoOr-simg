# autoOr-simg: design

How live mode works and why it is built this way. Comments in the code point to the
section numbers below. The design of the first version (virtual drive, prebuilt packs)
is in the git history of this file, before 25 December 2026.

| Section | |
|---|---|
| [1](#1-ordinary-files-not-a-virtual-drive) | Ordinary files, not a virtual drive |
| [2](#2-photos-to-textures) | Photos to textures |
| [3](#3-dashboard) | Dashboard |
| [4](#4-one-instance-clean-exit) | One instance, clean exit |
| [5](#5-imagery-sources) | Imagery sources |
| [6](#6-logging) | Logging |
| [7](#7-missing-photos) | Missing photos |
| [8](#8-stop-and-shutdown) | Stop and Shutdown |
| [9](#9-memory) | Memory |
| [10](#10-network) | Network |
| [11](#11-disk-limit) | Disk limit |
| [12](#12-what-is-built-first-and-how-sharp) | What is built first, and how sharp |
| [13](#13-packaging) | Packaging |
| [14](#14-tray-icon) | Tray icon |
| [15](#15-squares-and-mesh) | Squares and mesh |
| [16](#16-scenery-reload-and-the-plugin) | Scenery reload and the plugin |
| [17](#17-how-it-is-tested) | How it is tested |

## 1. Ordinary files, not a virtual drive

X-Plane reads real `.dsf`, `.ter` and `.dds` files from two packs in `Custom Scenery`:

| Pack | Holds |
|---|---|
| `z_xp_live` | Ground: mesh, terrain files, photo textures |
| `y_xp_live_overlays` | X-Plane's roads, forests and buildings, which the photo mesh would otherwise hide |

This works because of three things X-Plane does:

- It picks up a scenery file added to a known pack when it loads that area. The pack must
  be in `scenery_packs.ini` when X-Plane starts; its contents need not be.
- It opens a texture file again for each sharper level. A file replaced by `rename()` is
  read the next time it needs one.
- It never goes back for a level it already holds. A photo that arrives after X-Plane has
  read that level is only seen after a scenery reload. Time is therefore the main concern
  of the whole program.

What this removes compared with a virtual drive: a driver to install, X-Plane waiting on
the network inside a file read, and stale mounts after a crash. What it costs: files on
disk (section 11) and having to know in advance what X-Plane will read (section 12).

## 2. Photos to textures

A texture is 4096 × 4096 px and covers 16 × 16 photos of 256 px. It is stored as BC1 with
all its smaller levels: 11,184,952 bytes when full.

JPEG decoding and BC1 compression sit behind interfaces (`internal/native`). Linux uses
libjpeg-turbo and Intel's ISPC compressor; builds without cgo use Go code. Measured on an
i5-13600KF:

| | Go | Native | Faster |
|---|---:|---:|---:|
| Decode one 256 px photo | 394 µs | 158 µs | 2.5× |
| Compress one 4096 px texture | 133 ms | 37 ms | 3.6× |
| Whole texture, without download | 233 ms | 77 ms | 3× |

`tile.BuildLevels` writes only the levels that are needed. The file keeps the full layout
with holes where the sharper levels would be, so it takes little space, and X-Plane counts
its levels correctly. A `.low` marker beside the file says how many levels were left out.

Photo colours (`internal/tile/color.go`) are applied before compression, about 45 ms per
full texture. The values are kept in unused bytes of the DDS header, so textures with other
colours are recognised and built again.

### 2a. Every level must be valid

BC1 works on blocks of 4 × 4 px, but the chain of levels goes down to 1 × 1. The smallest
real level is repeated for the ones below it. If they are left empty, the texture can
disappear at a distance. A test checks every level.

## 3. Dashboard

One page at `http://127.0.0.1:5000`, plain HTML, CSS and JavaScript embedded in the binary.

- **The server holds the state.** Buttons send commands over a WebSocket and the page shows
  what the server reports back. Reloading or opening a second tab always shows the truth.
- **Pages know their version.** `index.html` carries a hash of the embedded files. After an
  update an open page reloads itself, and settings from an older page are refused.
- **Texts** are in `i18n.js`, ten languages. `i18n_test.go` fails if a language misses a text
  or a placeholder.
- **Demo mode** replaces the user name in paths and in the log, in the browser only.

At start there is one desktop notification, and the browser opens if `auto_open_ui` is on.
`-H` turns both off.

## 4. One instance, clean exit

A lock file stops a second copy from starting on the same data. It is released last,
after building has stopped and the log is written. Files are written under a temporary name
and renamed, so a crash leaves no half-written texture or scenery file. The scenery file of
a square is written after everything it refers to.

## 5. Imagery sources

`internal/provider` is a list; each entry has a URL function, headers, a user agent and a
limit on parallel requests. Adding a source is one entry.

They are the public tile servers behind the providers' own maps, used without a key, and
the providers' terms apply. Any of them may slow down or refuse requests. Downloaded photos
are kept and reused, failed ones are retried with growing pauses, and all requests share
one pool.

Yandex is left out: it needs another projection and has watermarks. Gaode and Tencent have
no photos outside China.

## 6. Logging

`log/slog` with a `component` on every line. The same record goes to the log file, the
terminal and the dashboard. The file is flushed on every line, like X-Plane's `Log.txt`.
Counters for native memory are written at shutdown and must be zero.

## 7. Missing photos

A photo that does not arrive is replaced by the matching part of a coarser one, or by a
plain colour if there is none. Nothing random is ever written. Textures with missing
photos are tried again.

## 8. Stop and Shutdown

*Stop* ends building and keeps the dashboard, so settings can be changed. *Shutdown* also
ends the program. Scenery already on disk stays usable in both cases, with X-Plane open or
not.

## 9. Memory

`internal/memwatch` measures the whole process every 5 seconds against shares of the
installed memory: at 50 % it frees idle textures, at 70 % it logs an error, at 85 % it shuts
down in the normal way before the system has to kill something.

## 10. Network

The dashboard listens on `127.0.0.1` only, since it can change settings and stop the
program. Position comes from X-Plane over UDP (port 49000) by subscription; X-Plane needs
no setting for it.

## 11. Disk limit

One number, `disk_limit_gb` (default 70), covers photos and scenery (`internal/live/budget.go`,
`disk.go`, `visits.go`).

1. Space is reserved before each write and settled after it. The total is measured again
   every 10 minutes, and 5 % (at most 256 MB) is held back.
2. Textures behind the aircraft lose their sharp levels first. The ground stays covered and
   the photos to sharpen them again are still there. Not on Windows, where files cannot get
   holes this way.
3. Above 90 % whole squares go, down to 85 %. The ones not visited for longest go first;
   each further day of visits counts as a week less away, up to eight.
4. Photos keep 15/70 of the limit and go last.
5. If nothing old is left, distant textures get one to three levels less.

Never touched: the area X-Plane has loaded, the area ahead, and the route ahead. Separately,
everything pauses when a drive has less than `min_free_gb` left.

Unbuilt textures are hard links to one grey file. ext4 allows 65,000 links to a file, so
`neutral.go` starts another copy when one is full.

## 12. What is built first, and how sharp

**Order.** Distance to the nearest edge of the texture, times 1 ahead, 1.5 to the side and
3 behind. Within 15 km, and below 15 m/s, every direction counts the same. Half of the
workers fill in cheap distant textures first, so that no grey is left.

**Grid.** With automatic detail the size of a texture on the ground depends on the place:

| Place | Default zoom | How it is found |
|---|---:|---|
| Airports, 1 km around the runways | 18 | X-Plane's `apt.dat` files |
| Towns | 17 | Town ground in X-Plane's own scenery, 0.5 km² or more |
| Everything else | 16 | |

**Levels.** X-Plane reads the sharpest level of a zoom 16 texture only within about 13.5 km,
and each coarser one farther out. Each texture gets the levels that will be asked for in the
next 120 seconds, by real distance including height.

**Flight plan.** The ground along the next 15 minutes of the plan (60 to 250 km) gets the
levels needed at the height the aircraft will have there. The height comes from the plan and
is never taken higher than a 2.3° slope from either airport. More than 30 km off the plan it
is ignored. Squares within 12 km of the route are built in advance, at most 150.

## 13. Packaging

| | Script | Contents |
|---|---|---|
| Linux | `packaging/linux/build.sh` | Program and `libispc_texcomp.so`, with an optional installer |
| Linux | `packaging/linux/build_appimage.sh` | One AppImage |
| Windows | `packaging/windows/build.sh` | One `.exe`, built without cgo |
| macOS | `packaging/macos/build.sh` | An `.app`; must be built on a Mac |

The Windows and macOS builds use the slower Go image code from section 2.

## 14. Tray icon

Open, Stop, Restart and Shutdown, the same actions as in the dashboard. Linux needs GTK 3 and
an AppIndicator library, which desktop systems have. Without a desktop session the icon is
left out.

## 15. Squares and mesh

`internal/dsf` reads and writes X-Plane's scenery format; `internal/xpmesh` turns a square of
Global Scenery into a photo square:

1. Read the original file (7z-compressed) in memory.
2. Cut each land triangle along the borders of the textures and give the pieces texture
   coordinates. Heights are X-Plane's own.
3. Where small textures meet large ones, add matching points along the edge, so there are
   no cracks.
4. Keep water and the data layers (elevation, seasons, sound) as they are.
5. Put roads, forests and buildings in the overlay pack.

X-Plane keeps about 4 × 3 squares loaded. The manager (`internal/live/manager.go`) builds
those, a ring around them and about 10 minutes along the track. Only squares for which
Global Scenery is installed can be built.

Known fault: around +50+008 a few cracks remain (`TestRetextureWatertight`).

## 16. Scenery reload and the plugin

If X-Plane loaded an area before its squares were ready, a reload shows them. It is a button,
and can be automatic: once after connecting or after a jump of more than 50 km, at most every
5 minutes. A reload needs a lot of video memory for a moment, and X-Plane has crashed on
that. The automatic one waits for 3 GB free and is dropped after 2 minutes; the button
asks first.

The plugin (`plugin/`, C, Linux) only observes so far: it reports flight loads, terrain file
opens and long frames. The goal is to hold X-Plane's loading screen until the start area is
sharp, with a button to skip.

## 17. How it is tested

- **Go tests** for each package, run with `go test ./...`.
- **Simulated flights**: `--simulate` flies a straight line without X-Plane. The disk limit
  was checked this way at 1.0, 1.2 and 2.0 GB, reading disk use about once a second; the peaks
  were 976, 1,170 and 1,950 MB.
- **Finished program**: `scripts/check_live.sh` starts a build on an empty X-Plane folder
  and checks that live mode runs. GitHub does this with the AppImage and the Windows `.exe`.
- **Autopilot simulator**: `flight_test/run_sims.sh` flies the Lua pilot through 23
  situations.
- **Real flights**: the same pilot in X-Plane, with `flight_test/record.py` logging position,
  frame time, memory and texture progress.
