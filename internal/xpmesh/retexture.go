// Package xpmesh turns a Laminar Global Scenery DSF into an orthophoto
// square: the physical land triangles are cut along the borders of the
// ortho textures and given texture coordinates; water stays X-Plane's; the
// roads, forests and buildings move to a separate overlay DSF.
package xpmesh

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"

	"autoOr-simg/internal/dsf"
)

// Options control the texture grid.
type Options struct {
	Zoom    int    // imagery zoom of the textures (a 4096 px texture is 16x16 tiles of this zoom)
	Maptype string // provider id used in texture names, e.g. "BI"
}

// Cell is one texture: a slippy tile at zoom Zoom-4.
type Cell struct{ X, Y int }

// Name is the AutoOrtho-style texture name: <row>_<col>_<map><zoom>, with
// row/col the top-left tile at the imagery zoom.
func (c Cell) Name(o Options) string {
	return fmt.Sprintf("%d_%d_%s%d", c.Y*16, c.X*16, o.Maptype, o.Zoom)
}

// Result is the rewritten square.
type Result struct {
	Base      *dsf.Writer
	Overlay   *dsf.Writer
	Cells     []Cell
	CellTris  map[Cell]int
	WaterTris int
	Dropped   int // degenerate triangles left out after quantization
}

// pool lattice: 1/8 degree boxes, as Laminar's own pools.
const boxesPerDeg = 8

const rasterElev = -32768.0

type vtx struct {
	lon, lat, elev float64
	raster         bool
	nx, ny         float64
	ex             [2]float64 // planes 5 and 6 of a water vertex
}

func less(a, b *vtx) bool {
	if a.lon != b.lon {
		return a.lon < b.lon
	}
	return a.lat < b.lat
}

// Retexture rewrites src (the square whose south-west corner is west/south).
func Retexture(src *dsf.DSF, west, south int, opt Options) (*Result, error) {
	if opt.Zoom < 5 || opt.Maptype == "" {
		return nil, fmt.Errorf("bad options %+v", opt)
	}
	elev := findRaster(src, "elevation")
	if elev == nil {
		return nil, fmt.Errorf("no elevation raster")
	}
	waterIdx := -1
	for i, t := range src.Terrain {
		if t == "terrain_Water" {
			waterIdx = i
		}
	}
	cz := opt.Zoom - 4
	n := math.Exp2(float64(cz))

	pm := newPools(float64(west), float64(south))
	orthoScale := []float64{1.0 / boxesPerDeg, 1.0 / boxesPerDeg, 65535, 2, 2, 1, 1}
	orthoOffset := []float64{0, 0, -32768, -1, -1, 0, 0}

	cellTris := map[Cell][][3]dsf.VRef{}
	var waterPatches []struct {
		near, far float32
		tris      [][3]dsf.VRef
	}
	res := &Result{CellTris: map[Cell]int{}}

	get := func(r dsf.VRef) vtx {
		p := src.Vertex(r)
		v := vtx{lon: p[0], lat: p[1], elev: p[2]}
		if len(p) > 4 {
			v.nx, v.ny = p[3], p[4]
		}
		if len(p) > 6 {
			v.ex = [2]float64{p[5], p[6]}
		}
		if v.elev <= rasterElev+0.5 {
			v.raster = true
			v.elev = rasterElev
		}
		return v
	}
	// height of a vertex for interpolation: the raster's where it defers to it
	height := func(v *vtx) float64 {
		if v.raster {
			return elev.sample(v.lon, v.lat, float64(west), float64(south))
		}
		return v.elev
	}
	interp := func(a, b *vtx, t float64) vtx {
		if less(b, a) { // canonical order: shared edges cut identically on both sides
			a, b = b, a
			t = 1 - t
		}
		o := vtx{
			lon: a.lon + t*(b.lon-a.lon),
			lat: a.lat + t*(b.lat-a.lat),
			nx:  a.nx + t*(b.nx-a.nx),
			ny:  a.ny + t*(b.ny-a.ny),
			ex:  [2]float64{a.ex[0] + t*(b.ex[0]-a.ex[0]), a.ex[1] + t*(b.ex[1]-a.ex[1])},
		}
		if a.raster && b.raster {
			o.raster, o.elev = true, rasterElev
		} else {
			ha, hb := height(a), height(b)
			o.elev = ha + t*(hb-ha)
		}
		return o
	}
	// clip keeps the part of poly where sign*(coord - val) >= 0
	clip := func(poly []vtx, lonAxis bool, val float64, sign float64) []vtx {
		if len(poly) == 0 {
			return nil
		}
		coord := func(v *vtx) float64 {
			if lonAxis {
				return v.lon
			}
			return v.lat
		}
		var out []vtx
		for i := range poly {
			a, b := &poly[i], &poly[(i+1)%len(poly)]
			da, db := sign*(coord(a)-val), sign*(coord(b)-val)
			if da >= 0 {
				out = append(out, *a)
			}
			if (da >= 0) != (db >= 0) && da != 0 && db != 0 {
				p := interp(a, b, da/(da-db))
				if lonAxis {
					p.lon = val
				} else {
					p.lat = val
				}
				out = append(out, p)
			}
		}
		return out
	}
	tx := func(lon float64) float64 { return (lon + 180) / 360 * n }
	ty := func(lat float64) float64 {
		r := lat * math.Pi / 180
		return (1 - math.Log(math.Tan(r)+1/math.Cos(r))/math.Pi) / 2 * n
	}
	lonOf := func(x float64) float64 { return x/n*360 - 180 }
	latOf := func(y float64) float64 { return math.Atan(math.Sinh(math.Pi*(1-2*y/n))) * 180 / math.Pi }

	// emit fans a clipped polygon into triangles of cell c; water polygons
	// (sp != nil) keep their source pool's planes and go to wt instead.
	emit := func(c Cell, poly []vtx, sp *dsf.Pool, wt *[][3]dsf.VRef) {
		if len(poly) < 3 {
			return
		}
		refs := make([]dsf.VRef, 0, len(poly))
		lat := make([][2]int64, 0, len(poly))
		for i := range poly {
			v := &poly[i]
			var r dsf.VRef
			var g [2]int64
			if sp != nil {
				vals := []float64{v.lon, v.lat, v.elev, v.nx, v.ny, v.ex[0], v.ex[1]}[:sp.Planes]
				r, g = pm.add("water"+sigOf(sp), sp.Scale, sp.Offset, vals)
			} else {
				s := tx(v.lon) - float64(c.X)
				t := float64(c.Y+1) - ty(v.lat)
				vals := []float64{v.lon, v.lat, v.elev, v.nx, v.ny, clamp01(s), clamp01(t)}
				r, g = pm.add("ortho", orthoScale, orthoOffset, vals)
			}
			if k := len(refs); k > 0 && lat[k-1] == g {
				continue
			}
			refs = append(refs, r)
			lat = append(lat, g)
		}
		if len(refs) > 1 && lat[0] == lat[len(lat)-1] {
			refs, lat = refs[:len(refs)-1], lat[:len(lat)-1]
		}
		for i := 1; i+1 < len(refs); i++ {
			if area2(lat[0], lat[i], lat[i+1]) == 0 {
				res.Dropped++
				continue
			}
			tri := [3]dsf.VRef{refs[0], refs[i], refs[i+1]}
			if sp != nil {
				*wt = append(*wt, tri)
			} else {
				cellTris[c] = append(cellTris[c], tri)
			}
		}
	}
	// cut splits a triangle along the texture grid and emits each piece.
	cut := func(tri []vtx, sp *dsf.Pool, wt *[][3]dsf.VRef) {
		minX, maxX := math.Inf(1), math.Inf(-1)
		minY, maxY := math.Inf(1), math.Inf(-1)
		for i := range tri {
			x, y := tx(tri[i].lon), ty(tri[i].lat)
			minX, maxX = math.Min(minX, x), math.Max(maxX, x)
			minY, maxY = math.Min(minY, y), math.Max(maxY, y)
		}
		x0, x1 := int(math.Floor(minX)), int(math.Floor(maxX))
		y0, y1 := int(math.Floor(minY)), int(math.Floor(maxY))
		if x0 == x1 && y0 == y1 {
			emit(Cell{x0, y0}, tri, sp, wt)
			return
		}
		for cx := x0; cx <= x1; cx++ {
			for cy := y0; cy <= y1; cy++ {
				W, E := lonOf(float64(cx)), lonOf(float64(cx+1))
				N, S := latOf(float64(cy)), latOf(float64(cy+1))
				poly := clip(tri, true, W, 1)
				poly = clip(poly, true, E, -1)
				poly = clip(poly, false, S, 1)
				poly = clip(poly, false, N, -1)
				emit(Cell{cx, cy}, poly, sp, wt)
			}
		}
	}

	for _, p := range src.Patches {
		if p.Flags&1 == 0 { // overlay blends: the photo shows the ground instead
			continue
		}
		if p.Terrain == waterIdx {
			var wt [][3]dsf.VRef
			for _, t := range p.Tris {
				cut([]vtx{get(t[0]), get(t[1]), get(t[2])}, &src.Pools[t[0].Pool], &wt)
			}
			waterPatches = append(waterPatches, struct {
				near, far float32
				tris      [][3]dsf.VRef
			}{p.Near, p.Far, wt})
			res.WaterTris += len(wt)
			continue
		}
		for _, t := range p.Tris {
			cut([]vtx{get(t[0]), get(t[1]), get(t[2])}, nil, nil)
		}
	}

	// Terrain list and commands.
	terrain := []string{"terrain_Water"}
	var cells []Cell
	for c := range cellTris {
		cells = append(cells, c)
	}
	sortCells(cells)
	var cmds dsf.CmdBuf
	for _, wp := range waterPatches {
		if len(wp.tris) == 0 {
			continue
		}
		cmds.SetDefinition(0)
		cmds.SelectPool(wp.tris[0][0].Pool)
		cmds.BeginPatch(1, wp.near, wp.far)
		cmds.CrossPoolTriangles(wp.tris)
	}
	for _, c := range cells {
		idx := len(terrain)
		terrain = append(terrain, "terrain/"+c.Name(opt)+".ter")
		cmds.SetDefinition(idx)
		if len(cellTris[c]) > 0 {
			cmds.SelectPool(cellTris[c][0][0].Pool)
		}
		cmds.BeginPatch(1, 0, -1)
		cmds.CrossPoolTriangles(cellTris[c])
		res.CellTris[c] = len(cellTris[c])
	}
	res.Cells = cells

	var rasters []dsf.Raster
	rasters = append(rasters, src.Rasters...)
	res.Base = &dsf.Writer{
		Props:       withProp(src.Props, "sim/creation_agent", "autoOr-simg xpmesh"),
		Terrain:     terrain,
		RasterNames: src.RasterNames,
		Pools:       pm.pools,
		Rasters:     rasters,
		Cmds:        cmds.Bytes(),
	}
	if len(pm.pools) > 65535 {
		return nil, fmt.Errorf("too many pools: %d", len(pm.pools))
	}
	res.Overlay = &dsf.Writer{
		Props:    append(withProp(src.Props, "sim/creation_agent", "autoOr-simg xpmesh"), [2]string{"sim/overlay", "1"}),
		Objects:  src.Objects,
		Polygons: src.Polygons,
		Networks: src.Networks,
		RawGEOD:  src.RawGEOD,
		Cmds:     src.OtherCmds,
	}
	return res, nil
}

// CellBounds returns a cell's west, south, east, north in degrees.
func CellBounds(c Cell, opt Options) (w, s, e, n float64) {
	z := math.Exp2(float64(opt.Zoom - 4))
	lonOf := func(x float64) float64 { return x/z*360 - 180 }
	latOf := func(y float64) float64 { return math.Atan(math.Sinh(math.Pi*(1-2*y/z))) * 180 / math.Pi }
	return lonOf(float64(c.X)), latOf(float64(c.Y + 1)), lonOf(float64(c.X + 1)), latOf(float64(c.Y))
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func area2(a, b, c [2]int64) int64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func sigOf(p *dsf.Pool) string {
	s := strconv.Itoa(p.Planes)
	for k := 2; k < p.Planes; k++ {
		s += fmt.Sprintf("|%g/%g", p.Scale[k], p.Offset[k])
	}
	return s
}

func withProp(props [][2]string, name, val string) [][2]string {
	out := make([][2]string, 0, len(props))
	found := false
	for _, p := range props {
		if p[0] == name {
			p[1], found = val, true
		}
		out = append(out, p)
	}
	if !found {
		out = append(out, [2]string{name, val})
	}
	return out
}

func sortCells(cs []Cell) {
	for i := 1; i < len(cs); i++ {
		for j := i; j > 0 && (cs[j].Y < cs[j-1].Y || cs[j].Y == cs[j-1].Y && cs[j].X < cs[j-1].X); j-- {
			cs[j], cs[j-1] = cs[j-1], cs[j]
		}
	}
}

// ---- pools ----

type poolKey struct {
	sig    string
	bx, by int
}

type pools struct {
	west, south float64
	pools       []dsf.OutPool
	open        map[poolKey]int     // current pool per key
	index       []map[[8]uint16]int // dedupe per pool
}

func newPools(west, south float64) *pools {
	return &pools{west: west, south: south, open: map[poolKey]int{}}
}

// add quantizes vals into the pool of the 1/8° box holding the point, on
// Laminar's lattice, and returns its reference and its global lattice
// position (for degeneracy checks).
func (pm *pools) add(sig string, scale, offset []float64, vals []float64) (dsf.VRef, [2]int64) {
	fx := (vals[0] - pm.west) * boxesPerDeg
	fy := (vals[1] - pm.south) * boxesPerDeg
	bx := min(max(int(math.Floor(fx)), 0), boxesPerDeg-1)
	by := min(max(int(math.Floor(fy)), 0), boxesPerDeg-1)
	gx := int64(math.Round(fx * 65535))
	gy := int64(math.Round(fy * 65535))
	key := poolKey{sig, bx, by}
	pi, ok := pm.open[key]
	if !ok || len(pm.pools[pi].Points) >= 65535 {
		sc := append([]float64(nil), scale...)
		of := append([]float64(nil), offset...)
		sc[0], sc[1] = 1.0/boxesPerDeg, 1.0/boxesPerDeg
		of[0] = pm.west + float64(bx)/boxesPerDeg
		of[1] = pm.south + float64(by)/boxesPerDeg
		pm.pools = append(pm.pools, dsf.OutPool{Scale: sc, Offset: of})
		pm.index = append(pm.index, map[[8]uint16]int{})
		pi = len(pm.pools) - 1
		pm.open[key] = pi
	}
	p := &pm.pools[pi]
	var q [8]uint16
	for k := 0; k < p.Planes(); k++ {
		q[k] = p.Quantize(k, vals[k])
	}
	if i, ok := pm.index[pi][q]; ok {
		return dsf.VRef{Pool: pi, Index: i}, [2]int64{gx, gy}
	}
	p.Points = append(p.Points, append([]uint16(nil), q[:p.Planes()]...))
	i := len(p.Points) - 1
	pm.index[pi][q] = i
	return dsf.VRef{Pool: pi, Index: i}, [2]int64{gx, gy}
}

// ---- elevation raster ----

type raster struct{ r *dsf.Raster }

func findRaster(d *dsf.DSF, name string) *raster {
	for i := range d.Rasters {
		if d.Rasters[i].Name == name {
			return &raster{&d.Rasters[i]}
		}
	}
	return nil
}

func (r *raster) at(x, y int) float64 {
	R := r.r
	x = min(max(x, 0), int(R.Width)-1)
	y = min(max(y, 0), int(R.Height)-1)
	i := (y*int(R.Width) + x) * int(R.BPP)
	var v float64
	switch {
	case R.BPP == 2 && R.Flags&3 == 1:
		v = float64(int16(binary.LittleEndian.Uint16(R.Data[i:])))
	case R.BPP == 2:
		v = float64(binary.LittleEndian.Uint16(R.Data[i:]))
	case R.BPP == 4 && R.Flags&3 == 0:
		v = float64(math.Float32frombits(binary.LittleEndian.Uint32(R.Data[i:])))
	case R.BPP == 4:
		v = float64(int32(binary.LittleEndian.Uint32(R.Data[i:])))
	case R.BPP == 1:
		v = float64(R.Data[i])
	}
	return v*float64(R.Scale) + float64(R.Offset)
}

// sample is a bilinear read; rows run south to north, posts on the edges.
func (r *raster) sample(lon, lat, west, south float64) float64 {
	R := r.r
	fx := (lon - west) * float64(R.Width-1)
	fy := (lat - south) * float64(R.Height-1)
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	dx, dy := fx-float64(x0), fy-float64(y0)
	a := r.at(x0, y0)*(1-dx) + r.at(x0+1, y0)*dx
	b := r.at(x0, y0+1)*(1-dx) + r.at(x0+1, y0+1)*dx
	return a*(1-dy) + b*dy
}

// RasterCheck compares explicit vertex heights with the raster, both row
// orders, to confirm the raster orientation. Returns mean abs error for
// south-up and north-up readings.
func RasterCheck(src *dsf.DSF, west, south int) (southUp, northUp float64, n int) {
	r := findRaster(src, "elevation")
	if r == nil {
		return
	}
	for _, p := range src.Patches {
		if p.Flags&1 == 0 {
			continue
		}
		for _, t := range p.Tris {
			v := src.Vertex(t[0])
			if v[2] <= rasterElev+0.5 {
				continue
			}
			southUp += math.Abs(r.sample(v[0], v[1], float64(west), float64(south)) - v[2])
			northUp += math.Abs(r.sample(v[0], float64(south)+float64(south+1)-v[1], float64(west), float64(south)) - v[2])
			n++
		}
	}
	if n > 0 {
		southUp /= float64(n)
		northUp /= float64(n)
	}
	return
}
