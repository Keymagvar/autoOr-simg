#!/usr/bin/env bash
# Summarise X-Plane's texture pager per session log: aircraft, airport,
# Texture Resolution pref, whether z_xp_live DSFs were loaded, and every
# "Target scale" line. Use it to compare test flights (pack on/off,
# other aircraft, X-World off, lower settings).
#
# Usage: scripts/xp_texscale.sh [LOG ...]
# Default: Log.txt plus everything in Output/Log Archive.
set -euo pipefail
XP="${XPLANE_DIR:-$HOME/.local/share/Steam/steamapps/common/X-Plane 12}"
if [ $# -eq 0 ]; then
	set -- "$XP"/Output/Log\ Archive/Log-*.txt "$XP/Log.txt"
fi
for f in "$@"; do
	[ -f "$f" ] || continue
	echo "=== $(basename "$f")"
	acf=$(grep -m1 -o 'Loading airplane number [0-9]* with .*' "$f" | sed 's/.* with //' || true)
	apt=$(grep -o 'Loading sim objects for airport .*' "$f" | sed 's/.* airport //' | sort -u | tr '\n' ' ' || true)
	res=$(grep -m1 -o 'Texture Resolution read from prefs as [0-9]*' "$f" | awk '{print $NF}' || true)
	live=$(grep -c 'z_xp_live/Earth nav data' "$f" || true)
	echo "aircraft: ${acf:-?}  airports: ${apt:-?}  texture res: ${res:-?}  z_xp_live DSFs: $live"
	grep -o '[0-9:.]* I/TEX: Target scale.*' "$f" |
		sed -E 's/ I\/TEX: Target scale moved to ([0-9]+)\.0+\. Texture usage is (.*) out of (.*) available\. Memory headroom is (.*)/  scale \1  usage \2  avail \3  headroom \4/' || true
done
