package live

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

// airportMarginKm is how far beyond an airport's runway ends the sharper
// airport imagery reaches (aprons, taxiways, the circuit's threshold).
const airportMarginKm = 1.0

type box struct{ w, s, e, n float64 }

// Airports is where the sharper airport imagery goes: the box around each
// land airport's runways, indexed by the 1° squares it touches.
type Airports struct {
	Count int
	bySq  map[Square][]box
}

// LoadAirports reads the runways of every land airport X-Plane knows: the
// Global Airports file and the airports in Custom Scenery. Custom ones
// that can't be read are skipped.
func LoadAirports(xplane, customScenery string) (*Airports, error) {
	a := &Airports{bySq: map[Square][]box{}}
	main := filepath.Join(xplane, "Global Scenery", "Global Airports", "Earth nav data", "apt.dat")
	if err := a.readFile(main); err != nil {
		return nil, fmt.Errorf("airport list: %w", err)
	}
	var custom []string
	packs, _ := os.ReadDir(customScenery) // not Glob: the folder's own name may hold a [
	for _, d := range packs {
		p := filepath.Join(customScenery, d.Name(), "Earth nav data", "apt.dat")
		if _, err := os.Stat(p); err == nil { // Stat: packs may be links
			custom = append(custom, p)
		}
	}
	for _, p := range custom {
		_ = a.readFile(p)
	}
	return a, nil
}

func (a *Airports) readFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return a.read(f)
}

// read parses apt.dat: row 1 starts a land airport (16 a seaplane base, 17
// a heliport), row 100 is a runway with both ends' coordinates.
func (a *Airports) read(r io.Reader) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	land := false
	var cur box
	have := false
	flush := func() {
		if have {
			a.add(cur)
		}
		have = false
	}
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) < 3 || line[0] != '1' {
			continue
		}
		i := bytes.IndexAny(line, " \t")
		if i < 0 {
			continue
		}
		switch string(line[:i]) {
		case "1", "16", "17":
			flush()
			land = i == 1
		case "100":
			if !land {
				continue
			}
			f := bytes.Fields(line)
			if len(f) < 20 {
				continue
			}
			for _, k := range []int{9, 18} {
				lat, err1 := strconv.ParseFloat(string(f[k]), 64)
				lon, err2 := strconv.ParseFloat(string(f[k+1]), 64)
				if err1 != nil || err2 != nil || math.Abs(lat) > 85 || math.Abs(lon) > 180 {
					continue
				}
				if !have {
					cur, have = box{lon, lat, lon, lat}, true
					continue
				}
				cur = box{math.Min(cur.w, lon), math.Min(cur.s, lat), math.Max(cur.e, lon), math.Max(cur.n, lat)}
			}
		}
	}
	flush()
	return sc.Err()
}

func (a *Airports) add(b box) {
	if b.e-b.w > 0.5 || b.n-b.s > 0.5 {
		return // bad data, or an airport on the date line
	}
	dy := airportMarginKm / 111.2
	dx := dy / math.Cos((b.s+b.n)/2*math.Pi/180)
	b = box{b.w - dx, b.s - dy, b.e + dx, b.n + dy}
	a.Count++
	for la := int(math.Floor(b.s)); la <= int(math.Floor(b.n)); la++ {
		for lo := int(math.Floor(b.w)); lo <= int(math.Floor(b.e)); lo++ {
			a.bySq[Square{la, lo}] = append(a.bySq[Square{la, lo}], b)
		}
	}
}

// Near reports whether an area touches any airport's box.
func (a *Airports) Near(w, s, e, n float64) bool {
	for la := int(math.Floor(s)); la <= int(math.Floor(n)); la++ {
		for lo := int(math.Floor(w)); lo <= int(math.Floor(e)); lo++ {
			for _, b := range a.bySq[Square{la, lo}] {
				if b.w < e && b.e > w && b.s < n && b.n > s {
					return true
				}
			}
		}
	}
	return false
}
