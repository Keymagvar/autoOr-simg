package webui

import (
	"bytes"
	"encoding/json"
	"sync"

	"autoOr-simg/internal/config"
	"autoOr-simg/internal/memwatch"
	"autoOr-simg/internal/provider"
)

const logRingSize = 500

// ConfigView is the subset of config.Config the dashboard reads and writes.
type ConfigView struct {
	XplanePath      string   `json:"xplane_path"`
	CacheDir        string   `json:"cache_dir"`
	MaptypeOverride string   `json:"maptype_override"`
	Maptypes        []string `json:"maptypes"`
	FetchThreads    int      `json:"fetch_threads"`
	TextureZoom     int      `json:"texture_zoom"`
	AirportZoom     int      `json:"airport_zoom"`
	AutoDetail      bool     `json:"auto_detail"`
	TownZoom        int      `json:"town_zoom"`
	Textures        string   `json:"textures"`
	SquareWorkers   int      `json:"square_workers"`
	TextureWorkers  int      `json:"texture_workers"`
	Ring            int      `json:"ring"`
	AutoStart       bool     `json:"auto_start"`
	AutoReload      bool     `json:"auto_reload"`
	DiskLimitGB     int      `json:"disk_limit_gb"`
	MinFreeGB       int      `json:"min_free_gb"`
	Brightness      int      `json:"photo_brightness"`
	Contrast        int      `json:"photo_contrast"`
	Saturation      int      `json:"photo_saturation"`
	Warmth          int      `json:"photo_warmth"`
	AutoOpenUI      bool     `json:"auto_open_ui"`
}

func configViewFrom(cfg *config.Config) ConfigView {
	return ConfigView{
		XplanePath:      cfg.Paths.XplanePath,
		CacheDir:        cfg.Paths.CacheDir,
		MaptypeOverride: cfg.AutoOrtho.MaptypeOverride,
		Maptypes:        provider.Names(),
		FetchThreads:    cfg.AutoOrtho.FetchThreads,
		TextureZoom:     cfg.Live.TextureZoom,
		AirportZoom:     cfg.Live.AirportZoom,
		AutoDetail:      cfg.Live.AutoDetail,
		TownZoom:        cfg.Live.TownZoom,
		Textures:        cfg.Live.Textures,
		SquareWorkers:   cfg.Live.SquareWorkers,
		TextureWorkers:  cfg.Live.TextureWorkers,
		Ring:            cfg.Live.Ring,
		AutoStart:       cfg.Live.AutoStart,
		AutoReload:      cfg.Live.AutoReload,
		DiskLimitGB:     cfg.Live.DiskLimitGB,
		MinFreeGB:       cfg.Live.MinFreeGB,
		Brightness:      cfg.Live.Brightness,
		Contrast:        cfg.Live.Contrast,
		Saturation:      cfg.Live.Saturation,
		Warmth:          cfg.Live.Warmth,
		AutoOpenUI:      cfg.General.AutoOpenUI,
	}
}

// Stats is the process counters.
type Stats struct {
	ProcessRSS     uint64 `json:"process_rss_bytes"`
	TotalSystemMem uint64 `json:"total_system_mem_bytes"`
}

// Snapshot is the full state sent as the first message on every new
// WebSocket connection, so a reloaded tab shows the real state at once.
type Snapshot struct {
	// Build names the dashboard page this app serves; a page with another
	// one is from before an update and reloads itself.
	Build   string     `json:"build"`
	Running bool       `json:"running"`
	Config  ConfigView `json:"config"`
	Live    LiveView   `json:"live"`
	Stats   Stats      `json:"stats"`
	Logs    []string   `json:"logs"`
}

// AppState is the single in-process source of truth DESIGN.md §3 requires:
// one mutex-guarded struct, with every control sending a command that
// mutates it server-side and then broadcasts the result — never a
// client-side-only state flip. Implements io.Writer so it can register
// itself via logging.AddSink and receive every log line as it's written.
type AppState struct {
	mu sync.Mutex

	cfg    *config.Config
	engine Engine

	logRing []string

	hub *Hub
}

func NewAppState(cfg *config.Config, engine Engine) *AppState {
	return &AppState{
		cfg:    cfg,
		engine: engine,
		hub:    newHub(),
	}
}

// Write implements io.Writer for logging.AddSink: every log line gets
// appended to the ring buffer and pushed to connected clients as a
// log_line event, with no separate polling/tailing mechanism (DESIGN.md
// §3's "Logs" paragraph).
func (s *AppState) Write(p []byte) (int, error) {
	line := string(bytes.TrimRight(p, "\n"))
	if line == "" {
		return len(p), nil
	}
	s.mu.Lock()
	s.logRing = append(s.logRing, line)
	if len(s.logRing) > logRingSize {
		s.logRing = s.logRing[len(s.logRing)-logRingSize:]
	}
	s.mu.Unlock()

	s.hub.broadcast(event{Type: "log_line", Data: line})
	return len(p), nil
}

// Snapshot renders the current state for a newly connected client or a
// REST poll (GET /api/state).
func (s *AppState) Snapshot() Snapshot {
	s.mu.Lock()
	cfgView := configViewFrom(s.cfg)
	logs := make([]string, len(s.logRing))
	copy(logs, s.logRing)
	s.mu.Unlock()
	return Snapshot{
		Build:   pageBuild,
		Running: s.engine.Running(),
		Config:  cfgView,
		Live:    s.engine.Live(),
		Stats:   s.currentStats(),
		Logs:    logs,
	}
}

func (s *AppState) currentStats() Stats {
	var st Stats
	if rss, err := memwatch.ReadRSSBytes(); err == nil {
		st.ProcessRSS = rss
	}
	if total, err := memwatch.TotalSystemMemoryBytes(); err == nil {
		st.TotalSystemMem = total
	}
	return st
}

// broadcastRunState fans out whether live mode is on, after Run/Stop, so
// every tab learns it from the server, never from its own click.
func (s *AppState) broadcastRunState() {
	s.hub.broadcast(event{Type: "run_state_changed", Data: map[string]any{
		"running": s.engine.Running(),
		"live":    s.engine.Live(),
	}})
}

// broadcastTick sends the periodic live + stats update.
func (s *AppState) broadcastTick() {
	s.hub.broadcast(event{Type: "tick", Data: map[string]any{
		"running": s.engine.Running(),
		"live":    s.engine.Live(),
		"stats":   s.currentStats(),
	}})
}

func (s *AppState) broadcastConfigSaved() {
	s.mu.Lock()
	cfgView := configViewFrom(s.cfg)
	s.mu.Unlock()
	s.hub.broadcast(event{Type: "config_saved", Data: cfgView})
}

func (s *AppState) broadcastError(msg string) {
	s.hub.broadcast(event{Type: "error", Data: msg})
}

type event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

func (e event) marshal() []byte {
	b, _ := json.Marshal(e)
	return b
}

// snapshotEvent wraps a Snapshot the same way other events are wrapped, so
// the client's one WebSocket message handler can switch on "type" for
// every message including the very first one.
func snapshotEvent(snap Snapshot) []byte {
	b, _ := json.Marshal(event{Type: "snapshot", Data: snap})
	return b
}
