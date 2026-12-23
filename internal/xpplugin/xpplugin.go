// Package xpplugin installs autoOr-simg's X-Plane plugin (source in
// ../../plugin, built by scripts/build_plugin.sh) and listens to it.
package xpplugin

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	// Version of the embedded plugin; VERSION in plugin/link.c.
	Version = "0.1.0"
	// Port is the loopback UDP port the plugin reports to; PORT in plugin/link.c.
	Port = 49533

	name = "autoOr-simg"
	// aliveFor is how long after its last message (one per second) the
	// plugin counts as connected.
	aliveFor = 5 * time.Second
)

//go:embed bin
var bin embed.FS

// Install states.
const (
	Unsupported = "unsupported" // no plugin build for this system
	NoXPlane    = "no_xplane"   // the X-Plane folder isn't set or has no plugins folder
	Missing     = "missing"
	Outdated    = "outdated" // differs from the embedded one
	Installed   = "installed"
)

func embedded() (dir string, data []byte) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "linux/amd64":
		dir = "lin_x64"
	default:
		return "", nil
	}
	data, err := bin.ReadFile("bin/" + dir + "/" + name + ".xpl")
	if err != nil {
		return "", nil
	}
	return dir, data
}

// target is the plugin's file in an X-Plane folder.
func target(xplane, dir string) string {
	return filepath.Join(xplane, "Resources", "plugins", name, dir, name+".xpl")
}

// State looks at the files in the X-Plane folder.
func State(xplane string) string {
	dir, want := embedded()
	if want == nil {
		return Unsupported
	}
	if xplane == "" {
		return NoXPlane
	}
	if fi, err := os.Stat(filepath.Join(xplane, "Resources", "plugins")); err != nil || !fi.IsDir() {
		return NoXPlane
	}
	have, err := os.ReadFile(target(xplane, dir))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Missing
	case err != nil || !bytes.Equal(have, want):
		return Outdated
	}
	return Installed
}

// Install writes or updates the plugin. The file is replaced by rename,
// never written in place: a running X-Plane has the old one mapped and
// would crash.
func Install(xplane string) error {
	switch State(xplane) {
	case Unsupported:
		return errors.New("there is no plugin for this system yet")
	case NoXPlane:
		return errors.New("set the X-Plane folder in Setup first")
	}
	dir, data := embedded()
	path := target(xplane, dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Remove deletes the plugin's file, and its folders if nothing else is in them.
func Remove(xplane string) error {
	dir, data := embedded()
	if data == nil || xplane == "" {
		return errors.New("the plugin is not installed")
	}
	path := target(xplane, dir)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	os.Remove(filepath.Dir(path)) // fails, as intended, if not empty
	os.Remove(filepath.Dir(filepath.Dir(path)))
	return nil
}

// Link receives the plugin's messages.
type Link struct {
	Log *slog.Logger

	mu      sync.Mutex
	last    time.Time
	version string
}

// Connected reports whether the plugin is running in X-Plane, and its version.
func (l *Link) Connected() (version string, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.version, !l.last.IsZero() && time.Since(l.last) < aliveFor
}

// Run listens until ctx ends.
func (l *Link) Run(ctx context.Context) error {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: Port})
	if err != nil {
		return fmt.Errorf("listening for the X-Plane plugin: %w", err)
	}
	return l.serve(ctx, c)
}

func (l *Link) serve(ctx context.Context, c *net.UDPConn) error {
	defer context.AfterFunc(ctx, func() { c.Close() })()
	defer c.Close()
	buf := make([]byte, 2048)
	for {
		n, _, err := c.ReadFromUDP(buf)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		l.handle(string(buf[:n]))
	}
}

// handle takes one "autoOr-simg|version|kind|text" message.
func (l *Link) handle(s string) {
	f := strings.SplitN(s, "|", 4)
	if len(f) != 4 || f[0] != name || len(f[1]) > 20 {
		return
	}
	switch f[2] {
	case "HB": // the only sign of life: an event can still follow BYE
		_, was := l.Connected()
		l.mu.Lock()
		l.version, l.last = f[1], time.Now()
		l.mu.Unlock()
		if !was {
			l.Log.Info("X-Plane plugin connected", "version", f[1])
		}
	case "BYE":
		l.mu.Lock()
		l.last = time.Time{}
		l.mu.Unlock()
		l.Log.Info("X-Plane plugin stopped")
	case "EV":
		l.Log.Info("X-Plane plugin", "event", f[3])
	}
}
