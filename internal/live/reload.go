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
	// ReloadNeedFree is the video memory that must be free for a reload.
	// X-Plane crashes when it runs out, and its use grew by about 2.5 GB
	// in the 30 s before a crash measured on a 12 GB card.
	ReloadNeedFree = 3 << 30
	// reloadHoldMax is how long a reload waits for video memory; after
	// that it is dropped, so it can't freeze X-Plane later in the flight.
	reloadHoldMax = 2 * time.Minute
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
	heldSince time.Time // waiting for video memory since; zero if not
}

// ReloadAction is what Step decided.
type ReloadAction int

const (
	ReloadNo   ReloadAction = iota
	ReloadSend              // send the reload now
	ReloadHeld              // due, but video memory is short: waiting
	ReloadSkip              // waited too long: dropped (reported once)
)

// Step is called on every position update. room says whether there is
// enough free video memory for a reload.
func (r *Reloader) Step(now time.Time, connected bool, p xpudp.Position, settled bool, newest time.Time, room bool) ReloadAction {
	defer func() { r.connected = connected }()
	if !connected || !p.Valid() {
		return ReloadNo
	}
	switch {
	case !r.connected:
		r.armed, r.loadedAt, r.heldSince = true, now.Add(-reloadGrace), time.Time{}
	case r.last.Valid() && haversine(r.last.Lat, r.last.Lon, p.Lat, p.Lon) > jumpKm:
		r.armed, r.loadedAt, r.heldSince = true, now.Add(-jumpGrace), time.Time{}
	}
	r.last = p
	if !r.armed {
		return ReloadNo
	}
	if !r.heldSince.IsZero() && now.Sub(r.heldSince) >= reloadHoldMax {
		r.armed, r.heldSince = false, time.Time{}
		return ReloadSkip
	}
	if !settled {
		return ReloadNo
	}
	if !newest.After(r.loadedAt) || // our files were there before X-Plane loaded the area
		(!r.lastSent.IsZero() && now.Sub(r.lastSent) < reloadMinGap) {
		r.armed, r.heldSince = false, time.Time{}
		return ReloadNo
	}
	if !room {
		if r.heldSince.IsZero() {
			r.heldSince = now
		}
		return ReloadHeld
	}
	r.Sent(now)
	return ReloadSend
}

// Sent records a reload sent by hand, so the automatic one doesn't
// repeat it right away.
func (r *Reloader) Sent(now time.Time) {
	r.lastSent, r.loadedAt, r.armed, r.heldSince = now, now, false, time.Time{}
}
