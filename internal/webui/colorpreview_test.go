package webui

import (
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestColorPreview(t *testing.T) {
	srv, cfg, _ := newTestServer(t)
	cfg.Paths.CacheDir = t.TempDir() // not the real one
	get := func(q string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		srv.handleColorPreview(w, httptest.NewRequest("GET", "/api/color-preview?"+q, nil))
		return w
	}
	if w := get("n=0"); w.Code != 404 {
		t.Fatalf("empty cache: %d", w.Code)
	}
	for c := range previewCols {
		for r := range previewRows {
			im := image.NewRGBA(image.Rect(0, 0, 256, 256))
			for i := range im.Pix {
				im.Pix[i] = []byte{160, 90, 40, 255}[i%4]
			}
			f, err := os.Create(filepath.Join(cfg.Paths.CacheDir, fmt.Sprintf("%d_%d_16_%s.jpg", 100+c, 200+r, cfg.Maptype())))
			if err != nil {
				t.Fatal(err)
			}
			jpeg.Encode(f, im, &jpeg.Options{Quality: 95})
			f.Close()
		}
	}
	at := func(q string) color.RGBA {
		w := get(q)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", q, w.Code, w.Body)
		}
		im, err := jpeg.Decode(w.Body)
		if err != nil || im.Bounds().Dx() != 768 || im.Bounds().Dy() != 512 {
			t.Fatalf("%s: %v", q, err)
		}
		return color.RGBAModel.Convert(im.At(600, 400)).(color.RGBA)
	}
	if grey := at("n=0&s=-50"); max(grey.R, grey.G, grey.B)-min(grey.R, grey.G, grey.B) > 3 {
		t.Errorf("no saturation gives %v", grey)
	}
	if plain := at("n=7"); plain.R < 150 || plain.B > 50 {
		t.Errorf("the photo itself was changed: %v", plain)
	}
}
