package xpmesh

import (
	"math"
	"sort"
)

// CellBounds returns a cell's west, south, east, north in degrees.
func CellBounds(c Cell) (w, s, e, n float64) {
	z := math.Exp2(float64(c.Zoom - 4))
	return lonOf(float64(c.X), z), latOf(float64(c.Y+1), z), lonOf(float64(c.X+1), z), latOf(float64(c.Y), z)
}

func lonOf(x, n float64) float64 { return x/n*360 - 180 }
func latOf(y, n float64) float64 {
	return math.Atan(math.Sinh(math.Pi*(1-2*y/n))) * 180 / math.Pi
}

// grid is the texture layout: cells of the base zoom, split into four one
// zoom sharper, again and again, wherever Options.Fine asks for it. It
// depends only on the position, never on the square being cut, so
// neighbouring squares agree along their border.
type grid struct {
	opt    Options
	splits map[Cell]bool
	cuts   map[sideKey][]float64
}

type sideKey struct {
	c    Cell
	side int
}

const (
	sideW = iota
	sideE
	sideS
	sideN
)

func newGrid(opt Options) *grid {
	return &grid{opt: opt, splits: map[Cell]bool{}, cuts: map[sideKey][]float64{}}
}

// split reports whether a cell is divided into its four children.
func (g *grid) split(c Cell) bool {
	if g.opt.Fine == nil || c.Zoom >= g.opt.FineZoom {
		return false
	}
	v, ok := g.splits[c]
	if !ok {
		w, s, e, n := CellBounds(c)
		v = g.opt.Fine(w, s, e, n, c.Zoom)
		g.splits[c] = v
	}
	return v
}

// sideCuts returns where the cells across one side of c have corners
// strictly inside that side: latitudes for sideW/sideE, longitudes for
// sideS/sideN, ascending. c's own triangles need vertices there too:
// X-Plane takes many vertex heights from the elevation raster, so a vertex
// on one side only would leave a gap in the ground.
func (g *grid) sideCuts(c Cell, side int) []float64 {
	k := sideKey{c, side}
	if v, ok := g.cuts[k]; ok {
		return v
	}
	nb := c
	switch side {
	case sideW:
		nb.X--
	case sideE:
		nb.X++
	case sideS:
		nb.Y++
	case sideN:
		nb.Y--
	}
	var out []float64
	var walk func(Cell)
	walk = func(q Cell) {
		if !g.split(q) {
			return
		}
		z := math.Exp2(float64(q.Zoom - 3)) // the children's grid
		a := Cell{q.X * 2, q.Y * 2, q.Zoom + 1}
		b := a
		switch side { // the two children that touch c
		case sideW:
			a.X, b.X, b.Y = a.X+1, b.X+1, b.Y+1
		case sideE:
			b.Y++
		case sideS:
			b.X++
		case sideN:
			a.Y, b.Y, b.X = a.Y+1, b.Y+1, b.X+1
		}
		if side == sideW || side == sideE {
			out = append(out, latOf(float64(q.Y*2+1), z))
		} else {
			out = append(out, lonOf(float64(q.X*2+1), z))
		}
		walk(a)
		walk(b)
	}
	if g.covered(nb) {
		walk(nb)
	}
	sort.Float64s(out)
	g.cuts[k] = out
	return out
}

// covered reports whether the layout reaches down to c's zoom at c; if
// not, a coarser cell lies there and has no corners inside c's side.
func (g *grid) covered(c Cell) bool {
	for c.Zoom > g.opt.Zoom {
		c = Cell{c.X >> 1, c.Y >> 1, c.Zoom - 1}
		if !g.split(c) {
			return false
		}
	}
	return true
}
