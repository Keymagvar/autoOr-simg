package tile

import (
	"encoding/binary"
	"math"
	"sync/atomic"

	"autoOr-simg/internal/native"
)

// Color is how photos are changed before they become textures. Every value
// goes from -ColorMax to ColorMax; all zero leaves the photo as it is.
type Color struct {
	Brightness, Contrast, Saturation, Warmth int
}

const ColorMax = 50

// Clamp keeps the values in range.
func (c Color) Clamp() Color {
	f := func(v int) int { return min(max(v, -ColorMax), ColorMax) }
	return Color{f(c.Brightness), f(c.Contrast), f(c.Saturation), f(c.Warmth)}
}

var textureColor atomic.Pointer[Color]

// SetColor sets the change for every texture built from now on.
func SetColor(c Color) {
	c = c.Clamp()
	textureColor.Store(&c)
}

func currentColor() Color {
	if c := textureColor.Load(); c != nil {
		return *c
	}
	return Color{}
}

// colorOffset is where a DDS file carries its Color, in header bytes the
// format leaves unused: a tag, then the four values. A file built without a
// change has zeros there, like those from before there was one.
const colorOffset = 32

var colorTag = [4]byte{'A', 'O', 'C', '1'}

func (c Color) stamp(header []byte) {
	if c == (Color{}) {
		return
	}
	copy(header[colorOffset:], colorTag[:])
	for i, v := range []int{c.Brightness, c.Contrast, c.Saturation, c.Warmth} {
		header[colorOffset+4+i] = byte(int8(v))
	}
}

// ColorOf reads the Color a DDS file was built with from its header.
func ColorOf(header []byte) Color {
	if len(header) < colorOffset+8 || binary.LittleEndian.Uint32(header[colorOffset:]) != binary.LittleEndian.Uint32(colorTag[:]) {
		return Color{}
	}
	v := header[colorOffset+4:]
	return Color{int(int8(v[0])), int(int8(v[1])), int(int8(v[2])), int(int8(v[3]))}
}

// Apply changes the image in place.
func (c Color) Apply(im *native.RGBAImage) {
	if c == (Color{}) {
		return
	}
	c = c.Clamp()
	// Per channel: contrast around mid-grey, a gain for brightness and one
	// for warmth. In 1/64 steps, so that saturation doesn't band.
	gain := math.Exp2(float64(c.Brightness) / 50)
	contrast := math.Exp2(float64(c.Contrast) / 50)
	warm := float64(c.Warmth) / 50 * 0.25
	var lut [3][256]int32
	for ch, g := range [3]float64{1 + warm, 1, 1 - warm} {
		for v := range 256 {
			x := ((float64(v)/255-0.5)*contrast + 0.5) * gain * g
			lut[ch][v] = int32(math.Round(min(max(x, 0), 1) * 255 * 64))
		}
	}
	sat := int32(math.Round(float64(ColorMax+c.Saturation) / ColorMax * 256)) // 0: grey, 512: twice
	pix := im.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		r, g, b := lut[0][pix[i]], lut[1][pix[i+1]], lut[2][pix[i+2]]
		if sat != 256 {
			grey := (r*54 + g*183 + b*19) >> 8
			r, g, b = grey+(r-grey)*sat>>8, grey+(g-grey)*sat>>8, grey+(b-grey)*sat>>8
		}
		pix[i], pix[i+1], pix[i+2] = to8(r), to8(g), to8(b)
	}
}

func to8(v int32) byte { return byte(min(max((v+32)>>6, 0), 255)) }
