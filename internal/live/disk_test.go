package live

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"autoOr-simg/internal/xpmesh"
	"autoOr-simg/internal/xpudp"
)

func writeSized(t *testing.T, p string, n int, age time.Duration) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-age)
	os.Chtimes(p, at, at)
}

func TestEvictCacheOldestFirstAndBC1(t *testing.T) {
	dir := t.TempDir()
	for i := range 10 {
		writeSized(t, filepath.Join(dir, "c"+string(rune('a'+i))+".jpg"), 1000, time.Duration(10-i)*time.Hour) // ca oldest
	}
	writeSized(t, filepath.Join(dir, "bc1_1_2_16_BI_mm0_x.bin"), 5000, 0)
	used, copies, freed := evictCache(dir, 5000)
	if used > 4500 {
		t.Fatalf("used %d after eviction, want <= 90%% of 5000", used)
	}
	if _, err := os.Stat(filepath.Join(dir, "bc1_1_2_16_BI_mm0_x.bin")); err == nil {
		t.Error("compressed-copy file kept")
	}
	if _, err := os.Stat(filepath.Join(dir, "ca.jpg")); err == nil {
		t.Error("oldest file kept")
	}
	if _, err := os.Stat(filepath.Join(dir, "cj.jpg")); err != nil {
		t.Error("newest file deleted")
	}
	if copies != 5000 || freed < 5000 {
		t.Errorf("copies %d, freed %d", copies, freed)
	}
	if u, c, f := evictCache(dir, 0); c+f != 0 || u != used {
		t.Errorf("no limit still evicted: %d %d", u, f)
	}
}

func TestParseCellName(t *testing.T) {
	c, o, ok := parseCellName("22976_34832_BI16")
	if !ok || c != (xpmesh.Cell{X: 34832 / 16, Y: 22976 / 16}) || o.Zoom != 16 || o.Maptype != "BI" {
		t.Fatalf("got %v %v %v", c, o, ok)
	}
	for _, bad := range []string{"_neutral", "1_2", "x_y_BI16", "22976_34832_BI", "22977_34832_BI16"} {
		if _, _, ok := parseCellName(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestEnforceSceneryBudget(t *testing.T) {
	xp := t.TempDir()
	os.MkdirAll(filepath.Join(xp, "Global Scenery"), 0o755)
	cs := filepath.Join(xp, "Custom Scenery")
	os.MkdirAll(cs, 0o755)
	opt := xpmesh.Options{Zoom: 16, Maptype: "BI"}
	m, err := New(Config{XPlanePath: xp, Opt: opt, Textures: "neutral", SceneryLimitBytes: 1})
	if err != nil {
		t.Fatal(err)
	}
	// One tracked square around the aircraft.
	here := Square{Lat: 47, Lon: 11}
	m.squares[here] = &sqEntry{status: SquareStatus{Lat: 47, Lon: 11, State: Ready}}
	m.pos = xpudp.Position{Lat: 47.5, Lon: 11.5, At: time.Now()}
	cellAt := func(lat, lon float64) xpmesh.Cell {
		n := float64(int(1) << 16)
		tx := (lon + 180) / 360 * n
		ty := (1 - asinhTan(lat)/3.141592653589793) / 2 * n
		return xpmesh.Cell{X: int(tx) / 16, Y: int(ty) / 16}
	}
	tex := filepath.Join(m.baseDir, "textures")
	near, far := cellAt(47.5, 11.5), cellAt(47.05, 11.05)
	away := cellAt(50.5, 8.5) // untracked square
	for _, c := range []xpmesh.Cell{near, far, away} {
		writeSized(t, filepath.Join(tex, c.Name(opt)+".dds"), 3_000_000, time.Hour)
		writeSized(t, filepath.Join(m.baseDir, "terrain", c.Name(opt)+".ter"), 100, time.Hour)
	}
	neutral, _ := os.Stat(m.neutral)
	// Budget: neutral + about two textures.
	m.cfg.SceneryLimitBytes = neutral.Size() + 6_500_000
	m.enforceScenery()

	if _, err := os.Stat(filepath.Join(tex, away.Name(opt)+".dds")); err == nil {
		t.Error("untracked texture not deleted first")
	}
	if _, err := os.Stat(filepath.Join(m.baseDir, "terrain", away.Name(opt)+".ter")); err == nil {
		t.Error("untracked .ter not deleted")
	}
	fiFar, err := os.Stat(filepath.Join(tex, far.Name(opt)+".dds"))
	if err != nil {
		t.Fatal("tracked texture deleted: a loaded DSF may name it")
	}
	if !os.SameFile(fiFar, neutral) {
		t.Error("farther tracked texture not reverted to neutral")
	}
	fiNear, _ := os.Stat(filepath.Join(tex, near.Name(opt)+".dds"))
	if os.SameFile(fiNear, neutral) {
		t.Error("nearest texture reverted")
	}
	d := m.Disk()
	if d.SceneryBytes > m.cfg.SceneryLimitBytes || d.HorizonKm <= 0 {
		t.Errorf("after eviction: %+v", d)
	}
	if _, queued := m.texQueue[far.Name(opt)]; !queued {
		t.Error("reverted texture not queued again")
	}
}

func asinhTan(lat float64) float64 {
	r := lat * 3.141592653589793 / 180
	return math.Asinh(math.Tan(r))
}

func TestLowDiskPausesBuilding(t *testing.T) {
	xp := t.TempDir()
	os.MkdirAll(filepath.Join(xp, "Global Scenery"), 0o755)
	os.MkdirAll(filepath.Join(xp, "Custom Scenery"), 0o755)
	m, err := New(Config{XPlanePath: xp, Opt: xpmesh.Options{Zoom: 16, Maptype: "BI"}, MinFreeBytes: 1 << 62})
	if err != nil {
		t.Fatal(err)
	}
	if !m.checkFree() || m.Disk().Paused == "" {
		t.Fatal("not paused with free space below the minimum")
	}
	m.squares[Square{1, 1}] = &sqEntry{status: SquareStatus{Lat: 1, Lon: 1, State: Queued}}
	m.pos = xpudp.Position{Lat: 1.5, Lon: 1.5, At: time.Now()}
	got := make(chan bool, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _, ok := m.next(ctx); got <- ok }()
	select {
	case <-got:
		t.Fatal("a square was handed out while paused")
	case <-time.After(200 * time.Millisecond):
	}
	m.cfg.MinFreeBytes = 1
	m.checkFree()
	select {
	case ok := <-got:
		if !ok {
			t.Fatal("next returned without a square")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("building did not resume once space came back")
	}
	cancel()
}
