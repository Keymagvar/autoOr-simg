#!/bin/sh
# Builds the X-Plane plugin (Linux) into the folder the app embeds, and
# plays a fake flight load through it. Run after changing plugin/, then
# rebuild the app.
set -eu
cd "$(dirname "$0")/.."
out=internal/xpplugin/bin/lin_x64/autoOr-simg.xpl
defs="-DLIN=1 -DXPLM200=1 -DXPLM210=1 -DXPLM300=1 -DXPLM301=1 -DXPLM302=1 -DXPLM303=1 -DXPLM400=1 -DXPLM410=1 -DXPLM411=1 -DXPLM420=1 -DXPLM430=1"
cc="${CC:-gcc} -std=gnu11 -O2 -Wall -Wextra -Wno-format-truncation -Iplugin/sdk/XPLM $defs"
# X-Plane provides the XPLM functions when it loads the plugin
$cc -shared -fPIC -fvisibility=hidden -s plugin/link.c -o "$out.new" -Wl,--version-script=plugin/exports.map -pthread
t=$(mktemp -d)
trap 'rm -rf "$t" "$out.new"' EXIT
mkdir -p "$t/xp/Output/preferences" "$t/xp/Custom Scenery/z_xp_live/textures" "$t/xp/Custom Scenery/z_xp_live/Earth nav data/+50+010"
: > "$t/xp/Custom Scenery/z_xp_live/textures/a.dds"
: > "$t/xp/Custom Scenery/z_xp_live/Earth nav data/+50+010/+52+013.dsf"
$cc -rdynamic plugin/test_host.c -o "$t/host" -ldl
"$t/host" "$PWD/$out.new" "$t/xp/"
log="$t/xp/Output/autoOr-simg-plugin.log"
for want in "FILE Freeflight.prf written" "MSG PLANE_LOADED plane 0 Test.acf at 52.3667,13.5033" "MSG FMOD_BANK_LOADED" \
	"FILE terrain opened: ours +52+013.dsf (by X-Plane)" "FILE 1 texture opens" "FRAME first one after" "MSG SCENERY_LOADED" "PLUGIN stop"; do
	[ "$(grep -cF "$want" "$log")" = 2 ] || { cat "$log"; echo "expected twice: $want" >&2; exit 1; }
done
[ "${SHOW:-}" ] && cat "$log"
mv "$out.new" "$out"
ls -l "$out"
