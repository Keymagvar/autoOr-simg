package live

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"autoOr-simg/internal/diskfree"
	"autoOr-simg/internal/tile"
)

// One limit covers everything the app keeps on disk: downloaded photos and
// the two scenery packs. It holds at every moment, not only after a
// clean-up: a file is written only once its size has been reserved here.
const (
	trimAt = 0.90 // trimming starts at this share of the limit ...
	trimTo = 0.85 // ... and goes down to this one
	// budgetMargin is kept back for what isn't counted one by one (folders,
	// placeholders, town lists, a file rewritten smaller).
	budgetMargin = 256 << 20
	// photoShare of the limit is kept for photos (15 of 70 GB) as long as
	// there is old scenery to delete instead.
	photoShare = 15.0 / 70
	blockSize  = 4096
)

var errNoRoom = errors.New("disk limit reached")

// budget is the running total. Its lock is never held while taking another.
type budget struct {
	mu       sync.Mutex
	limit    int64 // 0: none
	photos   int64
	scenery  int64
	reserved int64 // being written now
	// While the disk is being measured, what is added meanwhile: the walk
	// may or may not have seen it, so it is counted (again) at the end.
	measuring                 bool
	photosSince, scenerySince int64
	wake                      chan struct{} // room is getting short
}

func newBudget(limit int64) *budget {
	if limit > 0 {
		limit -= min(budgetMargin, limit/20)
	}
	return &budget{limit: limit, wake: make(chan struct{}, 1)}
}

// reserve sets n bytes aside, or reports that they don't fit.
func (b *budget) reserve(n int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.limit <= 0 {
		b.reserved += n
		return true
	}
	after := b.photos + b.scenery + b.reserved + n
	if after > int64(float64(b.limit)*trimAt) {
		select {
		case b.wake <- struct{}{}:
		default:
		}
	}
	if after > b.limit {
		return false
	}
	b.reserved += n
	return true
}

// settle ends a reservation of n bytes: the photos and the scenery grew by
// this much.
func (b *budget) settle(n, photos, scenery int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.reserved -= n
	b.photos += photos
	b.scenery += scenery
	if b.measuring {
		b.photosSince += max(0, photos)
		b.scenerySince += max(0, scenery)
	}
}

func (b *budget) beginMeasure() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.measuring, b.photosSince, b.scenerySince = true, 0, 0
}

func (b *budget) endMeasure(photos, scenery int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.measuring = false
	b.photos, b.scenery = photos+b.photosSince, scenery+b.scenerySince
}

func (b *budget) used() (photos, scenery, limit int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.photos, b.scenery + b.reserved, b.limit
}

// blocks rounds a file size up to what it takes on disk.
func blocks(n int64) int64 { return (n + blockSize - 1) / blockSize * blockSize }

// partsSize is what writeParts takes on disk.
func partsSize(parts []tile.Segment, size int64) int64 {
	if runtime.GOOS == "windows" {
		return blocks(size) // no holes there
	}
	var n int64
	for _, p := range parts {
		n += blocks(int64(len(p.Data))) + blockSize // it may straddle one more
	}
	return min(n, blocks(size))
}

// takes is the disk space of the file at path, for a texture with its
// marker: 0 if there is none or it is a link to the placeholder.
func (m *Manager) takes(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil || m.neutral.is(fi) {
		return 0
	}
	n := diskfree.Allocated(fi)
	if strings.HasSuffix(path, ".dds") {
		if mk, err := os.Stat(path + lowMarker); err == nil {
			n += diskfree.Allocated(mk)
		}
	}
	return n
}

// room reserves n bytes, freeing old data for them if it must.
func (m *Manager) room(n int64) bool {
	if m.bud.reserve(n) {
		return true
	}
	m.trimMu.Lock()
	ok := m.bud.reserve(n)                       // another worker may just have made room
	if !ok && time.Since(m.noRoomAt) > trimGap { // else nothing was left to delete a moment ago
		m.trimLocked(n)
		if ok = m.bud.reserve(n); !ok {
			m.noRoomAt = time.Now()
		}
	}
	m.trimMu.Unlock()
	if !ok {
		m.tighten()
	}
	return ok
}

// putGround is put for the files of a square itself. The ground matters more
// than how sharp it is far away, so distant textures make room for it.
func (m *Manager) putGround(path string, size int64, write func() error) error {
	err := m.put(path, size, write)
	if !errors.Is(err, errNoRoom) {
		return err
	}
	m.trimMu.Lock()
	if photos, scenery, limit := m.bud.used(); photos+scenery+size > limit {
		m.revertFar(photos + scenery + size - int64(float64(limit)*trimAt))
	}
	m.trimMu.Unlock()
	return m.put(path, size, write)
}

// put writes a scenery file that takes up to size bytes on disk. The old
// file and the new one exist side by side for a moment, so the whole new
// size must fit.
func (m *Manager) put(path string, size int64, write func() error) error {
	if !m.room(size) {
		return errNoRoom
	}
	old := m.takes(path)
	err := write()
	m.bud.settle(size, 0, m.takes(path)-old)
	return err
}
