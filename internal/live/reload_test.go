package live

import (
	"testing"
	"time"

	"autoOr-simg/internal/xpudp"
)

func TestReloader(t *testing.T) {
	t0 := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration, lat, lon float64) (time.Time, xpudp.Position) {
		return t0.Add(d), xpudp.Position{Lat: lat, Lon: lon, At: t0.Add(d)}
	}
	t.Run("files ready long before X-Plane: no reload", func(t *testing.T) {
		var r Reloader
		now, p := at(0, 47.26, 11.34)
		if r.Step(now, true, p, true, t0.Add(-time.Hour), true) == ReloadSend {
			t.Error("reloaded although our files predate X-Plane's load")
		}
	})
	t.Run("X-Plane first, files after: one reload once settled", func(t *testing.T) {
		var r Reloader
		now, p := at(0, 47.26, 11.34)
		if r.Step(now, true, p, false, time.Time{}, true) == ReloadSend {
			t.Fatal("reloaded before the area was built")
		}
		now, p = at(20*time.Second, 47.26, 11.34)
		if r.Step(now, true, p, true, t0.Add(10*time.Second), true) != ReloadSend {
			t.Fatal("no reload after building X-Plane's area")
		}
		// later writes in ordinary flight: never again
		now, p = at(time.Hour, 47.3, 11.5)
		if r.Step(now, true, p, true, t0.Add(59*time.Minute), true) == ReloadSend {
			t.Error("reloaded again in ordinary flight")
		}
	})
	t.Run("teleport re-arms", func(t *testing.T) {
		var r Reloader
		now, p := at(0, 47.26, 11.34)
		r.Step(now, true, p, true, t0.Add(-time.Hour), true) // nothing to do
		now, p = at(10*time.Minute, 4.69, -74.12)            // moved to Bogotá
		r.Step(now, true, p, false, t0, true)
		now, p = at(11*time.Minute, 4.69, -74.12)
		if r.Step(now, true, p, true, t0.Add(10*time.Minute+30*time.Second), true) != ReloadSend {
			t.Error("no reload after a teleport onto freshly built squares")
		}
	})
	t.Run("disconnect and reconnect re-arms, with a minimum gap", func(t *testing.T) {
		var r Reloader
		now, p := at(0, 47.26, 11.34)
		r.Sent(now) // manual reload just now
		r.Step(now, false, p, true, now, true)
		now, p = at(time.Minute, 47.26, 11.34)
		if r.Step(now, true, p, true, now, true) == ReloadSend {
			t.Error("reloaded within 5 minutes of the last one")
		}
	})
	t.Run("video memory short: held, then sent once there is room", func(t *testing.T) {
		var r Reloader
		now, p := at(0, 47.26, 11.34)
		if got := r.Step(now, true, p, true, t0, false); got != ReloadHeld {
			t.Fatalf("got %v, want held", got)
		}
		now, p = at(time.Minute, 47.26, 11.34)
		if got := r.Step(now, true, p, true, t0, true); got != ReloadSend {
			t.Errorf("got %v, want send", got)
		}
	})
	t.Run("video memory stays short: skipped once, never sent later", func(t *testing.T) {
		var r Reloader
		now, p := at(0, 47.26, 11.34)
		r.Step(now, true, p, true, t0, false)
		now, p = at(reloadHoldMax, 47.26, 11.34)
		if got := r.Step(now, true, p, true, t0, true); got != ReloadSkip {
			t.Fatalf("got %v, want skip", got)
		}
		now, p = at(reloadHoldMax+time.Minute, 47.3, 11.4)
		if got := r.Step(now, true, p, true, now, true); got != ReloadNo {
			t.Errorf("got %v after the skip, want nothing", got)
		}
	})
}
