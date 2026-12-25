package tile

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"autoOr-simg/internal/native"
)

func newCountingTile(t *testing.T, zoom int) (*Tile, func() map[string]int) {
	t.Helper()
	jpegData, err := os.ReadFile("testdata/chunk.jpg")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	byZoom := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		byZoom[r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]]++ // last path element: the zoom
		mu.Unlock()
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(jpegData)
	}))
	t.Cleanup(srv.Close)
	pool := NewFetchPool(defaultFetchThreads)
	t.Cleanup(pool.Close)
	tl := &Tile{
		Row: 0, Col: 0, Zoom: zoom, Maptype: "TEST",
		CacheDir:  t.TempDir(),
		Provider:  testProviderFor(srv.URL),
		fetchPool: pool,
		Client:    newTileHTTPClient(defaultFetchThreads),
		MaxWait:   5 * time.Second,
		DDS:       NewDDS(GridSize*256, GridSize*256, native.DefaultDecoder(), native.DefaultCompressor()),
		log:       noopLogger{},
	}
	total := func() map[string]int {
		mu.Lock()
		defer mu.Unlock()
		out := map[string]int{}
		for k, v := range byZoom {
			out[k] = v
		}
		return out
	}
	return tl, total
}

func requestCount(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

func TestBuildAllFullDownloadsOneGrid(t *testing.T) {
	tl, counts := newCountingTile(t, 10)
	degraded, err := tl.BuildAll(context.Background(), 0)
	if err != nil || degraded {
		t.Fatalf("BuildAll = %v, %v", degraded, err)
	}
	if n := requestCount(counts()); n != GridSize*GridSize {
		t.Errorf("%d requests, want %d (only the native grid)", n, GridSize*GridSize)
	}
	for i := range tl.DDS.Mipmaps {
		if !tl.DDS.IsRetrieved(i) {
			t.Errorf("mipmap %d not built", i)
		}
	}
	if got := len(tl.DDS.Read(0, tl.DDS.TotalSize)); got != tl.DDS.TotalSize {
		t.Errorf("read %d bytes, want %d", got, tl.DDS.TotalSize)
	}
}

func TestBuildAllLowDetail(t *testing.T) {
	tl, counts := newCountingTile(t, 10)
	if _, err := tl.BuildAll(context.Background(), 2); err != nil {
		t.Fatal(err)
	}
	if n := requestCount(counts()); n != 16 {
		t.Errorf("%d requests, want 16 (one 4x4 grid two zooms down)", n)
	}
	for i := range tl.DDS.Mipmaps {
		if !tl.DDS.IsRetrieved(i) {
			t.Fatalf("mipmap %d not built", i)
		}
		if got, want := len(tl.DDS.Mipmaps[i].Data), tl.DDS.Mipmaps[i].Length; got != want {
			t.Errorf("mipmap %d: %d bytes, want %d", i, got, want)
		}
	}
	if _, err := tl.BuildAll(context.Background(), 9); err == nil {
		t.Error("skip 9 accepted")
	}
}

func TestBuildSmall(t *testing.T) {
	tl, counts := newCountingTile(t, 10)
	file, degraded, err := tl.BuildSmall(context.Background(), 2)
	if err != nil || degraded {
		t.Fatalf("BuildSmall = %v, %v", degraded, err)
	}
	if n := requestCount(counts()); n != 16 {
		t.Errorf("%d requests, want 16", n)
	}
	want := NewDDS(1024, 1024, nil, nil)
	if len(file) != want.TotalSize {
		t.Fatalf("file %d bytes, want %d (a 1024 px DDS)", len(file), want.TotalSize)
	}
	if string(file[:4]) != "DDS " {
		t.Error("no DDS magic")
	}
	// header width/height at offsets 16 and 12
	h := func(off int) int {
		return int(file[off]) | int(file[off+1])<<8 | int(file[off+2])<<16 | int(file[off+3])<<24
	}
	if h(12) != 1024 || h(16) != 1024 {
		t.Errorf("header says %dx%d", h(16), h(12))
	}
	// Real data, not the fallback fill: the small file's levels must
	// equal levels 2.. of a 4096 px build from the same zoom-2 grid.
	big, _ := newCountingTile(t, 10)
	if _, err := big.BuildAll(context.Background(), 2); err != nil {
		t.Fatal(err)
	}
	off := 128
	for i := 2; i < len(big.DDS.Mipmaps); i++ {
		m := big.DDS.Mipmaps[i]
		if string(file[off:off+m.Length]) != string(m.Data[:m.Length]) {
			t.Fatalf("small level %d differs from level %d of the 4096 px build", i-2, i)
		}
		off += m.Length
	}
	if _, _, err := tl.BuildSmall(context.Background(), 0); err == nil {
		t.Error("skip 0 accepted")
	}
}

func TestBuildLevels(t *testing.T) {
	big, _ := newCountingTile(t, 10)
	if _, err := big.BuildAll(context.Background(), 2); err != nil {
		t.Fatal(err)
	}
	whole := big.DDS.Read(0, big.DDS.TotalSize)

	tl, counts := newCountingTile(t, 10)
	parts, size, degraded, err := tl.BuildLevels(context.Background(), 2)
	if err != nil || degraded {
		t.Fatalf("BuildLevels = %v, %v", degraded, err)
	}
	if n := requestCount(counts()); n != 16 {
		t.Errorf("%d requests, want 16", n)
	}
	if size != int64(len(whole)) {
		t.Fatalf("file of %d bytes, want %d", size, len(whole))
	}
	file := make([]byte, size)
	filled := 0
	for _, p := range parts {
		filled += copy(file[p.Off:], p.Data)
	}
	if string(file[:128]) != string(whole[:128]) {
		t.Error("header differs from the whole file's")
	}
	// everything from the stand-in level down equals the whole build
	from := big.DDS.Mipmaps[1].StartPos
	if string(file[from:]) != string(whole[from:]) {
		t.Error("levels differ from the whole build")
	}
	if want := 128 + len(whole) - from; filled != want {
		t.Errorf("%d bytes hold data, want %d", filled, want)
	}
	for _, skip := range []int{0, 9} {
		if _, _, _, err := tl.BuildLevels(context.Background(), skip); err == nil {
			t.Errorf("skip %d accepted", skip)
		}
	}
}
