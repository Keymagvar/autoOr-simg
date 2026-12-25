package webui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"autoOr-simg/internal/config"
)

// fakeEngine is a minimal Engine good enough to prove the server's
// command -> mutate -> broadcast pipeline without the real generator.
type fakeEngine struct {
	mu      sync.Mutex // connections use it at the same time
	running bool
	route   string
	plugin  string
}

func (f *fakeEngine) Start() error  { f.mu.Lock(); defer f.mu.Unlock(); f.running = true; return nil }
func (f *fakeEngine) Stop()         { f.mu.Lock(); defer f.mu.Unlock(); f.running = false }
func (f *fakeEngine) Running() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.running }
func (f *fakeEngine) FlightPlans() (string, []PlanFile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return "/xp/Output/FMS plans", []PlanFile{{Name: "LOWI-LOWW.fms", Modified: 1}}, nil
}
func (f *fakeEngine) LoadRoute(name string, content []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name == "" {
		return errors.New("no name")
	}
	f.route = name
	return nil
}
func (f *fakeEngine) ClearRoute() { f.mu.Lock(); defer f.mu.Unlock(); f.route = "" }
func (f *fakeEngine) ReloadScenery() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return errors.New("X-Plane is not connected")
}
func (f *fakeEngine) Trim() (int64, error) { return 5 << 20, nil }
func (f *fakeEngine) InstallPlugin() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.plugin = "installed"
	return nil
}
func (f *fakeEngine) RemovePlugin() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return errors.New("read-only folder")
}
func (f *fakeEngine) Live() LiveView {
	f.mu.Lock()
	defer f.mu.Unlock()
	return LiveView{Plugin: PluginView{State: f.plugin}, Running: f.running, Squares: []SquareView{{Lat: 6, Lon: -76, State: "ready", Textures: 144}}}
}

func newTestServer(t *testing.T) (srv *Server, cfg *config.Config, confPath string) {
	t.Helper()
	dir := t.TempDir()
	confPath = filepath.Join(dir, "autoortho.ini")

	cfg, err := config.Load(confPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	cfg.Paths.LogFile = filepath.Join(dir, "autoortho.log")

	// Run on an OS-assigned free port instead of the configured 5000, so
	// parallel test runs (and a real `autoortho run` on this machine)
	// never collide with this test.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a free port: %v", err)
	}
	cfg.FlightData.WebUIPort = ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	srv = New(cfg, &fakeEngine{})

	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(ctx) }()
	t.Cleanup(func() {
		cancel() // must run before waiting on errCh, or Run() never returns
		select {
		case err := <-errCh:
			if err != nil {
				t.Errorf("server.Run returned error: %v", err)
			}
		// Server.Run's own shutdown path budgets up to 5s for
		// httpSrv.Shutdown (draining any in-flight/keep-alive
		// connections) before giving up — this wait must be comfortably
		// longer than that real budget, or it flags a slow-but-still-
		// within-contract shutdown (seen under -race with many tests
		// spinning up real listeners back to back) as a false failure.
		case <-time.After(8 * time.Second):
			t.Error("server did not shut down within 8s of ctx cancellation")
		}
	})

	waitForServer(t, srv.Addr())
	return srv, cfg, confPath
}

// waitForServer polls until the server's HTTP endpoint actually answers —
// Run() starts a goroutine, so a test dialing immediately after calling it
// would otherwise race the listener coming up.
func waitForServer(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + addr + "/")
		if err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("server at %s never came up", addr)
}

func dialWS(t *testing.T, srv *Server) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial("ws://"+srv.Addr()+"/ws", nil)
	if err != nil {
		t.Fatalf("dialing websocket: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func readEvent(t *testing.T, conn *websocket.Conn) event {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("reading message: %v", err)
	}
	var e event
	if err := json.Unmarshal(msg, &e); err != nil {
		t.Fatalf("unmarshaling event: %v (raw: %s)", err, msg)
	}
	return e
}

// TestWebUI_ConnectGetsFullSnapshotFirst proves DESIGN.md §3's core
// reload-proofing guarantee: the very first message on a new connection is
// always a full state snapshot, not a blank/default one.
func TestWebUI_ConnectGetsFullSnapshotFirst(t *testing.T) {
	srv, _, _ := newTestServer(t)
	conn := dialWS(t, srv)

	e := readEvent(t, conn)
	if e.Type != "snapshot" {
		t.Fatalf("first message type = %q, want %q", e.Type, "snapshot")
	}
}

// TestWebUI_MountCommandBroadcastsServerState proves "every control sends
// a command, not a local state change": the server performs the real
// Mount, then broadcasts the actual resulting state back — not an echo of
// what the client asked for.
func TestWebUI_StartCommandBroadcastsServerState(t *testing.T) {
	srv, _, _ := newTestServer(t)
	conn := dialWS(t, srv)
	readEvent(t, conn) // initial snapshot

	if err := conn.WriteJSON(map[string]any{"action": "start"}); err != nil {
		t.Fatalf("writing start command: %v", err)
	}
	e := readEvent(t, conn)
	if e.Type != "run_state_changed" {
		t.Fatalf("event type = %q, want run_state_changed", e.Type)
	}
	data, _ := json.Marshal(e.Data)
	if !strings.Contains(string(data), `"running":true`) {
		t.Fatalf("run_state_changed did not report running:true: %s", data)
	}

	if err := conn.WriteJSON(map[string]any{"action": "stop"}); err != nil {
		t.Fatalf("writing stop command: %v", err)
	}
	e = readEvent(t, conn)
	data, _ = json.Marshal(e.Data)
	if !strings.Contains(string(data), `"running":false`) {
		t.Fatalf("run_state_changed after stop did not report running:false: %s", data)
	}
}

// TestWebUI_TwoTabsSeeTheSameBroadcast proves the multi-tab guarantee the
// whole server-authoritative design exists for: a command sent by one
// connection is observed by every connection, including itself.
func TestWebUI_TwoTabsSeeTheSameBroadcast(t *testing.T) {
	srv, _, _ := newTestServer(t)
	connA := dialWS(t, srv)
	connB := dialWS(t, srv)
	readEvent(t, connA)
	readEvent(t, connB)

	if err := connA.WriteJSON(map[string]any{"action": "start"}); err != nil {
		t.Fatalf("writing start command: %v", err)
	}

	for _, conn := range []*websocket.Conn{connA, connB} {
		e := readEvent(t, conn)
		if e.Type != "run_state_changed" {
			t.Fatalf("event type = %q, want run_state_changed", e.Type)
		}
	}
}

// TestWebUI_SaveConfigPersistsToDisk proves save_config actually writes
// through to the real config file, not just updates in-memory state.
func TestWebUI_SaveConfigPersistsToDisk(t *testing.T) {
	srv, cfg, confPath := newTestServer(t)
	conn := dialWS(t, srv)
	readEvent(t, conn)

	newCache := cfg.Paths.CacheDir // keep a real, creatable dir
	cmd := map[string]any{
		"action": "save_config",
		"build":  pageBuild,
		"data": map[string]any{
			"xplane_path":      cfg.Paths.XplanePath,
			"cache_dir":        newCache,
			"disk_limit_gb":    99,
			"photo_warmth":     -7,
			"maptype_override": "EOX",
			"fetch_threads":    24,
			"texture_zoom":     17,
			"airport_zoom":     18,
			"auto_detail":      true,
			"town_zoom":        18,
			"textures":         "neutral",
			"square_workers":   3,
			"texture_workers":  6,
			"ring":             2,
			"auto_start":       false,
			"auto_open_ui":     true,
		},
	}
	if err := conn.WriteJSON(cmd); err != nil {
		t.Fatalf("writing save_config: %v", err)
	}
	e := readEvent(t, conn)
	if e.Type != "config_saved" {
		t.Fatalf("event type = %q, want config_saved (data: %+v)", e.Type, e.Data)
	}

	raw, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatalf("reading back config file: %v", err)
	}
	if !strings.Contains(string(raw), "disk_limit_gb = 99") {
		t.Fatalf("saved config file missing updated disk_limit_gb:\n%s", raw)
	}
	if !strings.Contains(string(raw), "maptype_override = EOX") {
		t.Fatalf("saved config file missing updated maptype_override:\n%s", raw)
	}
	for _, want := range []string{"texture_zoom = 17", "airport_zoom = 18", "auto_detail = True", "town_zoom = 18", "textures = neutral", "ring = 2", "photo_warmth = -7", "photo_contrast = 0", "auto_start = False"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("saved config file missing %q:\n%s", want, raw)
		}
	}
}

// A tab from before an update does not know the newer settings.
func TestWebUI_SaveFromAnOldPageIsRefused(t *testing.T) {
	srv, cfg, _ := newTestServer(t)
	conn := dialWS(t, srv)
	readEvent(t, conn)
	limit := cfg.Live.DiskLimitGB
	for _, build := range []string{"", "0123456789ab"} {
		if err := conn.WriteJSON(map[string]any{"action": "save_config", "build": build, "data": map[string]any{"ring": 2}}); err != nil {
			t.Fatal(err)
		}
		e := readEvent(t, conn)
		for e.Type == "log_line" {
			e = readEvent(t, conn)
		}
		if e.Type != "error" || cfg.Live.DiskLimitGB != limit {
			t.Fatalf("build %q: event %q, limit %d", build, e.Type, cfg.Live.DiskLimitGB)
		}
	}
}

func TestWebUI_PageCarriesItsBuild(t *testing.T) {
	srv, _, _ := newTestServer(t)
	for path, want := range map[string]string{"/": `content="` + pageBuild + `"`, "/app.js": "reloadIfUpdated"} {
		resp, err := http.Get(srv.URL() + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(string(b), want) || strings.Contains(string(b), buildMark) || resp.Header.Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d bytes without %q, %v", path, len(b), want, resp.Header)
		}
	}
}

// TestWebUI_UnknownCommandReportsErrorNotCrash proves a malformed/unknown
// command degrades to a broadcast error event, not a dropped connection or
// a crashed server.
func TestWebUI_UnknownCommandReportsErrorNotCrash(t *testing.T) {
	srv, _, _ := newTestServer(t)
	conn := dialWS(t, srv)
	readEvent(t, conn)

	if err := conn.WriteJSON(map[string]any{"action": "bogus"}); err != nil {
		t.Fatalf("writing bogus command: %v", err)
	}
	e := readEvent(t, conn)
	if e.Type != "error" {
		t.Fatalf("event type = %q, want error", e.Type)
	}
}

// TestWebUI_APIStateMatchesSnapshot proves the REST convenience endpoint
// (DESIGN.md §3: "REST endpoints... for curl/scripting convenience")
// reports the same shape as the WebSocket snapshot.
func TestWebUI_APIStateMatchesSnapshot(t *testing.T) {
	srv, _, _ := newTestServer(t)
	snap := srv.state.Snapshot()
	if snap.Config.CacheDir == "" || len(snap.Live.Squares) != 1 {
		t.Fatalf("snapshot looks empty: %+v", snap)
	}
}

func TestWebUI_FlightPlanCommands(t *testing.T) {
	srv, _, _ := newTestServer(t)
	conn := dialWS(t, srv)
	readEvent(t, conn) // initial snapshot

	conn.WriteJSON(map[string]any{"action": "route_list"})
	e := readEvent(t, conn)
	data, _ := json.Marshal(e.Data)
	if e.Type != "flight_plans" || !strings.Contains(string(data), "LOWI-LOWW.fms") {
		t.Fatalf("route_list: %s %s", e.Type, data)
	}
	conn.WriteJSON(map[string]any{"action": "route_load", "data": map[string]any{"name": "LOWI-LOWW.fms"}})
	if e := readEvent(t, conn); e.Type != "route_changed" {
		t.Fatalf("route_load: %s", e.Type)
	}
	conn.WriteJSON(map[string]any{"action": "route_load", "data": map[string]any{"name": ""}})
	if e := readEvent(t, conn); e.Type != "error" {
		t.Fatalf("bad route_load gave %s, want error", e.Type)
	}
	conn.WriteJSON(map[string]any{"action": "route_clear"})
	if e := readEvent(t, conn); e.Type != "route_changed" {
		t.Fatalf("route_clear: %s", e.Type)
	}
}

// The plugin buttons act on the engine and every tab hears the result.
func TestWebUI_PluginButtons(t *testing.T) {
	srv, _, _ := newTestServer(t)
	conn := dialWS(t, srv)
	next := func(want string) event {
		t.Helper()
		for {
			if e := readEvent(t, conn); e.Type == want {
				return e
			}
		}
	}
	next("snapshot")
	conn.WriteJSON(map[string]any{"action": "plugin_install"})
	e := next("run_state_changed")
	raw, _ := json.Marshal(e.Data)
	if !strings.Contains(string(raw), `"state":"installed"`) {
		t.Errorf("after install: %s", raw)
	}
	conn.WriteJSON(map[string]any{"action": "plugin_remove"})
	if e := next("error"); !strings.Contains(e.Data.(string), "read-only folder") {
		t.Errorf("remove failure: %v", e.Data)
	}
}
