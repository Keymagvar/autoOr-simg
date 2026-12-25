package live

import (
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"autoOr-simg/internal/tile"
	"autoOr-simg/internal/xpmesh"
	"autoOr-simg/internal/xpudp"
)

// Automatic detail. X-Plane reads each level of a texture from the file when
// the aircraft comes within a certain distance of it, height included, and
// does not read a level twice. So a texture is given each level shortly
// before X-Plane asks for it, and no level it won't ask for from up there.
//
// The distances are OrthoStudio's measurements in X-Plane 12.4 (see
// ORTHOSTUDIO_NOTES.md): a 4096 px texture 7.08 km wide is read at full size
// within 13.5 km, at 1/2 within 24, at 1/4 within 43, at 1/8 within 81. They
// grow with the width of the texture.
const (
	level0PerKm  = 13.5 / 7.08
	detailMargin = 1.15 // read distances may differ a little here
	leadSeconds  = 120  // time to download and write before the aircraft is there
	minLeadKm    = 2.0
	descentKm    = 0.6 // height that may be lost in that time
)

// levelEnds: up to these multiples of the level 0 distance, levels 0-3.
var levelEnds = [...]float64{1, 24 / 13.5, 43 / 13.5, 81 / 13.5}

// lowTex is a texture built without its sharpest Skip levels.
type lowTex struct {
	xpmesh.Cell
	Skip int
}

// autoSkip is how many of the sharpest levels of a texture X-Plane will not
// ask for in the next leadSeconds.
func autoSkip(p xpudp.Position, c xpmesh.Cell) int {
	if !p.Valid() {
		return len(levelEnds)
	}
	w, s, e, n := xpmesh.CellBounds(c)
	lat, lon := min(max(p.Lat, s), n), min(max(p.Lon, w), e)
	flat := haversine(p.Lat, p.Lon, lat, lon) // to its nearest edge
	if flat > 0 {
		lead := minLeadKm
		if p.GSms >= weightMinGS {
			ahead := (1 + math.Cos((bearing(p.Lat, p.Lon, lat, lon)-p.TrackDeg)*math.Pi/180)) / 2
			lead += max(0, p.GSms*leadSeconds/1000-minLeadKm) * ahead
		}
		flat = max(0, flat-lead)
	}
	return levelAt(math.Hypot(flat, lowestKm(p)), (e-w)*111.32*math.Cos((s+n)/2*math.Pi/180))
}

// levelAt is the level X-Plane reads of a texture that wide at that distance.
func levelAt(km, widthKm float64) int {
	r := km / (widthKm * level0PerKm * detailMargin)
	for i, end := range levelEnds {
		if r <= end {
			return i
		}
	}
	return len(levelEnds)
}

// lowestKm is how high above the ground the aircraft may soon be.
func lowestKm(p xpudp.Position) float64 { return max(0, p.AGLM/1000-descentKm) }

// heightZoom is the sharpest zoom of use straight below the aircraft.
func heightZoom(p xpudp.Position) int {
	z := 19
	for ; z > 10; z-- {
		if levelAt(lowestKm(p), 40075/math.Exp2(float64(z-4))*math.Cos(p.Lat*math.Pi/180)) == 0 {
			break
		}
	}
	return z
}

// wantSkipLocked is how many of the sharpest levels a texture does without
// where the aircraft is now. m.mu must be held.
func (m *Manager) wantSkipLocked(c xpmesh.Cell) int {
	skip := m.usualSkipLocked(c)
	if m.cfg.AutoDetail && skip > 0 {
		skip = min(skip, m.routeSkipLocked(c))
	}
	return m.tightSkipLocked(c, skip)
}

// firstSkipLocked is the same without the flight plan's wishes: what a
// texture that is still grey gets first. m.mu must be held.
func (m *Manager) firstSkipLocked(c xpmesh.Cell) int {
	return m.tightSkipLocked(c, m.usualSkipLocked(c))
}

func (m *Manager) tightSkipLocked(c xpmesh.Cell, skip int) int {
	if m.disk.Tight > 0 && m.pos.Valid() { // the disk limit leaves no room for more
		w, s, e, n := xpmesh.CellBounds(c)
		if haversine(m.pos.Lat, m.pos.Lon, min(max(m.pos.Lat, s), n), min(max(m.pos.Lon, w), e)) > tightKm {
			skip = min(skip+m.disk.Tight, maxLowSkip)
		}
	}
	return skip
}

func (m *Manager) usualSkipLocked(c xpmesh.Cell) int {
	if m.cfg.AutoDetail {
		return autoSkip(m.pos, c)
	}
	w, s, e, n := xpmesh.CellBounds(c)
	if m.pos.Valid() && haversine(m.pos.Lat, m.pos.Lon, (s+n)/2, (w+e)/2) < FullDetailKm {
		return 0
	}
	// the same ground detail far away whatever the cell's zoom
	return min(lowSkip+c.Zoom-m.cfg.Opt.Zoom, maxLowSkip)
}

// logHeightLocked tells when the height changes how sharp the ground needs
// to be, at most twice a minute.
func (m *Manager) logHeightLocked() {
	if !m.cfg.AutoDetail || !m.pos.Valid() || time.Since(m.heightAt) < 30*time.Second {
		return
	}
	if z := heightZoom(m.pos); z != m.heightZoom {
		m.heightZoom, m.heightAt = z, time.Now()
		m.cfg.Log.Info("sharpest imagery of use at this height", "zoom", z, "agl_ft", int(m.pos.AGLM*3.28084))
	}
}

// AutoDetail reports whether detail follows distance and height.
func (m *Manager) AutoDetail() bool { return m.cfg.AutoDetail }

// HeightZoom is the sharpest zoom of use straight below the aircraft; 0
// without automatic detail or a position.
func (m *Manager) HeightZoom() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.cfg.AutoDetail || !m.pos.Valid() {
		return 0
	}
	return heightZoom(m.pos)
}

// writeParts writes a file with holes where no part lies.
func writeParts(path string, parts []tile.Segment, size int64) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	for _, p := range parts {
		if _, err = f.WriteAt(p.Data, p.Off); err != nil {
			break
		}
	}
	if err == nil {
		err = f.Truncate(size)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// readMarker reads a low-detail marker: the levels left out, or ok = false
// for a small file of the older kind, which has its own layout.
func readMarker(path string) (skip int, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	skip, err = strconv.Atoi(strings.TrimSpace(string(b)))
	return skip, err == nil && skip >= 1 && skip <= maxLowSkip
}
