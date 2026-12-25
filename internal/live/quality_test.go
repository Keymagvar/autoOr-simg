package live

import (
	"testing"
	"time"

	"autoOr-simg/internal/xpmesh"
	"autoOr-simg/internal/xpudp"
)

func TestProgressPerQuality(t *testing.T) {
	opt := xpmesh.Options{Zoom: 16, Maptype: "BI"}
	// cells found by their centre at 51.7448 N 36.3085 E and 1° away
	fine := xpmesh.Cell{X: 157504 / 16, Y: 86880 / 16, Zoom: 18}
	fine2 := xpmesh.Cell{X: 157504/16 + 1, Y: 86880 / 16, Zoom: 18}
	coarse := xpmesh.Cell{X: 39376/16 + 1, Y: 21712 / 16, Zoom: 16}
	far := xpmesh.Cell{X: 39376/16 + 12, Y: 21712 / 16, Zoom: 16}
	far2 := xpmesh.Cell{X: 39376/16 + 13, Y: 21712 / 16, Zoom: 16}
	off := xpmesh.Cell{X: 39376/16 + 30, Y: 21712 / 16, Zoom: 16}
	m := &Manager{
		cfg: Config{Opt: opt},
		pos: xpudp.Position{Lat: 51.7448, Lon: 36.3085, At: time.Now()},
		squares: map[Square]*sqEntry{
			{51, 36}: {cells: []xpmesh.Cell{fine, fine2, coarse, far}},
			{51, 37}: {cells: []xpmesh.Cell{far, far2}}, // shares far
			{51, 38}: {cells: []xpmesh.Cell{off}, routeOnly: true},
		},
		texDone:  map[string]bool{fine.Name(opt): true},
		texLow:   map[string]lowTex{coarse.Name(opt): {coarse, 2}, far.Name(opt): {far, 2}},
		texQueue: map[string]xpmesh.Cell{fine2.Name(opt): fine2, far2.Name(opt): far2},
	}
	p := m.Progress()
	want := []ZoomProgress{{18, 2, 1}, {16, 1, 0}} // a low build near the aircraft is not done yet
	if len(p.Near) != 2 || p.Near[0] != want[0] || p.Near[1] != want[1] {
		t.Errorf("near %+v, want %+v", p.Near, want)
	}
	if p.FarNeeded != 2 || p.FarBuilt != 1 {
		t.Errorf("far %d/%d, want 1/2", p.FarBuilt, p.FarNeeded)
	}
	if len(p.Textures) != 3 {
		t.Errorf("%d near textures, want 3", len(p.Textures))
	}
}
