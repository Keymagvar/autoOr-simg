package live

import (
	"context"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"autoOr-simg/internal/diskfree"
	"autoOr-simg/internal/xpmesh"
)

// Disk limits are enforced by a janitor goroutine, not on request: the
// FUSE-era cache had a 30 GB setting that only a button applied and grew
// to 133 GB.
const (
	freeCheckEvery = 15 * time.Second
	sizeCheckEvery = time.Minute
	evictTo        = 0.90 // evict down to this share of a limit
	relaxBelow     = 0.80 // scenery use under this share lifts the build horizon
	resumeMargin   = 2 << 30
)

// DiskStats is what the janitor last measured.
type DiskStats struct {
	CacheBytes   int64     `json:"cache_bytes"`
	CacheLimit   int64     `json:"cache_limit"`
	SceneryBytes int64     `json:"scenery_bytes"`
	SceneryLimit int64     `json:"scenery_limit"`
	FreeBytes    uint64    `json:"free_bytes"`
	MinFree      int64     `json:"min_free"`
	CacheFreed   int64     `json:"cache_freed"`          // bytes deleted from the cache this session
	SceneryFreed int64     `json:"scenery_freed"`        // bytes of textures deleted or reverted this session
	HorizonKm    float64   `json:"horizon_km,omitempty"` // textures farther than this wait (scenery budget full)
	Paused       string    `json:"paused,omitempty"`
	MeasuredAt   time.Time `json:"measured_at"`
}

// diskPaused reports whether building is paused for lack of space.
// m.mu must be held.
func (m *Manager) diskPausedLocked() bool { return m.disk.Paused != "" }

// Disk returns the last disk measurement.
func (m *Manager) Disk() DiskStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.disk
}

func (m *Manager) janitor(ctx context.Context) {
	m.enforceSizes()
	free := time.NewTicker(freeCheckEvery)
	size := time.NewTicker(sizeCheckEvery)
	defer free.Stop()
	defer size.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-free.C:
			if m.checkFree() {
				m.enforceSizes() // low on space: free what the limits allow at once
			}
		case <-size.C:
			m.enforceSizes()
		}
	}
}

// checkFree pauses or resumes building on free space; reports whether
// space is low.
func (m *Manager) checkFree() bool {
	free := uint64(math.MaxUint64)
	for _, d := range []string{m.cfg.CacheDir, m.baseDir} {
		if d == "" {
			continue
		}
		if n, err := diskfree.Bytes(d); err == nil && n < free {
			free = n
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.disk.FreeBytes, m.disk.MinFree = free, m.cfg.MinFreeBytes
	low := free < uint64(m.cfg.MinFreeBytes)
	switch {
	case low && m.disk.Paused == "":
		m.disk.Paused = fmt.Sprintf("disk almost full: %.1f GB free, minimum %.0f GB", gb(int64(free)), gb(m.cfg.MinFreeBytes))
		m.cfg.Log.Error("pausing all building and downloads: "+m.disk.Paused, "cache", m.cfg.CacheDir, "packs", m.baseDir)
	case !low && m.disk.Paused != "" && free > uint64(m.cfg.MinFreeBytes+resumeMargin):
		m.disk.Paused = ""
		m.cfg.Log.Info("free disk space back above the minimum; building resumes", "free_gb", fmt.Sprintf("%.1f", gb(int64(free))))
		m.cond.Broadcast()
	}
	return low
}

func gb(b int64) float64 { return float64(b) / (1 << 30) }

// enforceSizes measures the cache and the scenery packs and evicts down
// to their limits.
func (m *Manager) enforceSizes() {
	if m.cfg.CacheDir != "" {
		used, copies, freed := evictCache(m.cfg.CacheDir, m.cfg.CacheLimitBytes)
		if copies > 0 {
			m.cfg.Log.Info("deleted compressed texture copies from the image cache (live mode keeps textures in the pack instead)",
				"freed_gb", fmt.Sprintf("%.2f", gb(copies)))
		}
		if freed > 0 {
			m.cfg.Log.Info("image cache over its limit: deleted oldest images",
				"freed_gb", fmt.Sprintf("%.2f", gb(freed)), "now_gb", fmt.Sprintf("%.2f", gb(used)), "limit_gb", gb(m.cfg.CacheLimitBytes))
		}
		freed += copies
		m.mu.Lock()
		m.disk.CacheBytes, m.disk.CacheLimit = used, m.cfg.CacheLimitBytes
		m.disk.CacheFreed += freed
		m.mu.Unlock()
	}
	m.enforceScenery()
	m.mu.Lock()
	m.disk.MeasuredAt = time.Now()
	m.mu.Unlock()
}

// evictCache deletes the compressed-copy files (unused in live mode) and
// then the oldest files until the directory is under evictTo of limit.
// limit <= 0 means no limit. Returns the bytes left, the bytes of
// compressed copies and empty files removed, and the bytes of images
// evicted for the limit.
func evictCache(dir string, limit int64) (used, copies, freed int64) {
	type f struct {
		path string
		size int64
		mod  int64
	}
	var files []f
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		if strings.HasPrefix(d.Name(), "bc1_") || fi.Size() == 0 {
			if os.Remove(p) == nil {
				copies += fi.Size()
			}
			return nil
		}
		files = append(files, f{p, fi.Size(), fi.ModTime().UnixNano()})
		used += fi.Size()
		return nil
	})
	if limit <= 0 || used <= limit {
		return used, copies, 0
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod < files[j].mod })
	target := int64(float64(limit) * evictTo)
	for _, x := range files {
		if used <= target {
			break
		}
		if os.Remove(x.path) == nil {
			used -= x.size
			freed += x.size
		}
	}
	return used, copies, freed
}

type builtTex struct {
	name    string
	path    string
	size    int64
	mod     int64
	cell    xpmesh.Cell
	opt     xpmesh.Options
	tracked bool
	distKm  float64
	order   float64 // view-weighted distance: behind the aircraft goes first
}

// enforceScenery keeps the photo textures in the base pack under the
// scenery limit. Textures of untracked squares go first (file and .ter
// deleted); then textures of tracked squares farthest from the aircraft
// are turned back into the neutral placeholder (the file must stay: a
// loaded DSF names it) and textures beyond that distance wait.
func (m *Manager) enforceScenery() {
	limit := m.cfg.SceneryLimitBytes
	neutralFi, err := os.Stat(m.neutral)
	if err != nil {
		return
	}
	m.mu.Lock()
	tracked := make([]Square, 0, len(m.squares))
	for s := range m.squares {
		tracked = append(tracked, s)
	}
	pos := m.pos
	m.mu.Unlock()

	var used int64
	var texs []builtTex
	for _, pack := range []string{m.baseDir, m.overlayDir} {
		filepath.WalkDir(pack, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			fi, err := d.Info()
			if err != nil || os.SameFile(fi, neutralFi) {
				return nil
			}
			used += fi.Size()
			if filepath.Dir(p) != filepath.Join(m.baseDir, "textures") || !strings.HasSuffix(p, ".dds") {
				return nil
			}
			name := strings.TrimSuffix(d.Name(), ".dds")
			cell, opt, ok := parseCellName(name)
			if !ok {
				return nil
			}
			w, s, e, n := xpmesh.CellBounds(cell, opt)
			t := builtTex{name: name, path: p, size: fi.Size(), mod: fi.ModTime().UnixNano(), cell: cell, opt: opt}
			for _, sq := range tracked {
				if w < float64(sq.Lon+1) && e > float64(sq.Lon) && s < float64(sq.Lat+1) && n > float64(sq.Lat) {
					t.tracked = true
					break
				}
			}
			if pos.Valid() {
				t.distKm = haversine(pos.Lat, pos.Lon, (s+n)/2, (w+e)/2)
				t.order = weightedKm(pos, (s+n)/2, (w+e)/2)
			}
			texs = append(texs, t)
			return nil
		})
	}
	used += neutralFi.Size()

	m.mu.Lock()
	m.disk.SceneryBytes, m.disk.SceneryLimit = used, limit
	if limit > 0 && used < int64(float64(limit)*relaxBelow) && m.disk.HorizonKm > 0 {
		m.disk.HorizonKm = 0
		m.cfg.Log.Info("scenery use well under its budget; textures at any distance are built again")
		m.cond.Broadcast()
	}
	m.mu.Unlock()
	if limit <= 0 || used <= limit {
		return
	}

	target := int64(float64(limit) * evictTo)
	sort.Slice(texs, func(i, j int) bool {
		a, b := texs[i], texs[j]
		if a.tracked != b.tracked {
			return !a.tracked // untracked first
		}
		if !a.tracked {
			return a.mod < b.mod // oldest first
		}
		return a.order > b.order // farthest first, behind before ahead
	})
	var freed int64
	var horizon float64
	deleted, reverted := 0, 0
	for _, t := range texs {
		if used <= target {
			break
		}
		if t.tracked {
			// A loaded DSF may name it: swap in the neutral file instead.
			tmp := t.path + ".neutral"
			os.Remove(tmp)
			if os.Link(m.neutral, tmp) != nil || os.Rename(tmp, t.path) != nil {
				os.Remove(tmp)
				continue
			}
			if horizon == 0 || t.distKm < horizon {
				horizon = t.distKm
			}
			reverted++
			os.Remove(t.path + lowMarker)
			m.mu.Lock()
			delete(m.texLow, t.name)
			delete(m.texDone, t.name)
			delete(m.texRetry, t.name)
			m.texQueue[t.name] = t.cell
			m.mu.Unlock()
		} else {
			if os.Remove(t.path) != nil {
				continue
			}
			os.Remove(filepath.Join(m.baseDir, "terrain", t.name+".ter"))
			os.Remove(t.path + lowMarker)
			deleted++
			m.mu.Lock()
			delete(m.texLow, t.name)
			delete(m.texDone, t.name)
			delete(m.texRetry, t.name)
			delete(m.texQueue, t.name)
			m.mu.Unlock()
		}
		used -= t.size
		freed += t.size
	}
	m.mu.Lock()
	m.disk.SceneryBytes = used
	m.disk.SceneryFreed += freed
	if horizon > 0 {
		m.disk.HorizonKm = horizon
	}
	m.mu.Unlock()
	m.cfg.Log.Warn("scenery over its budget: freed photo textures",
		"freed_gb", fmt.Sprintf("%.2f", gb(freed)), "deleted_old", deleted, "reverted_far", reverted,
		"now_gb", fmt.Sprintf("%.2f", gb(used)), "budget_gb", gb(limit))
	if horizon > 0 {
		m.cfg.Log.Warn("scenery budget full: textures farther than this wait until space frees up",
			"km", fmt.Sprintf("%.0f", horizon))
	}
}

// parseCellName reads "<row>_<col>_<maptype><zoom>".
func parseCellName(name string) (xpmesh.Cell, xpmesh.Options, bool) {
	parts := strings.SplitN(name, "_", 3)
	if len(parts) != 3 {
		return xpmesh.Cell{}, xpmesh.Options{}, false
	}
	var row, col int
	if _, err := fmt.Sscanf(parts[0]+" "+parts[1], "%d %d", &row, &col); err != nil {
		return xpmesh.Cell{}, xpmesh.Options{}, false
	}
	tail := parts[2]
	i := len(tail)
	for i > 0 && tail[i-1] >= '0' && tail[i-1] <= '9' {
		i--
	}
	var zoom int
	if i == len(tail) || i == 0 {
		return xpmesh.Cell{}, xpmesh.Options{}, false
	}
	fmt.Sscanf(tail[i:], "%d", &zoom)
	if row%16 != 0 || col%16 != 0 {
		return xpmesh.Cell{}, xpmesh.Options{}, false
	}
	return xpmesh.Cell{X: col / 16, Y: row / 16}, xpmesh.Options{Zoom: zoom, Maptype: tail[:i]}, true
}
