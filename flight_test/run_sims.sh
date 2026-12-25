#!/bin/bash
# Flies every simulated case, six at a time.
cd "$(dirname "$0")" && T=${1:-$(mktemp -d)}
for i in $(seq 23); do
  (mkdir -p "$T/$i"; timeout 55 luajit sim_test.lua "$T/$i" "$i" > "$T/$i/out" 2>&1) &
  [ $((i % 6)) = 0 ] && wait
done; wait
for i in $(seq 23); do head -1 "$T/$i/out" | cut -c1-230; done
