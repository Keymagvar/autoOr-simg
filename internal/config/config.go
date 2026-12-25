package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// General holds app-level behaviour.
type General struct {
	GUI        bool // show the one-shot startup toast / auto-open browser
	ShowConfig bool
	Debug      bool
	AutoOpenUI bool // open the dashboard in a browser on startup
	Headless   bool // no toast, no browser launch
	EnableTray bool // native taskbar/menu-bar icon (internal/tray); ignored under Headless
}

// Paths are the folders the app reads and writes.
type Paths struct {
	XplanePath string // X-Plane 12 root (holds Global Scenery and Custom Scenery)
	CacheDir   string // downloaded imagery chunks
	LogFile    string
}

// AutoOrtho holds the imagery download settings.
type AutoOrtho struct {
	// MaptypeOverride is the imagery provider; "" means the default (BI).
	MaptypeOverride string
	Maptypes        []string
	// FetchThreads sizes the one shared chunk download pool.
	FetchThreads int
}

// Live controls the on-demand scenery generator.
type Live struct {
	// TextureZoom is the imagery zoom of the ortho textures: a 4096 px
	// texture covers 16x16 tiles of this zoom (16 = about 2.4 m/px).
	TextureZoom int
	// AirportZoom is the sharper zoom used around airports; 0, or anything
	// not above TextureZoom, means the same zoom everywhere.
	AirportZoom int
	// AutoDetail builds each texture only as sharp as X-Plane shows it from
	// the aircraft's distance and height, and gives towns up to TownZoom;
	// fields and forest stay at TextureZoom.
	AutoDetail bool
	// TownZoom is the zoom of towns with AutoDetail; 0, or anything not
	// above TextureZoom, means the same as the countryside.
	TownZoom int
	// Textures is "full" (download every texture) or "neutral" (grey
	// placeholders only: mesh testing without downloads).
	Textures string
	// SquareWorkers is how many 1° squares are built at once.
	SquareWorkers int
	// TextureWorkers is how many textures are built at once.
	TextureWorkers int
	// Ring is how many squares beyond X-Plane's loaded window are built ahead.
	Ring int
	// AutoStart starts live mode when the app starts.
	AutoStart bool
	// AutoReload makes X-Plane reload its scenery once after it connects
	// (or the aircraft is moved far) if the area it loaded was built
	// after it loaded it.
	AutoReload bool
	// DiskLimitGB caps downloaded photos and scenery textures together.
	DiskLimitGB int
	// MinFreeGB pauses all building and downloads when either disk (cache
	// or X-Plane) has less free space than this.
	MinFreeGB int
	// Changes to the photos, -50 to 50; 0 leaves them as they are.
	Brightness int
	Contrast   int
	Saturation int
	Warmth     int
}

// defaultDiskLimitGB holds about four flights plus the current one.
const defaultDiskLimitGB = 70

type Compression struct {
	Compressor string // "ISPC" or "STB"
	Format     string // "BC1" or "BC3"
}

type FlightData struct {
	WebUIPort     int
	XPlaneUDPPort int
}

type Memory struct {
	SoftPercent     float64
	HardPercent     float64
	CriticalPercent float64
}

type Config struct {
	General     General
	Paths       Paths
	AutoOrtho   AutoOrtho
	Live        Live
	Compression Compression
	FlightData  FlightData
	Memory      Memory

	XplaneCustomSceneryPath string

	confFile string
}

func DefaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".autoortho"), nil
}

func defaultDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".autoortho-data"), nil
}

func Default() (*Config, error) {
	dataDir, err := defaultDataDir()
	if err != nil {
		return nil, err
	}
	return &Config{
		General: General{GUI: true, ShowConfig: true, AutoOpenUI: true, EnableTray: true},
		Paths: Paths{
			CacheDir: filepath.Join(dataDir, "cache"),
			LogFile:  filepath.Join(dataDir, "logs", "autoortho.log"),
		},
		AutoOrtho: AutoOrtho{
			Maptypes:     []string{"BI", "NAIP", "EOX", "USGS", "Firefly"},
			FetchThreads: 128,
		},
		Live: Live{
			TextureZoom:    16,
			AirportZoom:    18,
			AutoDetail:     true,
			TownZoom:       17,
			Textures:       "full",
			SquareWorkers:  2,
			TextureWorkers: 8,
			Ring:           1,
			AutoStart:      true,
			DiskLimitGB:    defaultDiskLimitGB,
			MinFreeGB:      10,
		},
		Compression: Compression{Compressor: "ISPC", Format: "BC1"},
		FlightData:  FlightData{WebUIPort: 5000, XPlaneUDPPort: 49000},
		Memory:      Memory{SoftPercent: 0.50, HardPercent: 0.70, CriticalPercent: 0.85},
	}, nil
}

func Load(confFile string) (*Config, error) {
	cfg, err := Default()
	if err != nil {
		return nil, err
	}
	cfg.confFile = confFile
	if data, err := os.ReadFile(confFile); err == nil {
		doc, err := parseIni(strings.NewReader(string(data)))
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", confFile, err)
		}
		cfg.applyIni(doc)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if err := cfg.ComputeDerived(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// applyIni reads known keys; keys of removed features (scenery_path,
// download_dir, min_zoom, maxwait, [fuse], ...) are ignored and dropped on
// the next Save.
func (c *Config) applyIni(doc *iniDoc) {
	g := doc.section("general")
	setBool(&c.General.GUI, g, "gui")
	setBool(&c.General.ShowConfig, g, "showconfig")
	setBool(&c.General.Debug, g, "debug")
	setBool(&c.General.AutoOpenUI, g, "auto_open_ui")
	setBool(&c.General.EnableTray, g, "enable_tray")

	p := doc.section("paths")
	setStr(&c.Paths.XplanePath, p, "xplane_path")
	setStr(&c.Paths.CacheDir, p, "cache_dir")
	setStr(&c.Paths.LogFile, p, "log_file")

	a := doc.section("autoortho")
	setStr(&c.AutoOrtho.MaptypeOverride, a, "maptype_override")
	setInt(&c.AutoOrtho.FetchThreads, a, "fetch_threads")
	if v, ok := a.get("maptypes"); ok {
		c.AutoOrtho.Maptypes = parseStringList(v)
	}
	// "Null" was a FUSE-era pseudo provider (flat colour); not an imagery source.
	kept := c.AutoOrtho.Maptypes[:0]
	for _, m := range c.AutoOrtho.Maptypes {
		if m != "Null" {
			kept = append(kept, m)
		}
	}
	c.AutoOrtho.Maptypes = kept

	l := doc.section("live")
	setInt(&c.Live.TextureZoom, l, "texture_zoom")
	setInt(&c.Live.AirportZoom, l, "airport_zoom")
	setBool(&c.Live.AutoDetail, l, "auto_detail")
	setInt(&c.Live.TownZoom, l, "town_zoom")
	setStr(&c.Live.Textures, l, "textures")
	setInt(&c.Live.SquareWorkers, l, "square_workers")
	setInt(&c.Live.TextureWorkers, l, "texture_workers")
	setInt(&c.Live.Ring, l, "ring")
	setBool(&c.Live.AutoStart, l, "auto_start")
	setBool(&c.Live.AutoReload, l, "auto_reload")
	if _, ok := l.get("disk_limit_gb"); ok {
		setInt(&c.Live.DiskLimitGB, l, "disk_limit_gb")
	} else {
		// Before there was one limit there were two; keep to a smaller sum.
		photos, scenery := 30, 60
		setInt(&photos, doc.section("cache"), "file_cache_size")
		setInt(&scenery, l, "scenery_budget_gb")
		c.Live.DiskLimitGB = min(photos+scenery, defaultDiskLimitGB)
	}
	setInt(&c.Live.MinFreeGB, l, "min_free_gb")
	setInt(&c.Live.Brightness, l, "photo_brightness")
	setInt(&c.Live.Contrast, l, "photo_contrast")
	setInt(&c.Live.Saturation, l, "photo_saturation")
	setInt(&c.Live.Warmth, l, "photo_warmth")

	pd := doc.section("pydds")
	setStr(&c.Compression.Compressor, pd, "compressor")
	setStr(&c.Compression.Format, pd, "format")

	fd := doc.section("flightdata")
	setInt(&c.FlightData.WebUIPort, fd, "webui_port")
	setInt(&c.FlightData.XPlaneUDPPort, fd, "xplane_udp_port")

	me := doc.section("memory")
	setFloat(&c.Memory.SoftPercent, me, "soft_percent")
	setFloat(&c.Memory.HardPercent, me, "hard_percent")
	setFloat(&c.Memory.CriticalPercent, me, "critical_percent")
}

// Validate clamps values to what the generator supports.
func (c *Config) Validate() {
	c.Live.TextureZoom = min(max(c.Live.TextureZoom, 12), 19)
	c.Live.AirportZoom = min(max(c.Live.AirportZoom, 0), 19)
	c.Live.TownZoom = min(max(c.Live.TownZoom, 0), 19)
	if c.Live.Textures != "neutral" {
		c.Live.Textures = "full"
	}
	c.Live.SquareWorkers = min(max(c.Live.SquareWorkers, 1), 8)
	c.Live.TextureWorkers = min(max(c.Live.TextureWorkers, 1), 32)
	c.Live.Ring = min(max(c.Live.Ring, 0), 3)
	c.AutoOrtho.FetchThreads = min(max(c.AutoOrtho.FetchThreads, 1), 256)
	// Limits are never off: a cap that can be disabled is how the old
	// cache reached 133 GB.
	c.Live.DiskLimitGB = min(max(c.Live.DiskLimitGB, 10), 6000)
	c.Live.MinFreeGB = min(max(c.Live.MinFreeGB, 2), 500)
	for _, v := range []*int{&c.Live.Brightness, &c.Live.Contrast, &c.Live.Saturation, &c.Live.Warmth} {
		*v = min(max(*v, -50), 50)
	}
}

// Maptype is the provider to use.
func (c *Config) Maptype() string {
	if c.AutoOrtho.MaptypeOverride != "" {
		return c.AutoOrtho.MaptypeOverride
	}
	return "BI"
}

func (c *Config) ComputeDerived() error {
	c.Validate()
	c.XplaneCustomSceneryPath = ""
	if c.Paths.XplanePath != "" {
		abs, err := filepath.Abs(filepath.Join(c.Paths.XplanePath, "Custom Scenery"))
		if err != nil {
			return err
		}
		c.XplaneCustomSceneryPath = abs
	}
	for _, dir := range []string{c.Paths.CacheDir, filepath.Dir(c.Paths.LogFile)} {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating %s: %w", dir, err)
		}
	}
	return nil
}

// Save writes the config back to its confFile in the same INI-compatible
// format it was loaded from.
func (c *Config) Save() error {
	doc := newIniDoc()

	g := doc.section("general")
	g.set("gui", boolStr(c.General.GUI))
	g.set("showconfig", boolStr(c.General.ShowConfig))
	g.set("debug", boolStr(c.General.Debug))
	g.set("auto_open_ui", boolStr(c.General.AutoOpenUI))
	g.set("enable_tray", boolStr(c.General.EnableTray))

	p := doc.section("paths")
	p.set("xplane_path", c.Paths.XplanePath)
	p.set("cache_dir", c.Paths.CacheDir)
	p.set("log_file", c.Paths.LogFile)

	a := doc.section("autoortho")
	a.set("maptype_override", c.AutoOrtho.MaptypeOverride)
	a.set("fetch_threads", strconv.Itoa(c.AutoOrtho.FetchThreads))
	a.set("maptypes", "["+strings.Join(quoteAll(c.AutoOrtho.Maptypes), ", ")+"]")

	l := doc.section("live")
	l.set("texture_zoom", strconv.Itoa(c.Live.TextureZoom))
	l.set("airport_zoom", strconv.Itoa(c.Live.AirportZoom))
	l.set("auto_detail", boolStr(c.Live.AutoDetail))
	l.set("town_zoom", strconv.Itoa(c.Live.TownZoom))
	l.set("textures", c.Live.Textures)
	l.set("square_workers", strconv.Itoa(c.Live.SquareWorkers))
	l.set("texture_workers", strconv.Itoa(c.Live.TextureWorkers))
	l.set("ring", strconv.Itoa(c.Live.Ring))
	l.set("auto_start", boolStr(c.Live.AutoStart))
	l.set("auto_reload", boolStr(c.Live.AutoReload))
	l.set("disk_limit_gb", strconv.Itoa(c.Live.DiskLimitGB))
	l.set("min_free_gb", strconv.Itoa(c.Live.MinFreeGB))
	l.set("photo_brightness", strconv.Itoa(c.Live.Brightness))
	l.set("photo_contrast", strconv.Itoa(c.Live.Contrast))
	l.set("photo_saturation", strconv.Itoa(c.Live.Saturation))
	l.set("photo_warmth", strconv.Itoa(c.Live.Warmth))

	pd := doc.section("pydds")
	pd.set("compressor", c.Compression.Compressor)
	pd.set("format", c.Compression.Format)

	fd := doc.section("flightdata")
	fd.set("webui_port", strconv.Itoa(c.FlightData.WebUIPort))
	fd.set("xplane_udp_port", strconv.Itoa(c.FlightData.XPlaneUDPPort))

	me := doc.section("memory")
	me.set("soft_percent", strconv.FormatFloat(c.Memory.SoftPercent, 'f', -1, 64))
	me.set("hard_percent", strconv.FormatFloat(c.Memory.HardPercent, 'f', -1, 64))
	me.set("critical_percent", strconv.FormatFloat(c.Memory.CriticalPercent, 'f', -1, 64))

	f, err := os.Create(c.confFile)
	if err != nil {
		return err
	}
	defer f.Close()
	return writeIni(f, doc)
}

// --- small helpers -------------------------------------------------------

func setStr(dst *string, s *iniSection, key string) {
	if v, ok := s.get(key); ok {
		*dst = v
	}
}

func setBool(dst *bool, s *iniSection, key string) {
	v, ok := s.get(key)
	if !ok {
		return
	}
	switch strings.ToLower(v) {
	case "true", "1", "yes", "on":
		*dst = true
	case "false", "0", "no", "off":
		*dst = false
	}
}

func setInt(dst *int, s *iniSection, key string) {
	v, ok := s.get(key)
	if !ok {
		return
	}
	if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
		*dst = n
	}
}

func setFloat(dst *float64, s *iniSection, key string) {
	v, ok := s.get(key)
	if !ok {
		return
	}
	if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
		*dst = f
	}
}

func boolStr(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

// parseStringList parses Python-literal-list-looking strings like
// "['Null', 'BI', 'EOX']" written by the original config file.
func parseStringList(v string) []string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "[")
	v = strings.TrimSuffix(v, "]")
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, "'\"")
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func quoteAll(items []string) []string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = "'" + s + "'"
	}
	return out
}
