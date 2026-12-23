package tile

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"autoOr-simg/internal/native"
)

// Ground without imagery at the wanted zoom gets the right quarter of the
// next coarser picture, enlarged, and isn't retried.
func TestNoImageryUsesCoarserZoom(t *testing.T) {
	quarters := [4]color.RGBA{{200, 0, 0, 255}, {0, 200, 0, 255}, {0, 0, 200, 255}, {200, 200, 0, 255}}
	im := image.NewRGBA(image.Rect(0, 0, 256, 256))
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			im.Set(x, y, quarters[x/128+2*(y/128)])
		}
	}
	var pic bytes.Buffer
	if err := jpeg.Encode(&pic, im, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("z") == "12" {
			http.NotFound(w, r)
			return
		}
		w.Write(pic.Bytes())
	}))
	defer srv.Close()
	p := testProviderFor(srv.URL)
	p.NoData404 = true
	p.TileURL = func(col, row, zoom, _ int) string {
		return fmt.Sprintf("%s/?x=%d&y=%d&z=%d", srv.URL, col, row, zoom)
	}
	tl := &Tile{Zoom: 12, Maptype: "TEST", CacheDir: t.TempDir(), Provider: p, Client: &http.Client{}, MaxWait: 5 * time.Second,
		DDS: NewDDS(GridSize*256, GridSize*256, native.DefaultDecoder(), native.DefaultCompressor()), log: noopLogger{}}
	img, degraded := tl.fetchComposite(context.Background(), 0, 0, 2, 2, 12)
	if degraded {
		t.Error("degraded: would be retried forever")
	}
	for i, want := range quarters {
		x, y := 128+256*(i%2), 128+256*(i/2)
		px := img.Pix[(y*img.Width+x)*4:]
		for k, w := range []uint8{want.R, want.G, want.B} {
			if d := int(px[k]) - int(w); d < -12 || d > 12 {
				t.Errorf("chunk %d: colour %v, want %v", i, px[:3], want)
				break
			}
		}
	}
}
