package live

import (
	"math"
	"os"
	"testing"
	"time"

	"autoOr-simg/internal/xpudp"
)

func TestViewFactor(t *testing.T) {
	p := xpudp.Position{Lat: 47, Lon: 11, TrackDeg: 90, GSms: 100, At: time.Now()}
	ahead := viewFactor(p, 47, 11.5)
	side := viewFactor(p, 47.4, 11)
	behind := viewFactor(p, 47, 10.5)
	if math.Abs(ahead-1) > 0.01 || math.Abs(side-1.5) > 0.05 || math.Abs(behind-3) > 0.01 {
		t.Errorf("ahead %.2f side %.2f behind %.2f, want 1, 1.5, 3", ahead, side, behind)
	}
	p.GSms = 2 // parked: no direction
	if f := viewFactor(p, 47, 10.5); f != 1 {
		t.Errorf("parked factor %.2f, want 1", f)
	}
	// a point 30 km ahead is built before one 20 km behind
	p.GSms = 100
	a := weightedKm(p, 47, 11+30/75.8)
	b := weightedKm(p, 47, 11-20/75.8)
	if a >= b {
		t.Errorf("30 km ahead weighs %.1f, 20 km behind %.1f", a, b)
	}
}

const fms1100 = `I
1100 Version
CYCLE 2301
ADEP LOWI
ADES LOWW
NUMENR 4
1 LOWI ADEP 1906.000000 47.260231 11.343964
11 KPT DCT 0.000000 47.313833 12.165000
28 WPT1 DCT 0.000000 0.000000 0.000000
1 LOWW ADES 600.000000 48.110278 16.569722
`

const fms3 = `I
3 version
1
3
1 KSEA 0.000000 47.449000 -122.309000
11 SEA 0.000000 47.435000 -122.309000
1 KPDX 0.000000 45.588700 -122.597000
`

func TestParseFMS(t *testing.T) {
	pts, err := ParseFMS([]byte(fms1100))
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 3 || pts[0].Lat != 47.260231 || pts[0].Lon != 11.343964 || pts[2].Lat != 48.110278 || pts[2].Lon != 16.569722 {
		t.Errorf("1100: %v", pts)
	}
	pts, err = ParseFMS([]byte(fms3))
	if err != nil || len(pts) != 3 || pts[2].Lon != -122.597 {
		t.Errorf("v3: %v %v", pts, err)
	}
	if _, err := ParseFMS([]byte("hello\nworld\n")); err == nil {
		t.Error("garbage accepted")
	}
	if _, err := ParseFMS([]byte("I\n1100 Version\n1 X ADEP 0 95.0 10.0\n1 Y ADES 0 46 10\n")); err == nil {
		t.Error("latitude 95 accepted")
	}
}

func TestRouteSquaresAndCorridor(t *testing.T) {
	pts, _ := ParseFMS([]byte(fms1100))
	r, err := NewRoute("LOWI-LOWW", pts)
	if err != nil {
		t.Fatal(err)
	}
	sq := r.Squares()
	if sq[0] != (Square{47, 11}) {
		t.Errorf("first square %v, want +47+011", sq[0])
	}
	has := map[Square]bool{}
	for _, s := range sq {
		has[s] = true
	}
	for _, s := range []Square{{47, 12}, {47, 15}, {48, 16}} {
		if !has[s] {
			t.Errorf("route misses %v", s)
		}
	}
	if has[Square{45, 13}] || len(sq) > 20 {
		t.Errorf("route too wide: %d squares %v", len(sq), sq)
	}
	if d := r.DistanceKm(47.28, 11.7); d > 3 {
		t.Errorf("point on the first leg is %.1f km off", d)
	}
	if d := r.DistanceKm(46.5, 11.7); d < 60 {
		t.Errorf("point 80 km south is %.1f km off", d)
	}
	// ahead starts at the aircraft
	p := xpudp.Position{Lat: 47.9, Lon: 15.5, At: time.Now()}
	if a := r.ahead(p, 3); len(a) != 3 || DistanceKm(p.Lat, p.Lon, a[0]) > 80 {
		t.Errorf("ahead from mid-route: %v", a)
	}
	if _, err := NewRoute("x", pts[:1]); err == nil {
		t.Error("one-point route accepted")
	}
}

func TestManagerRoute(t *testing.T) {
	xp := t.TempDir()
	if err := mkdirs(xp+"/Global Scenery", xp+"/Custom Scenery"); err != nil {
		t.Fatal(err)
	}
	m, err := New(Config{XPlanePath: xp, Textures: "neutral"})
	if err != nil {
		t.Fatal(err)
	}
	pts, _ := ParseFMS([]byte(fms1100))
	r, _ := NewRoute("LOWI-LOWW", pts)
	m.SetRoute(r) // X-Plane not connected yet
	if !m.pos.Valid() || m.pos.Lat != pts[0].Lat {
		t.Fatalf("position not set from the departure: %+v", m.pos)
	}
	far := Square{48, 16} // LOWW, far from the departure window
	e := m.squares[far]
	if e == nil || !e.routeOnly || e.status.State != Queued {
		t.Fatalf("destination square: %+v", e)
	}
	if home := m.squares[Square{47, 11}]; home == nil || home.routeOnly {
		t.Fatalf("departure square should be a normal one: %+v", home)
	}
	// aircraft arrives near LOWW: the square is a normal one now
	m.Update(xpudp.Position{Lat: 48.1, Lon: 16.5, GSms: 70, TrackDeg: 90, At: time.Now()})
	if m.squares[far].routeOnly {
		t.Error("square near the aircraft still route-only")
	}
	// clearing the route drops squares far from the aircraft
	m.SetRoute(nil)
	m.Update(xpudp.Position{Lat: 48.1, Lon: 16.5, GSms: 70, TrackDeg: 90, At: time.Now()})
	if _, ok := m.squares[Square{47, 11}]; ok {
		t.Error("departure square kept after the route was cleared")
	}
}

func mkdirs(dirs ...string) error {
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func TestCorridorCountsAsAhead(t *testing.T) {
	xp := t.TempDir()
	mkdirs(xp+"/Global Scenery", xp+"/Custom Scenery")
	m, _ := New(Config{XPlanePath: xp, Textures: "neutral"})
	// flying west, away from the plan's eastbound route
	m.pos = xpudp.Position{Lat: 47.26, Lon: 11.34, GSms: 100, TrackDeg: 270, At: time.Now()}
	if f := m.factorLocked(47.3, 12.0); f < 2 {
		t.Fatalf("behind without a plan: factor %.2f", f)
	}
	pts, _ := ParseFMS([]byte(fms1100))
	m.route, _ = NewRoute("x", pts)
	if f := m.factorLocked(47.3, 12.0); f != 1 {
		t.Errorf("on the route behind the aircraft: factor %.2f, want 1", f)
	}
	if f := m.factorLocked(46.5, 12.0); f < 2 {
		t.Errorf("off the route behind: factor %.2f", f)
	}
}
