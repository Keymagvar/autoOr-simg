// Command autoortho generates X-Plane 12 ortho scenery on demand around
// the aircraft: it follows X-Plane over UDP, retextures the Global Scenery
// mesh of each nearby 1° square with photo textures, and writes real DSF,
// .ter and .dds files into two scenery packs. The web dashboard shows and
// controls it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"autoOr-simg/internal/config"
	"autoOr-simg/internal/lifecycle"
	"autoOr-simg/internal/logging"
	"autoOr-simg/internal/memwatch"
	"autoOr-simg/internal/tile"
	"autoOr-simg/internal/tray"
	"autoOr-simg/internal/webui"
)

// version is set at build time via -ldflags "-X main.version=...";
// "dev" for a plain `go build`.
var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	confPath, err := config.DefaultConfigPath()
	if err != nil {
		return err
	}
	cfg, err := config.Load(confPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	// Writes new defaults ([live]) and drops keys of removed features.
	if err := cfg.Save(); err != nil {
		return fmt.Errorf("saving config defaults: %w", err)
	}

	if _, err := logging.Init(cfg.Paths.LogFile); err != nil {
		return fmt.Errorf("initializing logging: %w", err)
	}
	if cfg.General.Debug {
		logging.Level.Set(slog.LevelDebug)
	}
	defer logging.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// Diagnostic pprof listener, localhost only
	// (`go tool pprof http://127.0.0.1:6061/debug/pprof/heap`).
	go func() {
		srv := &http.Server{Addr: "127.0.0.1:6061"}
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logging.For("pprof").Warn("pprof listener failed", "err", err)
		}
	}()

	if len(os.Args) < 2 {
		printUsage()
		return nil
	}
	switch os.Args[1] {
	case "version":
		fmt.Printf("autoOr-simg %s\n", version)
		return nil
	case "run":
		return runWithOptionalTray(ctx, cfg, os.Args[2:])
	case "tile":
		return tileCmd(ctx, cfg, os.Args[2:])
	case "config":
		fmt.Printf("Config file:    %s\n", confPath)
		fmt.Printf("X-Plane path:   %s\n", cfg.Paths.XplanePath)
		fmt.Printf("Custom Scenery: %s\n", cfg.XplaneCustomSceneryPath)
		fmt.Printf("Cache dir:      %s\n", cfg.Paths.CacheDir)
		fmt.Printf("Log file:       %s\n", cfg.Paths.LogFile)
		fmt.Printf("Imagery:        %s, zoom %d (airports %d), textures %s\n", cfg.Maptype(), cfg.Live.TextureZoom, max(cfg.Live.AirportZoom, cfg.Live.TextureZoom), cfg.Live.Textures)
		fmt.Printf("Workers:        %d squares, %d textures, %d download threads, ring %d\n",
			cfg.Live.SquareWorkers, cfg.Live.TextureWorkers, cfg.AutoOrtho.FetchThreads, cfg.Live.Ring)
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown command %q", os.Args[1])
	}
}

func printUsage() {
	fmt.Println(`autoOr-simg - on-demand ortho scenery for X-Plane 12

Usage:
  autoortho run [-H|--headless] [--at lat,lon] [--simulate lat,lon,track,knots]
        Start the dashboard at http://127.0.0.1:<webui_port> and (with
        live.auto_start) live mode: follow X-Plane over UDP and build the
        scenery around the aircraft into Custom Scenery/z_xp_live and
        y_xp_live_overlays. --simulate flies a fake straight line instead
        of reading X-Plane, to watch the generator without the sim.
        --at builds around a start position (your departure airport)
        until X-Plane connects: start it before X-Plane.
  autoortho config
        Show the active config.
  autoortho tile fetch <row> <col> <maptype> <zoom> <out.dds>
        Download and build one 4096 px texture (all mip levels) to out.dds.`)
}

func tileCmd(ctx context.Context, cfg *config.Config, args []string) error {
	if len(args) != 6 || args[0] != "fetch" {
		printUsage()
		return fmt.Errorf("tile: usage: autoortho tile fetch <row> <col> <maptype> <zoom> <out.dds>")
	}
	var row, col, zoom int
	if _, err := fmt.Sscanf(args[1]+" "+args[2]+" "+args[4], "%d %d %d", &row, &col, &zoom); err != nil {
		return fmt.Errorf("bad row/col/zoom: %w", err)
	}
	maptype, outPath := args[3], args[5]

	tile.SetPerformanceMode("off")
	cacher := tile.NewCacher(cfg.Paths.CacheDir, 4, 30*time.Second, 1, 4, cfg.AutoOrtho.FetchThreads)
	defer cacher.Shutdown()
	t, ok := cacher.Open(row, col, maptype, zoom, 0, 0)
	if !ok {
		return fmt.Errorf("unknown maptype %q", maptype)
	}
	defer cacher.Close(row, col, maptype, zoom)

	start := time.Now()
	for i := range t.DDS.Mipmaps {
		t.BuildMipmap(ctx, i)
	}
	full := t.DDS.Read(0, t.DDS.TotalSize)
	fmt.Printf("Built in %s (missing chunks: %d)\n", time.Since(start).Round(time.Millisecond), t.FallbackChunkCount())
	if err := os.WriteFile(outPath, full, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", outPath, err)
	}
	fmt.Printf("Wrote %d bytes to %s\n", len(full), outPath)
	return nil
}

// wantsTray reports whether to show the taskbar icon. runWithOptionalTray
// and runCmd both call it with the same inputs so they cannot disagree.
func wantsTray(cfg *config.Config, args []string) bool {
	if !cfg.General.EnableTray || cfg.General.Headless {
		return false
	}
	for _, a := range args {
		if a == "-H" || a == "--headless" {
			return false
		}
	}
	return tray.Available()
}

// runWithOptionalTray wraps runCmd in tray.Run when wanted: systray needs
// the OS thread that first called it for its event loop.
func runWithOptionalTray(ctx context.Context, cfg *config.Config, args []string) error {
	if !wantsTray(cfg, args) {
		return runCmd(ctx, cfg, args)
	}
	var runErr error
	tray.Run(func() {
		runErr = runCmd(ctx, cfg, args)
		tray.Quit()
	})
	return runErr
}

// runCmd holds the single-instance lock, serves the dashboard and runs
// live mode until Ctrl+C, the dashboard's Shutdown/Restart, or the memory
// watchdog's critical stage.
func runCmd(ctx context.Context, cfg *config.Config, args []string) (retErr error) {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	headlessShort := fs.Bool("H", false, "no toast, no browser launch")
	headlessLong := fs.Bool("headless", false, "no toast, no browser launch")
	simulate := fs.String("simulate", "", "fake flight lat,lon,track,knots instead of X-Plane")
	at := fs.String("at", "", "start position lat,lon: build around it until X-Plane connects")
	if err := fs.Parse(args); err != nil {
		return err
	}
	headless := cfg.General.Headless || *headlessShort || *headlessLong

	lockPath := filepath.Join(filepath.Dir(cfg.Paths.CacheDir), "autoortho.lock")
	lock, err := lifecycle.AcquireInstanceLock(lockPath)
	if err != nil {
		var already *lifecycle.ErrAlreadyRunning
		if errors.As(err, &already) {
			return fmt.Errorf("not starting: %w", err)
		}
		return fmt.Errorf("acquiring instance lock: %w", err)
	}
	defer lock.Release()

	eng := newLiveEngine(cfg, *simulate, *at)
	defer func() {
		if r := recover(); r != nil {
			eng.Stop()
			retErr = fmt.Errorf("recovered from panic, stopped cleanly: %v", r)
		}
	}()

	go func() {
		if err := eng.plugin.Run(ctx); err != nil {
			logging.For("plugin").Warn("can't hear the X-Plane plugin", "err", err)
		}
	}()

	webSrv := webui.New(cfg, eng)
	webErrCh := make(chan error, 1)
	go func() { webErrCh <- webSrv.Run(ctx) }()

	if cfg.Live.AutoStart || *simulate != "" || *at != "" {
		if err := eng.Start(); err != nil {
			logging.For("live").Warn("live mode not started; fix the setting and press Run", "err", err)
		}
	}

	if headless {
		fmt.Printf("autoOr-simg dashboard at %s (headless)\n", webSrv.URL())
	} else {
		if err := webui.NotifyStartup(webSrv.URL()); err != nil {
			logging.For("webui").Warn("startup notification failed (continuing without it)", "err", err)
		}
		fmt.Printf("autoOr-simg dashboard at %s\n", webSrv.URL())
		if cfg.General.AutoOpenUI {
			if err := webui.OpenBrowser(webSrv.URL()); err != nil {
				logging.For("webui").Warn("opening browser failed (continuing without it)", "err", err)
			}
		}
		if wantsTray(cfg, args) {
			tray.SetCallbacks(tray.Callbacks{
				Open: func() {
					if err := webui.OpenBrowser(webSrv.URL()); err != nil {
						logging.For("webui").Warn("opening browser from tray failed", "err", err)
					}
				},
				Stop:     webSrv.RequestStop,
				Restart:  webSrv.RequestRestart,
				Shutdown: webSrv.RequestShutdown,
			})
		}
	}

	// Memory watchdog: soft stage frees idle imagery tiles and returns
	// garbage to the OS; critical stage shuts down cleanly before the OOM
	// killer picks a process.
	critical := make(chan string, 1)
	if totalMem, err := memwatch.TotalSystemMemoryBytes(); err != nil {
		logging.For("memwatch").Warn("could not read total system memory, memory watchdog disabled", "err", err)
	} else {
		th := memwatch.NewThresholdsFromPercent(totalMem, cfg.Memory.SoftPercent, cfg.Memory.HardPercent, cfg.Memory.CriticalPercent)
		wd := memwatch.New(th, totalMem, 5*time.Second,
			func() {
				if n := eng.EvictIdle(); n > 0 {
					logging.For("memwatch").Info("soft threshold: evicted idle tiles", "evicted", n)
				}
				runtime.GC()
				debug.FreeOSMemory()
			},
			func(rss, total uint64) {
				logging.For("memwatch").Error("memory usage is high", "rss_bytes", rss, "total_bytes", total)
			},
			func(rss, total uint64) {
				select {
				case critical <- fmt.Sprintf("rss=%d total=%d", rss, total):
				default:
				}
			},
		)
		go wd.Run(ctx)
	}

	fmt.Printf("autoOr-simg running. Press Ctrl+C or use Shutdown at %s to exit.\n", webSrv.URL())
	restarting := false
	select {
	case <-ctx.Done():
		fmt.Println("\nShutdown requested...")
	case reason := <-critical:
		fmt.Printf("\nCRITICAL memory threshold crossed (%s), shutting down.\n", reason)
	case <-webSrv.ShutdownRequested():
		fmt.Println("\nShutdown requested from the dashboard...")
	case <-webSrv.RestartRequested():
		fmt.Println("\nRestart requested from the dashboard...")
		restarting = true
	case err := <-webErrCh:
		if err != nil {
			fmt.Printf("\ndashboard server exited unexpectedly (%v), shutting down...\n", err)
		}
	}
	eng.Stop()
	if restarting {
		lock.Release()
		fmt.Println("Restarting...")
		if err := reExecSelf(); err != nil {
			return fmt.Errorf("restarting: %w", err)
		}
	}
	fmt.Println("Shutdown complete.")
	return nil
}
