package xpplugin

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func needBuild(t *testing.T) (string, []byte) {
	dir, data := embedded()
	if data == nil {
		t.Skip("no plugin build for this system")
	}
	return dir, data
}

func TestInstallUpdateRemove(t *testing.T) {
	dir, data := needBuild(t)
	xp := t.TempDir()
	if s := State(xp); s != NoXPlane {
		t.Fatalf("empty folder: %s", s)
	}
	if Install(xp) == nil {
		t.Fatal("installed into a folder that isn't X-Plane")
	}
	other := filepath.Join(xp, "Resources", "plugins", "Other", "x.xpl")
	os.MkdirAll(filepath.Dir(other), 0o755)
	os.WriteFile(other, nil, 0o644)
	if s := State(xp); s != Missing {
		t.Fatalf("before install: %s", s)
	}
	if err := Install(xp); err != nil {
		t.Fatal(err)
	}
	if s := State(xp); s != Installed {
		t.Fatalf("after install: %s", s)
	}

	// Update: a running X-Plane keeps the old file's contents.
	path := target(xp, dir)
	os.WriteFile(path, []byte("old"), 0o755)
	if s := State(xp); s != Outdated {
		t.Fatalf("old file: %s", s)
	}
	running, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer running.Close()
	if err := Install(xp); err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(running); string(b) != "old" {
		t.Error("the file in use was overwritten in place")
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, data) {
		t.Error("not updated")
	}

	// Remove leaves files that aren't ours.
	mine := filepath.Join(xp, "Resources", "plugins", name, "notes.txt")
	os.WriteFile(mine, nil, 0o644)
	if err := Remove(xp); err != nil {
		t.Fatal(err)
	}
	if s := State(xp); s != Missing {
		t.Errorf("after remove: %s", s)
	}
	for _, f := range []string{mine, other} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("remove deleted %s", f)
		}
	}
	os.Remove(mine)
	if err := Remove(xp); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(mine)); err == nil {
		t.Error("empty folder left behind")
	}
}

// The C source, the built file and this package must agree.
func TestVersionsAgree(t *testing.T) {
	_, data := needBuild(t)
	src, err := os.ReadFile("../../plugin/link.c")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `#define VERSION "`+Version+`"`) || !strings.Contains(string(src), "#define PORT 49533 ") || Port != 49533 {
		t.Error("plugin/link.c has another version or port")
	}
	if !bytes.Contains(data, []byte("autoOr-simg|"+Version+"|")) {
		t.Error("the built plugin has another version: run scripts/build_plugin.sh")
	}
}

func TestLink(t *testing.T) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	l := &Link{Log: slog.New(slog.NewTextHandler(&out, nil))}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- l.serve(ctx, c) }()
	s, err := net.Dial("udp4", c.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	wait := func(want bool) {
		t.Helper()
		for i := 0; i < 200; i++ {
			if _, ok := l.Connected(); ok == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("connected never became %v", want)
	}
	s.Write([]byte("something else"))
	s.Write([]byte("autoOr-simg|0.1.0|EV|12:00:00.000 MSG PLANE_LOADED"))
	s.Write([]byte("autoOr-simg|0.1.0|HB|12"))
	wait(true)
	if v, _ := l.Connected(); v != "0.1.0" {
		t.Errorf("version %q", v)
	}
	s.Write([]byte("autoOr-simg|0.1.0|BYE|"))
	wait(false)
	s.Write([]byte("autoOr-simg|0.1.0|EV|12:00:01.000 PLUGIN stop")) // must not count as alive
	time.Sleep(50 * time.Millisecond)
	wait(false)
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
	if !strings.Contains(out.String(), "PLANE_LOADED") {
		t.Errorf("event not logged: %s", out.String())
	}
}
