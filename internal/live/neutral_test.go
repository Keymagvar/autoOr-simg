package live

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// limitLinks makes n behave like a file system allowing max links per file.
func limitLinks(n *neutralSet, max int) {
	count := map[string]int{}
	n.link = func(o, d string) error {
		if count[o] >= max {
			return &os.LinkError{Op: "link", Old: o, New: d, Err: syscall.EMLINK}
		}
		count[o]++
		return os.Link(o, d)
	}
}

func TestNeutralLinkLimit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "odd [name]")
	n, err := openNeutrals(dir)
	if err != nil {
		t.Fatal(err)
	}
	limitLinks(n, 3)
	copies := 0
	for i := 0; i < 8; i++ {
		p := filepath.Join(dir, fmt.Sprintf("%d.dds", i))
		added, err := n.linkTo(p)
		if err != nil {
			t.Fatalf("link %d: %v", i, err)
		}
		if added {
			copies++
		}
		if fi, err := os.Stat(p); err != nil || !n.is(fi) {
			t.Errorf("link %d is not seen as a placeholder (%v)", i, err)
		}
	}
	if copies != 2 || len(n.paths) != 3 {
		t.Errorf("%d copies added, %d in all; want 2 and 3", copies, len(n.paths))
	}

	// The next run must still tell every placeholder from a real texture.
	again, err := openNeutrals(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		if fi, _ := os.Stat(filepath.Join(dir, fmt.Sprintf("%d.dds", i))); !again.is(fi) {
			t.Errorf("after a restart link %d is not seen as a placeholder", i)
		}
	}
	real := filepath.Join(dir, "real.dds")
	os.WriteFile(real, []byte("x"), 0o644)
	if fi, _ := os.Stat(real); again.is(fi) {
		t.Error("real texture taken for a placeholder")
	}
	if _, err := again.linkTo(real); err == nil {
		t.Error("linked over an existing file")
	}
}
