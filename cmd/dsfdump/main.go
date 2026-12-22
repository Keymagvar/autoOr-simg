// Command dsfdump prints a summary of a DSF file: properties, definitions,
// pools, rasters and terrain patches.
package main

import (
	"fmt"
	"math"
	"os"
	"sort"

	"autoOr-simg/internal/dsf"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: dsfdump file.dsf")
		os.Exit(2)
	}
	d, err := dsf.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("PROPS:")
	for _, p := range d.Props {
		fmt.Printf("  %s = %s\n", p[0], p[1])
	}
	fmt.Printf("TERT %d, OBJT %d, POLY %d, NETW %d, DEMN %v\n", len(d.Terrain), len(d.Objects), len(d.Polygons), len(d.Networks), d.RasterNames)
	for i, t := range d.Terrain {
		if i < 15 {
			fmt.Printf("  terrain[%d] %s\n", i, t)
		}
	}
	fmt.Printf("POOLS16 %d, POOLS32 %d\n", len(d.Pools), len(d.Pools32))
	planeHist := map[int]int{}
	for _, p := range d.Pools {
		planeHist[p.Planes]++
	}
	fmt.Println("  planes histogram:", planeHist)
	for i, p := range d.Pools {
		if i < 4 || i == len(d.Pools)-1 {
			fmt.Printf("  pool %d: %d pts, %d planes, scale %v offset %v\n", i, len(p.Points), p.Planes, p.Scale, p.Offset)
			if len(p.Points) > 0 {
				fmt.Printf("    first pt %v\n", p.Points[0])
			}
		}
	}
	for _, r := range d.Rasters {
		fmt.Printf("RASTER %s v%d bpp%d flags%d %dx%d scale %g offset %g bytes %d\n", r.Name, r.Version, r.BPP, r.Flags, r.Width, r.Height, r.Scale, r.Offset, len(r.Data))
	}
	type agg struct{ patches, tris, flags int }
	byTer := map[string]*agg{}
	flagHist := map[uint8]int{}
	elevFlag, elevTotal := 0, 0
	minE, maxE := math.Inf(1), math.Inf(-1)
	lodHist := map[[2]float32]int{}
	for _, p := range d.Patches {
		name := d.Terrain[p.Terrain]
		a := byTer[name]
		if a == nil {
			a = &agg{}
			byTer[name] = a
		}
		a.patches++
		a.tris += len(p.Tris)
		flagHist[p.Flags]++
		lodHist[[2]float32{p.Near, p.Far}]++
		for _, t := range p.Tris {
			for _, v := range t {
				e := d.Vertex(v)[2]
				elevTotal++
				if e < -32000 {
					elevFlag++
				} else {
					minE, maxE = math.Min(minE, e), math.Max(maxE, e)
				}
			}
		}
	}
	fmt.Printf("PATCHES %d, flags %v, lod %v\n", len(d.Patches), flagHist, lodHist)
	fmt.Printf("  vertex refs %d, elev<-32000 %d, explicit elev range %.1f..%.1f\n", elevTotal, elevFlag, minE, maxE)
	names := make([]string, 0, len(byTer))
	for n := range byTer {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return byTer[names[i]].tris > byTer[names[j]].tris })
	for i, n := range names {
		if i < 12 {
			fmt.Printf("  %-60s patches %5d tris %7d\n", n, byTer[n].patches, byTer[n].tris)
		}
	}
	// plane counts per terrain kind, overlay vs physical
	pp := map[string]int{}
	for _, p := range d.Patches {
		if len(p.Tris) == 0 {
			continue
		}
		k := fmt.Sprintf("flags=%d planes=%d water=%v", p.Flags, d.Pools[p.Tris[0][0].Pool].Planes, d.Terrain[p.Terrain] == "terrain_Water")
		pp[k]++
	}
	fmt.Println("  patch kinds:", pp)
	fmt.Printf("OTHER CMDS %d bytes\n", len(d.OtherCmds))
}
