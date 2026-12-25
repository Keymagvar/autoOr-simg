package webui

// Engine is the seam between the dashboard and the live scenery generator
// (cmd/autoortho wires internal/live + internal/xpudp behind it), so this
// package stays about HTTP/WebSocket plumbing and state broadcasting.
type Engine interface {
	// Start begins live mode with the current config: follow X-Plane over
	// UDP and build the squares around the aircraft. Safe to call again
	// after Stop; settings saved meanwhile apply.
	Start() error
	// Stop pauses live mode. Files already written stay, so X-Plane keeps
	// flying on them.
	Stop()
	// Running reports whether live mode is on.
	Running() bool
	// Live reports what live mode is doing right now.
	Live() LiveView
	// FlightPlans lists the .fms files in X-Plane's Output/FMS plans.
	FlightPlans() (dir string, files []PlanFile, err error)
	// LoadRoute loads a flight plan: content if given (an uploaded file),
	// else the named file from FlightPlans' folder. Squares along it are
	// built ahead of the aircraft.
	LoadRoute(name string, content []byte) error
	// ClearRoute unloads the flight plan.
	ClearRoute()
	// ReloadScenery tells X-Plane to reload the scenery around the
	// aircraft, so it picks up squares built after it loaded them.
	ReloadScenery() error
	// Trim shrinks what X-Plane has left behind and, near the limit,
	// deletes old data; it returns the bytes freed.
	Trim() (int64, error)
	// InstallPlugin installs or updates the X-Plane plugin; RemovePlugin
	// deletes it.
	InstallPlugin() error
	RemovePlugin() error
}

// PluginView is the X-Plane plugin's state.
type PluginView struct {
	State     string `json:"state"` // internal/xpplugin's states
	Version   string `json:"version"`
	Connected bool   `json:"connected"`
	// Running is the version loaded in X-Plane; an update needs a restart.
	Running string `json:"running_version,omitempty"`
}

// PlanFile is one .fms file.
type PlanFile struct {
	Name     string `json:"name"`
	Modified int64  `json:"modified"` // unix seconds
}

// RouteView is the loaded flight plan.
type RouteView struct {
	Name     string       `json:"name"`
	Points   [][2]float64 `json:"points"`  // lat, lon
	Squares  int          `json:"squares"` // 1° squares along it
	LengthKm float64      `json:"length_km"`
}

// LiveView is live mode's state for the dashboard.
type LiveView struct {
	Running  bool          `json:"running"`
	XPlane   bool          `json:"xplane_connected"`
	Position *PositionView `json:"position,omitempty"`
	Squares  []SquareView  `json:"squares"`
	Textures TextureView   `json:"textures"`
	Disk     DiskView      `json:"disk"`
	Route    *RouteView    `json:"route,omitempty"`
	// LastReload is when X-Plane was last told to reload (unix seconds).
	LastReload int64 `json:"last_reload,omitempty"`
	// ReloadNote says the automatic reload is waiting for video memory
	// ("held") or was dropped for lack of it ("skipped").
	ReloadNote string  `json:"reload_note,omitempty"`
	GPU        GPUView `json:"gpu"`
	// PackDir is the base pack folder X-Plane reads (for display).
	PackDir string     `json:"pack_dir,omitempty"`
	Error   string     `json:"error,omitempty"`
	Plugin  PluginView `json:"plugin"`
}

// GPUView is the video memory in use on the whole card; total 0 if unknown.
type GPUView struct {
	UsedBytes  int64 `json:"used_bytes"`
	TotalBytes int64 `json:"total_bytes"`
	Low        bool  `json:"low"` // too little free for a safe scenery reload
}

// PositionView is the aircraft state, in pilot units.
type PositionView struct {
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	AltFt    float64 `json:"alt_ft"`
	AGLFt    float64 `json:"agl_ft"`
	GSKt     float64 `json:"gs_kt"`
	TrackDeg float64 `json:"track_deg"`
	AgeSec   float64 `json:"age_sec"`
}

// SquareView is one 1° square.
type SquareView struct {
	Lat           int     `json:"lat"`
	Lon           int     `json:"lon"`
	State         string  `json:"state"` // queued, building, ready, none, failed
	Textures      int     `json:"textures"`
	TexturesBuilt int     `json:"textures_built"`
	Route         bool    `json:"route,omitempty"` // pre-built for the flight plan only
	BuildMs       float64 `json:"build_ms,omitempty"`
	Error         string  `json:"error,omitempty"`
}

// TextureView are the texture pipeline counters.
type TextureView struct {
	Mode     string `json:"mode"` // full or neutral
	Queued   int    `json:"queued"`
	Low      int    `json:"low"`
	Building int    `json:"building"`
	Done     int    `json:"done"`
	Built    int64  `json:"built_session"`
	Degraded int64  `json:"degraded_session"`
	// Per quality: near the aircraft (NearKm) at full detail, one entry per
	// zoom, sharpest first; farther away at low detail.
	NearKm    float64    `json:"near_km"`
	Near      []ZoomView `json:"near"`
	FarNeeded int        `json:"far_needed"`
	FarBuilt  int        `json:"far_built"`
	// Sharper than usual because of the flight plan.
	RouteNeeded int `json:"route_needed,omitempty"`
	RouteBuilt  int `json:"route_built,omitempty"`
	// Recolor textures still have the colours set before.
	Recolor int `json:"recolor,omitempty"`
	// Cells are the near textures: west, south, east, north, zoom,
	// quality (0 waiting, 1 low detail, 2 full detail).
	Cells [][6]float64 `json:"cells"`
	// With automatic detail: the sharpest zoom of use at this height.
	Auto       bool `json:"auto"`
	HeightZoom int  `json:"height_zoom,omitempty"`
}

// ZoomView is the progress of one zoom near the aircraft.
type ZoomView struct {
	Zoom   int `json:"zoom"`
	Needed int `json:"needed"`
	Full   int `json:"full"`
}

// DiskView is the disk use against the limit.
type DiskView struct {
	Limit        int64   `json:"limit"` // photos and scenery together
	CacheBytes   int64   `json:"cache_bytes"`
	SceneryBytes int64   `json:"scenery_bytes"`
	FreeBytes    uint64  `json:"free_bytes"`
	MinFree      int64   `json:"min_free"`
	CacheFreed   int64   `json:"cache_freed"`
	SceneryFreed int64   `json:"scenery_freed"`
	Shrunk       int     `json:"shrunk"`
	Tight        int     `json:"tight,omitempty"`
	HorizonKm    float64 `json:"horizon_km,omitempty"`
	Paused       string  `json:"paused,omitempty"`
}
