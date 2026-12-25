#!/usr/bin/env bash
# Starts a built autoOr-simg on an empty X-Plane folder with a simulated
# flight and checks that live mode runs: dashboard up, both scenery packs
# created and listed, squares around the aircraft worked through, clean stop.
# Needs no X-Plane and downloads nothing. Linux, and Windows under Git Bash.
#
#   scripts/check_live.sh ./autoortho
#   scripts/check_live.sh dist/autoOr-simg-x86_64.AppImage --appimage-extract-and-run
set -euo pipefail

[ $# -ge 1 ] || { echo "usage: $0 <program> [arguments before 'run']" >&2; exit 2; }
prog="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
shift
port="${PORT:-5077}"
windows=false
case "$(uname -s)" in MINGW* | MSYS* | CYGWIN*) windows=true ;; esac

if curl -s -o /dev/null --max-time 2 "http://127.0.0.1:$port/"; then
	echo "FAIL: something already answers on port $port (set PORT)" >&2
	exit 1
fi

# its own home folder: the real settings and photos are not touched
home="$(mktemp -d)"
pid=""
finish() {
	[ -z "$pid" ] || kill -KILL -- "-$pid" 2>/dev/null || kill -KILL "$pid" 2>/dev/null || true
	rm -rf "$home" || true
}
trap finish EXIT
scenery="$home/xplane/Custom Scenery"
mkdir -p "$scenery" "$home/xplane/Global Scenery"
native="$home"
if $windows; then native="$(cygpath -m "$home")"; fi
cat > "$home/.autoortho" <<EOF
[general]
auto_open_ui = False
enable_tray = False

[paths]
xplane_path = $native/xplane

[live]
auto_start = True
textures = neutral
min_free_gb = 1

[flightdata]
webui_port = $port
EOF

log="$home/out.log"
fail() {
	echo "FAIL: $1" >&2
	echo "---- log ----" >&2
	cat "$log" >&2
	exit 1
}

set -m # own process group, so that a wrapper such as an AppImage stops too
HOME="$home" USERPROFILE="$native" "$prog" "$@" run -H --simulate 50.5,10.5,60,250 > "$log" 2>&1 &
pid=$!
set +m

# wait_for <what> <command...>: up to 40 seconds
wait_for() {
	local what="$1"
	shift
	for _ in $(seq 40); do
		if "$@" > /dev/null 2>&1; then echo "ok: $what"; return; fi
		kill -0 "$pid" 2>/dev/null || fail "$what: the program has ended"
		sleep 1
	done
	fail "$what"
}
state_has() { curl -fsS --max-time 5 "http://127.0.0.1:$port/api/state" | grep -q "$1"; }

wait_for "dashboard answers" curl -fsS --max-time 5 "http://127.0.0.1:$port/"
wait_for "live mode started" grep -q 'msg="live mode started"' "$log"
wait_for "simulated flight followed" state_has '"xplane_connected":true'
# there is no Global Scenery here, so every square is left to X-Plane
wait_for "squares around the aircraft worked through" grep -q 'left to X-Plane.*square=+50+010' "$log"
for pack in z_xp_live y_xp_live_overlays; do
	wait_for "$pack created" test -d "$scenery/$pack/Earth nav data"
	wait_for "$pack listed" grep -q "Custom Scenery/$pack/" "$scenery/scenery_packs.ini"
done
wait_for "placeholder texture written" test -s "$scenery/z_xp_live/textures/_neutral.dds"
if grep -q 'level=ERROR' "$log"; then fail "errors in the log"; fi

# Windows has no signal to ask a console program to stop
if ! $windows; then
	kill -TERM -- "-$pid"
	for _ in $(seq 15); do kill -0 "$pid" 2>/dev/null || break; sleep 1; done
	if kill -0 "$pid" 2>/dev/null; then fail "still running 15 s after being asked to stop"; fi
	grep -q 'Shutdown complete' "$log" || fail "no clean shutdown"
	echo "ok: clean shutdown"
fi
echo "live mode works"
