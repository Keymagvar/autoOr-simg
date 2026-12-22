// Command xpsquare builds one orthophoto square from X-Plane 12's own Global
// Scenery: the base mesh re-textured with ortho imagery, plus an overlay pack
// with X-Plane's roads, forests and buildings. Prototype for the no-FUSE
// streaming design (see ORTHOSTUDIO_NOTES.md).
//
//	xpsquare -square +06-076 -zoom 16 -textures download -out /path/to/staging
package main

import (
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"autoOr-simg/internal/dsf"
	"autoOr-simg/internal/tile"
	"autoOr-simg/internal/xpmesh"
)

const (
	basePack    = "z_xpmesh_live"
	overlayPack = "y_xpmesh_live_overlays"
)

func main() {
	xp := flag.String("xp", os.ExpandEnv("$HOME/.local/share/Steam/steamapps/common/X-Plane 12"), "X-Plane 12 folder")
	square := flag.String("square", "+06-076", "1° square, south-west corner, as +LL+LLL")
	zoom := flag.Int("zoom", 16, "imagery zoom of the textures")
	maptype := flag.String("maptype", "BI", "imagery provider")
	textures := flag.String("textures", "neutral", "neutral (grey placeholders) or download")
	out := flag.String("out", "", "staging folder; packs are written inside it")
	cache := flag.String("cache", os.ExpandEnv("$HOME/.autoortho-data/cache"), "chunk cache folder")
	workers := flag.Int("workers", 6, "textures built at once (download mode)")
	flag.Parse()

	var lat, lon int
	if _, err := fmt.Sscanf(*square, "%d%d", &lat, &lon); err != nil {
		log.Fatalf("bad -square %q: %v", *square, err)
	}
	if *out == "" {
		log.Fatal("-out is required")
	}
	opt := xpmesh.Options{Zoom: *zoom, Maptype: *maptype}

	rel := dsfRel(lat, lon)
	src := filepath.Join(*xp, "Global Scenery", "X-Plane 12 Global Scenery", rel)
	t0 := time.Now()
	d, err := dsf.ReadFile(src)
	if err != nil {
		log.Fatalf("read %s: %v", src, err)
	}
	log.Printf("read %s: %d patches, %d pools (%s)", rel, len(d.Patches), len(d.Pools), time.Since(t0).Round(time.Millisecond))

	su, nu, n := xpmesh.RasterCheck(d, lon, lat)
	log.Printf("raster orientation check over %d explicit vertices: south-up err %.2f m, north-up err %.2f m", n, su, nu)

	t1 := time.Now()
	res, err := xpmesh.Retexture(d, lon, lat, opt)
	if err != nil {
		log.Fatal(err)
	}
	total := 0
	for _, c := range res.CellTris {
		total += c
	}
	log.Printf("retextured: %d textures, %d land triangles, %d water triangles, %d degenerate dropped, %d pools (%s)",
		len(res.Cells), total, res.WaterTris, res.Dropped, len(res.Base.Pools), time.Since(t1).Round(time.Millisecond))

	baseDir := filepath.Join(*out, basePack)
	ovDir := filepath.Join(*out, overlayPack)
	for _, dir := range []string{
		filepath.Dir(filepath.Join(baseDir, rel)), filepath.Dir(filepath.Join(ovDir, rel)),
		filepath.Join(baseDir, "terrain"), filepath.Join(baseDir, "textures"),
	} {
		must(os.MkdirAll(dir, 0o755))
	}

	// Terrain and textures first, DSF last: X-Plane must never see a DSF
	// naming files that are not there yet.
	for _, c := range res.Cells {
		w, s, e, n := xpmesh.CellBounds(c, opt)
		clat, clon := (s+n)/2, (w+e)/2
		size := (e - w) * 111320 * math.Cos(clat*math.Pi/180)
		ter := fmt.Sprintf("A\n800\nTERRAIN\n\nLOAD_CENTER %.5f %.5f %d 4096\nBASE_TEX_NOWRAP ../textures/%s.dds\nNO_ALPHA\n",
			clat, clon, int(size), c.Name(opt))
		must(os.WriteFile(filepath.Join(baseDir, "terrain", c.Name(opt)+".ter"), []byte(ter), 0o644))
	}

	switch *textures {
	case "neutral":
		writeNeutral(baseDir, res.Cells, opt)
	case "download":
		download(baseDir, res.Cells, opt, *cache, *workers)
	default:
		log.Fatalf("bad -textures %q", *textures)
	}

	base := res.Base.Bytes()
	ov := res.Overlay.Bytes()
	writeAtomic(filepath.Join(ovDir, rel), ov)
	writeAtomic(filepath.Join(baseDir, rel), base)
	log.Printf("wrote base DSF %.1f MB, overlay DSF %.1f MB", float64(len(base))/1e6, float64(len(ov))/1e6)

	// Validate: decode both back.
	for _, p := range []string{filepath.Join(baseDir, rel), filepath.Join(ovDir, rel)} {
		v, err := dsf.ReadFile(p)
		if err != nil {
			log.Fatalf("validate %s: %v", p, err)
		}
		tris := 0
		for _, pt := range v.Patches {
			tris += len(pt.Tris)
		}
		log.Printf("validated %s: %d patches, %d triangles, %d terrain defs, %d bytes other cmds",
			filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(p)))), len(v.Patches), tris, len(v.Terrain), len(v.OtherCmds))
	}
}

func dsfRel(lat, lon int) string {
	fl := func(v int) int { return int(math.Floor(float64(v)/10)) * 10 }
	return filepath.Join("Earth nav data", fmt.Sprintf("%+03d%+04d", fl(lat), fl(lon)), fmt.Sprintf("%+03d%+04d.dsf", lat, lon))
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func writeAtomic(path string, b []byte) {
	tmp := path + ".tmp"
	must(os.WriteFile(tmp, b, 0o644))
	must(os.Rename(tmp, path))
}

// writeNeutral hard-links every texture to one mid-grey BC1 DDS.
func writeNeutral(baseDir string, cells []xpmesh.Cell, opt xpmesh.Options) {
	dds := tile.NewDDS(4096, 4096, nil, nil)
	buf := make([]byte, dds.TotalSize)
	copy(buf, dds.Header())
	// grey 565 (0x8410) in both endpoints, all indices 0
	for off := 128; off+8 <= len(buf); off += 8 {
		binary.LittleEndian.PutUint16(buf[off:], 0x8410)
		binary.LittleEndian.PutUint16(buf[off+2:], 0x8410)
	}
	neutral := filepath.Join(baseDir, "textures", "_neutral.dds")
	must(os.WriteFile(neutral, buf, 0o644))
	for _, c := range cells {
		p := filepath.Join(baseDir, "textures", c.Name(opt)+".dds")
		os.Remove(p)
		must(os.Link(neutral, p))
	}
	log.Printf("linked %d textures to the neutral DDS", len(cells))
}

// download builds every texture's full mip chain from imagery.
func download(baseDir string, cells []xpmesh.Cell, opt xpmesh.Options, cacheDir string, workers int) {
	must(os.MkdirAll(cacheDir, 0o755))
	c := tile.NewCacher(cacheDir, len(cells)+8, 30*time.Second, workers, len(cells)+8, 64)
	jobs := make(chan xpmesh.Cell)
	var done atomic.Int64
	var wg sync.WaitGroup
	start := time.Now()
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for cell := range jobs {
				row, col := cell.Y*16, cell.X*16
				p := filepath.Join(baseDir, "textures", cell.Name(opt)+".dds")
				if fi, err := os.Stat(p); err == nil && fi.Size() == int64(tile.DDSSize()) && fi.Mode().IsRegular() {
					done.Add(1)
					continue
				}
				t, ok := c.Open(row, col, opt.Maptype, opt.Zoom, 0, 0)
				if !ok {
					log.Printf("cannot open tile %s", cell.Name(opt))
					continue
				}
				ctx := context.Background()
				for i := range t.DDS.Mipmaps {
					t.BuildMipmap(ctx, i)
				}
				data := t.DDS.Read(0, t.DDS.TotalSize)
				c.Close(row, col, opt.Maptype, opt.Zoom)
				os.Remove(p)
				writeAtomic(p, data)
				n := done.Add(1)
				log.Printf("texture %d/%d %s (%s)", n, len(cells), cell.Name(opt), time.Since(start).Round(time.Second))
			}
		}()
	}
	for _, cell := range cells {
		jobs <- cell
	}
	close(jobs)
	wg.Wait()
}
