package live

import (
	"errors"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"autoOr-simg/internal/dsf"
)

// townGrid is how many points per degree, each way, the town maps have.
const townGrid = 256

// townMinKm2: an area with less town than this counts as countryside.
const townMinKm2 = 0.5

const townMapBytes = townGrid * townGrid / 8

// townMap marks the points of a square that lie in a town, rows from the
// south, columns from the west.
type townMap [townMapBytes]byte

func (t *townMap) set(x, y int)     { t[(y*townGrid+x)/8] |= 1 << (x & 7) }
func (t *townMap) at(x, y int) bool { return t[(y*townGrid+x)/8]&(1<<(x&7)) != 0 }

// towns knows where the towns are, from the ground types in X-Plane's own
// scenery. The map of each square is kept in dir: reading it from the
// scenery takes up to a second.
type towns struct {
	xplane, dir string
	log         *slog.Logger

	mu sync.Mutex
	sq map[Square]*townEntry
}

type townEntry struct {
	once sync.Once
	m    *townMap // nil: no scenery there
}

func newTowns(xplane, dir string, log *slog.Logger) *towns {
	return &towns{xplane: xplane, dir: dir, log: log, sq: map[Square]*townEntry{}}
}

func sourceDSF(xplane string, s Square) string {
	return filepath.Join(xplane, "Global Scenery", "X-Plane 12 Global Scenery", s.DSFRel())
}

// square returns the map of a square; d is its scenery if already read.
func (t *towns) square(s Square, d *dsf.DSF) *townMap {
	t.mu.Lock()
	e := t.sq[s]
	if e == nil {
		e = &townEntry{}
		t.sq[s] = e
	}
	t.mu.Unlock()
	e.once.Do(func() { e.m = t.load(s, d) })
	return e.m
}

func (t *towns) load(s Square, d *dsf.DSF) *townMap {
	src := sourceDSF(t.xplane, s)
	si, err := os.Stat(src)
	if err != nil {
		return nil // open sea, or a region that is not installed
	}
	kept := filepath.Join(t.dir, s.String()+".towns")
	if b, err := os.ReadFile(kept); err == nil && len(b) == townMapBytes {
		if ki, err := os.Stat(kept); err == nil && ki.ModTime().After(si.ModTime()) {
			return (*townMap)(b)
		}
	}
	if d == nil {
		if d, err = dsf.ReadFile(src); err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				t.log.Warn("ground types not readable; taken as countryside", "square", s.String(), "err", err)
			}
			return nil
		}
	}
	m := findTowns(d, s)
	if err := writeAtomic(kept, m[:]); err != nil {
		t.log.Warn("ground types not kept", "square", s.String(), "err", err)
	}
	return m
}

// isTown tells X-Plane's town ground types (urban_tmp_sdry12, industry and
// city parks among them, and semidry_crptwn_irr: villages in farmland).
func isTown(terrain string) bool {
	n := terrain[strings.LastIndexByte(terrain, '/')+1:]
	return strings.HasPrefix(n, "urban_") || strings.Contains(n, "crptwn")
}

// findTowns marks every point inside a triangle of town ground.
func findTowns(d *dsf.DSF, s Square) *townMap {
	m := &townMap{}
	for _, p := range d.Patches {
		if p.Flags&1 == 0 || p.Terrain >= len(d.Terrain) || !isTown(d.Terrain[p.Terrain]) {
			continue
		}
		for _, tri := range p.Tris {
			var x, y [3]float64
			for i, r := range tri {
				v := d.Vertex(r)
				x[i] = (v[0]-float64(s.Lon))*townGrid - 0.5 // points lie in the middle of their box
				y[i] = (v[1]-float64(s.Lat))*townGrid - 0.5
			}
			y0 := max(int(math.Ceil(min(y[0], y[1], y[2]))), 0)
			y1 := min(int(math.Floor(max(y[0], y[1], y[2]))), townGrid-1)
			for row := y0; row <= y1; row++ {
				lo, hi := math.Inf(1), math.Inf(-1)
				for i := range 3 {
					j := (i + 1) % 3
					a, b, f := y[i], y[j], float64(row)
					if a == b || f < min(a, b) || f > max(a, b) {
						continue
					}
					at := x[i] + (f-a)/(b-a)*(x[j]-x[i])
					lo, hi = min(lo, at), max(hi, at)
				}
				if lo > hi {
					continue
				}
				for col := max(int(math.Ceil(lo)), 0); col <= min(int(math.Floor(hi)), townGrid-1); col++ {
					m.set(col, row)
				}
			}
		}
	}
	return m
}

// near reports whether an area holds at least townMinKm2 of town. What it
// says depends only on the area, so squares agree along their border.
func (t *towns) near(w, s, e, n float64) bool {
	first := func(v float64) int { return int(math.Ceil(v*townGrid - 0.5)) } // first point at or past v
	x0, x1, y0, y1 := first(w), first(e), first(s), first(n)
	km := 111.32 / townGrid
	var sum float64
	var sq Square
	var m *townMap
	have := false
	for y := y0; y < y1; y++ {
		lat := (float64(y) + 0.5) / townGrid
		each := km * km * math.Cos(lat*math.Pi/180)
		for x := x0; x < x1; x++ {
			at := Square{floorDiv(y, townGrid), floorDiv(x, townGrid)}
			if !have || at != sq {
				sq, m, have = at, t.square(at, nil), true
			}
			if m != nil && m.at(x-at.Lon*townGrid, y-at.Lat*townGrid) {
				if sum += each; sum >= townMinKm2 {
					return true
				}
			}
		}
	}
	return false
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}
