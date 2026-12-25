package live

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// visits remembers when X-Plane last had each 1° square loaded and on how
// many days the aircraft was in or next to it. File dates can't tell: they
// say when a texture was built, so a home airport would be the oldest.
type visits struct {
	path  string
	mu    sync.Mutex
	m     map[Square]visit
	dirty bool
}

type visit struct {
	Last int64 `json:"last"` // unix seconds
	Days int   `json:"days"`
}

const (
	// recentVisit: squares X-Plane had loaded this short before the latest
	// position may still be in use. It outlives a restart of the app.
	recentVisit = 10 * time.Minute
	dayBonus    = 7 * 24 * 3600 // each further day there counts as a week less away
	maxBonus    = 8
)

func loadVisits(path string) *visits {
	v := &visits{path: path, m: map[Square]visit{}}
	b, err := os.ReadFile(path)
	if err != nil {
		return v
	}
	var in map[string]visit
	if json.Unmarshal(b, &in) == nil {
		for name, x := range in {
			var s Square
			if _, err := fmt.Sscanf(name, "%d%d", &s.Lat, &s.Lon); err == nil {
				v.m[s] = x
			}
		}
	}
	return v
}

// note records the aircraft at lat/lon.
func (v *visits) note(now time.Time, lat, lon float64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	here := []Square{squareAt(lat, lon)}
	for _, s := range Window(lat, lon) {
		x := v.m[s]
		if squareDist(s, here) <= 1 && (x.Days == 0 || time.Unix(x.Last, 0).Format(time.DateOnly) != now.Format(time.DateOnly)) {
			x.Days++
		}
		x.Last = now.Unix()
		v.m[s] = x
	}
	v.dirty = true
}

// recent returns the squares X-Plane had loaded last.
func (v *visits) recent() map[Square]bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	var newest int64
	for _, x := range v.m {
		newest = max(newest, x.Last)
	}
	out := map[Square]bool{}
	for s, x := range v.m {
		if newest-x.Last < int64(recentVisit/time.Second) {
			out[s] = true
		}
	}
	return out
}

// score orders squares for deletion, lowest first: the time of the last
// visit, moved up for places flown often. written stands in for a square
// from before visits were recorded.
func (v *visits) score(s Square, written int64) int64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	x, ok := v.m[s]
	if !ok {
		return written
	}
	return x.Last + int64(min(max(x.Days-1, 0), maxBonus))*dayBonus
}

func (v *visits) save() error {
	v.mu.Lock()
	if !v.dirty {
		v.mu.Unlock()
		return nil
	}
	out := make(map[string]visit, len(v.m))
	for s, x := range v.m {
		out[s.String()] = x
	}
	v.dirty = false
	v.mu.Unlock()
	b, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Clean(v.path), b)
}
