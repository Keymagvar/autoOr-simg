package live

import (
	"time"

	"autoOr-simg/internal/xpudp"
)

// ReloadCommand makes X-Plane reload the scenery around the aircraft.
const ReloadCommand = "sim/operation/reload_scenery"

const (
	// reloadGrace: X-Plane loads the area before it starts sending its
	// position, by up to this much (loading screen). DSFs written after
	// connect-reloadGrace may have missed that load.
	reloadGrace = 2 * time.Minute
	// jumpKm: a position change this big between two updates is a
	// teleport or a new flight, and X-Plane loads the new area then.
	jumpKm       = 50.0
	jumpGrace    = 20 * time.Second
	reloadMinGap = 5 * time.Minute
)

// Reloader decides when to reload X-Plane's scenery automatically: once
// after X-Plane connects (or the aircraft is moved far), as soon as the
// squares of X-Plane's loaded area are all built, and only if one of
// them was written after X-Plane loaded that area. It never fires in
// ordinary flight, where squares are built before X-Plane gets to them.
type Reloader struct {
	armed     bool
	loadedAt  time.Time // when X-Plane last loaded its area (estimate)
	lastSent  time.Time
	connected bool
	last      xpudp.Position
}

// Step is called on every position update. It reports whether to send
// the reload now, and why.
func (r *Reloader) Step(now time.Time, connected bool, p xpudp.Position, settled bool, newest time.Time) (send bool, why string) {
	defer func() { r.connected = connected }()
	if !connected || !p.Valid() {
		return false, ""
	}
	switch {
	case !r.connected:
		r.armed, r.loadedAt = true, now.Add(-reloadGrace)
	case r.last.Valid() && haversine(r.last.Lat, r.last.Lon, p.Lat, p.Lon) > jumpKm:
		r.armed, r.loadedAt = true, now.Add(-jumpGrace)
	}
	r.last = p
	if !r.armed || !settled {
		return false, ""
	}
	r.armed = false
	if !newest.After(r.loadedAt) {
		return false, "" // our files were there before X-Plane loaded the area
	}
	if !r.lastSent.IsZero() && now.Sub(r.lastSent) < reloadMinGap {
		return false, ""
	}
	r.lastSent, r.loadedAt = now, now
	return true, "squares around the aircraft were written after X-Plane loaded them"
}

// Sent records a reload sent by hand, so the automatic one doesn't
// repeat it right away.
func (r *Reloader) Sent(now time.Time) { r.lastSent, r.loadedAt, r.armed = now, now, false }
