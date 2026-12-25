package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"autoOr-simg/internal/config"
	"autoOr-simg/internal/gpumem"
	"autoOr-simg/internal/live"
	"autoOr-simg/internal/logging"
	"autoOr-simg/internal/tile"
	"autoOr-simg/internal/webui"
	"autoOr-simg/internal/xpmesh"
	"autoOr-simg/internal/xpplugin"
	"autoOr-simg/internal/xpudp"
)

// liveEngine runs live mode behind the dashboard: an X-Plane UDP client
// feeds the aircraft position to a live.Manager, which builds the 1°
// squares around it.
type liveEngine struct {
	cfg *config.Config
	log *slog.Logger
	// simulate, if set, replaces X-Plane with a fake flight "lat,lon,track,knots".
	simulate string
	// at, if set ("lat,lon"), is built around until X-Plane connects, so a
	// start airport is ready before X-Plane loads it.
	at string
	// plugin listens to our plugin in X-Plane, also while live mode is stopped.
	plugin xpplugin.Link

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	done    chan struct{}
	mgr     *live.Manager // kept after Stop so the map still shows the last state
	client  *xpudp.Client
	source  func() xpudp.Position
	// connected reports real X-Plane data (not the --at start position).
	connected  func() bool
	lastErr    string
	route      *live.Route // kept across Stop/Start
	reloader   live.Reloader
	lastReload time.Time
	gpu        gpumem.Usage
	reloadNote string // "", "held" or "skipped": the automatic reload and video memory
}

func newLiveEngine(cfg *config.Config, simulate, at string) *liveEngine {
	return &liveEngine{cfg: cfg, log: logging.For("live"), simulate: simulate, at: at, plugin: xpplugin.Link{Log: logging.For("plugin")}}
}

func (e *liveEngine) Start() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		return nil
	}
	if e.cfg.Paths.XplanePath == "" {
		e.lastErr = "set the X-Plane folder in Setup first"
		return fmt.Errorf("%s", e.lastErr)
	}
	m, err := live.New(live.Config{
		XPlanePath:   e.cfg.Paths.XplanePath,
		Opt:          xpmesh.Options{Zoom: e.cfg.Live.TextureZoom, FineZoom: e.cfg.Live.AirportZoom, Maptype: e.cfg.Maptype()},
		AutoDetail:   e.cfg.Live.AutoDetail,
		TownZoom:     e.cfg.Live.TownZoom,
		Workers:      e.cfg.Live.SquareWorkers,
		Textures:     e.cfg.Live.Textures,
		TexWorkers:   e.cfg.Live.TextureWorkers,
		CacheDir:     e.cfg.Paths.CacheDir,
		FetchThreads: e.cfg.AutoOrtho.FetchThreads,
		Ring:         e.cfg.Live.Ring,
		LimitBytes:   int64(e.cfg.Live.DiskLimitGB) << 30,
		MinFreeBytes: int64(e.cfg.Live.MinFreeGB) << 30,
		Color:        tile.Color{Brightness: e.cfg.Live.Brightness, Contrast: e.cfg.Live.Contrast, Saturation: e.cfg.Live.Saturation, Warmth: e.cfg.Live.Warmth},
		Log:          e.log,
	})
	if err != nil {
		e.lastErr = err.Error()
		return err
	}
	if e.route != nil {
		m.SetRoute(e.route)
	}
	ctx, cancel := context.WithCancel(context.Background())
	client := &xpudp.Client{XPAddr: fmt.Sprintf("127.0.0.1:%d", e.cfg.FlightData.XPlaneUDPPort)}
	source := client.Latest
	connected := client.Connected
	if e.simulate != "" {
		connected = func() bool { return true }
		if source, err = simulatedFlight(e.simulate); err != nil {
			cancel()
			e.lastErr = err.Error()
			return err
		}
		e.log.Info("simulating a flight instead of X-Plane", "flight", e.simulate)
	} else {
		go func() {
			if err := client.Run(ctx); err != nil && ctx.Err() == nil {
				e.log.Error("X-Plane UDP client stopped", "err", err)
			}
		}()
		if e.at != "" {
			var lat, lon float64
			if _, err := fmt.Sscanf(strings.ReplaceAll(e.at, ",", " "), "%g %g", &lat, &lon); err != nil {
				cancel()
				e.lastErr = fmt.Sprintf("bad --at %q (want lat,lon)", e.at)
				return fmt.Errorf("%s", e.lastErr)
			}
			e.log.Info("preparing the start position until X-Plane connects", "lat", lat, "lon", lon)
			source = func() xpudp.Position {
				if client.Connected() {
					return client.Latest()
				}
				return xpudp.Position{Lat: lat, Lon: lon, At: time.Now()}
			}
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		wg.Add(1)
		go func() { defer wg.Done(); m.Run(ctx) }()
		e.follow(ctx, m, source, connected)
		wg.Wait()
	}()

	e.running, e.cancel, e.done, e.mgr, e.client, e.source, e.lastErr = true, cancel, done, m, client, source, ""
	e.connected = connected
	e.reloadNote = ""
	e.reloader = live.Reloader{} // the first X-Plane update counts as a new connection
	e.log.Info("live mode started",
		"packs", m.BaseDir(), "zoom", e.cfg.Live.TextureZoom, "airport_zoom", e.cfg.Live.AirportZoom,
		"auto_detail", e.cfg.Live.AutoDetail, "town_zoom", e.cfg.Live.TownZoom, "maptype", e.cfg.Maptype(),
		"textures", e.cfg.Live.Textures, "square_workers", e.cfg.Live.SquareWorkers,
		"texture_workers", e.cfg.Live.TextureWorkers, "fetch_threads", e.cfg.AutoOrtho.FetchThreads,
		"ring", e.cfg.Live.Ring, "udp", client.XPAddr,
		"disk_limit_gb", e.cfg.Live.DiskLimitGB,
		"photo_colours", fmt.Sprintf("brightness %d contrast %d saturation %d warmth %d", e.cfg.Live.Brightness, e.cfg.Live.Contrast, e.cfg.Live.Saturation, e.cfg.Live.Warmth), "min_free_gb", e.cfg.Live.MinFreeGB)
	return nil
}

// follow feeds the position to the manager every 2 s and logs X-Plane
// connecting and disconnecting.
func (e *liveEngine) follow(ctx context.Context, m *live.Manager, source func() xpudp.Position, connected func() bool) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	was := false
	waitingLogged := false
	var gpuAt time.Time
	for {
		p := source()
		now := connected()
		switch {
		case now && !was:
			e.log.Info("X-Plane connected", "lat", fmt.Sprintf("%.4f", p.Lat), "lon", fmt.Sprintf("%.4f", p.Lon))
		case !now && was:
			e.log.Warn("X-Plane stopped sending position; squares already built stay in place")
		case !now && !waitingLogged:
			e.log.Info("waiting for X-Plane position over UDP (nothing to set up in X-Plane: the app subscribes itself)")
			waitingLogged = true
		}
		was = now
		if p.Valid() {
			m.Update(p)
		}
		if time.Since(gpuAt) >= 6*time.Second {
			u := gpumem.Read()
			gpuAt = time.Now()
			e.mu.Lock()
			e.gpu = u
			e.mu.Unlock()
		}
		if e.cfg.Live.AutoReload && e.simulate == "" {
			settled, newest := m.WindowState(p.Lat, p.Lon)
			e.mu.Lock()
			gpu, noteWas := e.gpu, e.reloadNote
			act := e.reloader.Step(time.Now(), now, p, settled, newest, reloadRoom(gpu))
			switch {
			case act == live.ReloadHeld:
				e.reloadNote = "held"
			case act == live.ReloadSkip:
				e.reloadNote = "skipped"
			case act == live.ReloadSend || e.reloadNote == "held":
				e.reloadNote = ""
			}
			e.mu.Unlock()
			mem := []any{"free_mb", gpu.Free() >> 20, "needed_mb", int64(live.ReloadNeedFree) >> 20, "total_mb", gpu.Total >> 20}
			switch {
			case act == live.ReloadSend:
				e.log.Info("asking X-Plane to reload its scenery", append([]any{"why", "squares around the aircraft were written after X-Plane loaded them"}, mem...)...)
				e.sendReload()
			case act == live.ReloadHeld && noteWas != "held":
				e.log.Warn("scenery reload held: too little free video memory, X-Plane could crash", mem...)
			case act == live.ReloadSkip:
				e.log.Warn("scenery reload skipped: video memory stayed short; reload from the dashboard if the ground is missing", mem...)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// reloadRoom reports whether a scenery reload has enough free video
// memory. A card that can't be read doesn't block reloads.
func reloadRoom(u gpumem.Usage) bool { return !u.Known() || u.Free() >= live.ReloadNeedFree }

func (e *liveEngine) Stop() {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return
	}
	cancel, done := e.cancel, e.done
	e.running = false
	e.mu.Unlock()
	cancel()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		e.log.Warn("live mode workers still finishing after 30 s; continuing")
	}
	e.log.Info("live mode stopped; files already written stay, so X-Plane keeps them")
}

func (e *liveEngine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

// EvictIdle frees idle imagery tiles (memory watchdog soft stage).
func (e *liveEngine) EvictIdle() int {
	e.mu.Lock()
	m := e.mgr
	e.mu.Unlock()
	if m == nil {
		return 0
	}
	return m.EvictIdle()
}

func (e *liveEngine) Live() webui.LiveView {
	e.mu.Lock()
	running, m, source, connected, lastErr := e.running, e.mgr, e.source, e.connected, e.lastErr
	lastReload, gpu, note := e.lastReload, e.gpu, e.reloadNote
	e.mu.Unlock()
	v := webui.LiveView{Running: running, Squares: []webui.SquareView{}, Error: lastErr}
	v.GPU = webui.GPUView{UsedBytes: gpu.Used, TotalBytes: gpu.Total, Low: !reloadRoom(gpu)}
	v.ReloadNote = note
	if !lastReload.IsZero() {
		v.LastReload = lastReload.Unix()
	}
	v.Plugin = webui.PluginView{State: xpplugin.State(e.cfg.Paths.XplanePath), Version: xpplugin.Version}
	v.Plugin.Running, v.Plugin.Connected = e.plugin.Connected()
	v.Textures.Mode = e.cfg.Live.Textures
	if m == nil {
		return v
	}
	v.PackDir = m.BaseDir()
	if r := m.Route(); r != nil {
		rv := &webui.RouteView{Name: r.Name, Squares: len(r.Squares())}
		for i, p := range r.Points {
			rv.Points = append(rv.Points, [2]float64{p.Lat, p.Lon})
			if i > 0 {
				rv.LengthKm += live.HaversineKm(r.Points[i-1].Lat, r.Points[i-1].Lon, p.Lat, p.Lon)
			}
		}
		v.Route = rv
	}
	sq, _ := m.Snapshot()
	for _, s := range sq {
		v.Squares = append(v.Squares, webui.SquareView{
			Lat: s.Lat, Lon: s.Lon, State: string(s.State),
			Textures: s.Textures, TexturesBuilt: s.TexturesBuilt,
			BuildMs: float64(s.BuildTime.Milliseconds()), Error: s.Error, Route: s.RouteOnly,
		})
	}
	ts := m.Textures()
	v.Textures.Queued, v.Textures.Building, v.Textures.Done = ts.Queued, ts.Building, ts.Done
	v.Textures.Built, v.Textures.Degraded = ts.Built, ts.Degraded
	v.Textures.Low = ts.Low
	pr := m.Progress()
	v.Textures.NearKm = live.FullDetailKm
	v.Textures.Auto, v.Textures.HeightZoom = m.AutoDetail(), m.HeightZoom()
	v.Textures.FarNeeded, v.Textures.FarBuilt = pr.FarNeeded, pr.FarBuilt
	v.Textures.RouteNeeded, v.Textures.RouteBuilt, v.Textures.Recolor = pr.RouteNeeded, pr.RouteBuilt, pr.Recolor
	for _, z := range pr.Near {
		v.Textures.Near = append(v.Textures.Near, webui.ZoomView{Zoom: z.Zoom, Needed: z.Needed, Full: z.Full})
	}
	for _, c := range pr.Textures {
		v.Textures.Cells = append(v.Textures.Cells, [6]float64{c.W, c.S, c.E, c.N, float64(c.Zoom), float64(c.Quality)})
	}
	d := m.Disk()
	v.Disk = webui.DiskView{
		Limit: d.Limit, CacheBytes: d.CacheBytes, SceneryBytes: d.SceneryBytes,
		Shrunk: d.Shrunk, Tight: d.Tight,
		FreeBytes: d.FreeBytes, MinFree: d.MinFree,
		CacheFreed: d.CacheFreed, SceneryFreed: d.SceneryFreed,
		HorizonKm: d.HorizonKm, Paused: d.Paused,
	}
	if source != nil {
		p := source()
		if p.Valid() {
			age := time.Since(p.At).Seconds()
			v.XPlane = running && connected != nil && connected()
			v.Position = &webui.PositionView{
				Lat: p.Lat, Lon: p.Lon, AltFt: p.AltM * 3.28084, AGLFt: p.AGLM * 3.28084,
				GSKt: p.GSms * 1.943844, TrackDeg: p.TrackDeg, AgeSec: age,
			}
		}
	}
	return v
}

func simulatedFlight(spec string) (func() xpudp.Position, error) {
	var lat, lon, trk, kts float64
	if _, err := fmt.Sscanf(strings.ReplaceAll(spec, ",", " "), "%g %g %g %g", &lat, &lon, &trk, &kts); err != nil {
		return nil, fmt.Errorf("bad --simulate %q (want lat,lon,track,knots): %w", spec, err)
	}
	start := time.Now()
	return func() xpudp.Position {
		gs := kts * 0.514444
		la, lo := live.Project(lat, lon, trk, gs*time.Since(start).Seconds()/1000)
		return xpudp.Position{Lat: la, Lon: lo, GSms: gs, TrackDeg: trk, AltM: 3000, AGLM: 2500, At: time.Now()}
	}, nil
}

// InstallPlugin installs or updates the X-Plane plugin.
func (e *liveEngine) InstallPlugin() error {
	if err := xpplugin.Install(e.cfg.Paths.XplanePath); err != nil {
		return err
	}
	e.log.Info("X-Plane plugin installed; X-Plane loads it the next time it starts", "version", xpplugin.Version)
	return nil
}

// RemovePlugin deletes the X-Plane plugin.
func (e *liveEngine) RemovePlugin() error {
	if err := xpplugin.Remove(e.cfg.Paths.XplanePath); err != nil {
		return err
	}
	e.log.Info("X-Plane plugin removed")
	return nil
}

func (e *liveEngine) fmsDir() string {
	return filepath.Join(e.cfg.Paths.XplanePath, "Output", "FMS plans")
}

// FlightPlans lists X-Plane's saved .fms files, newest first.
func (e *liveEngine) FlightPlans() (string, []webui.PlanFile, error) {
	dir := e.fmsDir()
	ents, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return dir, nil, nil // X-Plane creates it when a plan is first saved
	}
	if err != nil {
		return dir, nil, err
	}
	var out []webui.PlanFile
	for _, de := range ents {
		if de.IsDir() || !strings.EqualFold(filepath.Ext(de.Name()), ".fms") {
			continue
		}
		fi, err := de.Info()
		if err != nil {
			continue
		}
		out = append(out, webui.PlanFile{Name: de.Name(), Modified: fi.ModTime().Unix()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modified > out[j].Modified })
	return dir, out, nil
}

// LoadRoute parses a flight plan and hands it to the manager (now, if
// running, and on every later Start).
func (e *liveEngine) LoadRoute(name string, content []byte) error {
	if content == nil {
		if name == "" || name != filepath.Base(name) || !strings.EqualFold(filepath.Ext(name), ".fms") {
			return fmt.Errorf("not a flight plan file name: %q", name)
		}
		b, err := os.ReadFile(filepath.Join(e.fmsDir(), name))
		if err != nil {
			return err
		}
		content = b
	}
	pts, err := live.ParseFMS(content)
	if err != nil {
		return err
	}
	r, err := live.NewRoute(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)), pts)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.route = r
	m, running := e.mgr, e.running
	e.mu.Unlock()
	if m != nil && running {
		m.SetRoute(r)
	}
	e.log.Info("flight plan loaded: building along it ahead of the aircraft",
		"plan", r.Name, "waypoints", len(pts), "squares", len(r.Squares()), "corridor_km", live.RouteCorridorKm)
	return nil
}

// ClearRoute unloads the flight plan.
func (e *liveEngine) ClearRoute() {
	e.mu.Lock()
	e.route = nil
	m := e.mgr
	e.mu.Unlock()
	if m != nil {
		m.SetRoute(nil)
	}
}

// Trim runs the disk clean-up now.
func (e *liveEngine) Trim() (int64, error) {
	e.mu.Lock()
	m := e.mgr
	e.mu.Unlock()
	if m == nil || !e.Running() {
		return 0, errors.New("start live mode first")
	}
	return m.Trim(), nil
}

// ReloadScenery sends X-Plane its reload-scenery command (dashboard button).
func (e *liveEngine) ReloadScenery() error {
	e.mu.Lock()
	running, client, connected := e.running, e.client, e.connected
	e.mu.Unlock()
	if !running || client == nil {
		return fmt.Errorf("live mode is not running")
	}
	if e.simulate != "" {
		return fmt.Errorf("simulated flight: there is no X-Plane to reload")
	}
	if connected == nil || !connected() {
		return fmt.Errorf("X-Plane is not connected")
	}
	gpu := gpumem.Read()
	e.log.Info("asking X-Plane to reload its scenery", "why", "requested from the dashboard",
		"free_mb", gpu.Free()>>20, "total_mb", gpu.Total>>20)
	return e.sendReload()
}

func (e *liveEngine) sendReload() error {
	e.mu.Lock()
	client := e.client
	e.mu.Unlock()
	if err := client.Command(live.ReloadCommand); err != nil {
		e.log.Error("reload command not sent", "err", err)
		return err
	}
	now := time.Now()
	e.mu.Lock()
	e.reloader.Sent(now)
	e.lastReload, e.reloadNote = now, ""
	e.mu.Unlock()
	return nil
}
