// Package gpumem reads how much video memory is in use on the whole card
// (all programs together): nvidia-smi for NVIDIA, sysfs for AMD on Linux.
package gpumem

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Usage is one reading, in bytes. Total 0 means unknown.
type Usage struct{ Used, Total int64 }

// Known reports whether the reading worked.
func (u Usage) Known() bool { return u.Total > 0 }

// Free is the memory not in use.
func (u Usage) Free() int64 { return u.Total - u.Used }

// Read returns the usage of the card with the most memory, or a zero
// Usage if no card can be read.
func Read() Usage {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=memory.used,memory.total", "--format=csv,noheader,nounits")
	hideWindow(cmd)
	if out, err := cmd.Output(); err == nil {
		if u := parseNvidia(string(out)); u.Known() {
			return u
		}
	}
	return readSysfs("/sys/class/drm")
}

func parseNvidia(out string) (best Usage) {
	for _, line := range strings.Split(out, "\n") {
		var used, total int64
		if n, _ := fmt.Sscanf(strings.ReplaceAll(line, ",", " "), "%d %d", &used, &total); n == 2 && total<<20 > best.Total {
			best = Usage{Used: used << 20, Total: total << 20}
		}
	}
	return best
}

func readSysfs(root string) (best Usage) {
	files, _ := filepath.Glob(filepath.Join(root, "card*", "device", "mem_info_vram_total"))
	for _, f := range files {
		total, err1 := readInt(f)
		used, err2 := readInt(filepath.Join(filepath.Dir(f), "mem_info_vram_used"))
		if err1 == nil && err2 == nil && total > best.Total {
			best = Usage{Used: used, Total: total}
		}
	}
	return best
}

func readInt(path string) (int64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
}
