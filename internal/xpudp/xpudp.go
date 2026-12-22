// Package xpudp reads the aircraft's position from X-Plane over UDP with
// dataref subscriptions (RREF): no plugin and no X-Plane setting needed.
//
// Request (to X-Plane's port, 49000 by default):
//
//	"RREF\0" | int32 frequency | int32 index | char[400] dataref
//
// X-Plane answers to the sender's address, at that frequency:
//
//	"RREF" | 1 byte | { int32 index | float32 value } ...
//
// A frequency of 0 cancels a subscription.
package xpudp

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"net"
	"sync"
	"time"
)

// Position is the latest aircraft state.
type Position struct {
	Lat, Lon float64   // degrees
	AltM     float64   // metres above sea level
	AGLM     float64   // metres above ground
	GSms     float64   // ground speed, m/s
	TrackDeg float64   // true track over ground, degrees
	At       time.Time // when the last datagram arrived
}

// Valid reports whether p holds a real fix.
func (p Position) Valid() bool { return !p.At.IsZero() && (p.Lat != 0 || p.Lon != 0) }

var datarefs = []string{
	"sim/flightmodel/position/latitude",
	"sim/flightmodel/position/longitude",
	"sim/flightmodel/position/elevation",
	"sim/flightmodel/position/y_agl",
	"sim/flightmodel/position/groundspeed",
	"sim/flightmodel/position/hpath",
}

// Client subscribes to X-Plane and keeps the latest Position.
type Client struct {
	XPAddr string // X-Plane's UDP address, default 127.0.0.1:49000
	Freq   int    // updates per second, default 2

	mu   sync.RWMutex
	conn *net.UDPConn // set while Run is running, for Command
	xp   *net.UDPAddr
	pos  Position
	vals [6]float64
	seen [6]bool
}

// Latest returns the most recent position (zero if none yet).
func (c *Client) Latest() Position {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.pos
}

// Connected reports whether X-Plane answered within the last 5 seconds.
func (c *Client) Connected() bool {
	p := c.Latest()
	return !p.At.IsZero() && time.Since(p.At) < 5*time.Second
}

// Run subscribes and reads until ctx ends, re-subscribing while X-Plane is
// silent (it may start after us, or restart).
func (c *Client) Run(ctx context.Context) error {
	addr := c.XPAddr
	if addr == "" {
		addr = "127.0.0.1:49000"
	}
	freq := c.Freq
	if freq <= 0 {
		freq = 2
	}
	xp, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return err
	}
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return err
	}
	defer conn.Close()
	c.mu.Lock()
	c.conn, c.xp = conn, xp
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.conn = nil
		c.mu.Unlock()
	}()
	subscribe := func(f int) {
		for i, d := range datarefs {
			conn.WriteToUDP(rrefRequest(f, i, d), xp)
		}
	}
	defer subscribe(0)

	go func() { <-ctx.Done(); conn.SetReadDeadline(time.Now()) }()
	buf := make([]byte, 2048)
	lastSub := time.Time{}
	for ctx.Err() == nil {
		if !c.Connected() && time.Since(lastSub) > 3*time.Second {
			subscribe(freq)
			lastSub = time.Now()
		}
		conn.SetReadDeadline(time.Now().Add(time.Second))
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			if ctx.Err() != nil {
				break
			}
			return err
		}
		c.handle(buf[:n])
	}
	return nil
}

// ErrNotRunning: Command was called while Run isn't running.
var ErrNotRunning = errors.New("not connected to X-Plane's UDP port")

// Command runs an X-Plane command (a path from Resources/plugins/
// Commands.txt, such as sim/operation/reload_scenery) once, as if its
// key or button were pressed. X-Plane does not acknowledge it.
func (c *Client) Command(name string) error {
	c.mu.RLock()
	conn, xp := c.conn, c.xp
	c.mu.RUnlock()
	if conn == nil {
		return ErrNotRunning
	}
	_, err := conn.WriteToUDP(cmndPacket(name), xp)
	return err
}

func cmndPacket(name string) []byte {
	return append([]byte("CMND\x00"+name), 0)
}

func rrefRequest(freq, idx int, dataref string) []byte {
	b := make([]byte, 5+4+4+400)
	copy(b, "RREF\x00")
	binary.LittleEndian.PutUint32(b[5:], uint32(int32(freq)))
	binary.LittleEndian.PutUint32(b[9:], uint32(int32(idx)))
	copy(b[13:], dataref)
	return b
}

func (c *Client) handle(b []byte) {
	if len(b) < 5 || string(b[:4]) != "RREF" {
		return
	}
	b = b[5:]
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(b) >= 8 {
		idx := int(int32(binary.LittleEndian.Uint32(b)))
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4:])))
		b = b[8:]
		if idx >= 0 && idx < len(c.vals) {
			c.vals[idx], c.seen[idx] = v, true
		}
	}
	if c.seen[0] && c.seen[1] {
		c.pos = Position{
			Lat: c.vals[0], Lon: c.vals[1], AltM: c.vals[2], AGLM: c.vals[3],
			GSms: c.vals[4], TrackDeg: c.vals[5], At: time.Now(),
		}
	}
}

// Inject sets a position directly (tests, or a start position given before
// X-Plane runs).
func (c *Client) Inject(p Position) {
	if p.At.IsZero() {
		p.At = time.Now()
	}
	c.mu.Lock()
	c.pos = p
	c.mu.Unlock()
}
