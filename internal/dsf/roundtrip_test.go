package dsf

import (
	"os"
	"testing"
)

// TestRoundTrip writes a small mesh and reads it back.
func TestRoundTrip(t *testing.T) {
	pool := OutPool{
		Scale:  []float64{0.125, 0.125, 65535, 2, 2},
		Offset: []float64{-76, 6, -32768, -1, -1},
	}
	pts := [][]float64{
		{-75.99, 6.01, 1500, 0, 0},
		{-75.90, 6.01, -32768, 0, 0},
		{-75.95, 6.10, 1490, 0, 0},
	}
	for _, p := range pts {
		q := make([]uint16, 5)
		for k := range p {
			q[k] = pool.Quantize(k, p[k])
		}
		pool.Points = append(pool.Points, q)
	}
	var cmds CmdBuf
	cmds.SetDefinition(1)
	cmds.BeginPatch(1, 0, -1)
	cmds.CrossPoolTriangles([][3]VRef{{{0, 0}, {0, 1}, {0, 2}}})
	w := Writer{
		Props:   [][2]string{{"sim/west", "-76"}, {"sim/east", "-75"}, {"sim/north", "7"}, {"sim/south", "6"}},
		Terrain: []string{"terrain_Water", "terrain/a.ter"},
		Pools:   []OutPool{pool},
		Cmds:    cmds.Bytes(),
	}
	d, err := Decode(w.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Patches) != 1 || len(d.Patches[0].Tris) != 1 || d.Patches[0].Terrain != 1 || d.Patches[0].Flags != 1 {
		t.Fatalf("patches = %+v", d.Patches)
	}
	for i, v := range d.Patches[0].Tris[0] {
		got := d.Vertex(v)
		for k := range got {
			if diff := got[k] - pts[i][k]; diff > 1e-5 && k < 2 || (k == 2 && (diff > 0.5 || diff < -0.5)) {
				t.Errorf("pt %d plane %d = %v want %v", i, k, got[k], pts[i][k])
			}
		}
	}
	if d.Prop("sim/north") != "7" {
		t.Errorf("props %v", d.Props)
	}
}

// TestLaminarSquare decodes a real Global Scenery DSF when one is available.
func TestLaminarSquare(t *testing.T) {
	path := os.Getenv("DSF_TEST_FILE")
	if path == "" {
		t.Skip("DSF_TEST_FILE not set")
	}
	d, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Patches) == 0 || len(d.Pools) == 0 {
		t.Fatal("no patches or pools")
	}
}
