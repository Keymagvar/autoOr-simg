package gpumem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseNvidia(t *testing.T) {
	if u := parseNvidia("300, 2048\n8372, 12282\n"); u.Used != 8372<<20 || u.Total != 12282<<20 || u.Free() != 3910<<20 {
		t.Errorf("got %+v", u)
	}
	for _, s := range []string{"", "[N/A], [N/A]\n", "NVIDIA-SMI has failed"} {
		if parseNvidia(s).Known() {
			t.Errorf("%q read as a known usage", s)
		}
	}
}

func TestReadSysfs(t *testing.T) {
	root := t.TempDir()
	if readSysfs(root).Known() {
		t.Error("no card, but usage known")
	}
	d := filepath.Join(root, "card1", "device")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "mem_info_vram_total"), []byte("1000\n"), 0o644)
	os.WriteFile(filepath.Join(d, "mem_info_vram_used"), []byte("400\n"), 0o644)
	if u := readSysfs(root); u.Used != 400 || u.Total != 1000 {
		t.Errorf("got %+v", u)
	}
}
