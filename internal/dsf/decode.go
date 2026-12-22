// Package dsf reads and writes X-Plane DSF (Distributable Scenery Format)
// files: enough to take a Laminar Global Scenery tile apart, re-texture its
// terrain mesh with orthophotos, and write it back.
//
// Format reference: https://developer.x-plane.com/article/dsf-file-format-specification/
package dsf

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/bodgit/sevenzip"
)

const fileMagic = "XPLNEDSF"

var sevenZipMagic = []byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C}

// Pool is a decoded coordinate pool: Points[i][plane].
type Pool struct {
	Planes int
	Scale  []float64
	Offset []float64
	Points [][]float64
}

// Raster is one DEM raster (DEMI header + DEMD payload), kept as raw bytes.
type Raster struct {
	Name    string
	Version uint8
	BPP     uint8
	Flags   uint16
	Width   uint32
	Height  uint32
	Scale   float32
	Offset  float32
	Data    []byte
}

// VRef addresses one vertex: a pool index and a point index in it.
type VRef struct {
	Pool  int
	Index int
}

// Patch is one terrain patch from the command stream.
type Patch struct {
	Terrain   int
	Flags     uint8 // bit0 physical, bit1 overlay
	Near, Far float32
	Tris      [][3]VRef
}

// DSF is a decoded file. Raw command bytes that are not terrain patches are
// kept in OtherCmds, in order, so an overlay copy can be written verbatim.
type DSF struct {
	Props       [][2]string
	Terrain     []string
	Objects     []string
	Polygons    []string
	Networks    []string
	RasterNames []string
	Pools       []Pool // 16-bit pools
	Pools32     []Pool // 32-bit pools
	Rasters     []Raster
	Patches     []Patch
	OtherCmds   []byte

	// Raw top-level atoms (payloads, without the 8-byte atom header), for
	// verbatim copying of sections we don't rewrite.
	RawGEOD []byte
	RawDEFN []byte
}

// ReadFile reads a DSF from disk, unpacking it first if it is 7z-compressed.
func ReadFile(path string) (*DSF, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Decode(b)
}

// Decode parses DSF bytes (plain or 7z-wrapped).
func Decode(b []byte) (*DSF, error) {
	if bytes.HasPrefix(b, sevenZipMagic) {
		var err error
		if b, err = unpack7z(b); err != nil {
			return nil, fmt.Errorf("7z: %w", err)
		}
	}
	if len(b) < 12+16 || string(b[:8]) != fileMagic {
		return nil, errors.New("not a DSF file")
	}
	if v := binary.LittleEndian.Uint32(b[8:12]); v != 1 {
		return nil, fmt.Errorf("unsupported DSF version %d", v)
	}
	body := b[:len(b)-16]
	if sum := md5.Sum(body); !bytes.Equal(sum[:], b[len(b)-16:]) {
		return nil, errors.New("DSF MD5 footer mismatch")
	}
	d := &DSF{}
	atoms, err := splitAtoms(body[12:])
	if err != nil {
		return nil, err
	}
	var cmds []byte
	for _, a := range atoms {
		switch a.id {
		case "HEAD":
			sub, err := splitAtoms(a.data)
			if err != nil {
				return nil, fmt.Errorf("HEAD: %w", err)
			}
			for _, s := range sub {
				if s.id == "PROP" {
					st := stringTable(s.data)
					for i := 0; i+1 < len(st); i += 2 {
						d.Props = append(d.Props, [2]string{st[i], st[i+1]})
					}
				}
			}
		case "DEFN":
			d.RawDEFN = a.data
			sub, err := splitAtoms(a.data)
			if err != nil {
				return nil, fmt.Errorf("DEFN: %w", err)
			}
			for _, s := range sub {
				switch s.id {
				case "TERT":
					d.Terrain = stringTable(s.data)
				case "OBJT":
					d.Objects = stringTable(s.data)
				case "POLY":
					d.Polygons = stringTable(s.data)
				case "NETW":
					d.Networks = stringTable(s.data)
				case "DEMN":
					d.RasterNames = stringTable(s.data)
				}
			}
		case "GEOD":
			d.RawGEOD = a.data
			if err := d.decodeGEOD(a.data); err != nil {
				return nil, fmt.Errorf("GEOD: %w", err)
			}
		case "DEMS":
			if err := d.decodeDEMS(a.data); err != nil {
				return nil, fmt.Errorf("DEMS: %w", err)
			}
		case "CMDS":
			cmds = a.data
		}
	}
	for i := range d.Rasters {
		if i < len(d.RasterNames) {
			d.Rasters[i].Name = d.RasterNames[i]
		}
	}
	if err := d.decodeCMDS(cmds); err != nil {
		return nil, fmt.Errorf("CMDS: %w", err)
	}
	return d, nil
}

func unpack7z(b []byte) ([]byte, error) {
	r, err := sevenzip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	if len(r.File) == 0 {
		return nil, errors.New("empty archive")
	}
	f, err := r.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

type atom struct {
	id   string
	data []byte
}

func atomID(v uint32) string {
	return string([]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
}

func splitAtoms(b []byte) ([]atom, error) {
	var out []atom
	for len(b) > 0 {
		if len(b) < 8 {
			return nil, errors.New("truncated atom header")
		}
		id := atomID(binary.LittleEndian.Uint32(b[0:4]))
		n := binary.LittleEndian.Uint32(b[4:8])
		if n < 8 || int(n) > len(b) {
			return nil, fmt.Errorf("atom %q: bad length %d", id, n)
		}
		out = append(out, atom{id, b[8:n]})
		b = b[n:]
	}
	return out, nil
}

func stringTable(b []byte) []string {
	var out []string
	for len(b) > 0 {
		i := bytes.IndexByte(b, 0)
		if i < 0 {
			out = append(out, string(b))
			break
		}
		out = append(out, string(b[:i]))
		b = b[i+1:]
	}
	return out
}

func (d *DSF) decodeGEOD(b []byte) error {
	atoms, err := splitAtoms(b)
	if err != nil {
		return err
	}
	var raw16, raw32 []Pool
	var sc16, sc32 [][]float64
	for _, a := range atoms {
		switch a.id {
		case "POOL":
			p, err := decodePool(a.data, 2)
			if err != nil {
				return fmt.Errorf("POOL %d: %w", len(raw16), err)
			}
			raw16 = append(raw16, p)
		case "PO32":
			p, err := decodePool(a.data, 4)
			if err != nil {
				return fmt.Errorf("PO32 %d: %w", len(raw32), err)
			}
			raw32 = append(raw32, p)
		case "SCAL":
			sc16 = append(sc16, floats(a.data))
		case "SC32":
			sc32 = append(sc32, floats(a.data))
		}
	}
	if len(sc16) != len(raw16) || len(sc32) != len(raw32) {
		return errors.New("pool/scale count mismatch")
	}
	apply := func(ps []Pool, sc [][]float64, div float64) {
		for i := range ps {
			p := &ps[i]
			p.Scale = make([]float64, p.Planes)
			p.Offset = make([]float64, p.Planes)
			for k := 0; k < p.Planes && 2*k+1 < len(sc[i]); k++ {
				p.Scale[k], p.Offset[k] = sc[i][2*k], sc[i][2*k+1]
			}
			for _, pt := range p.Points {
				for k := range pt {
					if p.Scale[k] != 0 {
						pt[k] = pt[k]*p.Scale[k]/div + p.Offset[k]
					} else {
						pt[k] += p.Offset[k]
					}
				}
			}
		}
	}
	apply(raw16, sc16, 65535)
	apply(raw32, sc32, 4294967295)
	d.Pools, d.Pools32 = raw16, raw32
	return nil
}

func floats(b []byte) []float64 {
	out := make([]float64, len(b)/4)
	for i := range out {
		out[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])))
	}
	return out
}

// decodePool decodes a planar, optionally RLE- and/or delta-encoded pool into
// raw integer values (stored as float64, scaled later).
func decodePool(b []byte, width int) (Pool, error) {
	if len(b) < 5 {
		return Pool{}, errors.New("short pool")
	}
	n := int(binary.LittleEndian.Uint32(b[0:4]))
	planes := int(b[4])
	b = b[5:]
	p := Pool{Planes: planes, Points: make([][]float64, n)}
	flat := make([]float64, n*planes)
	for i := range p.Points {
		p.Points[i] = flat[i*planes : (i+1)*planes]
	}
	read := func() (uint32, error) {
		if len(b) < width {
			return 0, errors.New("truncated pool data")
		}
		var v uint32
		if width == 2 {
			v = uint32(binary.LittleEndian.Uint16(b))
		} else {
			v = binary.LittleEndian.Uint32(b)
		}
		b = b[width:]
		return v, nil
	}
	vals := make([]uint32, n)
	for k := 0; k < planes; k++ {
		if len(b) < 1 {
			return Pool{}, errors.New("truncated plane header")
		}
		enc := b[0]
		b = b[1:]
		if enc&2 != 0 { // run-length
			for i := 0; i < n; {
				if len(b) < 1 {
					return Pool{}, errors.New("truncated RLE")
				}
				code := b[0]
				b = b[1:]
				cnt := int(code & 0x7F)
				if code&0x80 != 0 {
					v, err := read()
					if err != nil {
						return Pool{}, err
					}
					for j := 0; j < cnt && i < n; j++ {
						vals[i] = v
						i++
					}
				} else {
					for j := 0; j < cnt && i < n; j++ {
						v, err := read()
						if err != nil {
							return Pool{}, err
						}
						vals[i] = v
						i++
					}
				}
			}
		} else {
			for i := 0; i < n; i++ {
				v, err := read()
				if err != nil {
					return Pool{}, err
				}
				vals[i] = v
			}
		}
		if enc&1 != 0 { // differenced
			var acc uint32
			mask := uint32(0xFFFF)
			if width == 4 {
				mask = 0xFFFFFFFF
			}
			for i := range vals {
				acc = (acc + vals[i]) & mask
				vals[i] = acc
			}
		}
		for i := 0; i < n; i++ {
			p.Points[i][k] = float64(vals[i])
		}
	}
	return p, nil
}

func (d *DSF) decodeDEMS(b []byte) error {
	atoms, err := splitAtoms(b)
	if err != nil {
		return err
	}
	var cur *Raster
	for _, a := range atoms {
		switch a.id {
		case "DEMI":
			if len(a.data) < 20 {
				return errors.New("short DEMI")
			}
			r := Raster{
				Version: a.data[0],
				BPP:     a.data[1],
				Flags:   binary.LittleEndian.Uint16(a.data[2:]),
				Width:   binary.LittleEndian.Uint32(a.data[4:]),
				Height:  binary.LittleEndian.Uint32(a.data[8:]),
				Scale:   math.Float32frombits(binary.LittleEndian.Uint32(a.data[12:])),
				Offset:  math.Float32frombits(binary.LittleEndian.Uint32(a.data[16:])),
			}
			d.Rasters = append(d.Rasters, r)
			cur = &d.Rasters[len(d.Rasters)-1]
		case "DEMD":
			if cur == nil {
				return errors.New("DEMD before DEMI")
			}
			cur.Data = a.data
			cur = nil
		}
	}
	return nil
}

// decodeCMDS walks the command stream, turning terrain patches into Patches
// and copying every other command's bytes into OtherCmds.
func (d *DSF) decodeCMDS(b []byte) error {
	pool := 0
	def := 0
	var cur *Patch
	var flags uint8
	var near, far float32 = 0, -1
	pos := 0
	need := func(n int) error {
		if pos+n > len(b) {
			return fmt.Errorf("truncated command at %d", pos)
		}
		return nil
	}
	u8 := func() int { v := b[pos]; pos++; return int(v) }
	u16 := func() int { v := binary.LittleEndian.Uint16(b[pos:]); pos += 2; return int(v) }
	u32 := func() int { v := binary.LittleEndian.Uint32(b[pos:]); pos += 4; return int(v) }
	f32 := func() float32 { v := math.Float32frombits(binary.LittleEndian.Uint32(b[pos:])); pos += 4; return v }
	newPatch := func() {
		d.Patches = append(d.Patches, Patch{Terrain: def, Flags: flags, Near: near, Far: far})
		cur = &d.Patches[len(d.Patches)-1]
	}
	addList := func(refs []VRef, mode int) error {
		if cur == nil {
			return errors.New("patch triangles outside a patch")
		}
		switch mode {
		case 0: // triangles
			for i := 0; i+2 < len(refs); i += 3 {
				cur.Tris = append(cur.Tris, [3]VRef{refs[i], refs[i+1], refs[i+2]})
			}
		case 1: // strip
			for i := 0; i+2 < len(refs); i++ {
				if i%2 == 0 {
					cur.Tris = append(cur.Tris, [3]VRef{refs[i], refs[i+1], refs[i+2]})
				} else {
					cur.Tris = append(cur.Tris, [3]VRef{refs[i+1], refs[i], refs[i+2]})
				}
			}
		case 2: // fan
			for i := 1; i+1 < len(refs); i++ {
				cur.Tris = append(cur.Tris, [3]VRef{refs[0], refs[i], refs[i+1]})
			}
		}
		return nil
	}
	for pos < len(b) {
		start := pos
		op := u8()
		keep := true // copy into OtherCmds
		var err error
		switch op {
		case 1: // pool select
			if err = need(2); err == nil {
				pool = u16()
			}
		case 2: // junction offset
			if err = need(4); err == nil {
				u32()
			}
		case 3:
			if err = need(1); err == nil {
				def = u8()
			}
		case 4:
			if err = need(2); err == nil {
				def = u16()
			}
		case 5:
			if err = need(4); err == nil {
				def = u32()
			}
		case 6: // road subtype
			err = need(1)
			pos++
		case 7: // object
			err = need(2)
			pos += 2
		case 8, 10: // object range, network chain range
			err = need(4)
			pos += 4
		case 9: // network chain
			if err = need(1); err == nil {
				n := u8()
				err = need(2 * n)
				pos += 2 * n
			}
		case 11: // network chain 32
			if err = need(1); err == nil {
				n := u8()
				err = need(4 * n)
				pos += 4 * n
			}
		case 12: // polygon
			if err = need(3); err == nil {
				u16()
				n := u8()
				err = need(2 * n)
				pos += 2 * n
			}
		case 13: // polygon range
			err = need(6)
			pos += 6
		case 14: // nested polygon
			if err = need(3); err == nil {
				u16()
				w := u8()
				for i := 0; i < w && err == nil; i++ {
					if err = need(1); err == nil {
						n := u8()
						err = need(2 * n)
						pos += 2 * n
					}
				}
			}
		case 15: // nested polygon range
			if err = need(3); err == nil {
				u16()
				n := u8()
				err = need(2 * (n + 1))
				pos += 2 * (n + 1)
			}
		case 16: // terrain patch, same flags/LOD
			keep = false
			newPatch()
		case 17:
			keep = false
			if err = need(1); err == nil {
				flags = uint8(u8())
				newPatch()
			}
		case 18:
			keep = false
			if err = need(9); err == nil {
				flags = uint8(u8())
				near, far = f32(), f32()
				newPatch()
			}
		case 23, 26, 29: // triangle / strip / fan, current pool
			keep = false
			if err = need(1); err == nil {
				n := u8()
				if err = need(2 * n); err == nil {
					refs := make([]VRef, n)
					for i := range refs {
						refs[i] = VRef{pool, u16()}
					}
					err = addList(refs, (op-23)/3)
				}
			}
		case 24, 27, 30: // cross-pool variants
			keep = false
			if err = need(1); err == nil {
				n := u8()
				if err = need(4 * n); err == nil {
					refs := make([]VRef, n)
					for i := range refs {
						p := u16()
						refs[i] = VRef{p, u16()}
					}
					err = addList(refs, (op-24)/3)
				}
			}
		case 25, 28, 31: // range variants [first, last)
			keep = false
			if err = need(4); err == nil {
				first, last := u16(), u16()
				refs := make([]VRef, 0, last-first)
				for i := first; i < last; i++ {
					refs = append(refs, VRef{pool, i})
				}
				err = addList(refs, (op-25)/3)
			}
		case 32:
			if err = need(1); err == nil {
				n := u8()
				err = need(n)
				pos += n
			}
		case 33:
			if err = need(2); err == nil {
				n := u16()
				err = need(n)
				pos += n
			}
		case 34:
			if err = need(4); err == nil {
				n := u32()
				err = need(n)
				pos += n
			}
		default:
			return fmt.Errorf("unknown command %d at %d", op, start)
		}
		if err != nil {
			return err
		}
		if keep {
			d.OtherCmds = append(d.OtherCmds, b[start:pos]...)
		}
	}
	return nil
}

// Prop returns the first value of a property, or "".
func (d *DSF) Prop(name string) string {
	for _, p := range d.Props {
		if p[0] == name {
			return p[1]
		}
	}
	return ""
}

// Vertex returns a vertex's plane values.
func (d *DSF) Vertex(r VRef) []float64 {
	return d.Pools[r.Pool].Points[r.Index]
}
