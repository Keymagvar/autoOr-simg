package xpmesh

import (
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
	srcOpen, srcTotal := openEdges(t, src, float64(west), float64(south))
	t.Logf("source: %d open of %d edges", srcOpen, srcTotal)

	res, err := Retexture(src, west, south, Options{Zoom: 16, Maptype: "BI"})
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
}
