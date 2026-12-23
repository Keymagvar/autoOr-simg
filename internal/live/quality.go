package live

import (
	"sort"

	"autoOr-simg/internal/xpmesh"
)

// Quality of a texture file.
const (
	QualityNone = 0 // grey placeholder
	QualityLow  = 1 // low-detail build
	QualityFull = 2 // every pixel of its zoom
)

// ZoomProgress counts the textures of one zoom near the aircraft.
type ZoomProgress struct {
	Zoom, Needed, Full int
}

// NearTexture is one texture near the aircraft.
type NearTexture struct {
	W, S, E, N    float64
	Zoom, Quality int
}

// Progress is how far the textures are, per quality.
type Progress struct {
	Near     []ZoomProgress // within FullDetailKm, wanted at full detail; sharpest first
	Textures []NearTexture  // the same textures one by one
	// Farther away low detail is enough (full counts as well).
	FarNeeded, FarBuilt int
}

// Progress counts every texture once, also those that two squares share.
func (m *Manager) Progress() Progress {
	m.mu.Lock()
	defer m.mu.Unlock()
	var p Progress
	seen := map[xpmesh.Cell]bool{}
	zooms := map[int]*ZoomProgress{}
	for _, e := range m.squares {
		for _, c := range e.cells {
			if seen[c] {
				continue
			}
			name := c.Name(m.cfg.Opt)
			q := QualityNone
			if m.texDone[name] {
				q = QualityFull
			} else if _, low := m.texLow[name]; low {
				q = QualityLow
			} else if _, queued := m.texQueue[name]; e.routeOnly && !queued {
				continue // outside the flight plan's corridor: not wanted yet
			}
			seen[c] = true
			w, s, ea, n := xpmesh.CellBounds(c)
			if !m.pos.Valid() || haversine(m.pos.Lat, m.pos.Lon, (s+n)/2, (w+ea)/2) >= FullDetailKm {
				p.FarNeeded++
				if q != QualityNone {
					p.FarBuilt++
				}
				continue
			}
			z := zooms[c.Zoom]
			if z == nil {
				z = &ZoomProgress{Zoom: c.Zoom}
				zooms[c.Zoom] = z
			}
			z.Needed++
			if q == QualityFull {
				z.Full++
			}
			p.Textures = append(p.Textures, NearTexture{w, s, ea, n, c.Zoom, q})
		}
	}
	for _, z := range zooms {
		p.Near = append(p.Near, *z)
	}
	sort.Slice(p.Near, func(i, j int) bool { return p.Near[i].Zoom > p.Near[j].Zoom })
	return p
}
