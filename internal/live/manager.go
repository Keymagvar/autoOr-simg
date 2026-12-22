package live

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"autoOr-simg/internal/dsf"
	"autoOr-simg/internal/scenery"
	"autoOr-simg/internal/tile"
	"autoOr-simg/internal/xpmesh"
	"autoOr-simg/internal/xpudp"
)

// Pack folder names under Custom Scenery.
const (
	BasePack    = "z_xp_live"
	OverlayPack = "y_xp_live_overlays"
)

const (
	// Ring is how many squares beyond X-Plane's window are built ahead.
	Ring = 1
	// Keep is how far beyond the window a square's DSFs stay on disk.
	Keep = 2
	// lookAheadMin is how far ahead along the track the wanted block is
	// also computed, so the next column is ready before X-Plane shifts.
	lookAheadMin = 10.0
	// lookAheadMaxKm caps that distance (about 10 minutes at 480 kt).
	lookAheadMaxKm = 150.0
	// FullDetailKm: textures nearer than this are built at full detail;
	// farther ones first get a low-detail build (lowSkip zoom levels
	// down: 16 downloads instead of 256) and are upgraded when the
	// aircraft comes this near. X-Plane shows the sharpest level only
	// within roughly 13 km.
	FullDetailKm = 15.0
	lowSkip      = 2
	maxLowSkip   = 4      // a texture is one image then; the tile package goes no lower
	lowMarker    = ".low" // empty file next to a low-detail .dds
)

// State of a square.
type State string

const (
	Queued   State = "queued"
	Building State = "building"
	Ready    State = "ready"
	NoSource State = "none"   // no Global Scenery DSF installed for it (ocean, or region not installed)
	Failed   State = "failed" // build error; retried later
)

// SquareStatus is one square's state, for the UI.
type SquareStatus struct {
	Lat, Lon      int
	State         State
	Textures      int // textures this square names
	TexturesBuilt int
	RouteOnly     bool          `json:",omitempty"` // pre-built for the flight plan
	Error         string        `json:",omitempty"`
	BuildTime     time.Duration `json:",omitempty"`
}

// Config for a Manager.
type Config struct {
	XPlanePath    string // X-Plane 12 folder
	CustomScenery string // where the packs go; default <XPlanePath>/Custom Scenery
	Opt           xpmesh.Options
	Workers       int    // squares built at once (default 2)
	Textures      string // "neutral": grey placeholders only; "full": download every texture at full size
	TexWorkers    int    // textures built at once in "full" mode (default 4)
	CacheDir      string // imagery chunk cache
	FetchThreads  int    // shared chunk download pool (default 32)
	Ring          int    // squares built beyond X-Plane's window (default Ring)
	// Disk limits (enforced by the janitor). <= 0 means no limit, except
	// MinFreeBytes which defaults to 10 GB.
	CacheLimitBytes   int64 // image chunk cache
	SceneryLimitBytes int64 // photo textures and DSFs in the packs
	MinFreeBytes      int64 // pause everything below this much free space
	Log               *slog.Logger
}

type sqEntry struct {
	status   SquareStatus
	cells    []xpmesh.Cell
	failedAt time.Time
	// refresh: found on disk at start (Ready, but its texture list is
	// unknown); rebuilt in the background once nothing is Queued.
	refresh bool
	// routeOnly: wanted only for the flight plan, not near the aircraft;
	// only its textures in the route corridor are built.
	routeOnly bool
	// writtenAt: when its DSFs were last written with new content (a
	// refresh that rewrites the same content leaves it alone).
	writtenAt  time.Time
	refreshing bool
}

// Manager follows the aircraft and keeps the squares around it built.
type Manager struct {
	cfg        Config
	baseDir    string
	overlayDir string
	neutral    string

	mu       sync.Mutex
	cond     *sync.Cond
	squares  map[Square]*sqEntry
	pos      xpudp.Position
	texQueue map[string]xpmesh.Cell // texture name -> cell, waiting for a build
	texDone  map[string]bool
	texLow   map[string]xpmesh.Cell // low-detail built; upgraded within FullDetailKm
	route    *Route
	texRetry map[string]time.Time // degraded textures, rebuilt after this time
	texBusy  int
	built    int64 // textures written this session
	degraded int64 // of which with stand-in chunks (queued again)

	cacher *tile.Cacher
	disk   DiskStats
}

// New prepares the packs (folders, neutral texture, scenery_packs.ini).
func New(cfg Config) (*Manager, error) {
	if cfg.Workers <= 0 {
		cfg.Workers = 2
	}
	if cfg.TexWorkers <= 0 {
		cfg.TexWorkers = 4
	}
	if cfg.Textures == "" {
		cfg.Textures = "neutral"
	}
	if cfg.FetchThreads <= 0 {
		cfg.FetchThreads = 128
	}
	if cfg.Ring <= 0 {
		cfg.Ring = Ring
	}
	if cfg.MinFreeBytes <= 0 {
		cfg.MinFreeBytes = 10 << 30
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	cs := cfg.CustomScenery
	if cs == "" {
		cs = filepath.Join(cfg.XPlanePath, "Custom Scenery")
	}
	if _, err := os.Stat(filepath.Join(cfg.XPlanePath, "Global Scenery")); err != nil {
		return nil, fmt.Errorf("not an X-Plane 12 folder (no Global Scenery): %s", cfg.XPlanePath)
	}
	m := &Manager{
		cfg:        cfg,
		baseDir:    filepath.Join(cs, BasePack),
		overlayDir: filepath.Join(cs, OverlayPack),
		squares:    map[Square]*sqEntry{},
		texQueue:   map[string]xpmesh.Cell{},
		texDone:    map[string]bool{},
		texLow:     map[string]xpmesh.Cell{},
		texRetry:   map[string]time.Time{},
	}
	m.cond = sync.NewCond(&m.mu)
	if _, err := os.Stat(m.baseDir); errors.Is(err, fs.ErrNotExist) {
		cfg.Log.Warn("creating the live scenery packs; if X-Plane is already running, restart it once so it lists them",
			"base", m.baseDir, "overlay", m.overlayDir)
	}
	for _, d := range []string{
		filepath.Join(m.baseDir, "Earth nav data"), filepath.Join(m.baseDir, "terrain"),
		filepath.Join(m.baseDir, "textures"), filepath.Join(m.overlayDir, "Earth nav data"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	if m.cfg.Opt.FineZoom > m.cfg.Opt.Zoom && m.cfg.Opt.Fine == nil {
		t0 := time.Now()
		if ap, err := LoadAirports(cfg.XPlanePath, cs); err != nil {
			cfg.Log.Warn("airports get no sharper imagery", "err", err)
		} else {
			m.cfg.Opt.Fine = ap.Near
			cfg.Log.Info("airports get sharper imagery", "airports", ap.Count, "zoom", m.cfg.Opt.FineZoom,
				"elsewhere", m.cfg.Opt.Zoom, "took", time.Since(t0).Round(time.Millisecond))
		}
	}
	m.neutral = filepath.Join(m.baseDir, "textures", "_neutral.dds")
	if err := writeNeutral(m.neutral); err != nil {
		return nil, err
	}
	// Overlay first: each registration is appended, so the overlay lands
	// above the base mesh.
	for _, p := range []string{OverlayPack, BasePack} {
		if err := scenery.EnsureSceneryPackRegistered(cs, p); err != nil {
			return nil, err
		}
	}
	m.adoptExisting()
	if cfg.Textures == "full" {
		if err := os.MkdirAll(cfg.CacheDir, 0o755); err != nil {
			return nil, err
		}
		// Whole textures are built and kept on disk: wait long for slow
		// chunks rather than bake a stand-in, and never drop zoom under load.
		tile.SetPerformanceMode("off")
		tile.SetBC1Cache(false) // the pack keeps every finished texture
		m.cacher = tile.NewCacher(cfg.CacheDir, cfg.TexWorkers*4, 30*time.Second, cfg.TexWorkers, cfg.TexWorkers*4, cfg.FetchThreads)
	}
	return m, nil
}

// adoptExisting marks squares already on disk (from an earlier run) ready.
func (m *Manager) adoptExisting() {
	root := filepath.Join(m.baseDir, "Earth nav data")
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".dsf" {
			return nil
		}
		var s Square
		if _, e := fmt.Sscanf(filepath.Base(p), "%d%d.dsf", &s.Lat, &s.Lon); e == nil {
			en := &sqEntry{status: SquareStatus{Lat: s.Lat, Lon: s.Lon, State: Ready}, refresh: true}
			if fi, err := d.Info(); err == nil {
				en.writtenAt = fi.ModTime()
			}
			m.squares[s] = en
		}
		return nil
	})
}

// Update gives the manager the aircraft's latest position: it queues the
// squares that must exist and drops those left far behind.
func (m *Manager) Update(p xpudp.Position) {
	if !p.Valid() {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pos = p
	m.updateLocked()
}

// SetRoute loads (or with nil clears) the flight plan. Squares along it
// are built ahead of time; with no position yet, from the departure.
func (m *Manager) SetRoute(r *Route) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.route = r
	if r != nil && !m.pos.Valid() {
		m.cfg.Log.Info("no aircraft position yet: building from the flight plan's departure")
		m.pos = xpudp.Position{Lat: r.Points[0].Lat, Lon: r.Points[0].Lon, At: time.Now()}
	}
	if m.pos.Valid() {
		m.updateLocked()
	}
}

// WindowState reports on X-Plane's loaded area around lat/lon: whether
// every square in it is settled (ready, no source DSF, or failed) and
// the newest time one of their DSFs was written.
func (m *Manager) WindowState(lat, lon float64) (settled bool, newest time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	settled = true
	for _, s := range Window(lat, lon) {
		e := m.squares[s]
		if e == nil {
			settled = false
			continue
		}
		switch e.status.State {
		case Queued, Building:
			settled = false
		}
		if e.writtenAt.After(newest) {
			newest = e.writtenAt
		}
	}
	return settled, newest
}

// Route returns the loaded flight plan, or nil.
func (m *Manager) Route() *Route {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.route
}

func (m *Manager) updateLocked() {
	p := m.pos
	want := map[Square]bool{}
	for _, s := range Wanted(p.Lat, p.Lon, m.cfg.Ring) {
		want[s] = true
	}
	win := Window(p.Lat, p.Lon)
	var ahead []Square
	// also the block where the aircraft will be in lookAheadMin minutes
	if p.GSms > 30 {
		dist := math.Min(p.GSms*60*lookAheadMin/1000, lookAheadMaxKm)
		alat, alon := Project(p.Lat, p.Lon, p.TrackDeg, dist)
		ahead = Window(alat, alon)
		for _, s := range ahead {
			want[s] = true
		}
	}
	routeWant := map[Square]bool{}
	if m.route != nil {
		for _, s := range m.route.ahead(p, maxRouteSquares) {
			if !want[s] {
				routeWant[s] = true
			}
		}
	}
	for s := range want {
		e := m.squares[s]
		switch {
		case e == nil:
			m.squares[s] = &sqEntry{status: SquareStatus{Lat: s.Lat, Lon: s.Lon, State: Queued}}
		case e.status.State == Failed && time.Since(e.failedAt) > 30*time.Second:
			e.status.State = Queued
		}
		if e != nil && e.routeOnly {
			// the aircraft is near now: all its textures are wanted
			e.routeOnly = false
			if e.status.State == Ready && m.cfg.Textures == "full" {
				for _, c := range e.cells {
					n := c.Name(m.cfg.Opt)
					if _, low := m.texLow[n]; !m.texDone[n] && !low {
						m.texQueue[n] = c
					}
				}
			}
		}
	}
	for s := range routeWant {
		want[s] = true
		e := m.squares[s]
		switch {
		case e == nil:
			m.squares[s] = &sqEntry{status: SquareStatus{Lat: s.Lat, Lon: s.Lon, State: Queued}, routeOnly: true}
		case e.status.State == Failed && time.Since(e.failedAt) > 30*time.Second:
			e.status.State = Queued
		}
	}
	for s, e := range m.squares {
		if want[s] || e.status.State == Building {
			continue
		}
		if squareDist(s, win) > Keep && (ahead == nil || squareDist(s, ahead) > Keep) {
			if e.status.State == Ready {
				m.dropFiles(s)
			}
			delete(m.squares, s)
		}
	}
	m.cond.Broadcast()
}

// dropFiles removes a square's DSFs (base first). Its .ter files and
// texture names stay: neighbours may share them, and they are cheap.
func (m *Manager) dropFiles(s Square) {
	for _, d := range []string{m.baseDir, m.overlayDir} {
		if err := os.Remove(filepath.Join(d, s.DSFRel())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			m.cfg.Log.Warn("drop square", "square", s.String(), "err", err)
		}
	}
	m.cfg.Log.Info("square dropped", "square", s.String())
}

// EvictIdle drops idle tiles from the imagery cache's memory (memory watchdog).
func (m *Manager) EvictIdle() int {
	if m.cacher == nil {
		return 0
	}
	return m.cacher.ForceEvictIdle()
}

// BaseDir is the base pack folder.
func (m *Manager) BaseDir() string { return m.baseDir }

// Idle reports whether no square is queued or building.
func (m *Manager) Idle() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.squares {
		if e.status.State == Queued || e.status.State == Building {
			return false
		}
	}
	return m.cfg.Textures != "full" || len(m.texQueue) == 0
}

// TextureStats are the texture pipeline counters.
type TextureStats struct {
	Queued   int   `json:"queued"`
	Low      int   `json:"low"` // built at low detail, upgraded when near
	Building int   `json:"building"`
	Done     int   `json:"done"`
	Built    int64 `json:"built_session"`
	Degraded int64 `json:"degraded_session"`
}

// Textures returns the texture counters.
func (m *Manager) Textures() TextureStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	return TextureStats{Queued: len(m.texQueue), Low: len(m.texLow), Building: m.texBusy, Done: len(m.texDone), Built: m.built, Degraded: m.degraded}
}

// Snapshot returns every tracked square and the last position.
func (m *Manager) Snapshot() ([]SquareStatus, xpudp.Position) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]SquareStatus, 0, len(m.squares))
	for _, e := range m.squares {
		st := e.status
		st.RouteOnly = e.routeOnly
		if len(e.cells) > 0 {
			st.TexturesBuilt = 0
			for _, c := range e.cells {
				n := c.Name(m.cfg.Opt)
				if _, low := m.texLow[n]; m.texDone[n] || low {
					st.TexturesBuilt++
				}
			}
		}
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Lat != out[j].Lat {
			return out[i].Lat > out[j].Lat
		}
		return out[i].Lon < out[j].Lon
	})
	return out, m.pos
}

// next picks the queued square nearest the aircraft, waiting for one.
func (m *Manager) next(ctx context.Context) (Square, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for {
		if ctx.Err() != nil {
			return Square{}, false
		}
		if m.diskPausedLocked() {
			m.cond.Wait()
			continue
		}
		best, bestD, found := Square{}, math.Inf(1), false
		for s, e := range m.squares {
			if e.status.State != Queued {
				continue
			}
			clat, clon := s.Centre()
			if d := DistanceKm(m.pos.Lat, m.pos.Lon, s) * m.factorLocked(clat, clon); d < bestD {
				best, bestD, found = s, d, true
			}
		}
		if found {
			m.squares[best].status.State = Building
			return best, true
		}
		// Nothing new to build: rebuild squares adopted from disk, so
		// their textures get queued (the old DSF stays live meanwhile).
		for s, e := range m.squares {
			if e.refresh && e.status.State == Ready && m.pos.Valid() {
				if d := DistanceKm(m.pos.Lat, m.pos.Lon, s); d < bestD {
					best, bestD, found = s, d, true
				}
			}
		}
		if found {
			m.squares[best].refresh = false
			m.squares[best].refreshing = true
			m.squares[best].status.State = Building // not dropped mid-write
			return best, true
		}
		m.cond.Wait()
	}
}

// Run builds squares (and, in "full" mode, textures) until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	go func() { <-ctx.Done(); m.mu.Lock(); m.cond.Broadcast(); m.mu.Unlock() }()
	var wg sync.WaitGroup
	m.checkFree() // before any worker starts, so a full disk blocks the first build too
	wg.Add(1)
	go func() { defer wg.Done(); m.janitor(ctx) }()
	for range m.cfg.Workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				s, ok := m.next(ctx)
				if !ok {
					return
				}
				m.buildSquare(s)
			}
		}()
	}
	if m.cfg.Textures == "full" {
		for range m.cfg.TexWorkers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				m.textureWorker(ctx)
			}()
		}
	}
	wg.Wait()
	if m.cacher != nil {
		m.cacher.Shutdown()
	}
}

func (m *Manager) setState(s Square, f func(e *sqEntry)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.squares[s]; e != nil {
		f(e)
	}
	m.cond.Broadcast()
}

// buildSquare writes one square: .ter files and texture names first, then
// the overlay DSF, then the base DSF last, each by rename, so X-Plane never
// opens a DSF naming files that are not there yet.
func (m *Manager) buildSquare(s Square) {
	t0 := time.Now()
	log := m.cfg.Log.With("square", s.String())
	src := filepath.Join(m.cfg.XPlanePath, "Global Scenery", "X-Plane 12 Global Scenery", s.DSFRel())
	if _, err := os.Stat(src); errors.Is(err, fs.ErrNotExist) {
		m.setState(s, func(e *sqEntry) { e.status.State = NoSource })
		log.Info("no Global Scenery DSF: left to X-Plane")
		return
	}
	fail := func(err error) {
		log.Error("square failed", "err", err)
		m.setState(s, func(e *sqEntry) {
			e.status.State, e.status.Error, e.failedAt = Failed, err.Error(), time.Now()
			e.refreshing = false
		})
	}
	d, err := dsf.ReadFile(src)
	if err != nil {
		fail(fmt.Errorf("read: %w", err))
		return
	}
	res, err := xpmesh.Retexture(d, s.Lon, s.Lat, m.cfg.Opt)
	if err != nil {
		fail(fmt.Errorf("retexture: %w", err))
		return
	}
	for _, c := range res.Cells {
		if err := m.placeCell(c); err != nil {
			fail(err)
			return
		}
	}
	if err := writeAtomic(filepath.Join(m.overlayDir, s.DSFRel()), res.Overlay.Bytes()); err != nil {
		fail(err)
		return
	}
	dst, base := filepath.Join(m.baseDir, s.DSFRel()), res.Base.Bytes()
	old, _ := os.ReadFile(dst)
	changed := !bytes.Equal(old, base) // e.g. adopted from a run with other zooms
	if err := writeAtomic(dst, base); err != nil {
		fail(err)
		return
	}
	took := time.Since(t0)
	m.mu.Lock()
	if e := m.squares[s]; e != nil {
		e.status.State, e.status.Error = Ready, ""
		if !e.refreshing || changed {
			e.writtenAt = time.Now()
		}
		e.refreshing = false
		e.status.Textures = len(res.Cells)
		e.status.BuildTime = took
		e.cells = res.Cells
	}
	if m.cfg.Textures == "full" {
		e := m.squares[s]
		corridor := e != nil && e.routeOnly && m.route != nil
		for _, c := range res.Cells {
			n := c.Name(m.cfg.Opt)
			if _, low := m.texLow[n]; m.texDone[n] || low {
				continue
			}
			if corridor {
				w, so, ea, no := xpmesh.CellBounds(c)
				if m.route.DistanceKm((so+no)/2, (w+ea)/2) > RouteCorridorKm {
					continue // only the flight plan's corridor until the aircraft is near
				}
			}
			m.texQueue[n] = c
		}
	}
	m.cond.Broadcast()
	m.mu.Unlock()
	log.Info("square ready", "textures", len(res.Cells), "took", took.Round(time.Millisecond))
}

// placeCell writes a texture's .ter file and, when it has no texture yet,
// links the neutral one under its name.
func (m *Manager) placeCell(c xpmesh.Cell) error {
	name := c.Name(m.cfg.Opt)
	ter := filepath.Join(m.baseDir, "terrain", name+".ter")
	if _, err := os.Stat(ter); errors.Is(err, fs.ErrNotExist) {
		w, s, e, n := xpmesh.CellBounds(c)
		clat, clon := (s+n)/2, (w+e)/2
		size := (e - w) * 111320 * math.Cos(clat*math.Pi/180)
		body := fmt.Sprintf("A\n800\nTERRAIN\n\nLOAD_CENTER %.5f %.5f %d 4096\nBASE_TEX_NOWRAP ../textures/%s.dds\nNO_ALPHA\n",
			clat, clon, int(size), name)
		if err := writeAtomic(ter, []byte(body)); err != nil {
			return err
		}
	}
	tex := filepath.Join(m.baseDir, "textures", name+".dds")
	fi, err := os.Stat(tex)
	if errors.Is(err, fs.ErrNotExist) {
		return os.Link(m.neutral, tex)
	}
	if err == nil && !m.isNeutral(fi) {
		_, lerr := os.Stat(tex + lowMarker)
		m.mu.Lock()
		if lerr == nil {
			m.texLow[name] = c
		} else {
			m.texDone[name] = true
		}
		m.mu.Unlock()
	}
	return nil
}

func (m *Manager) isNeutral(fi os.FileInfo) bool {
	nf, err := os.Stat(m.neutral)
	return err == nil && os.SameFile(fi, nf)
}

// textureWorker builds queued textures, nearest the aircraft first, and
// renames each over its neutral link.
func (m *Manager) textureWorker(ctx context.Context) {
	for ctx.Err() == nil {
		m.mu.Lock()
		var pick string
		var cell xpmesh.Cell
		bestD, bestW := math.Inf(1), math.Inf(1) // distance to its centre; build order
		horizon := m.disk.HorizonKm
		upgrade := false
		consider := func(n string, c xpmesh.Cell, isUpgrade bool) {
			if at, ok := m.texRetry[n]; ok && time.Now().Before(at) {
				return
			}
			w, s, e, no := xpmesh.CellBounds(c)
			lat, lon := (s+no)/2, (w+e)/2
			d := haversine(m.pos.Lat, m.pos.Lon, lat, lon)
			if horizon > 0 && d >= horizon {
				return // scenery budget full: only nearer textures are built
			}
			if isUpgrade && d >= FullDetailKm {
				return
			}
			// The texture under the aircraft first, then by distance to the
			// nearest edge (textures differ in size); the centre breaks ties.
			edge := haversine(m.pos.Lat, m.pos.Lon, min(max(m.pos.Lat, s), no), min(max(m.pos.Lon, w), e))
			if wd := (edge + d/1000) * m.factorLocked(lat, lon); wd < bestW {
				pick, cell, bestD, bestW, upgrade = n, c, d, wd, isUpgrade
			}
		}
		if !m.diskPausedLocked() {
			for n, c := range m.texQueue {
				consider(n, c, false)
			}
			for n, c := range m.texLow {
				consider(n, c, true)
			}
		}
		skip := 0
		if pick != "" {
			if upgrade {
				delete(m.texLow, pick)
			} else {
				delete(m.texQueue, pick)
			}
			if bestD >= FullDetailKm {
				// the same ground detail far away whatever the cell's zoom
				skip = min(lowSkip+cell.Zoom-m.cfg.Opt.Zoom, maxLowSkip)
			}
			m.texBusy++
		}
		m.mu.Unlock()
		if pick == "" {
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
			continue
		}
		row, col := cell.Y*16, cell.X*16
		t, ok := m.cacher.Open(row, col, m.cfg.Opt.Maptype, cell.Zoom, 0, 0)
		if !ok {
			m.cfg.Log.Error("unknown imagery provider", "maptype", m.cfg.Opt.Maptype)
			return
		}
		t0 := time.Now()
		var data []byte
		var missing bool
		var berr error
		if skip > 0 {
			data, missing, berr = t.BuildSmall(ctx, skip) // real size: 16x smaller on disk and in VRAM
		} else if missing, berr = t.BuildAll(ctx, 0); berr == nil {
			data = t.DDS.Read(0, t.DDS.TotalSize)
		}
		m.cacher.Close(row, col, m.cfg.Opt.Maptype, cell.Zoom)
		// back to where it came from if it isn't finished
		requeue := func() {
			if upgrade {
				m.texLow[pick] = cell
			} else {
				m.texQueue[pick] = cell
			}
		}
		if ctx.Err() != nil {
			m.mu.Lock()
			m.texBusy--
			requeue() // not lost: built again on the next Start
			m.mu.Unlock()
			return
		}
		tex := filepath.Join(m.baseDir, "textures", pick+".dds")
		err := berr
		if err == nil && skip > 0 {
			err = os.WriteFile(tex+lowMarker, nil, 0o644) // before the texture: a crash leaves it marked low
		}
		if err == nil {
			err = writeAtomic(tex, data)
		}
		if err == nil && skip == 0 {
			os.Remove(tex + lowMarker)
		}
		m.mu.Lock()
		m.texBusy--
		switch {
		case err != nil:
			m.cfg.Log.Error("texture build", "texture", pick, "err", err)
			requeue()
			m.texRetry[pick] = time.Now().Add(time.Minute)
		case missing:
			// written (better than grey), but missing pieces: build again later
			m.degraded++
			requeue()
			m.texRetry[pick] = time.Now().Add(time.Minute)
			m.cfg.Log.Warn("texture built with missing imagery, will retry", "texture", pick)
		case skip > 0:
			m.texLow[pick] = cell
			delete(m.texRetry, pick)
			m.built++
			m.cfg.Log.Debug("texture built at low detail", "texture", pick, "km", fmt.Sprintf("%.0f", bestD), "took", time.Since(t0).Round(time.Millisecond))
		default:
			m.texDone[pick] = true
			delete(m.texRetry, pick)
			m.built++
			m.cfg.Log.Debug("texture built", "texture", pick, "km", fmt.Sprintf("%.0f", bestD), "took", time.Since(t0).Round(time.Millisecond))
		}
		m.mu.Unlock()
	}
}

// writeNeutral writes a mid-grey 4096 px BC1 DDS with its full mip chain.
func writeNeutral(path string) error {
	dds := tile.NewDDS(4096, 4096, nil, nil)
	if fi, err := os.Stat(path); err == nil && fi.Size() == int64(dds.TotalSize) {
		return nil
	}
	buf := make([]byte, dds.TotalSize)
	copy(buf, dds.Header())
	for off := 128; off+8 <= len(buf); off += 8 {
		binary.LittleEndian.PutUint16(buf[off:], 0x8410)
		binary.LittleEndian.PutUint16(buf[off+2:], 0x8410)
	}
	return writeAtomic(path, buf)
}

func writeAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
