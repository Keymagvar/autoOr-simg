package live

import (
	"math"

	"autoOr-simg/internal/xpmesh"
	"autoOr-simg/internal/xpudp"
)

// Detail follows the height the aircraft has now, so from cruise the
// arrival is built coarse and has to be sharpened in a hurry on the way
// down. With a flight plan the height further on is known: the ground along
// the next routeAheadSec of it gets the detail it will need there.
const (
	routeAheadSec   = 900
	routeAheadMinKm = 60 // also when parked: the climb-out
	routeAheadMaxKm = 250
	routeStepKm     = 3.0
	offRouteKm      = 30.0 // farther from the plan than this, it says nothing
	// profileSlope is a shallow climb or descent (2.3°; airliners fly about
	// 3): where the real flight is lower than the plan the ground must not
	// be coarse.
	profileSlope = 0.04
	airportMaxFt = 15000 // a plan that ends higher ends at a waypoint
	kmPerFt      = 0.0003048
	kmPerDegLat  = 111.2
)

// profilePoint is a point of the plan and the height above ground there.
type profilePoint struct {
	lat, lon, km, high float64
}

// heightProfile samples the plan every routeStepKm.
func heightProfile(pts []LatLon) []profilePoint {
	at := make([]float64, len(pts)) // km from the start
	for i := 1; i < len(pts); i++ {
		at[i] = at[i-1] + haversine(pts[i-1].Lat, pts[i-1].Lon, pts[i].Lat, pts[i].Lon)
	}
	last := len(pts) - 1
	total := at[last]
	fromGround, toGround := pts[0].AltFt < airportMaxFt, pts[last].AltFt < airportMaxFt
	ground := func(km float64) float64 { // between the elevations of the two airports
		a, b := pts[0].AltFt, pts[last].AltFt
		if !fromGround {
			a = 0
		}
		if !toGround {
			b = 0
		}
		return (a + (b-a)*km/max(total, 1)) * kmPerFt
	}
	// Waypoints without a height in the plan have 0. Without any height on
	// the way only the slope counts.
	var known []int
	for i := range pts {
		if i == 0 || i == last || pts[i].AltFt > 0 {
			known = append(known, i)
		}
	}
	planned := func(km float64) float64 {
		if len(known) < 3 && fromGround && toGround {
			return math.Inf(1)
		}
		for k := 1; k < len(known); k++ {
			i, j := known[k-1], known[k]
			if km <= at[j] || j == last {
				f := min(1, (km-at[i])/max(at[j]-at[i], 1e-6))
				return (pts[i].AltFt + (pts[j].AltFt-pts[i].AltFt)*f) * kmPerFt
			}
		}
		return math.Inf(1)
	}
	var out []profilePoint
	add := func(lat, lon, km float64) {
		h := planned(km) - ground(km)
		if fromGround {
			h = min(h, km*profileSlope)
		}
		if toGround {
			h = min(h, (total-km)*profileSlope)
		}
		out = append(out, profilePoint{lat, lon, km, max(0, h)})
	}
	for i := 0; i < last; i++ {
		leg := at[i+1] - at[i]
		crs := bearing(pts[i].Lat, pts[i].Lon, pts[i+1].Lat, pts[i+1].Lon)
		for n, k := max(1, int(math.Ceil(leg/routeStepKm))), 0; k < n; k++ {
			d := leg * float64(k) / float64(n)
			lat, lon := Project(pts[i].Lat, pts[i].Lon, crs, d)
			add(lat, lon, at[i]+d)
		}
	}
	add(pts[last].Lat, pts[last].Lon, total)
	return out
}

// routeAhead is the part of the plan being prepared, and what it asks of
// each texture. Working that out for every texture on every look would be
// too slow, so it is kept until the aircraft has moved on.
type routeAhead struct {
	route  *Route
	at     xpudp.Position
	points []profilePoint
	skip   map[xpmesh.Cell]int
	told   bool // the arrival was announced in the log
}

// routeSkipLocked is how many of the sharpest levels of a texture X-Plane
// will not ask for on the next stretch of the flight plan. m.mu must be held.
func (m *Manager) routeSkipLocked(c xpmesh.Cell) int {
	a := &m.ahead
	if m.route == nil || !m.pos.Valid() {
		return len(levelEnds)
	}
	if a.route != m.route || haversine(a.at.Lat, a.at.Lon, m.pos.Lat, m.pos.Lon) > 2 || math.Abs(a.at.GSms-m.pos.GSms) > 20 {
		told := a.told && a.route == m.route
		*a = routeAhead{route: m.route, at: m.pos, skip: map[xpmesh.Cell]int{}, told: told}
		a.points = m.route.next(m.pos)
		if n := len(a.points); n > 0 && !told {
			all := m.route.profile
			if a.points[n-1] == all[len(all)-1] {
				a.told = true
				m.cfg.Log.Info("arrival in reach: its ground is sharpened ahead of the descent",
					"plan", m.route.Name, "km_to_go", int(a.points[n-1].km-a.points[0].km))
			}
		}
	}
	if len(a.points) == 0 {
		return len(levelEnds)
	}
	skip, ok := a.skip[c]
	if !ok {
		skip = skipAlong(a.points, c)
		a.skip[c] = skip
	}
	return skip
}

// next is the profile from the aircraft on, as far as it is prepared; nil
// when the aircraft is not on the plan.
func (r *Route) next(p xpudp.Position) []profilePoint {
	from, best := 0, math.Inf(1)
	for i, q := range r.profile {
		if d := haversine(p.Lat, p.Lon, q.lat, q.lon); d < best {
			from, best = i, d
		}
	}
	if best > offRouteKm {
		return nil
	}
	reach := min(max(p.GSms*routeAheadSec/1000, routeAheadMinKm), routeAheadMaxKm)
	to := from
	for to < len(r.profile) && r.profile[to].km-r.profile[from].km <= reach {
		to++
	}
	return r.profile[from:to]
}

func skipAlong(pts []profilePoint, c xpmesh.Cell) int {
	w, s, e, n := xpmesh.CellBounds(c)
	kmLon := kmPerDegLat * math.Cos((s+n)/2*math.Pi/180)
	width := (e - w) * kmLon
	mid, half := (w+e)/2, (e-w)/2
	near := math.Inf(1) // only the smallest distance matters: the level grows with it
	for _, p := range pts {
		dx := math.Abs(p.lon - mid)
		if dx > 180 {
			dx = 360 - dx
		}
		x := max(0, dx-half) * kmLon
		y := max(0, s-p.lat, p.lat-n) * kmPerDegLat
		flat, h := max(0, math.Sqrt(x*x+y*y)-minLeadKm), max(0, p.high-descentKm)
		near = min(near, flat*flat+h*h)
	}
	return levelAt(math.Sqrt(near), width)
}
