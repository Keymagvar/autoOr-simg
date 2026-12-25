// Package webui is the Go equivalent of config_ui.py (the retired
// PySimpleGUI desktop window) and flighttrack.py's map/stats routes,
// rebuilt as DESIGN.md §3 specifies: one page, one net/http server, one
// WebSocket per browser tab, server-authoritative state. See AppState
// (state.go) for the single source of truth and Hub (hub.go) for the
// broadcaster every connected tab shares.
package webui

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"autoOr-simg/internal/config"
	"autoOr-simg/internal/logging"
)

//go:embed web
var webFS embed.FS

// Server is the net/http + WebSocket server DESIGN.md §3 describes,
// bound to loopback only by default (§10).
type Server struct {
	cfg    *config.Config
	engine Engine
	state  *AppState
	log    *slog.Logger

	preview  previewCache
	httpSrv  *http.Server
	upgrader websocket.Upgrader

	// baseCtx is the server/app-lifetime context (set from Run's ctx), used
	// for work that must outlive any single WebSocket connection — e.g. a
	// scenery install shouldn't abort just because the browser tab that
	// started it was reloaded or closed. Using a per-request r.Context()
	// for that would cancel it the moment the WS connection drops.
	baseCtx context.Context

	shutdownRequested chan struct{}
	restartRequested  chan struct{}
}

// New builds a Server over cfg (saved back to its own file by the
// dashboard's Save) and the live engine.
func New(cfg *config.Config, engine Engine) *Server {
	state := NewAppState(cfg, engine)
	logging.AddSink(state)

	return &Server{
		cfg:      cfg,
		engine:   engine,
		state:    state,
		log:      logging.For("webui"),
		upgrader: websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 1024},
		// Buffered so a handler never blocks trying to signal shutdown.
		shutdownRequested: make(chan struct{}, 1),
		restartRequested:  make(chan struct{}, 1),
	}
}

// ShutdownRequested fires once if the page's Shutdown action is used — the
// real entrypoint (cmd/autoortho/main.go's runCmd) selects on this
// alongside ctx.Done() and the memory watchdog's Critical channel, so a
// web-UI-triggered shutdown runs through the exact same guaranteed
// unmount-then-exit sequence as a SIGINT (DESIGN.md §4c/§8).
func (s *Server) ShutdownRequested() <-chan struct{} {
	return s.shutdownRequested
}

// RestartRequested fires once if the page's Restart action is used — same
// select-alongside-ctx.Done()/Critical pattern as ShutdownRequested, so a
// web-UI-triggered restart runs through the exact same guaranteed
// unmount-then-release-lock sequence, except runCmd re-execs the binary
// afterward instead of letting the process exit. See cmd/autoortho's
// reExecSelf.
func (s *Server) RestartRequested() <-chan struct{} {
	return s.restartRequested
}

// Addr is "127.0.0.1:<port>" — DESIGN.md §10: bind to loopback by default,
// never 0.0.0.0, so this isn't reachable from the rest of the LAN without
// the user deliberately choosing to expose it some other way.
func (s *Server) Addr() string {
	return fmt.Sprintf("127.0.0.1:%d", s.cfg.FlightData.WebUIPort)
}

// Run starts the HTTP server and blocks until ctx is cancelled, then shuts
// the server down with a bounded grace period. Intended to run in its own
// goroutine from runCmd.
func (s *Server) Run(ctx context.Context) error {
	s.baseCtx = ctx

	mux := http.NewServeMux()
	webRoot, err := fs.Sub(webFS, "web")
	if err != nil {
		return fmt.Errorf("webui: embedding static assets: %w", err)
	}
	mux.Handle("/", servePage(webRoot))
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/api/state", s.handleAPIState)
	mux.HandleFunc("/api/browse", s.handleAPIBrowse)
	mux.HandleFunc("/api/color-preview", s.handleColorPreview)
	mux.HandleFunc("/api/browse/native", s.handleAPIBrowseNative)
	mux.HandleFunc("/api/detect-xplane", s.handleAPIDetectXPlane)

	s.httpSrv = &http.Server{Addr: s.Addr(), Handler: mux}

	ln, err := net.Listen("tcp", s.Addr())
	if err != nil {
		return fmt.Errorf("webui: listening on %s: %w", s.Addr(), err)
	}

	errCh := make(chan error, 1)
	go func() { errCh <- s.httpSrv.Serve(ln) }()

	// Periodic stats_tick (DESIGN.md §3's live stats counters) — cheap
	// enough to just always run; the page only renders it if it's on
	// screen.
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = s.httpSrv.Shutdown(shutdownCtx)
			return nil
		case err := <-errCh:
			if err != nil && err != http.ErrServerClosed {
				return fmt.Errorf("webui: server exited: %w", err)
			}
			return nil
		case <-ticker.C:
			s.state.broadcastTick()
		}
	}
}

// URL is the address to open a browser to / show in the startup toast.
func (s *Server) URL() string {
	return "http://" + s.Addr()
}

func (s *Server) handleAPIState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.state.Snapshot())
}

// handleWS upgrades to a WebSocket and runs DESIGN.md §3's exact protocol:
// a full Snapshot first, then incremental events, with every inbound
// message treated as a command the server acts on and then broadcasts the
// result of — never a client-side state mutation.
func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		s.log.Warn("websocket upgrade failed", "err", err)
		return
	}
	defer conn.Close()

	ch := s.state.hub.subscribe()
	defer s.state.hub.unsubscribe(ch)

	if err := conn.WriteMessage(websocket.TextMessage, snapshotEvent(s.state.Snapshot())); err != nil {
		return
	}

	writeErr := make(chan struct{})
	go func() {
		defer close(writeErr)
		for msg := range ch {
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		}
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			s.log.Debug("websocket disconnected", "err", err)
			<-writeErr
			return
		}
		var cmd command
		if err := json.Unmarshal(data, &cmd); err != nil {
			s.state.broadcastError(fmt.Sprintf("bad command: %v", err))
			continue
		}
		s.handleCommand(r.Context(), cmd)
	}
}

type command struct {
	Action string          `json:"action"`
	Build  string          `json:"build,omitempty"` // the page it comes from
	Data   json.RawMessage `json:"data,omitempty"`
}

// handleCommand performs each control's real action, then broadcasts the
// result to every tab; it never answers just the caller.
func (s *Server) handleCommand(ctx context.Context, cmd command) {
	switch cmd.Action {
	case "start", "mount": // "mount": older pages
		s.doStart()
	case "stop":
		s.doStop()
	case "shutdown":
		s.doShutdown()
	case "restart":
		s.doRestart()
	case "save_config":
		if cmd.Build != pageBuild {
			// It may lack newer settings, and saving would reset those.
			s.log.Warn("settings not saved: they came from a dashboard tab opened before the last update; reload it")
			s.state.broadcastError("not saved: a tab opened before the last update; reload it with Ctrl+Shift+R")
			return
		}
		s.doSaveConfig(cmd.Data)
	case "trim":
		s.doTrim()
	case "reload_scenery":
		if err := s.engine.ReloadScenery(); err != nil {
			s.state.broadcastError(fmt.Sprintf("reload scenery: %v", err))
		}
	case "route_list":
		s.doRouteList()
	case "route_load":
		s.doRouteLoad(cmd.Data)
	case "route_clear":
		s.engine.ClearRoute()
		s.log.Info("flight plan cleared from the dashboard")
		s.state.hub.broadcast(event{Type: "route_changed"})
	case "plugin_install":
		s.doPlugin("install", s.engine.InstallPlugin)
	case "plugin_remove":
		s.doPlugin("remove", s.engine.RemovePlugin)
	default:
		s.state.broadcastError(fmt.Sprintf("unknown action %q", cmd.Action))
	}
}

func (s *Server) doPlugin(what string, do func() error) {
	if err := do(); err != nil {
		s.log.Error("X-Plane plugin", "action", what, "err", err)
		s.state.broadcastError(fmt.Sprintf("%s plugin: %v", what, err))
	}
	s.state.broadcastRunState()
}

func (s *Server) doStart() {
	if err := s.engine.Start(); err != nil {
		s.log.Error("start requested from the dashboard failed", "err", err)
		s.state.broadcastError(fmt.Sprintf("start failed: %v", err))
	}
	s.state.broadcastRunState()
}

func (s *Server) doStop() {
	s.engine.Stop()
	s.state.broadcastRunState()
}

// RequestStop runs the same Stop action the web UI's own Stop button
// triggers (doStop above) — exported so another UI surface (the systray
// menu, internal/tray) can reach it without duplicating the logic.
func (s *Server) RequestStop() {
	s.doStop()
}

// RequestShutdown runs the same Shutdown action the web UI's own Shutdown
// button triggers (doShutdown below) — exported for internal/tray's
// Shutdown menu item, same reasoning as RequestStop.
func (s *Server) RequestShutdown() {
	s.doShutdown()
}

// doShutdown is DESIGN.md §8's Shutdown: Stop, then signal runCmd to run
// the rest of the guaranteed sequence (release the lock, exit). It
// deliberately does not release the lock or exit itself — that stays
// owned by the one guaranteed-shutdown path in cmd/autoortho/main.go so
// there is exactly one place that sequence lives, matching §4(c).
func (s *Server) doShutdown() {
	s.engine.Stop()
	s.state.broadcastRunState()
	select {
	case s.shutdownRequested <- struct{}{}:
	default:
	}
}

// RequestRestart runs the same Restart action the web UI's own Restart
// button triggers (doRestart below) — exported for parity with
// RequestStop/RequestShutdown, in case another UI surface wants it later.
func (s *Server) RequestRestart() {
	s.doRestart()
}

// doRestart is doShutdown's sibling: identical Stop-then-signal sequence,
// but signals restartRequested instead — runCmd runs the exact same
// unmount-then-release-lock cleanup either way, then re-execs the binary
// instead of letting the process exit. Deliberately does not re-exec
// itself, same reasoning as doShutdown not releasing the lock itself: the
// guaranteed sequence lives in exactly one place (cmd/autoortho/main.go).
func (s *Server) doRestart() {
	s.engine.Stop()
	s.state.broadcastRunState()
	select {
	case s.restartRequested <- struct{}{}:
	default:
	}
}

func (s *Server) doSaveConfig(data json.RawMessage) {
	var in ConfigView
	if err := json.Unmarshal(data, &in); err != nil {
		s.state.broadcastError(fmt.Sprintf("save_config: %v", err))
		return
	}

	s.state.mu.Lock()
	cfg := s.cfg
	cfg.Paths.XplanePath = in.XplanePath
	if in.CacheDir != "" {
		cfg.Paths.CacheDir = in.CacheDir
	}
	cfg.AutoOrtho.MaptypeOverride = in.MaptypeOverride
	cfg.AutoOrtho.FetchThreads = in.FetchThreads
	cfg.Live.TextureZoom = in.TextureZoom
	cfg.Live.AirportZoom = in.AirportZoom
	cfg.Live.AutoDetail = in.AutoDetail
	cfg.Live.TownZoom = in.TownZoom
	cfg.Live.Textures = in.Textures
	cfg.Live.SquareWorkers = in.SquareWorkers
	cfg.Live.TextureWorkers = in.TextureWorkers
	cfg.Live.Ring = in.Ring
	cfg.Live.AutoStart = in.AutoStart
	cfg.Live.AutoReload = in.AutoReload
	cfg.Live.DiskLimitGB = in.DiskLimitGB
	cfg.Live.MinFreeGB = in.MinFreeGB
	cfg.Live.Brightness = in.Brightness
	cfg.Live.Contrast = in.Contrast
	cfg.Live.Saturation = in.Saturation
	cfg.Live.Warmth = in.Warmth
	cfg.General.AutoOpenUI = in.AutoOpenUI
	err := cfg.ComputeDerived() // clamps values, creates folders
	s.state.mu.Unlock()
	if err != nil {
		s.state.broadcastError(fmt.Sprintf("saving config: %v", err))
		return
	}
	if err := cfg.Save(); err != nil {
		s.state.broadcastError(fmt.Sprintf("saving config: %v", err))
		return
	}
	if s.engine.Running() {
		s.log.Info("settings saved; Stop and Run to apply them to live mode")
	}
	s.state.broadcastConfigSaved()
}

// doTrim is the "Trim now" button.
func (s *Server) doTrim() {
	go func() {
		freed, err := s.engine.Trim()
		if err != nil {
			s.state.broadcastError(fmt.Sprintf("trim: %v", err))
			return
		}
		s.log.Info("disk use trimmed from the dashboard", "freed_mb", freed>>20)
		s.state.hub.broadcast(event{Type: "trimmed", Data: map[string]any{"bytes_freed": freed}})
	}()
}

func (s *Server) doRouteList() {
	dir, files, err := s.engine.FlightPlans()
	data := map[string]any{"dir": dir, "files": files}
	if err != nil {
		data["error"] = err.Error()
	}
	s.state.hub.broadcast(event{Type: "flight_plans", Data: data})
}

func (s *Server) doRouteLoad(raw json.RawMessage) {
	var in struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		s.state.broadcastError(fmt.Sprintf("load flight plan: %v", err))
		return
	}
	var content []byte
	if in.Content != "" {
		content = []byte(in.Content)
	}
	if err := s.engine.LoadRoute(in.Name, content); err != nil {
		s.log.Error("flight plan not loaded", "file", in.Name, "err", err)
		s.state.broadcastError(fmt.Sprintf("flight plan %s: %v", in.Name, err))
		return
	}
	s.state.hub.broadcast(event{Type: "route_changed"})
}
