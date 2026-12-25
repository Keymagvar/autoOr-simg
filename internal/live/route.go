package live

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"autoOr-simg/internal/xpudp"
)

// View weights: what the pilot is looking at is built first. The real
// distance is multiplied by a factor that grows with the angle between
// the aircraft's track and the direction to the point: 1 straight ahead,
// 1.5 abeam, 3 behind. Below weightMinGS (on the ground, hovering) the
// track means nothing and plain distance is used. Within FullDetailKm the
// factor is always 1: the nearest ground comes first in every direction,
// and anything farther has a longer weighted distance anyway.
const (
	weightBack  = 3.0
	weightMinGS = 15.0 // m/s, about 30 kt
)

// weightedKm is the distance used to order work: true distance scaled by
// where the point lies relative to the track.
func weightedKm(p xpudp.Position, lat, lon float64) float64 {
	d := haversine(p.Lat, p.Lon, lat, lon)
	return d * viewFactor(p, lat, lon)
}

func viewFactor(p xpudp.Position, lat, lon float64) float64 {
	if p.GSms < weightMinGS || haversine(p.Lat, p.Lon, lat, lon) <= FullDetailKm {
		return 1
	}
	rel := (bearing(p.Lat, p.Lon, lat, lon) - p.TrackDeg) * math.Pi / 180
	behind := (1 - math.Cos(rel)) / 2 // 0 ahead, 0.5 abeam, 1 behind
	return 1 + (weightBack-1)*behind*behind
}

// factorLocked is viewFactor, except that the flight plan's corridor
// counts as straight ahead: that is where the aircraft is going.
// m.mu must be held.
func (m *Manager) factorLocked(lat, lon float64) float64 {
	if m.route != nil && m.route.DistanceKm(lat, lon) <= RouteCorridorKm {
		return 1
	}
	return viewFactor(m.pos, lat, lon)
}

// bearing is the initial great-circle course from 1 to 2, degrees.
func bearing(lat1, lon1, lat2, lon2 float64) float64 {
	φ1, φ2 := lat1*math.Pi/180, lat2*math.Pi/180
	dλ := (lon2 - lon1) * math.Pi / 180
	y := math.Sin(dλ) * math.Cos(φ2)
	x := math.Cos(φ1)*math.Sin(φ2) - math.Sin(φ1)*math.Cos(φ2)*math.Cos(dλ)
	return math.Mod(math.Atan2(y, x)*180/math.Pi+360, 360)
}

// Flight plan pre-building.
const (
	// RouteCorridorKm: textures within this distance either side of the
	// route are pre-built (at low detail, upgraded when the aircraft
	// comes near like any other).
	RouteCorridorKm = 12.0
	// maxRouteSquares caps how many squares ahead along the route are
	// built at once, so a long-haul plan doesn't fill the disk.
	maxRouteSquares = 150
	routeSampleKm   = 2.0
)

// LatLon is a route point. AltFt is its height in the plan (above sea
// level), 0 if it has none.
type LatLon struct{ Lat, Lon, AltFt float64 }

// Route is a loaded flight plan.
type Route struct {
	Name   string
	Points []LatLon
	// squares along the route, in route order, no repeats
	squares []Square
	profile []profilePoint
}

// NewRoute checks the points and works out the squares along them.
func NewRoute(name string, pts []LatLon) (*Route, error) {
	if len(pts) < 2 {
		return nil, errors.New("a flight plan needs at least two waypoints with coordinates")
	}
	r := &Route{Name: name, Points: pts, profile: heightProfile(pts)}
	seen := map[Square]bool{}
	add := func(lat, lon float64) {
		s := Square{int(math.Floor(lat)), int(math.Floor(lon))}
		if !seen[s] {
			seen[s] = true
			r.squares = append(r.squares, s)
		}
	}
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		leg := haversine(a.Lat, a.Lon, b.Lat, b.Lon)
		crs := bearing(a.Lat, a.Lon, b.Lat, b.Lon)
		n := max(1, int(math.Ceil(leg/routeSampleKm)))
		for k := 0; k <= n; k++ {
			lat, lon := Project(a.Lat, a.Lon, crs, leg*float64(k)/float64(n))
			add(lat, lon)
			for _, side := range []float64{-90, 90} {
				add(Project(lat, lon, crs+side, RouteCorridorKm))
			}
		}
	}
	return r, nil
}

// Squares returns the squares along the route in route order.
func (r *Route) Squares() []Square { return r.squares }

// DistanceKm is the distance from a point to the nearest leg.
func (r *Route) DistanceKm(lat, lon float64) float64 {
	best := math.Inf(1)
	for i := 0; i+1 < len(r.Points); i++ {
		best = math.Min(best, segmentKm(lat, lon, r.Points[i], r.Points[i+1]))
	}
	return best
}

// segmentKm: distance from p to the segment a-b on a local flat
// projection around p (fine at corridor scale; legs are sampled for
// anything bigger by NewRoute).
func segmentKm(lat, lon float64, a, b LatLon) float64 {
	const kmPerDeg = 111.32
	k := math.Cos(lat * math.Pi / 180)
	ax, ay := (a.Lon-lon)*k*kmPerDeg, (a.Lat-lat)*kmPerDeg
	bx, by := (b.Lon-lon)*k*kmPerDeg, (b.Lat-lat)*kmPerDeg
	dx, dy := bx-ax, by-ay
	t := 0.0
	if l2 := dx*dx + dy*dy; l2 > 0 {
		t = math.Max(0, math.Min(1, -(ax*dx+ay*dy)/l2))
	}
	x, y := ax+t*dx, ay+t*dy
	flat := math.Hypot(x, y)
	if flat > 500 { // far away: the flat projection is off; use the nearer end
		return math.Min(haversine(lat, lon, a.Lat, a.Lon), haversine(lat, lon, b.Lat, b.Lon))
	}
	return flat
}

// ahead returns up to max route squares starting at the one nearest the
// aircraft (all from the start if there's no position).
func (r *Route) ahead(p xpudp.Position, limit int) []Square {
	start := 0
	if p.Valid() {
		best := math.Inf(1)
		for i, s := range r.squares {
			if d := DistanceKm(p.Lat, p.Lon, s); d < best {
				best, start = d, i
			}
		}
	}
	end := min(len(r.squares), start+limit)
	return r.squares[start:end]
}

// ParseFMS reads an X-Plane .fms flight plan (format 3 or 1100) and
// returns its waypoints. Each waypoint line is "type ident [via] alt lat
// lon"; the last two numbers are the coordinates.
func ParseFMS(data []byte) ([]LatLon, error) {
	if len(data) > 1<<20 {
		return nil, errors.New("file too large for a flight plan")
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	var pts []LatLon
	lineNo := 0
	for sc.Scan() {
		lineNo++
		f := strings.Fields(sc.Text())
		if len(f) < 5 {
			continue // header lines: I/A, "1100 Version", CYCLE, ADEP, NUMENR ...
		}
		if _, err := strconv.Atoi(f[0]); err != nil {
			continue
		}
		lat, err1 := strconv.ParseFloat(f[len(f)-2], 64)
		lon, err2 := strconv.ParseFloat(f[len(f)-1], 64)
		if err1 != nil || err2 != nil {
			continue
		}
		if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
			return nil, fmt.Errorf("line %d: coordinates out of range: %v %v", lineNo, lat, lon)
		}
		if lat == 0 && lon == 0 {
			continue // unresolved waypoint
		}
		if n := len(pts); n > 0 && pts[n-1].Lat == lat && pts[n-1].Lon == lon {
			continue
		}
		alt, err := strconv.ParseFloat(f[len(f)-3], 64)
		if err != nil || alt < 0 || alt > 70000 {
			alt = 0
		}
		pts = append(pts, LatLon{lat, lon, alt})
	}
	if len(pts) < 2 {
		return nil, errors.New("no waypoints with coordinates found: is this an X-Plane .fms file?")
	}
	return pts, nil
}
