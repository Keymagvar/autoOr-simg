package xpmesh

import (
	"encoding/binary"
	"math"
	"os"
	"testing"

	"autoOr-simg/internal/dsf"
)

type gp [2]int64

// openEdges counts physical-mesh edges (on the global 1/8°/65535 lattice)
// used by exactly one triangle and not on the square's border: cracks or
// T-junctions.
func openEdges(t *testing.T, d *dsf.DSF, west, south float64) (open, total int) {
	t.Helper()
	q := func(v []float64) gp {
		return gp{int64(math.Round((v[0] - west) * 8 * 65535)), int64(math.Round((v[1] - south) * 8 * 65535))}
	}
	edges := map[[2]gp]int{}
	for _, p := range d.Patches {
		if p.Flags&1 == 0 {
			continue
		}
		for _, tr := range p.Tris {
			var g [3]gp
			for k, r := range tr {
				g[k] = q(d.Vertex(r))
			}
			for k := 0; k < 3; k++ {
				a, b := g[k], g[(k+1)%3]
				if b[0] < a[0] || b[0] == a[0] && b[1] < a[1] {
					a, b = b, a
				}
				edges[[2]gp{a, b}]++
			}
		}
	}
	const edge = 8 * 65535
	onBorder := func(a, b gp) bool {
		return a[0] == b[0] && (a[0] == 0 || a[0] == edge) || a[1] == b[1] && (a[1] == 0 || a[1] == edge)
	}
	for e, n := range edges {
		total++
		if n == 1 && !onBorder(e[0], e[1]) {
			open++
		}
	}
	return
}

func TestRetextureWatertight(t *testing.T) {
	path := os.Getenv("DSF_TEST_FILE")
	if path == "" {
		t.Skip("DSF_TEST_FILE not set (a Global Scenery DSF, with DSF_TEST_WEST/SOUTH)")
	}
	var west, south int
	if _, err := fmtSscan(os.Getenv("DSF_TEST_SW"), &south, &west); err != nil {
		t.Fatalf("DSF_TEST_SW: %v", err)
	}
	src, err := dsf.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("one zoom", func(t *testing.T) { checkRetexture(t, src, west, south, Options{Zoom: 16, Maptype: "BI"}) })
	t.Run("airports", func(t *testing.T) { checkRetexture(t, src, west, south, mixed(float64(west), float64(south))) })
}

// mixed asks for zoom 18 in a few small boxes, one across the square's
// border, on zoom 16.
func mixed(west, south float64) Options {
	return Options{Zoom: 16, FineZoom: 18, Maptype: "BI", Fine: func(w, s, e, n float64, _ int) bool {
		for _, c := range [][2]float64{{0.3, 0.75}, {0.62, 0.41}, {0.999, 0.5}, {0.1, 0.1}} {
			x, y := west+c[0], south+c[1]
			if w < x+0.03 && e > x-0.03 && s < y+0.02 && n > y-0.02 {
				return true
			}
		}
		return false
	}}
}

// TestRetextureMixedZoom cuts a made-up square: a hilly raster under a
// coarse mesh with a lake, vertex heights partly left to the raster.
func TestRetextureMixedZoom(t *testing.T) {
	const side, west, south = 7, 36, 51
	data := make([]byte, 11*11*2)
	for i := range 121 {
		binary.LittleEndian.PutUint16(data[i*2:], uint16(i*37%500))
	}
	src := &dsf.DSF{
		Terrain: []string{"terrain_Water", "land"},
		Rasters: []dsf.Raster{{Name: "elevation", BPP: 2, Flags: 1, Width: 11, Height: 11, Scale: 1, Data: data}},
	}
	land, water := dsf.Pool{Planes: 5}, dsf.Pool{Planes: 7}
	one := []float64{1, 1, 65535, 2, 2, 1, 1}
	zero := []float64{west, south, -32768, -1, -1, 0, 0}
	land.Scale, land.Offset = one[:5], zero[:5]
	water.Scale, water.Offset = one, zero
	for y := range side + 1 {
		for x := range side + 1 {
			h := -32768.0
			if (x+y)%3 == 0 {
				h = float64(100 + x*10)
			}
			v := []float64{west + float64(x)/side, south + float64(y)/side, h, 0, 0, 0.5, 0.5}
			land.Points = append(land.Points, v[:5])
			water.Points = append(water.Points, v)
		}
	}
	src.Pools = []dsf.Pool{land, water}
	patches := []dsf.Patch{{Terrain: 0, Flags: 1, Far: -1}, {Terrain: 1, Flags: 1, Far: -1}}
	for y := range side {
		for x := range side {
			p, pool := 1, 0
			if x == 2 && y >= 4 { // the lake reaches into the first box
				p, pool = 0, 1
			}
			i := y*(side+1) + x
			r := func(k int) dsf.VRef { return dsf.VRef{Pool: pool, Index: k} }
			patches[p].Tris = append(patches[p].Tris,
				[3]dsf.VRef{r(i), r(i + 1), r(i + side + 2)}, [3]dsf.VRef{r(i), r(i + side + 2), r(i + side + 1)})
		}
	}
	src.Patches = patches
	res := checkRetexture(t, src, west, south, mixed(west, south))
	byZoom := map[int]int{}
	for _, c := range res.Cells {
		byZoom[c.Zoom]++
	}
	if byZoom[16] == 0 || byZoom[17] == 0 || byZoom[18] == 0 {
		t.Errorf("cells per zoom %v, want some of 16, 17 and 18", byZoom)
	}
}

func checkRetexture(t *testing.T, src *dsf.DSF, west, south int, opt Options) *Result {
	t.Helper()
	srcOpen, srcTotal := openEdges(t, src, float64(west), float64(south))
	t.Logf("source: %d open of %d edges", srcOpen, srcTotal)

	res, err := Retexture(src, west, south, opt)
	if err != nil {
		t.Fatal(err)
	}
	out, err := dsf.Decode(res.Base.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	// X-Plane takes a patch's coordinate depth from the selected pool and
	// crashes without one: every patch needs a pool select (op 1) first.
	selects := 0
	for i := 0; i < len(out.OtherCmds); {
		switch out.OtherCmds[i] {
		case 1:
			selects++
			i += 3
		case 3:
			i += 2
		case 4:
			i += 3
		default:
			t.Fatalf("unexpected base command %d", out.OtherCmds[i])
		}
	}
	if selects != len(out.Patches) {
		t.Fatalf("%d pool selects for %d patches", selects, len(out.Patches))
	}
	outOpen, outTotal := openEdges(t, out, float64(west), float64(south))
	t.Logf("retextured: %d open of %d edges", outOpen, outTotal)
	// A sliver flattened by quantization is dropped (X-Plane's flight model
	// catches on vertical faces); it leaves at most 3 zero-width T-junction
	// edges behind. Anything beyond that is a real crack.
	if outOpen-srcOpen > 3*res.Dropped {
		t.Errorf("retexturing opened %d new edges (%d slivers dropped)", outOpen-srcOpen, res.Dropped)
	}

	// the ground covers exactly what it did, all facing the same way
	a0, b0 := planArea(src, float64(west), float64(south))
	a1, b1 := planArea(out, float64(west), float64(south))
	if math.Abs(a1-a0) > 1e-4*math.Abs(a0) || b1 > b0+1e-4*math.Abs(a0) {
		t.Errorf("area %.6f (of it %.6f reversed), was %.6f (%.6f)", a1, b1, a0, b0)
	}

	// every texture coordinate inside [0,1]
	for _, p := range out.Patches {
		if out.Terrain[p.Terrain] == "terrain_Water" {
			continue
		}
		for _, tr := range p.Tris {
			for _, r := range tr {
				v := out.Vertex(r)
				if len(v) != 7 || v[5] < -1e-6 || v[5] > 1+1e-6 || v[6] < -1e-6 || v[6] > 1+1e-6 {
					t.Fatalf("bad ortho vertex %v", v)
				}
			}
		}
	}
	return res
}

// planArea is the ground area in square degrees and how much of it is
// wound against the rest.
func planArea(d *dsf.DSF, west, south float64) (total, reversed float64) {
	var cw, ccw float64
	for _, p := range d.Patches {
		if p.Flags&1 == 0 {
			continue
		}
		for _, tr := range p.Tris {
			a, b, c := d.Vertex(tr[0]), d.Vertex(tr[1]), d.Vertex(tr[2])
			v := ((b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])) / 2
			if v > 0 {
				ccw += v
			} else {
				cw -= v
			}
		}
	}
	return cw + ccw, math.Min(cw, ccw)
}
