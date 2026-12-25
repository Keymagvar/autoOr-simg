package live

import (
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"autoOr-simg/internal/diskfree"
	"autoOr-simg/internal/dsf"
	"autoOr-simg/internal/tile"
	"autoOr-simg/internal/xpmesh"
	"autoOr-simg/internal/xpudp"
)

func cellAtZoom(lat, lon float64, zoom int) xpmesh.Cell {
	n := math.Exp2(float64(zoom - 4))
	return xpmesh.Cell{X: int((lon + 180) / 360 * n), Y: int((1 - asinhTan(lat)/math.Pi) / 2 * n), Zoom: zoom}
}

func TestAutoSkip(t *testing.T) {
	at := func(aglM, gs, trk float64) xpudp.Position {
		return xpudp.Position{Lat: 53.5, Lon: 50.15, AGLM: aglM, GSms: gs, TrackDeg: trk, At: time.Now()}
	}
	below := func(z int) xpmesh.Cell { return cellAtZoom(53.5, 50.15, z) }
	north := func(z int, km float64) xpmesh.Cell { return cellAtZoom(53.5+km/111.2, 50.15, z) }
	for _, tc := range []struct {
		name string
		p    xpudp.Position
		c    xpmesh.Cell
		want int
	}{
		{"parked, airport", at(0, 0, 0), below(18), 0},
		{"parked, fields", at(0, 0, 0), below(15), 0},
		{"parked, airport 12 km off", at(0, 0, 0), north(18, 12), 2},
		{"at 35,000 ft, airport below", at(10700, 230, 0), below(18), 2},
		{"at 35,000 ft, town below", at(10700, 230, 0), below(17), 1},
		{"at 35,000 ft, fields below", at(10700, 230, 0), below(15), 0},
		{"far fields", at(3000, 75, 0), north(15, 200), 4},
		{"no position", xpudp.Position{}, below(15), 4},
	} {
		if got := autoSkip(tc.p, tc.c); got != tc.want {
			t.Errorf("%s: skip %d, want %d", tc.name, got, tc.want)
		}
	}
	// ahead is prepared earlier than behind
	if a, b := autoSkip(at(500, 75, 0), north(17, 14)), autoSkip(at(500, 75, 180), north(17, 14)); a >= b {
		t.Errorf("ahead %d, behind %d", a, b)
	}
	last := 19
	for _, ft := range []float64{0, 3000, 10000, 20000, 35000, 60000} {
		z := heightZoom(at(ft/3.28084, 0, 0))
		if z > last {
			t.Errorf("zoom %d at %.0f ft, sharper than lower down", z, ft)
		}
		last = z
	}
	if last > 16 {
		t.Errorf("zoom %d of use at 60,000 ft", last)
	}
}

func TestTowns(t *testing.T) {
	dir := t.TempDir()
	tw := newTowns(dir, filepath.Join(dir, "ground"), slog.Default())
	// A town of two triangles, 0.2° x 0.1°, across the border of two squares.
	tri := func(s Square, w, so, e, n float64) *dsf.DSF {
		return &dsf.DSF{
			Terrain: []string{"terrain_Water", "lib/g10/terrain10/urban_tmp_sdry9.ter"},
			Pools: []dsf.Pool{{Planes: 2, Scale: []float64{0, 0}, Offset: []float64{0, 0},
				Points: [][]float64{{w, so}, {e, so}, {e, n}, {w, n}}}},
			Patches: []dsf.Patch{{Terrain: 1, Flags: 1, Tris: [][3]dsf.VRef{{{Pool: 0, Index: 0}, {Pool: 0, Index: 1}, {Pool: 0, Index: 2}}, {{Pool: 0, Index: 0}, {Pool: 0, Index: 2}, {Pool: 0, Index: 3}}}}},
		}
	}
	a, b := Square{-1, -1}, Square{-1, 0}
	tw.sq[a], tw.sq[b] = &townEntry{m: findTowns(tri(a, -0.1, -0.5, 0, -0.4), a)}, &townEntry{m: findTowns(tri(b, 0, -0.5, 0.1, -0.4), b)}
	for _, e := range tw.sq {
		e.once.Do(func() {})
	}
	count := 0
	for _, v := range tw.sq {
		for y := range townGrid {
			for x := range townGrid {
				if v.m.at(x, y) {
					count++
				}
			}
		}
	}
	if want := 0.2 * 0.1 * townGrid * townGrid; math.Abs(float64(count)-want) > want/10 {
		t.Errorf("%d points in town, want about %.0f", count, want)
	}
	if !tw.near(-0.02, -0.47, 0.02, -0.43) {
		t.Error("town across the border not found")
	}
	if tw.near(-0.3, -0.47, -0.12, -0.43) || tw.near(0.2, 0.2, 0.4, 0.4) {
		t.Error("countryside taken for a town")
	}
	if !isTown("lib/g10/terrain10/semidry_crptwn_irr.ter") || isTown("lib/g10/terrain10/crp_tmp_sdry.ter") || isTown("terrain_Water") {
		t.Error("ground types told apart wrongly")
	}
}

func TestWriteParts(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.dds")
	const size = 4 << 20
	if err := writeParts(p, []tile.Segment{{Off: 0, Data: []byte("DDS ")}, {Off: size - 4096, Data: make([]byte, 4096)}}, size); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil || fi.Size() != size {
		t.Fatalf("%v %v", fi, err)
	}
	t.Logf("%d bytes on disk of %d", diskfree.Allocated(fi), size)
	for body, want := range map[string]int{"3": 3, "": 0, "9": 0} {
		os.WriteFile(p+lowMarker, []byte(body), 0o644)
		if got, ok := readMarker(p + lowMarker); ok != (want > 0) || ok && got != want {
			t.Errorf("marker %q read as %d, %v", body, got, ok)
		}
	}
}
