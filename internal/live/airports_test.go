package live

import (
	"strings"
	"testing"

	"autoOr-simg/internal/xpudp"
)

func TestAirports(t *testing.T) {
	a := &Airports{bySq: map[Square][]box{}}
	err := a.read(strings.NewReader(`I
1200 Generated

1    686 0 0 UUOK Kursk
1302 datum_lat 51.750555556
100 45.00 1 0 0.25 1 3 0 12 51.7549 36.2752 0 60 2 0 0 0 30 51.7463 36.3155 0 60 2 0 0 0
17   600 0 0 HELI Heliport
102 H1 51.10 36.10 0 10 10 1 0 0 0.25 0
16   600 0 0 SEA Seaplane base
100 45.00 1 0 0.25 1 3 0 12 51.3 36.3 0 60 2 0 0 0 30 51.31 36.31 0 60 2 0 0 0
99
`))
	if err != nil {
		t.Fatal(err)
	}
	if a.Count != 1 {
		t.Fatalf("%d airports, want only the land one", a.Count)
	}
	for _, c := range []struct {
		lat, lon float64
		want     bool
	}{
		{51.7506, 36.2955, true},  // on the runway
		{51.7549, 36.2652, true},  // 700 m past its end
		{51.7506, 36.4000, false}, // 6 km east
		{51.3050, 36.3050, false}, // seaplane base
	} {
		if got := a.Near(c.lon-1e-4, c.lat-1e-4, c.lon+1e-4, c.lat+1e-4); got != c.want {
			t.Errorf("Near(%v, %v) = %v", c.lat, c.lon, got)
		}
	}
}

// The nearest ground comes first in every direction, also at speed.
func TestNearGroundBeforeAhead(t *testing.T) {
	p := xpudp.Position{Lat: 51, Lon: 36, TrackDeg: 0, GSms: 60}
	behind := weightedKm(p, 51-5/111.2, 36)
	ahead := weightedKm(p, 51+6/111.2, 36)
	if behind >= ahead {
		t.Errorf("5 km behind ordered at %.1f, after 6 km ahead at %.1f", behind, ahead)
	}
	if far := weightedKm(p, 51-40/111.2, 36); far < 100 {
		t.Errorf("40 km behind ordered at %.1f, want it pushed back", far)
	}
}
