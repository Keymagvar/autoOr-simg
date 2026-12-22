package live

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"autoOr-simg/internal/dsf"
	"autoOr-simg/internal/xpmesh"
	"autoOr-simg/internal/xpudp"
)

func TestWindow(t *testing.T) {
	// 6.2N 75.6W: nearest boundary -76 -> columns -78..-75; rows 5..7
	w := Window(6.2, -75.6)
	if len(w) != 12 {
		t.Fatalf("window size %d", len(w))
	}
	want := map[Square]bool{}
	for la := 5; la <= 7; la++ {
		for lo := -78; lo <= -75; lo++ {
			want[Square{la, lo}] = true
		}
	}
	for _, s := range w {
		if !want[s] {
			t.Errorf("unexpected %v", s)
		}
	}
	if n := len(Wanted(6.2, -75.6, 1)); n != 30 {
		t.Errorf("wanted %d squares, want 30", n)
	}
	if got := (Square{6, -76}).DSFRel(); got != "Earth nav data/+00-080/+06-076.dsf" {
		t.Errorf("DSFRel %q", got)
	}
	if got := (Square{-34, 151}).DSFRel(); got != "Earth nav data/-40+150/-34+151.dsf" {
		t.Errorf("DSFRel %q", got)
	}
	if d := squareDist(Square{6, -72}, w); d != 3 {
		t.Errorf("squareDist %d", d)
	}
}

// TestManagerBuildsAndDrops runs against a real X-Plane install
// (LIVE_TEST_XP), writing into a temporary Custom Scenery.
func TestManagerBuildsAndDrops(t *testing.T) {
	xp := os.Getenv("LIVE_TEST_XP")
	if xp == "" {
		t.Skip("LIVE_TEST_XP not set")
	}
	cs := t.TempDir()
	m, err := New(Config{XPlanePath: xp, CustomScenery: cs, Opt: xpmesh.Options{Zoom: 16, Maptype: "BI"}, Workers: 4})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Run(ctx)
	m.Update(xpudp.Position{Lat: 6.2, Lon: -75.6, At: time.Now()})
	deadline := time.Now().Add(3 * time.Minute)
	for !m.Idle() {
		if time.Now().After(deadline) {
			t.Fatal("timeout")
		}
		time.Sleep(200 * time.Millisecond)
	}
	sq, _ := m.Snapshot()
	ready := 0
	for _, s := range sq {
		if s.State == Failed {
			t.Errorf("%+v", s)
		}
		if s.State == Ready {
			ready++
		}
	}
	t.Logf("%d squares tracked, %d ready", len(sq), ready)
	base := filepath.Join(cs, BasePack, Square{6, -76}.DSFRel())
	d, err := dsf.ReadFile(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, ter := range d.Terrain[1:] {
		if _, err := os.Stat(filepath.Join(cs, BasePack, ter)); err != nil {
			t.Fatalf("DSF names missing terrain: %v", err)
		}
	}
	ini, _ := os.ReadFile(filepath.Join(cs, "scenery_packs.ini"))
	if want := "SCENERY_PACK Custom Scenery/" + OverlayPack + "/\nSCENERY_PACK Custom Scenery/" + BasePack + "/\n"; !contains(string(ini), want) {
		t.Errorf("scenery_packs.ini:\n%s", ini)
	}
	// fly 10 degrees east: the Medellín square must be dropped
	m.Update(xpudp.Position{Lat: 6.2, Lon: -65.6, At: time.Now()})
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Errorf("square not dropped: %v", err)
	}
	cancel()
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
