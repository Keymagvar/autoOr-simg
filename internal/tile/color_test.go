package tile

import (
	"bytes"
	"testing"

	"autoOr-simg/internal/native"
)

func TestColorApply(t *testing.T) {
	px := func(c Color, r, g, b byte) [3]int {
		im := &native.RGBAImage{Width: 1, Height: 1, Pix: []byte{r, g, b, 255}}
		c.Apply(im)
		if im.Pix[3] != 255 {
			t.Error("alpha changed")
		}
		return [3]int{int(im.Pix[0]), int(im.Pix[1]), int(im.Pix[2])}
	}
	if got := px(Color{}, 10, 120, 250); got != [3]int{10, 120, 250} {
		t.Errorf("no change gives %v", got)
	}
	if got := px(Color{Saturation: -50}, 200, 60, 20); got[0] != got[1] || got[1] != got[2] {
		t.Errorf("no saturation gives %v", got)
	}
	if a, b := px(Color{Saturation: 30}, 120, 100, 80), px(Color{Saturation: -30}, 120, 100, 80); a[0]-a[2] <= 40 || b[0]-b[2] >= 40 {
		t.Errorf("saturation: %v %v", a, b)
	}
	if a, b := px(Color{Brightness: 20}, 100, 100, 100), px(Color{Brightness: -20}, 100, 100, 100); a[0] <= 100 || b[0] >= 100 {
		t.Errorf("brightness: %v %v", a, b)
	}
	if d, l := px(Color{Contrast: 20}, 50, 50, 50), px(Color{Contrast: 20}, 200, 200, 200); d[0] >= 50 || l[0] <= 200 {
		t.Errorf("contrast: %v %v", d, l)
	}
	if got := px(Color{Warmth: 20}, 100, 100, 100); got[0] <= 100 || got[1] != 100 || got[2] >= 100 {
		t.Errorf("warmth: %v", got)
	}
	if got := px(Color{50, 50, 50, 50}, 255, 255, 255); got[0] != 255 || got[1] != 255 {
		t.Errorf("white overflows: %v", got)
	}
}

func TestColorInHeader(t *testing.T) {
	defer SetColor(Color{})
	d := NewDDS(4096, 4096, nil, nil)
	SetColor(Color{})
	plain := d.Header()
	if ColorOf(plain) != (Color{}) || !bytes.Equal(plain[32:76], make([]byte, 44)) {
		t.Error("an unchanged file is marked")
	}
	want := Color{-50, 50, -1, 7}
	SetColor(want)
	h := d.Header()
	if ColorOf(h) != want || len(h) != len(plain) {
		t.Errorf("read back %+v", ColorOf(h))
	}
	if !bytes.Equal(h[:32], plain[:32]) || !bytes.Equal(h[40:], plain[40:]) {
		t.Error("fields X-Plane reads changed")
	}
}

func BenchmarkColorApply4096(b *testing.B) {
	im := &native.RGBAImage{Width: 4096, Height: 4096, Pix: bytes.Repeat([]byte{90, 110, 70, 255}, 4096*4096)}
	for b.Loop() {
		Color{5, 5, -10, 5}.Apply(im)
	}
}
