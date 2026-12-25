// Command xplive streams orthophoto scenery into X-Plane 12 as real files:
// it follows the aircraft over UDP and builds every 1° square around it
// from X-Plane's own Global Scenery, before X-Plane loads it.
//
//	xplive                                  # follow X-Plane
//	xplive -at 6.2,-75.6 -once              # prepare a start, then exit
//	xplive -simulate 6.2,-75.6,90,250       # fake a flight: lat,lon,track,knots
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"autoOr-simg/internal/live"
	"autoOr-simg/internal/xpmesh"
	"autoOr-simg/internal/xpudp"
)

func main() {
	xp := flag.String("xp", os.ExpandEnv("$HOME/.local/share/Steam/steamapps/common/X-Plane 12"), "X-Plane 12 folder")
	cs := flag.String("custom-scenery", "", "where the packs go (default <xp>/Custom Scenery)")
	zoom := flag.Int("zoom", 16, "imagery zoom of the textures")
	airportZoom := flag.Int("airport-zoom", 18, "imagery zoom around airports (0: same as -zoom)")
	auto := flag.Bool("auto", true, "detail by distance, height and ground type")
	townZoom := flag.Int("town-zoom", 17, "with -auto: imagery zoom of towns")
	maptype := flag.String("maptype", "BI", "imagery provider")
	textures := flag.String("textures", "neutral", "neutral (grey placeholders) or full (download every texture)")
	cache := flag.String("cache", os.ExpandEnv("$HOME/.autoortho-data/cache"), "imagery chunk cache")
	workers := flag.Int("workers", 2, "squares built at once")
	texWorkers := flag.Int("tex-workers", 4, "textures built at once (full mode)")
	udp := flag.String("udp", "127.0.0.1:49000", "X-Plane UDP address")
	at := flag.String("at", "", "start position lat,lon: build around it before X-Plane runs")
	once := flag.Bool("once", false, "with -at: exit once everything is built")
	sim := flag.String("simulate", "", "fake flight lat,lon,track,knots instead of X-Plane")
	limit := flag.Float64("limit-gb", 0, "disk limit for imagery and packs together (0: none)")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	m, err := live.New(live.Config{
		XPlanePath: *xp, CustomScenery: *cs,
		Opt:        xpmesh.Options{Zoom: *zoom, FineZoom: *airportZoom, Maptype: *maptype},
		AutoDetail: *auto, TownZoom: *townZoom,
		Workers: *workers, Textures: *textures, TexWorkers: *texWorkers,
		CacheDir: *cache, LimitBytes: int64(*limit * (1 << 30)), Log: log,
	})
	if err != nil {
		log.Error("start", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go m.Run(ctx)

	client := &xpudp.Client{XPAddr: *udp}
	var source func() xpudp.Position
	switch {
	case *sim != "":
		var lat, lon, trk, kts float64
		if _, err := fmt.Sscanf(strings.ReplaceAll(*sim, ",", " "), "%g %g %g %g", &lat, &lon, &trk, &kts); err != nil {
			log.Error("bad -simulate", "err", err)
			os.Exit(2)
		}
		start := time.Now()
		source = func() xpudp.Position {
			gs := kts * 0.514444
			la, lo := live.Project(lat, lon, trk, gs*time.Since(start).Seconds()/1000)
			return xpudp.Position{Lat: la, Lon: lo, GSms: gs, TrackDeg: trk, AltM: 3000, At: time.Now()}
		}
		log.Info("simulating a flight", "lat", lat, "lon", lon, "track", trk, "knots", kts)
	case *at != "":
		var lat, lon float64
		if _, err := fmt.Sscanf(strings.ReplaceAll(*at, ",", " "), "%g %g", &lat, &lon); err != nil {
			log.Error("bad -at", "err", err)
			os.Exit(2)
		}
		p := xpudp.Position{Lat: lat, Lon: lon, At: time.Now()}
		go client.Run(ctx)
		source = func() xpudp.Position {
			if client.Connected() {
				return client.Latest()
			}
			p.At = time.Now()
			return p
		}
	default:
		go client.Run(ctx)
		source = client.Latest
		log.Info("waiting for X-Plane", "udp", *udp)
	}

	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	report := time.Now()
	m.Update(source())
	for {
		select {
		case <-ctx.Done():
			log.Info("stopped")
			return
		case <-tick.C:
		}
		p := source()
		m.Update(p)
		if time.Since(report) >= 10*time.Second {
			report = time.Now()
			sq, _ := m.Snapshot()
			counts := map[live.State]int{}
			tex, built := 0, 0
			for _, s := range sq {
				counts[s.State]++
				tex += s.Textures
				built += s.TexturesBuilt
			}
			log.Info("status", "lat", fmt.Sprintf("%.3f", p.Lat), "lon", fmt.Sprintf("%.3f", p.Lon),
				"xplane", client.Connected(), "ready", counts[live.Ready], "queued", counts[live.Queued],
				"building", counts[live.Building], "none", counts[live.NoSource], "failed", counts[live.Failed],
				"textures", fmt.Sprintf("%d/%d", built, tex))
		}
		if *once && *at != "" && m.Idle() {
			log.Info("start prepared; exiting")
			return
		}
	}
}
