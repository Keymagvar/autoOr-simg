package xpudp

import (
	"context"
	"encoding/binary"
	"math"
	"net"
	"testing"
	"time"
)

// fakeXPlane answers RREF subscriptions like X-Plane does.
func fakeXPlane(t *testing.T, vals map[int]float32) *net.UDPConn {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		buf := make([]byte, 1024)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if n != 413 || string(buf[:5]) != "RREF\x00" {
				continue
			}
			freq := int32(binary.LittleEndian.Uint32(buf[5:]))
			idx := int32(binary.LittleEndian.Uint32(buf[9:]))
			if freq == 0 {
				continue
			}
			out := []byte("RREF,")
			var rec [8]byte
			binary.LittleEndian.PutUint32(rec[0:], uint32(idx))
			binary.LittleEndian.PutUint32(rec[4:], math.Float32bits(vals[int(idx)]))
			out = append(out, rec[:]...)
			conn.WriteToUDP(out, from)
		}
	}()
	return conn
}

func TestClientReadsPosition(t *testing.T) {
	xp := fakeXPlane(t, map[int]float32{0: 6.2199, 1: -75.5906, 2: 1500, 3: 0, 4: 60, 5: 182})
	defer xp.Close()
	c := &Client{XPAddr: xp.LocalAddr().String(), Freq: 5}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go c.Run(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p := c.Latest()
		if p.Valid() && p.TrackDeg != 0 && p.GSms != 0 {
			if math.Abs(p.Lat-6.2199) > 1e-4 || math.Abs(p.Lon+75.5906) > 1e-4 || p.TrackDeg != 182 {
				t.Fatalf("position %+v", p)
			}
			if !c.Connected() {
				t.Fatal("not connected")
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no position, got %+v", c.Latest())
}

func TestClientCommand(t *testing.T) {
	c := &Client{}
	if err := c.Command("sim/operation/reload_scenery"); err != ErrNotRunning {
		t.Fatalf("Command before Run: %v", err)
	}
	xp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer xp.Close()
	got := make(chan string, 16)
	go func() {
		buf := make([]byte, 1024)
		for {
			n, _, err := xp.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if string(buf[:5]) == "CMND\x00" {
				got <- string(buf[:n])
			}
		}
	}()
	c.XPAddr = xp.LocalAddr().String()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for c.Command("sim/operation/reload_scenery") == ErrNotRunning && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case p := <-got:
		if p != "CMND\x00sim/operation/reload_scenery\x00" {
			t.Errorf("packet %q", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no CMND packet")
	}
}
