package tile

import (
	"context"
	"fmt"

	"autoOr-simg/internal/native"
)

// BuildAll fills every mip level of the texture from a single download
// grid, for live mode, which writes whole files instead of serving reads.
//
// skip 0 downloads the 16x16 grid at the native zoom and computes every
// smaller level from it: 256 images instead of the 340 that building each
// level on its own downloads (it fetches zoom-1, -2 and -3 grids too).
//
// skip k > 0 is a low-detail build: one grid at zoom-k (256>>2k images,
// 16 for k=2) gives level k and below exactly as a full build would, and
// the sharper levels are scaled up from it. X-Plane only shows those
// sharper levels up close, so a distant texture looks the same, and a
// full build replaces it once the aircraft comes near.
//
// It reports whether imagery was missing (the texture then has the
// fallback colour in places). An error means nothing was stored.
func (t *Tile) BuildAll(ctx context.Context, skip int) (degraded bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if skip < 0 || skip > maxFetchDepth {
		return false, fmt.Errorf("skip %d out of range 0..%d", skip, maxFetchDepth)
	}
	if t.buildSem != nil {
		select {
		case t.buildSem <- struct{}{}:
			defer func() { <-t.buildSem }()
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
	col, row, w, h, zoom, diff := t.quickZoom(skip)
	img, degraded := t.fetchComposite(ctx, col, row, w, h, zoom)
	if ctx.Err() == nil {
		currentColor().Apply(img)
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if want := t.DDS.Width >> diff; img.Width != want {
		return false, fmt.Errorf("composite %d px wide, want %d", img.Width, want)
	}
	compress := func(mm int, im *native.RGBAImage) error {
		data, err := t.DDS.Compressor.CompressBC1(im.Pix, im.Width, im.Height)
		if err != nil {
			return fmt.Errorf("compress mipmap %d: %w", mm, err)
		}
		t.DDS.SetMipmapData(mm, data)
		return nil
	}
	for mm := 0; mm < diff; mm++ {
		if err := compress(mm, cropScaleUp(img, 0, 0, img.Width, img.Height, 1<<(diff-mm))); err != nil {
			return false, err
		}
	}
	for mm := diff; mm <= t.DDS.SmallestRealMipmap; mm++ {
		if err := compress(mm, img); err != nil {
			return false, err
		}
		if mm < t.DDS.SmallestRealMipmap {
			img = reduce2(img)
		}
	}
	if t.onBuilt != nil {
		t.onBuilt()
	}
	return degraded, nil
}

// BuildSmall is the low-detail build written at its real size: one grid
// at zoom-skip makes a complete DDS file (4096>>skip px, with its own
// mip chain) instead of a 4096 px file whose sharper levels are only
// scaled up. For skip 2 that is 1024 px and about 0.7 MB instead of
// 11 MB, on disk and in X-Plane's video memory. It returns the whole
// file; the Tile's own DDS is not touched.
func (t *Tile) BuildSmall(ctx context.Context, skip int) (file []byte, degraded bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if skip < 1 || skip > maxFetchDepth {
		return nil, false, fmt.Errorf("skip %d out of range 1..%d", skip, maxFetchDepth)
	}
	if t.buildSem != nil {
		select {
		case t.buildSem <- struct{}{}:
			defer func() { <-t.buildSem }()
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
	col, row, w, h, zoom, diff := t.quickZoom(skip)
	img, degraded := t.fetchComposite(ctx, col, row, w, h, zoom)
	if ctx.Err() == nil {
		currentColor().Apply(img)
	}
	if ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	small := NewDDS(t.DDS.Width>>diff, t.DDS.Height>>diff, t.DDS.Decoder, t.DDS.Compressor)
	if img.Width != small.Width {
		return nil, false, fmt.Errorf("composite %d px wide, want %d", img.Width, small.Width)
	}
	for mm := 0; mm <= small.SmallestRealMipmap; mm++ {
		data, err := small.Compressor.CompressBC1(img.Pix, img.Width, img.Height)
		if err != nil {
			return nil, false, fmt.Errorf("compress mipmap %d: %w", mm, err)
		}
		small.SetMipmapData(mm, data)
		if mm < small.SmallestRealMipmap {
			img = reduce2(img)
		}
	}
	return small.Read(0, small.TotalSize), degraded, nil
}

// Segment is a run of bytes of a file.
type Segment struct {
	Off  int64
	Data []byte
}

// BuildLevels builds the texture from level skip on, in the layout of the
// whole 4096 px file: the parts of a file of size bytes that hold data. The
// levels sharper than skip are not there, except the first of them, scaled
// up from skip as a stand-in should X-Plane ask early. X-Plane counts
// levels from the top of the file, so a texture keeps this layout however
// much of it is built.
func (t *Tile) BuildLevels(ctx context.Context, skip int) (parts []Segment, size int64, degraded bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if skip < 1 || skip > maxFetchDepth {
		return nil, 0, false, fmt.Errorf("skip %d out of range 1..%d", skip, maxFetchDepth)
	}
	if t.buildSem != nil {
		select {
		case t.buildSem <- struct{}{}:
			defer func() { <-t.buildSem }()
		case <-ctx.Done():
			return nil, 0, false, ctx.Err()
		}
	}
	col, row, w, h, zoom, diff := t.quickZoom(skip)
	img, degraded := t.fetchComposite(ctx, col, row, w, h, zoom)
	if ctx.Err() == nil {
		currentColor().Apply(img)
	}
	if ctx.Err() != nil {
		return nil, 0, false, ctx.Err()
	}
	d := NewDDS(t.DDS.Width, t.DDS.Height, t.DDS.Decoder, t.DDS.Compressor)
	if want := d.Width >> skip; diff != skip || img.Width != want {
		return nil, 0, false, fmt.Errorf("composite %d px wide, want %d", img.Width, want)
	}
	parts = append(parts, Segment{0, d.Header()})
	add := func(mm int, im *native.RGBAImage) error {
		data, err := d.Compressor.CompressBC1(im.Pix, im.Width, im.Height)
		if err != nil {
			return fmt.Errorf("compress mipmap %d: %w", mm, err)
		}
		last := mm
		if mm == d.SmallestRealMipmap {
			last = len(d.Mipmaps) - 1 // the levels under 4x4 repeat its bytes
		}
		for ; mm <= last; mm++ {
			m := d.Mipmaps[mm]
			parts = append(parts, Segment{int64(m.StartPos), data[:min(m.Length, len(data))]})
		}
		return nil
	}
	if err := add(skip-1, cropScaleUp(img, 0, 0, img.Width, img.Height, 2)); err != nil {
		return nil, 0, false, err
	}
	for mm := skip; mm <= d.SmallestRealMipmap; mm++ {
		if err := add(mm, img); err != nil {
			return nil, 0, false, err
		}
		if mm < d.SmallestRealMipmap {
			img = reduce2(img)
		}
	}
	return parts, int64(d.TotalSize), degraded, nil
}
