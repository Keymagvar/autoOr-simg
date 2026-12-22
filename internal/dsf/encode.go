package dsf

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"math"
)

// OutPool is a 16-bit pool to write: Points hold raw quantized values.
type OutPool struct {
	Scale  []float64
	Offset []float64
	Points [][]uint16
}

// Planes is the pool's plane count.
func (p *OutPool) Planes() int { return len(p.Scale) }

// Quantize maps a real value of plane k to its raw 16-bit value, clamped.
func (p *OutPool) Quantize(k int, v float64) uint16 {
	if p.Scale[k] == 0 {
		return 0
	}
	r := math.Round((v - p.Offset[k]) * 65535 / p.Scale[k])
	if r < 0 {
		r = 0
	} else if r > 65535 {
		r = 65535
	}
	return uint16(r)
}

// Writer assembles a DSF file.
type Writer struct {
	Props       [][2]string
	Terrain     []string
	Objects     []string
	Polygons    []string
	Networks    []string
	RasterNames []string

	// RawGEOD, when non-nil, is written verbatim instead of Pools.
	RawGEOD []byte
	Pools   []OutPool

	Rasters []Raster
	Cmds    []byte
}

func putAtom(buf *bytes.Buffer, id string, payload []byte) {
	var h [8]byte
	v := uint32(id[0])<<24 | uint32(id[1])<<16 | uint32(id[2])<<8 | uint32(id[3])
	binary.LittleEndian.PutUint32(h[0:], v)
	binary.LittleEndian.PutUint32(h[4:], uint32(len(payload)+8))
	buf.Write(h[:])
	buf.Write(payload)
}

func strTable(ss []string) []byte {
	var b bytes.Buffer
	for _, s := range ss {
		b.WriteString(s)
		b.WriteByte(0)
	}
	return b.Bytes()
}

// Bytes encodes the whole file including the MD5 footer.
func (w *Writer) Bytes() []byte {
	var out bytes.Buffer
	out.WriteString(fileMagic)
	binary.Write(&out, binary.LittleEndian, uint32(1))

	// HEAD
	var props []string
	for _, p := range w.Props {
		props = append(props, p[0], p[1])
	}
	var head bytes.Buffer
	putAtom(&head, "PROP", strTable(props))
	putAtom(&out, "HEAD", head.Bytes())

	// DEFN
	var defn bytes.Buffer
	putAtom(&defn, "TERT", strTable(w.Terrain))
	putAtom(&defn, "OBJT", strTable(w.Objects))
	putAtom(&defn, "POLY", strTable(w.Polygons))
	putAtom(&defn, "NETW", strTable(w.Networks))
	putAtom(&defn, "DEMN", strTable(w.RasterNames))
	putAtom(&out, "DEFN", defn.Bytes())

	// GEOD
	if w.RawGEOD != nil {
		putAtom(&out, "GEOD", w.RawGEOD)
	} else {
		var geod bytes.Buffer
		for i := range w.Pools {
			p := &w.Pools[i]
			var pb bytes.Buffer
			binary.Write(&pb, binary.LittleEndian, uint32(len(p.Points)))
			pb.WriteByte(byte(p.Planes()))
			for k := 0; k < p.Planes(); k++ {
				pb.WriteByte(0) // raw, no RLE, no differencing
				for _, pt := range p.Points {
					binary.Write(&pb, binary.LittleEndian, pt[k])
				}
			}
			putAtom(&geod, "POOL", pb.Bytes())
		}
		for i := range w.Pools {
			p := &w.Pools[i]
			var sb bytes.Buffer
			for k := 0; k < p.Planes(); k++ {
				binary.Write(&sb, binary.LittleEndian, float32(p.Scale[k]))
				binary.Write(&sb, binary.LittleEndian, float32(p.Offset[k]))
			}
			putAtom(&geod, "SCAL", sb.Bytes())
		}
		putAtom(&out, "GEOD", geod.Bytes())
	}

	// DEMS
	if len(w.Rasters) > 0 {
		var dems bytes.Buffer
		for _, r := range w.Rasters {
			var hb bytes.Buffer
			hb.WriteByte(r.Version)
			hb.WriteByte(r.BPP)
			binary.Write(&hb, binary.LittleEndian, r.Flags)
			binary.Write(&hb, binary.LittleEndian, r.Width)
			binary.Write(&hb, binary.LittleEndian, r.Height)
			binary.Write(&hb, binary.LittleEndian, r.Scale)
			binary.Write(&hb, binary.LittleEndian, r.Offset)
			putAtom(&dems, "DEMI", hb.Bytes())
			putAtom(&dems, "DEMD", r.Data)
		}
		putAtom(&out, "DEMS", dems.Bytes())
	}

	putAtom(&out, "CMDS", w.Cmds)

	sum := md5.Sum(out.Bytes())
	out.Write(sum[:])
	return out.Bytes()
}

// CmdBuf builds a command stream.
type CmdBuf struct{ bytes.Buffer }

func (c *CmdBuf) u8(v int)  { c.WriteByte(byte(v)) }
func (c *CmdBuf) u16(v int) { binary.Write(c, binary.LittleEndian, uint16(v)) }

// SetDefinition emits the smallest set-definition command for idx.
func (c *CmdBuf) SetDefinition(idx int) {
	switch {
	case idx < 256:
		c.u8(3)
		c.u8(idx)
	case idx < 65536:
		c.u8(4)
		c.u16(idx)
	default:
		c.u8(5)
		binary.Write(c, binary.LittleEndian, uint32(idx))
	}
}

// SelectPool makes pool idx current. X-Plane's DSF reader takes a patch's
// coordinate count from the current pool when the patch begins, even if
// every triangle names its pools explicitly: without a selected pool of
// the right depth it reads past the vertex data and crashes.
func (c *CmdBuf) SelectPool(idx int) {
	c.u8(1)
	c.u16(idx)
}

// BeginPatch starts a terrain patch with flags and LOD. Select a pool with
// the patch vertices' plane count first (SelectPool).
func (c *CmdBuf) BeginPatch(flags uint8, near, far float32) {
	c.u8(18)
	c.u8(int(flags))
	binary.Write(c, binary.LittleEndian, near)
	binary.Write(c, binary.LittleEndian, far)
}

// CrossPoolTriangles emits triangles whose vertices may live in different
// pools, in commands of at most 85 triangles.
func (c *CmdBuf) CrossPoolTriangles(tris [][3]VRef) {
	for len(tris) > 0 {
		n := min(len(tris), 85)
		c.u8(24)
		c.u8(3 * n)
		for _, t := range tris[:n] {
			for _, v := range t {
				c.u16(v.Pool)
				c.u16(v.Index)
			}
		}
		tris = tris[n:]
	}
}
