package live

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"autoOr-simg/internal/tile"
	"autoOr-simg/internal/xpmesh"
	"autoOr-simg/internal/xpudp"
)

const planWithHeights = `I
1100 Version
CYCLE 2406
NUMENR 7
1 EDDC ADEP 755.000000 51.134360 13.767992
11 OMELO DRCT 12000.000000 50.837914 14.000758
11 EVIKU DRCT 24000.000000 50.460833 14.541389
11 NIMUL DRCT 25000.000000 50.193914 14.975000
11 SUKAV DRCT 19000.000000 49.679286 15.569581
11 TUMKA DRCT 12000.000000 49.407894 15.947267
1 LKTB ADES 778.000000 49.151314 16.693884
`

func testRoute(t testing.TB, plan string) *Route {
	t.Helper()
	pts, err := ParseFMS([]byte(plan))
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRoute("test", pts)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestHeightProfile(t *testing.T) {
	r := testRoute(t, planWithHeights)
	pr := r.profile
	first, last := pr[0], pr[len(pr)-1]
	if first.high != 0 || last.high != 0 || last.km < 300 || last.km > 340 {
		t.Errorf("ends: %+v %+v", first, last)
	}
	top := 0.0
	for i, p := range pr {
		top = max(top, p.high)
		if i > 0 && (p.km <= pr[i-1].km || p.km-pr[i-1].km > routeStepKm+0.01) {
			t.Fatalf("step from %.1f to %.1f km", pr[i-1].km, p.km)
		}
		if togo := last.km - p.km; p.high > togo*profileSlope+1e-9 {
			t.Errorf("%.1f km high with %.0f km to go", p.high, togo)
		}
	}
	if top < 5 || top > 7.62 { // 25,000 ft less the ground
		t.Errorf("highest %.2f km", top)
	}

	// no heights on the way: the slope alone, not a flight along the ground
	r = testRoute(t, "1 A ADEP 100 50 10\n11 B DRCT 0 51 12\n1 C ADES 100 52 14\n")
	if mid := r.profile[len(r.profile)/2]; mid.high < 5 {
		t.Errorf("%.2f km high halfway", mid.high)
	}
	// ending at a waypoint in cruise: no descent
	r = testRoute(t, "1 A ADEP 100 50 10\n11 B DRCT 35000 51 12\n11 C DRCT 35000 52 14\n")
	if e := r.profile[len(r.profile)-1]; e.high < 10 {
		t.Errorf("%.2f km high at a cruise waypoint", e.high)
	}
}

func TestArrivalIsSharpenedFromCruise(t *testing.T) {
	m := newDiskTest(t, 0)
	// overhead SUKAV at 19,000 ft, about 100 km to go
	m.pos = xpudp.Position{Lat: 49.679, Lon: 15.570, AltM: 5800, AGLM: 5300, GSms: 180, TrackDeg: 130, At: time.Now()}
	field, city := cellAtZoom(49.1513, 16.6939, 17), cellAtZoom(49.80, 18.25, 17) // Brno airport; Ostrava, off the route
	before, elsewhere := m.wantSkipLocked(field), m.wantSkipLocked(city)
	if before < 2 {
		t.Fatalf("without a plan the arrival already is at skip %d", before)
	}
	m.route = testRoute(t, planWithHeights)
	if got := m.wantSkipLocked(field); got != 0 {
		t.Errorf("arrival at skip %d", got)
	}
	if got := m.wantSkipLocked(city); got != elsewhere {
		t.Errorf("a town off the route went from skip %d to %d", elsewhere, got)
	}
	if !m.ahead.told {
		t.Error("not announced in the log")
	}
	// Ground passed already gets nothing from the plan.
	if got := m.routeSkipLocked(cellAtZoom(51.1344, 13.768, 17)); got != len(levelEnds) {
		t.Errorf("the departure is at skip %d", got)
	}
	// Far off the plan it says nothing.
	m.pos.Lat, m.pos.Lon = 48.0, 12.0
	if got := m.routeSkipLocked(field); got != len(levelEnds) {
		t.Errorf("off the plan: skip %d", got)
	}
	// Too early: 300 km out only the stretch ahead counts.
	m.pos = xpudp.Position{Lat: 51.1344, Lon: 13.768, At: time.Now()}
	if got := m.routeSkipLocked(field); got != len(levelEnds) {
		t.Errorf("parked at the departure: arrival at skip %d", got)
	}
	if got := m.routeSkipLocked(cellAtZoom(50.95, 13.91, 15)); got != 0 {
		t.Errorf("climb-out at skip %d", got)
	}
}

func BenchmarkRouteSkip(b *testing.B) {
	r := testRoute(b, planWithHeights)
	c := cellAtZoom(49.5, 16, 15)
	for b.Loop() {
		skipAlong(r.profile, c)
	}
}

func TestOtherColoursAreBuiltAgain(t *testing.T) {
	xp := t.TempDir()
	os.MkdirAll(filepath.Join(xp, "Global Scenery"), 0o755)
	os.MkdirAll(filepath.Join(xp, "Custom Scenery"), 0o755)
	want := tile.Color{Saturation: -20}
	t.Cleanup(func() { tile.SetColor(tile.Color{}) })
	m, err := New(Config{XPlanePath: xp, CacheDir: filepath.Join(xp, "cache"), AutoDetail: true, Color: want,
		Opt: xpmesh.Options{Zoom: 16, Maptype: "BI"}, Textures: "full", TexWorkers: 1, FetchThreads: 1, MinFreeBytes: 1})
	if err != nil {
		t.Fatal(err)
	}
	cells := []xpmesh.Cell{cellAt(47.5, 11.5), cellAt(47.6, 11.6)}
	for i, c := range []tile.Color{want, {}} {
		tile.SetColor(c)
		p := filepath.Join(m.baseDir, "textures", cells[i].Name(m.cfg.Opt)+".dds")
		if err := os.WriteFile(p, append(wholeDDS.Header(), make([]byte, 1000)...), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := m.placeCell(cells[i]); err != nil {
			t.Fatal(err)
		}
	}
	same, other := cells[0].Name(m.cfg.Opt), cells[1].Name(m.cfg.Opt)
	if !m.texDone[same] || m.texDone[other] || !m.recolor[other] || m.recolor[same] {
		t.Errorf("done %v, to recolour %v", m.texDone, m.recolor)
	}
	if m.Progress().Recolor != 1 {
		t.Error("not reported")
	}

	// Its square is dropped: nobody builds it, so nothing waits for it.
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := func(st State, c ...xpmesh.Cell) *sqEntry {
		return &sqEntry{status: SquareStatus{State: st}, cells: c}
	}
	m.squares[Square{47, 11}] = entry(Ready, cells[1])
	m.squares[Square{47, 12}] = entry(Building)
	m.forgetRecolorLocked()
	if !m.recolor[other] {
		t.Error("forgotten while its square is there")
	}
	delete(m.squares, Square{47, 11})
	m.forgetRecolorLocked()
	if !m.recolor[other] {
		t.Error("forgotten while a square's textures are not known yet")
	}
	m.squares[Square{47, 12}] = entry(Ready, cells[0])
	m.forgetRecolorLocked()
	if len(m.recolor) != 0 || m.recoloring {
		t.Errorf("still waiting for %v of a dropped square", m.recolor)
	}
}
