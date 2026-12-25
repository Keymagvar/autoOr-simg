package webui

import (
	"fmt"
	"image"
	"image/jpeg"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"autoOr-simg/internal/native"
	"autoOr-simg/internal/tile"
)

// The colour preview shows downloaded photos with the sliders applied, by
// the same code that builds the textures.
const (
	previewCols, previewRows = 3, 2
	previewSamples           = 12
	previewKeep              = 10 * time.Minute
	previewLook              = 200_000 // file names looked at
)

type previewCache struct {
	mu      sync.Mutex
	key     string
	at      time.Time
	corners []photo // top left photo of each sample
	n       int     // the sample in img
	img     *native.RGBAImage
}

type photo struct {
	col, row, zoom int
	maptype        string
}

func (p photo) path(dir string) string {
	return filepath.Join(dir, fmt.Sprintf("%d_%d_%d_%s.jpg", p.col, p.row, p.zoom, p.maptype))
}

func parsePhoto(name string) (p photo, ok bool) {
	f := strings.SplitN(strings.TrimSuffix(name, ".jpg"), "_", 4)
	if len(f) != 4 || !strings.HasSuffix(name, ".jpg") {
		return p, false
	}
	var err [3]error
	p.col, err[0] = strconv.Atoi(f[0])
	p.row, err[1] = strconv.Atoi(f[1])
	p.zoom, err[2] = strconv.Atoi(f[2])
	p.maptype = f[3]
	return p, err[0] == nil && err[1] == nil && err[2] == nil
}

// findSamples picks places of which every photo is there, from the given
// provider if it has any.
func findSamples(dir, maptype string) []photo {
	d, err := os.Open(dir)
	if err != nil {
		return nil
	}
	names, _ := d.Readdirnames(previewLook)
	d.Close()
	var wanted, other []photo
	for _, n := range names {
		if p, ok := parsePhoto(n); ok && p.zoom >= 15 && p.zoom <= 17 {
			if p.maptype == maptype {
				wanted = append(wanted, p)
			} else {
				other = append(other, p)
			}
		}
	}
	for _, list := range [][]photo{wanted, other} {
		var out []photo
		rand.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
		for i, p := range list {
			if len(out) == previewSamples || i == 5000 {
				break
			}
			if whole(dir, p) {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

func whole(dir string, p photo) bool {
	for r := range previewRows {
		for c := range previewCols {
			q := p
			q.col, q.row = p.col+c, p.row+r
			if _, err := os.Stat(q.path(dir)); err != nil {
				return false
			}
		}
	}
	return true
}

func loadSample(dir string, p photo) (*native.RGBAImage, error) {
	out := &native.RGBAImage{Width: previewCols * 256, Height: previewRows * 256}
	out.Pix = make([]byte, out.Width*out.Height*4)
	for r := range previewRows {
		for c := range previewCols {
			q := p
			q.col, q.row = p.col+c, p.row+r
			b, err := os.ReadFile(q.path(dir))
			if err != nil {
				return nil, err
			}
			im, err := native.DefaultDecoder().Decode(b)
			if err != nil {
				return nil, err
			}
			if im.Width != 256 || im.Height != 256 {
				return nil, fmt.Errorf("photo is %dx%d", im.Width, im.Height)
			}
			for y := range 256 {
				copy(out.Pix[((r*256+y)*out.Width+c*256)*4:], im.Pix[y*256*4:(y+1)*256*4])
			}
		}
	}
	return out, nil
}

// sample returns a copy of the n-th sample, for the caller to change.
func (pc *previewCache) sample(dir, maptype string, n int) (*native.RGBAImage, error) {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if key := dir + "|" + maptype; pc.key != key || time.Since(pc.at) > previewKeep || len(pc.corners) == 0 {
		pc.key, pc.at, pc.corners, pc.img = key, time.Now(), findSamples(dir, maptype), nil
	}
	if len(pc.corners) == 0 {
		return nil, os.ErrNotExist
	}
	n %= len(pc.corners)
	if pc.img == nil || pc.n != n {
		im, err := loadSample(dir, pc.corners[n])
		if err != nil {
			pc.corners = nil // deleted meanwhile: look again next time
			return nil, err
		}
		pc.n, pc.img = n, im
	}
	out := *pc.img
	out.Pix = append([]byte(nil), pc.img.Pix...)
	return &out, nil
}

// handleColorPreview: ?n=sample&b=&c=&s=&w= -> JPEG.
func (s *Server) handleColorPreview(w http.ResponseWriter, r *http.Request) {
	num := func(k string) int { v, _ := strconv.Atoi(r.URL.Query().Get(k)); return v }
	s.state.mu.Lock()
	dir, maptype := s.cfg.Paths.CacheDir, s.cfg.Maptype()
	s.state.mu.Unlock()
	im, err := s.preview.sample(dir, maptype, max(0, num("n")))
	if err != nil {
		http.Error(w, "no downloaded photos to show", http.StatusNotFound)
		return
	}
	tile.Color{Brightness: num("b"), Contrast: num("c"), Saturation: num("s"), Warmth: num("w")}.Apply(im)
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	jpeg.Encode(w, &image.RGBA{Pix: im.Pix, Stride: im.Width * 4, Rect: image.Rect(0, 0, im.Width, im.Height)}, &jpeg.Options{Quality: 90})
}
