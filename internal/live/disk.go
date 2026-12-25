package live

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"autoOr-simg/internal/diskfree"
	"autoOr-simg/internal/tile"
	"autoOr-simg/internal/xpmesh"
)

// The janitor keeps the app's files under one limit (budget.go):
//
//  1. Textures of squares X-Plane has left behind lose their sharp levels.
//     A few thousand sharp textures hold most of the bytes, the ground stays
//     covered, and the photos to sharpen them again are still there.
//  2. Short of room, whole squares go, the ones not visited for longest
//     first, with their photos while there are more than photoShare of them.
//  3. Photos beyond that go last.
//
// Squares with a DSF on disk and those X-Plane had loaded lately keep their
// textures: a DSF names them.
const (
	freeCheckEvery = 15 * time.Second
	trimEvery      = time.Minute
	measureEvery   = 10 * time.Minute // the running total is exact but for files others touch
	trimGap        = 10 * time.Second
	relaxBelow     = 0.80 // use under this share lifts the restrictions again
	resumeMargin   = 2 << 30
	maxTight       = 3
	tightKm        = 5.0 // textures nearer than this never lose detail for lack of room
)

// DiskStats is the disk use and what the janitor did about it.
type DiskStats struct {
	Limit        int64   `json:"limit"` // photos and scenery together
	CacheBytes   int64   `json:"cache_bytes"`
	SceneryBytes int64   `json:"scenery_bytes"`
	FreeBytes    uint64  `json:"free_bytes"`
	MinFree      int64   `json:"min_free"`
	CacheFreed   int64   `json:"cache_freed"`          // bytes of photos deleted this session
	SceneryFreed int64   `json:"scenery_freed"`        // bytes of textures shrunk or deleted this session
	Shrunk       int     `json:"shrunk"`               // textures shrunk this session
	Tight        int     `json:"tight,omitempty"`      // levels of detail distant textures do without for lack of room
	HorizonKm    float64 `json:"horizon_km,omitempty"` // textures farther than this wait (over the limit)
	Paused       string  `json:"paused,omitempty"`
}

// diskPaused reports whether building is paused for lack of space.
// m.mu must be held.
func (m *Manager) diskPausedLocked() bool { return m.disk.Paused != "" }

// Disk returns the disk use.
func (m *Manager) Disk() DiskStats {
	photos, scenery, _ := m.bud.used()
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.disk
	d.CacheBytes, d.SceneryBytes, d.Limit = photos, scenery, max(0, m.cfg.LimitBytes)
	return d
}

func (m *Manager) janitor(ctx context.Context) {
	free := time.NewTicker(freeCheckEvery)
	trim := time.NewTicker(trimEvery)
	measure := time.NewTicker(measureEvery)
	defer free.Stop()
	defer trim.Stop()
	defer measure.Stop()
	defer m.saveVisits()
	var last time.Time
	for {
		wake := m.bud.wake
		if time.Since(last) < trimGap {
			wake = nil // looked just now; the ticker below comes back to it
		}
		select {
		case <-ctx.Done():
			return
		case <-free.C:
			m.checkFree()
		case <-measure.C:
			m.measure()
		case <-wake:
			m.Trim()
			last = time.Now()
		case <-trim.C:
			m.Trim()
			m.saveVisits()
			last = time.Now()
		}
	}
}

func (m *Manager) saveVisits() {
	if err := m.visits.save(); err != nil {
		m.cfg.Log.Warn("list of visited squares not saved", "err", err)
	}
}

// Trim shrinks what X-Plane has left behind and, over trimAt, deletes old
// data. It returns the bytes freed.
func (m *Manager) Trim() int64 {
	m.trimMu.Lock()
	defer m.trimMu.Unlock()
	return m.trimLocked(0)
}

// checkFree pauses or resumes building on free space.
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

func gbs(b int64) string { return fmt.Sprintf("%.2f", gb(b)) }

// measure counts what is on disk. Compressed texture copies of older
// versions, empty files and half-written ones are deleted on the way.
func (m *Manager) measure() {
	m.bud.beginMeasure()
	var photos, scenery, copies int64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if m.cfg.CacheDir == "" {
			return
		}
		walkFiles(m.cfg.CacheDir, func(p string, fi fs.FileInfo) {
			old := time.Since(fi.ModTime()) > time.Minute // not one being written now
			if strings.HasPrefix(fi.Name(), "bc1_") || fi.Size() == 0 && old {
				if os.Remove(p) == nil {
					copies += diskfree.Allocated(fi)
				}
				return
			}
			photos += diskfree.Allocated(fi)
		})
	}()
	for _, pack := range []string{m.baseDir, m.overlayDir} {
		walkFiles(pack, func(p string, fi fs.FileInfo) {
			if strings.HasSuffix(p, ".tmp") && time.Since(fi.ModTime()) > time.Minute {
				os.Remove(p) // left by a run that was killed
				return
			}
			if !m.neutral.is(fi) {
				scenery += diskfree.Allocated(fi)
			}
		})
	}
	scenery += m.neutral.size()
	wg.Wait()
	m.bud.endMeasure(photos, scenery)
	if copies > 0 {
		m.cfg.Log.Info("deleted compressed texture copies from the photo cache", "freed_gb", gbs(copies))
		m.mu.Lock()
		m.disk.CacheFreed += copies
		m.mu.Unlock()
	}
}

func walkFiles(dir string, f func(path string, fi fs.FileInfo)) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			f(p, fi)
		}
		return nil
	})
}

// texFile is a photo texture on disk.
type texFile struct {
	name    string
	path    string
	size    int64 // on disk
	mod     int64
	whole   bool // has the layout of the full texture, whatever part of it is there
	cell    xpmesh.Cell
	touches []Square
	home    Square // its centre's
}

func (m *Manager) textureFiles() []texFile {
	var out []texFile
	whole := int64(wholeDDS.TotalSize)
	walkFiles(filepath.Join(m.baseDir, "textures"), func(p string, fi fs.FileInfo) {
		name, isTex := strings.CutSuffix(fi.Name(), ".dds")
		if !isTex {
			return
		}
		cell, _, ok := parseCellName(name)
		if !ok || m.neutral.is(fi) {
			return
		}
		w, s, e, n := xpmesh.CellBounds(cell)
		out = append(out, texFile{
			name: name, path: p, size: diskfree.Allocated(fi), mod: fi.ModTime().Unix(), whole: fi.Size() == whole,
			cell: cell, touches: touched(w, s, e, n), home: squareAt((s+n)/2, (w+e)/2),
		})
	})
	return out
}

func squareAt(lat, lon float64) Square {
	return Square{int(math.Floor(lat)), wrapLon(int(math.Floor(lon)))}
}

// touched lists the squares an area lies in.
func touched(w, s, e, n float64) (out []Square) {
	const eps = 1e-9 // an edge on the line belongs to one side
	for la := int(math.Floor(s + eps)); la <= int(math.Floor(n-eps)); la++ {
		for lo := int(math.Floor(w + eps)); lo <= int(math.Floor(e-eps)); lo++ {
			out = append(out, Square{la, wrapLon(lo)})
		}
	}
	return out
}

func anyIn(sq []Square, set map[Square]bool) bool {
	for _, s := range sq {
		if set[s] {
			return true
		}
	}
	return false
}

// trimLocked does the work of Trim and makes room for need more bytes.
// m.trimMu must be held.
func (m *Manager) trimLocked(need int64) (freed int64) {
	texs := m.textureFiles()
	recent := m.visits.recent()
	freed = m.shrinkLeftBehind(texs, recent)

	photos, scenery, limit := m.bud.used()
	used := photos + scenery
	if limit <= 0 {
		return freed
	}
	if float64(used) < float64(limit)*relaxBelow {
		m.relax()
	}
	if float64(used+need) <= float64(limit)*trimAt {
		return freed
	}
	over := used + need - int64(float64(limit)*trimTo)
	freed += m.deleteOld(texs, recent, over, photos-int64(float64(limit)*photoShare))
	if photos, scenery, _ = m.bud.used(); photos+scenery > limit {
		freed += m.revertFar(photos + scenery - int64(float64(limit)*trimAt)) // the limit was lowered
	}
	return freed
}

// wholeDDS is the layout of a full texture.
var wholeDDS = tile.NewDDS(4096, 4096, nil, nil)

// shrinkLeftBehind rewrites sharp textures as the smallest kind, once
// X-Plane has unloaded the squares they lie in.
func (m *Manager) shrinkLeftBehind(texs []texFile, recent map[Square]bool) (freed int64) {
	if runtime.GOOS == "windows" {
		return 0 // files have no holes there, so nothing would be saved
	}
	m.mu.Lock()
	keep := map[Square]bool{}
	for s := range recent {
		keep[s] = true
	}
	if m.pos.Valid() {
		for _, s := range Window(m.pos.Lat, m.pos.Lon) {
			keep[s] = true
		}
		for _, s := range m.aheadWindow() {
			keep[s] = true
		}
		if m.route != nil {
			for _, s := range m.route.ahead(m.pos, maxRouteSquares) {
				keep[s] = true
			}
		}
	} else if len(recent) == 0 {
		m.mu.Unlock()
		return 0 // no telling where X-Plane is
	}
	m.mu.Unlock()

	small := wholeDDS.TotalSize - wholeDDS.Mipmaps[maxLowSkip-1].StartPos
	n := 0
	for i := range texs {
		t := &texs[i]
		if !t.whole || t.size <= blocks(int64(small))+4*blockSize || anyIn(t.touches, keep) {
			continue
		}
		m.mu.Lock()
		_, queued := m.texQueue[t.name]
		had, low := m.texLow[t.name]
		done := m.texDone[t.name]
		if queued || m.texBuilding[t.name] || m.wantSkipLocked(t.cell) < maxLowSkip-1 {
			m.mu.Unlock()
			continue
		}
		delete(m.texLow, t.name) // out of the workers' hands meanwhile
		delete(m.texDone, t.name)
		m.mu.Unlock()

		before := m.takes(t.path)
		err := shrinkTexture(t.path)

		m.mu.Lock()
		switch {
		case err != nil && done:
			m.texDone[t.name] = true
		case err != nil && low:
			m.texLow[t.name] = had
		case done || low:
			m.texLow[t.name] = lowTex{t.cell, maxLowSkip}
		}
		m.mu.Unlock()
		if err != nil {
			m.cfg.Log.Warn("texture not shrunk", "texture", t.name, "err", err)
			continue
		}
		now := m.takes(t.path)
		m.bud.settle(0, 0, now-before)
		freed += before - now
		t.size = now
		n++
	}
	if n > 0 {
		m.mu.Lock()
		m.disk.SceneryFreed += freed
		m.disk.Shrunk += n
		m.mu.Unlock()
		m.cfg.Log.Info("shrank textures X-Plane has left behind", "textures", n, "freed_gb", gbs(freed))
	}
	return freed
}

// shrinkTexture leaves out the sharpest levels of a whole-layout texture.
// The first one kept is real where a fresh low-detail build has a stand-in.
// The file is replaced, not cut: X-Plane may still have the old one open.
func shrinkTexture(path string) error {
	from := int64(wholeDDS.Mipmaps[maxLowSkip-1].StartPos)
	head, tail := make([]byte, wholeDDS.Mipmaps[0].StartPos), make([]byte, int64(wholeDDS.TotalSize)-from)
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	_, err = f.ReadAt(head, 0)
	if err == nil {
		_, err = f.ReadAt(tail, from)
	}
	f.Close()
	if err != nil {
		return err
	}
	old, oldErr := os.ReadFile(path + lowMarker)
	// marker first: a crash in between leaves it marked low
	if err := os.WriteFile(path+lowMarker, strconv.AppendInt(nil, maxLowSkip, 10), 0o644); err != nil {
		return err
	}
	err = writeParts(path, []tile.Segment{{Off: 0, Data: head}, {Off: from, Data: tail}}, int64(wholeDDS.TotalSize))
	if err != nil {
		if oldErr == nil {
			os.WriteFile(path+lowMarker, old, 0o644)
		} else {
			os.Remove(path + lowMarker)
		}
	}
	return err
}

// oldSquare is what a square has on disk.
type oldSquare struct {
	Square
	texs    []*texFile
	size    int64
	photos  int64
	written int64
	score   int64
	kept    bool // its textures may be in use
}

// deleteOld frees over bytes: squares not visited for longest first.
// sparePhotos is by how much the photos exceed their share.
func (m *Manager) deleteOld(texs []texFile, recent map[Square]bool, over, sparePhotos int64) (freed int64) {
	m.mu.Lock()
	kept := map[Square]bool{}
	for s := range m.squares {
		kept[s] = true
	}
	m.mu.Unlock()
	for s := range recent {
		kept[s] = true
	}
	by := map[Square]*oldSquare{}
	at := func(s Square) *oldSquare {
		o := by[s]
		if o == nil {
			o = &oldSquare{Square: s, kept: kept[s]}
			by[s] = o
		}
		return o
	}
	for i := range texs {
		t := &texs[i]
		o := at(t.home)
		o.written = max(o.written, t.mod)
		if !anyIn(t.touches, kept) {
			o.texs = append(o.texs, t)
			o.size += t.size + blockSize // and its .ter
		}
	}
	if m.cfg.CacheDir != "" {
		walkFiles(m.cfg.CacheDir, func(p string, fi fs.FileInfo) {
			if s, ok := photoSquare(fi.Name()); ok {
				o := at(s)
				o.photos += diskfree.Allocated(fi)
				o.written = max(o.written, fi.ModTime().Unix())
			}
		})
	}
	order := make([]*oldSquare, 0, len(by))
	for _, o := range by {
		o.score = m.visits.score(o.Square, o.written)
		order = append(order, o)
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if a.kept != b.kept {
			return !a.kept
		}
		if a.score != b.score {
			return a.score < b.score
		}
		return a.Lat < b.Lat || a.Lat == b.Lat && a.Lon < b.Lon
	})

	left := over
	drop := map[Square]bool{} // photos to delete
	var names []string
	for _, o := range order {
		if left <= 0 {
			break
		}
		if o.kept {
			continue
		}
		if len(o.texs) > 0 {
			got := m.deleteTextures(o.texs)
			left -= got
			freed += got
			names = append(names, o.String())
		}
		if left > 0 && o.photos > 0 && sparePhotos > 0 {
			drop[o.Square] = true
			left -= o.photos
			sparePhotos -= o.photos
		}
	}
	for _, o := range order {
		if left <= 0 {
			break
		}
		if o.photos > 0 && !drop[o.Square] {
			drop[o.Square] = true
			left -= o.photos
		}
	}
	scenery := freed
	var photos int64
	if len(drop) > 0 {
		walkFiles(m.cfg.CacheDir, func(p string, fi fs.FileInfo) {
			if s, ok := photoSquare(fi.Name()); ok && drop[s] && os.Remove(p) == nil {
				photos += diskfree.Allocated(fi)
			}
		})
		m.bud.settle(0, -photos, 0)
		freed += photos
	}
	if freed > 0 {
		m.mu.Lock()
		m.disk.SceneryFreed += scenery
		m.disk.CacheFreed += photos
		m.mu.Unlock()
		p, s, l := m.bud.used()
		m.cfg.Log.Info("disk limit near: deleted the squares not visited for longest",
			"scenery_of", strings.Join(names, " "), "scenery_gb", gbs(scenery), "photos_of_squares", len(drop), "photos_gb", gbs(photos),
			"now_gb", gbs(p+s), "limit_gb", gbs(l))
	}
	return freed
}

// deleteTextures removes textures with their .ter files. Each is checked
// again under the lock: the aircraft may have turned back, and then a DSF
// is about to name it.
func (m *Manager) deleteTextures(texs []*texFile) (freed int64) {
	for _, t := range texs {
		m.mu.Lock()
		used := m.texBuilding[t.name]
		for _, s := range t.touches {
			used = used || m.squares[s] != nil
		}
		if !used {
			ter := filepath.Join(m.baseDir, "terrain", t.name+".ter")
			size := m.takes(t.path) + m.takes(ter)
			// the .ter first: one without its texture would be an error in X-Plane
			if err := os.Remove(ter); err == nil || errors.Is(err, fs.ErrNotExist) {
				if os.Remove(t.path) == nil {
					os.Remove(t.path + lowMarker)
					m.forgetLocked(t.name)
					m.bud.settle(0, 0, -size)
					freed += size
				}
			}
		}
		m.mu.Unlock()
	}
	return freed
}

func (m *Manager) forgetLocked(name string) {
	delete(m.texLow, name)
	delete(m.texDone, name)
	delete(m.texRetry, name)
	delete(m.texQueue, name)
	delete(m.recolor, name)
}

// revertFar is the last resort, for a limit lowered below what the squares
// in use take: the textures farthest from the aircraft turn back into the
// placeholder (the file must stay: a loaded DSF names it), and textures
// beyond that distance wait.
func (m *Manager) revertFar(over int64) (freed int64) {
	m.mu.Lock()
	pos := m.pos
	m.mu.Unlock()
	texs := m.textureFiles()
	dist := make(map[string]float64, len(texs))
	for _, t := range texs {
		w, s, e, n := xpmesh.CellBounds(t.cell)
		dist[t.name] = haversine(pos.Lat, pos.Lon, (s+n)/2, (w+e)/2)
	}
	sort.Slice(texs, func(i, j int) bool { return dist[texs[i].name] > dist[texs[j].name] })
	n, horizon := 0, 0.0
	for _, t := range texs {
		if freed >= over {
			break
		}
		m.mu.Lock()
		if !m.texBuilding[t.name] {
			tmp, size := t.path+".neutral", m.takes(t.path)
			os.Remove(tmp)
			if m.linkNeutral(tmp) == nil && os.Rename(tmp, t.path) == nil {
				os.Remove(t.path + lowMarker)
				m.forgetLocked(t.name)
				m.texQueue[t.name] = t.cell
				m.bud.settle(0, 0, -size)
				freed += size
				horizon = dist[t.name]
				n++
			} else {
				os.Remove(tmp)
			}
		}
		m.mu.Unlock()
	}
	if n == 0 {
		return 0
	}
	m.mu.Lock()
	m.disk.SceneryFreed += freed
	m.disk.HorizonKm = horizon
	m.mu.Unlock()
	m.cfg.Log.Warn("disk limit is too low for the area in use: far textures turned back into placeholders and wait",
		"textures", n, "freed_gb", gbs(freed), "beyond_km", fmt.Sprintf("%.0f", horizon))
	return freed
}

// tighten makes distant textures do with less detail: a write found no
// room and nothing old is left to delete.
func (m *Manager) tighten() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.disk.Tight >= maxTight || time.Since(m.tightAt) < 30*time.Second {
		return
	}
	m.disk.Tight++
	m.tightAt = time.Now()
	m.cfg.Log.Warn("disk limit reached and nothing old is left to delete: distant textures are built less sharp", "levels", m.disk.Tight)
}

func (m *Manager) relax() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.disk.Tight == 0 && m.disk.HorizonKm == 0 {
		return
	}
	m.disk.Tight, m.disk.HorizonKm = 0, 0
	m.cfg.Log.Info("well under the disk limit again: distant textures at their usual detail")
}

// photoSquare is the square of a photo, from "<col>_<row>_<zoom>_<maptype>.jpg".
func photoSquare(name string) (Square, bool) {
	var v [3]int
	rest := name
	for i := range v {
		num, tail, ok := strings.Cut(rest, "_")
		n, err := strconv.Atoi(num)
		if !ok || err != nil {
			return Square{}, false
		}
		v[i], rest = n, tail
	}
	if v[2] < 0 || v[2] > 24 || !strings.HasSuffix(rest, ".jpg") {
		return Square{}, false
	}
	size := math.Exp2(float64(v[2]))
	lon := (float64(v[0])+0.5)/size*360 - 180
	lat := math.Atan(math.Sinh(math.Pi*(1-2*(float64(v[1])+0.5)/size))) * 180 / math.Pi
	return squareAt(lat, lon), true
}

// parseCellName reads "<row>_<col>_<maptype><zoom>".
func parseCellName(name string) (c xpmesh.Cell, maptype string, ok bool) {
	parts := strings.SplitN(name, "_", 3)
	if len(parts) != 3 {
		return xpmesh.Cell{}, "", false
	}
	row, err1 := strconv.Atoi(parts[0])
	col, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return xpmesh.Cell{}, "", false
	}
	tail := parts[2]
	i := len(tail)
	for i > 0 && tail[i-1] >= '0' && tail[i-1] <= '9' {
		i--
	}
	if i == len(tail) || i == 0 {
		return xpmesh.Cell{}, "", false
	}
	zoom, _ := strconv.Atoi(tail[i:])
	if row%16 != 0 || col%16 != 0 {
		return xpmesh.Cell{}, "", false
	}
	return xpmesh.Cell{X: col / 16, Y: row / 16, Zoom: zoom}, tail[:i], true
}
