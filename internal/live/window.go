// Package live streams orthophoto scenery into X-Plane as ordinary files:
// it follows the aircraft and builds each 1° square (DSF, .ter files,
// textures) from X-Plane's own Global Scenery before X-Plane loads it.
// No virtual filesystem.
package live

import (
	"fmt"
	"math"
	"sort"
)

// Square is a 1° tile named by its south-west corner.
type Square struct{ Lat, Lon int }

func (s Square) String() string { return fmt.Sprintf("%+03d%+04d", s.Lat, s.Lon) }

// DSFRel is the square's DSF path relative to a scenery pack.
func (s Square) DSFRel() string {
	fl := func(v int) int { return int(math.Floor(float64(v)/10)) * 10 }
	return fmt.Sprintf("Earth nav data/%+03d%+04d/%s.dsf", fl(s.Lat), fl(s.Lon), s)
}

// Centre returns the square's centre.
func (s Square) Centre() (lat, lon float64) { return float64(s.Lat) + 0.5, float64(s.Lon) + 0.5 }

// Window is the block of squares X-Plane 12 keeps loaded around the
// aircraft: 4 columns of longitude centred on the nearest square boundary,
// 3 rows of latitude centred on the aircraft's row (measured by the
// OrthoStudio XP project's probe flights, 12.4.x).
func Window(lat, lon float64) []Square { return block(lat, lon, 0) }

// Wanted is the window plus ring squares on every side: what must exist on
// disk before X-Plane reaches it.
func Wanted(lat, lon float64, ring int) []Square { return block(lat, lon, ring) }

func block(lat, lon float64, ring int) []Square {
	b := int(math.Round(lon))
	r := int(math.Floor(lat))
	var out []Square
	for la := r - 1 - ring; la <= r+1+ring; la++ {
		if la < -90 || la > 89 {
			continue
		}
		for lo := b - 2 - ring; lo <= b+1+ring; lo++ {
			out = append(out, Square{la, wrapLon(lo)})
		}
	}
	return out
}

func wrapLon(lo int) int {
	for lo < -180 {
		lo += 360
	}
	for lo >= 180 {
		lo -= 360
	}
	return lo
}

// DistanceKm is the great-circle distance from a point to a square's centre.
func DistanceKm(lat, lon float64, s Square) float64 {
	clat, clon := s.Centre()
	return haversine(lat, lon, clat, clon)
}

// HaversineKm is the great-circle distance between two points.
func HaversineKm(lat1, lon1, lat2, lon2 float64) float64 { return haversine(lat1, lon1, lat2, lon2) }

func haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371.0
	p1, p2 := lat1*math.Pi/180, lat2*math.Pi/180
	dp := p2 - p1
	dl := (lon2 - lon1) * math.Pi / 180
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}

// Project moves a point along a true track by distKm.
func Project(lat, lon, trackDeg, distKm float64) (float64, float64) {
	const r = 6371.0
	d := distKm / r
	th := trackDeg * math.Pi / 180
	p1, l1 := lat*math.Pi/180, lon*math.Pi/180
	p2 := math.Asin(math.Sin(p1)*math.Cos(d) + math.Cos(p1)*math.Sin(d)*math.Cos(th))
	l2 := l1 + math.Atan2(math.Sin(th)*math.Sin(d)*math.Cos(p1), math.Cos(d)-math.Sin(p1)*math.Sin(p2))
	return p2 * 180 / math.Pi, math.Mod(l2*180/math.Pi+540, 360) - 180
}

// SortByDistance orders squares nearest first.
func SortByDistance(sq []Square, lat, lon float64) {
	sort.Slice(sq, func(i, j int) bool { return DistanceKm(lat, lon, sq[i]) < DistanceKm(lat, lon, sq[j]) })
}

// squareDist is the Chebyshev distance in squares from s to the window
// (0 inside it).
func squareDist(s Square, win []Square) int {
	best := math.MaxInt
	for _, w := range win {
		dl := abs(s.Lat - w.Lat)
		do := abs(wrapLon(s.Lon - w.Lon))
		best = min(best, max(dl, do))
	}
	return best
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
