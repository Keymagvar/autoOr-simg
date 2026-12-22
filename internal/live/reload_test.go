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
		if send, _ := r.Step(now, true, p, true, t0.Add(-time.Hour)); send {
			t.Error("reloaded although our files predate X-Plane's load")
		}
	})
	t.Run("X-Plane first, files after: one reload once settled", func(t *testing.T) {
		var r Reloader
		now, p := at(0, 47.26, 11.34)
		if send, _ := r.Step(now, true, p, false, time.Time{}); send {
			t.Fatal("reloaded before the area was built")
		}
		now, p = at(20*time.Second, 47.26, 11.34)
		if send, why := r.Step(now, true, p, true, t0.Add(10*time.Second)); !send || why == "" {
			t.Fatal("no reload after building X-Plane's area")
		}
		// later writes in ordinary flight: never again
		now, p = at(time.Hour, 47.3, 11.5)
		if send, _ := r.Step(now, true, p, true, t0.Add(59*time.Minute)); send {
			t.Error("reloaded again in ordinary flight")
		}
	})
	t.Run("teleport re-arms", func(t *testing.T) {
		var r Reloader
		now, p := at(0, 47.26, 11.34)
		r.Step(now, true, p, true, t0.Add(-time.Hour)) // nothing to do
		now, p = at(10*time.Minute, 4.69, -74.12)      // moved to Bogotá
		r.Step(now, true, p, false, t0)
		now, p = at(11*time.Minute, 4.69, -74.12)
		if send, _ := r.Step(now, true, p, true, t0.Add(10*time.Minute+30*time.Second)); !send {
			t.Error("no reload after a teleport onto freshly built squares")
		}
	})
	t.Run("disconnect and reconnect re-arms, with a minimum gap", func(t *testing.T) {
		var r Reloader
		now, p := at(0, 47.26, 11.34)
		r.Sent(now) // manual reload just now
		r.Step(now, false, p, true, now)
		now, p = at(time.Minute, 47.26, 11.34)
		if send, _ := r.Step(now, true, p, true, now); send {
			t.Error("reloaded within 5 minutes of the last one")
		}
	})
}
