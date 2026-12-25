package live

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
)

// neutralSet is the grey placeholder every unbuilt texture is a hard link
// to. A file system caps the links to one file (ext4 65,000, NTFS 1,024) and
// a few zoom-18 squares pass that, so further copies are added when all the
// present ones are full.
type neutralSet struct {
	dir  string
	link func(oldname, newname string) error // os.Link; replaced in tests

	mu    sync.Mutex
	paths []string
	infos []os.FileInfo
}

// openNeutrals finds the copies of earlier runs and makes the first one.
func openNeutrals(dir string) (*neutralSet, error) {
	n := &neutralSet{dir: dir, link: os.Link}
	first := filepath.Join(dir, "_neutral.dds")
	if err := writeNeutral(first); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir) // not Glob: the folder's own name may hold a [
	if err != nil {
		return nil, err
	}
	var more []string
	for _, f := range files {
		if ok, _ := filepath.Match("_neutral_*.dds", f.Name()); ok {
			more = append(more, filepath.Join(dir, f.Name()))
		}
	}
	for _, p := range append([]string{first}, more...) {
		if err := n.add(p); err != nil {
			return nil, err
		}
	}
	return n, nil
}

func (n *neutralSet) add(p string) error {
	fi, err := os.Stat(p)
	if err != nil {
		return err
	}
	n.paths, n.infos = append(n.paths, p), append(n.infos, fi)
	return nil
}

// linkTo makes dst a placeholder. It reports whether a new copy was needed.
func (n *neutralSet) linkTo(dst string) (added bool, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, p := range n.paths {
		if err = n.link(p, dst); !tooManyLinks(err) {
			return false, err
		}
	}
	var p string
	for i := 2; ; i++ {
		p = filepath.Join(n.dir, fmt.Sprintf("_neutral_%d.dds", i))
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			break
		} else if err != nil {
			return false, err
		}
	}
	if err := writeNeutral(p); err != nil {
		return false, err
	}
	if err := n.add(p); err != nil {
		return false, err
	}
	return true, n.link(p, dst)
}

// is reports whether fi is a placeholder.
func (n *neutralSet) is(fi os.FileInfo) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, x := range n.infos {
		if os.SameFile(fi, x) {
			return true
		}
	}
	return false
}

// size is the disk space of all copies; the links take none.
func (n *neutralSet) size() (b int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, x := range n.infos {
		b += x.Size()
	}
	return b
}

func tooManyLinks(err error) bool {
	if errors.Is(err, syscall.EMLINK) {
		return true
	}
	var no syscall.Errno
	return runtime.GOOS == "windows" && errors.As(err, &no) && no == 1142 // ERROR_TOO_MANY_LINKS
}
