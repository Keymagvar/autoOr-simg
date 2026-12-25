package live

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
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

func TestParseCellName(t *testing.T) {
	c, o, ok := parseCellName("22976_34832_BI16")
	if !ok || c != (xpmesh.Cell{X: 34832 / 16, Y: 22976 / 16, Zoom: 16}) || o != "BI" {
		t.Fatalf("got %v %v %v", c, o, ok)
	}
	for _, bad := range []string{"_neutral", "1_2", "x_y_BI16", "22976_34832_BI", "22977_34832_BI16"} {
		if _, _, ok := parseCellName(bad); ok {
			t.Errorf("%q parsed", bad)
		}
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

func newDiskTest(t *testing.T, limit int64) *Manager {
	t.Helper()
	xp := t.TempDir()
	os.MkdirAll(filepath.Join(xp, "Global Scenery"), 0o755)
	os.MkdirAll(filepath.Join(xp, "Custom Scenery"), 0o755)
	m, err := New(Config{XPlanePath: xp, CacheDir: filepath.Join(xp, "cache"), LimitBytes: limit, AutoDetail: true,
		Opt: xpmesh.Options{Zoom: 16, Maptype: "BI"}, Textures: "neutral", MinFreeBytes: 1})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func cellAt(lat, lon float64) xpmesh.Cell {
	n := float64(int(1) << 16)
	return xpmesh.Cell{X: int((lon+180)/360*n) / 16, Y: int((1-asinhTan(lat)/math.Pi)/2*n) / 16, Zoom: 16}
}

func (m *Manager) testTexture(t *testing.T, lat, lon float64, n int) string {
	t.Helper()
	name := cellAt(lat, lon).Name(m.cfg.Opt)
	p := filepath.Join(m.baseDir, "textures", name+".dds")
	os.Remove(p)
	writeSized(t, p, n, time.Hour)
	writeSized(t, filepath.Join(m.baseDir, "terrain", name+".ter"), 100, time.Hour)
	return p
}

func (m *Manager) testPhoto(t *testing.T, lat, lon float64, i, n int) string {
	t.Helper()
	c := cellAt(lat, lon)
	p := filepath.Join(m.cfg.CacheDir, fmt.Sprintf("%d_%d_16_BI.jpg", c.X*16+i, c.Y*16))
	writeSized(t, p, n, time.Hour)
	return p
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestBudgetNeverPassesTheLimit(t *testing.T) {
	b := newBudget(1 << 30)
	limit := b.limit
	if limit >= 1<<30 {
		t.Fatal("no margin")
	}
	var wg sync.WaitGroup
	for w := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 400 {
				n := int64((w*31+i*17)%900+100) << 10
				if b.reserve(n) {
					b.settle(n, n/2, n/2)
				}
				if p, s, _ := b.used(); p+s > limit {
					t.Errorf("%d bytes in use, limit %d", p+s, limit)
					return
				}
			}
		}()
	}
	wg.Wait()
	if b.reserve(limit) {
		t.Error("reserved more than there is")
	}
	select {
	case <-b.wake:
	default:
		t.Error("the janitor was not woken")
	}
}

func TestMeasureKeepsWhatIsWrittenMeanwhile(t *testing.T) {
	b := newBudget(1 << 40)
	b.beginMeasure()
	b.reserve(100)
	b.settle(100, 40, 60)
	b.settle(0, 0, -30) // deleted: the walk may have counted it
	b.endMeasure(1000, 2000)
	if p, s, _ := b.used(); p != 1040 || s != 2060 {
		t.Errorf("photos %d scenery %d", p, s)
	}
}

func TestPutRefusesWithoutRoom(t *testing.T) {
	m := newDiskTest(t, 10<<20)
	m.measure()
	wrote := false
	err := m.put(filepath.Join(m.baseDir, "x"), 20<<20, func() error { wrote = true; return nil })
	if !errors.Is(err, errNoRoom) || wrote {
		t.Errorf("err %v, wrote %v", err, wrote)
	}
	if m.Disk().Tight != 1 {
		t.Error("distant textures not made to do with less")
	}
	m.pos = xpudp.Position{Lat: 47.5, Lon: 11.5, At: time.Now()}
	far, near := cellAt(47.9, 11.9), cellAt(47.5, 11.5)
	if got, usual := m.wantSkipLocked(far), m.usualSkipLocked(far); got != min(usual+1, maxLowSkip) {
		t.Errorf("far: skip %d, usually %d", got, usual)
	}
	if m.wantSkipLocked(near) != m.usualSkipLocked(near) {
		t.Error("detail under the aircraft reduced")
	}
}

func TestShrinkOnlyWhatIsLeftBehind(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no holes in files")
	}
	m := newDiskTest(t, 1<<30)
	m.pos = xpudp.Position{Lat: 47.5, Lon: 11.5, GSms: 200, TrackDeg: 90, At: time.Now()}
	m.visits.note(time.Now(), 47.5, 11.5)
	m.visits.m[Square{47, 2}] = visit{Last: time.Now().Add(-time.Hour).Unix(), Days: 1}
	behind := m.testTexture(t, 47.5, 2.5, wholeDDS.TotalSize)
	here := m.testTexture(t, 47.5, 11.5, wholeDDS.TotalSize)
	ahead := m.testTexture(t, 47.5, 13.9, wholeDDS.TotalSize)
	// recognisable contents
	want := make([]byte, wholeDDS.TotalSize)
	for i := range want {
		want[i] = byte(i * 7 >> 3)
	}
	os.WriteFile(behind, want, 0o644)
	name := cellAt(47.5, 2.5).Name(m.cfg.Opt)
	m.texDone[name] = true
	m.measure()
	before := m.Disk().SceneryBytes
	open, _ := os.Open(behind) // as X-Plane would
	defer open.Close()

	freed := m.Trim()
	if got := m.takes(behind); got > 400_000 || freed < 10_000_000 {
		t.Fatalf("still %d bytes, freed %d", got, freed)
	}
	if m.takes(here) < 11_000_000 || m.takes(ahead) < 11_000_000 {
		t.Error("shrank a texture X-Plane may have loaded")
	}
	got, _ := os.ReadFile(behind)
	from := wholeDDS.Mipmaps[maxLowSkip-1].StartPos
	if len(got) != len(want) || !bytes.Equal(got[from:], want[from:]) || !bytes.Equal(got[:128], want[:128]) {
		t.Error("header or kept levels changed")
	}
	old := make([]byte, 64)
	if _, err := open.ReadAt(old, 4096); err != nil || !bytes.Equal(old, want[4096:4160]) {
		t.Error("an open texture changed under its reader")
	}
	if skip, ok := readMarker(behind + lowMarker); !ok || skip != maxLowSkip {
		t.Error("not marked low")
	}
	if m.texDone[name] || m.texLow[name].Skip != maxLowSkip {
		t.Error("will not be sharpened when the aircraft returns")
	}
	if d := m.Disk(); d.Shrunk != 1 || before-d.SceneryBytes != freed {
		t.Errorf("counted %d, freed %d: %+v", before-d.SceneryBytes, freed, d)
	}
	if m.Trim() != 0 {
		t.Error("shrunk twice")
	}
}

func TestDeletesLeastRecentlyVisitedFirst(t *testing.T) {
	m := newDiskTest(t, 100<<20) // 95 MB to use; photos keep 20
	m.pos = xpudp.Position{Lat: 47.5, Lon: 11.5, At: time.Now()}
	m.visits.note(time.Now(), 47.5, 11.5)
	m.squares[Square{47, 11}] = &sqEntry{status: SquareStatus{Lat: 47, Lon: 11, State: Ready}}
	day := func(d int) int64 { return time.Now().Add(-time.Duration(d) * 24 * time.Hour).Unix() }
	m.visits.m[Square{40, 2}] = visit{day(30), 1}
	m.visits.m[Square{41, 2}] = visit{day(32), 4} // older, but flown often
	m.visits.m[Square{42, 2}] = visit{day(3), 1}
	const mb = 1 << 20
	oldest, often := m.testTexture(t, 40.5, 2.5, 9*mb), m.testTexture(t, 41.5, 2.5, 9*mb)
	newer, used := m.testTexture(t, 42.5, 2.5, 9*mb), m.testTexture(t, 47.5, 11.5, 9*mb)
	oldPhotos := m.testPhoto(t, 40.5, 2.5, 0, 30*mb)
	newPhotos := m.testPhoto(t, 42.5, 2.5, 0, 25*mb)
	m.measure()
	m.Trim() // 91 MB in use, down to 81: the oldest square with some of its photos
	if exists(oldest) || exists(filepath.Join(m.baseDir, "terrain", cellAt(40.5, 2.5).Name(m.cfg.Opt)+".ter")) {
		t.Error("the square not visited for longest is still there")
	}
	if !exists(often) || !exists(newer) || !exists(used) || !exists(newPhotos) {
		t.Error("deleted more than needed, or the wrong square")
	}
	p, s, limit := m.bud.used()
	if float64(p+s) > float64(limit)*trimAt {
		t.Errorf("%d of %d still in use", p+s, limit)
	}

	// Everything old goes before what a loaded DSF names, photos last.
	if !m.room(int64(float64(limit) * 0.75)) {
		t.Error("no room made")
	}
	if exists(oldPhotos) || exists(often) || exists(newer) {
		t.Error("old data kept although room was needed")
	}
	if !exists(used) {
		t.Error("deleted a texture a loaded DSF names")
	}
	a, b, _ := m.bud.used()
	m.bud.settle(int64(float64(limit)*0.75), 0, 0)
	m.measure()
	if c, d, _ := m.bud.used(); a+b-int64(float64(limit)*0.75) != c+d {
		t.Errorf("running total %d, measured %d", a+b-int64(float64(limit)*0.75), c+d)
	}
}

func TestLimitBelowTheAreaInUse(t *testing.T) {
	m := newDiskTest(t, 50<<20)
	m.pos = xpudp.Position{Lat: 47.5, Lon: 11.5, At: time.Now()}
	m.visits.note(time.Now(), 47.5, 11.5)
	m.squares[Square{47, 11}] = &sqEntry{status: SquareStatus{Lat: 47, Lon: 11, State: Ready}}
	near, far := m.testTexture(t, 47.5, 11.5, 20<<20), m.testTexture(t, 47.05, 11.05, 20<<20)
	m.measure()
	m.Trim()
	fi, err := os.Stat(far)
	if err != nil || !m.neutral.is(fi) {
		t.Error("far texture neither kept nor a placeholder")
	}
	if m.takes(near) == 0 {
		t.Error("nearest texture reverted")
	}
	d := m.Disk()
	if d.HorizonKm <= 0 || d.CacheBytes+d.SceneryBytes > d.Limit {
		t.Errorf("%+v", d)
	}
	if _, queued := m.texQueue[cellAt(47.05, 11.05).Name(m.cfg.Opt)]; !queued {
		t.Error("reverted texture not queued again")
	}
}

func TestGroundBeforeFarTextures(t *testing.T) {
	m := newDiskTest(t, 60<<20) // 57 to use, 11 of it the placeholder
	m.pos = xpudp.Position{Lat: 47.5, Lon: 11.5, At: time.Now()}
	m.visits.note(time.Now(), 47.5, 11.5)
	m.squares[Square{47, 11}] = &sqEntry{status: SquareStatus{Lat: 47, Lon: 11, State: Ready}}
	near, far := m.testTexture(t, 47.5, 11.5, 20<<20), m.testTexture(t, 47.05, 11.05, 20<<20)
	m.measure()
	dsf := filepath.Join(m.baseDir, "x.dsf")
	if err := m.putGround(dsf, 15<<20, func() error { return writeAtomic(dsf, make([]byte, 15<<20)) }); err != nil {
		t.Fatal(err)
	}
	if m.takes(far) != 0 || m.takes(near) == 0 || m.takes(dsf) != 15<<20 {
		t.Error("the square did not take the place of the farthest texture")
	}
}

func TestVisitsSurviveARestart(t *testing.T) {
	p := filepath.Join(t.TempDir(), "visits.json")
	v := loadVisits(p)
	now := time.Now()
	v.note(now.Add(-48*time.Hour), -33.9, -70.8)
	v.note(now, -33.9, -70.8)
	v.note(now, 7.2, 8.4)
	if err := v.save(); err != nil {
		t.Fatal(err)
	}
	w := loadVisits(p)
	if len(w.m) == 0 || !maps.Equal(v.m, w.m) {
		t.Fatalf("saved %v, read %v", v.m, w.m)
	}
	if x := w.m[Square{-34, -71}]; x.Days != 2 || x.Last != now.Unix() {
		t.Errorf("%+v", x)
	}
}

func TestPhotoSquare(t *testing.T) {
	c := cellAt(-33.5, -70.5)
	if s, ok := photoSquare(fmt.Sprintf("%d_%d_16_GO2.jpg", c.X*16, c.Y*16)); !ok || s != (Square{-34, -71}) {
		t.Errorf("%v %v", s, ok)
	}
	for _, bad := range []string{"a_1_2_BI.jpg", "1_2.jpg", "1_2_16_BI.png", "1_2_99_BI.jpg"} {
		if _, ok := photoSquare(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}
