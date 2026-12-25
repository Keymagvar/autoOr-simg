package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// An existing install's file, written by the Python app / FUSE-era Go app:
// its removed keys must be ignored, the kept ones read.
const oldConfigTemplate = `[general]
gui        = false
showconfig = false
debug      = false

[paths]
xplane_path  = %[1]s/xplane
scenery_path = %[1]s/xplane/Custom Scenery/z_autoortho
cache_dir    = %[1]s/cache
download_dir = %[1]s/downloads
log_file     = %[1]s/logs/autoortho.log

[autoortho]
maptype_override = BI
min_zoom         = 14
maxwait          = 0.5
fetch_threads    = 48
maptypes         = ['Null', 'BI', 'EOX', 'NAIP']

[fuse]
threading = true

[flightdata]
webui_port      = 5000
xplane_udp_port = 49000

[cache]
file_cache_size = 30
`

func TestLoadOldConfig(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, ".autoortho")
	if err := os.WriteFile(confPath, []byte(fmt.Sprintf(oldConfigTemplate, dir)), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(confPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Paths.XplanePath != dir+"/xplane" {
		t.Errorf("XplanePath = %q", cfg.Paths.XplanePath)
	}
	if cfg.AutoOrtho.FetchThreads != 48 || cfg.Maptype() != "BI" {
		t.Errorf("autoortho section = %+v", cfg.AutoOrtho)
	}
	if len(cfg.AutoOrtho.Maptypes) != 3 || cfg.AutoOrtho.Maptypes[0] != "BI" {
		t.Errorf("Maptypes = %v, want Null dropped", cfg.AutoOrtho.Maptypes)
	}
	if cfg.Live.TextureZoom != 16 || cfg.Live.AirportZoom != 18 || cfg.Live.Textures != "full" || !cfg.Live.AutoStart {
		t.Errorf("live defaults = %+v", cfg.Live)
	}
	if cfg.General.ShowConfig {
		t.Error("ShowConfig should be false per the sample file")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, ".autoortho")
	cfg, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	cfg.confFile = confPath
	cfg.Paths.XplanePath = dir
	cfg.Live = Live{TextureZoom: 17, AirportZoom: 18, AutoDetail: true, TownZoom: 18, Textures: "neutral", SquareWorkers: 3, TextureWorkers: 6, Ring: 2, AutoStart: false, DiskLimitGB: 80, MinFreeGB: 15, Brightness: -10, Contrast: 5, Saturation: -50, Warmth: 50}
	cfg.Memory = Memory{SoftPercent: 0.3, HardPercent: 0.6, CriticalPercent: 0.9}
	if err := cfg.ComputeDerived(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reloaded, err := Load(confPath)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Live != cfg.Live {
		t.Errorf("Live after round trip = %+v, want %+v", reloaded.Live, cfg.Live)
	}
	if reloaded.Memory != cfg.Memory {
		t.Errorf("Memory after round trip = %+v, want %+v", reloaded.Memory, cfg.Memory)
	}
	if len(reloaded.AutoOrtho.Maptypes) != len(cfg.AutoOrtho.Maptypes) {
		t.Errorf("Maptypes lost in round trip: got %v", reloaded.AutoOrtho.Maptypes)
	}
	if reloaded.XplaneCustomSceneryPath != filepath.Join(dir, "Custom Scenery") {
		t.Errorf("XplaneCustomSceneryPath = %q", reloaded.XplaneCustomSceneryPath)
	}
}

func TestValidateClamps(t *testing.T) {
	cfg, _ := Default()
	cfg.Live = Live{TextureZoom: 25, Textures: "bogus", SquareWorkers: 0, TextureWorkers: 99, Ring: -1, DiskLimitGB: 0, MinFreeGB: 0}
	cfg.Validate()
	if cfg.Live.TextureZoom != 19 || cfg.Live.Textures != "full" || cfg.Live.SquareWorkers != 1 || cfg.Live.TextureWorkers != 32 || cfg.Live.Ring != 0 {
		t.Errorf("Validate = %+v", cfg.Live)
	}
	if cfg.Live.DiskLimitGB < 10 || cfg.Live.MinFreeGB < 1 {
		t.Errorf("a disk limit can be switched off: limit %d, min free %d",
			cfg.Live.DiskLimitGB, cfg.Live.MinFreeGB)
	}
}

func TestDiskLimitFromTheTwoOldLimits(t *testing.T) {
	for _, c := range []struct {
		ini  string
		want int
	}{
		{"[cache]\nfile_cache_size = 30\n[live]\nscenery_budget_gb = 60\n", 70},
		{"[cache]\nfile_cache_size = 10\n[live]\nscenery_budget_gb = 25\n", 35},
		{"[cache]\nfile_cache_size = 10\n[live]\nscenery_budget_gb = 25\ndisk_limit_gb = 120\n", 120},
		{"", 70},
	} {
		dir := t.TempDir()
		p := filepath.Join(dir, ".autoortho")
		os.WriteFile(p, []byte("[paths]\ncache_dir = "+dir+"/cache\nlog_file = "+dir+"/log\n"+c.ini), 0o644)
		cfg, err := Load(p)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Live.DiskLimitGB != c.want {
			t.Errorf("%q: limit %d, want %d", c.ini, cfg.Live.DiskLimitGB, c.want)
		}
	}
}
