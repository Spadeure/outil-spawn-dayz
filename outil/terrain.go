package main

// Lecture du terrain de DayZ (.wrp, format OPRW 32) : altitude, arbres, rochers, bâtiments et routes.
// Structure décrite par le projet dayz-wrp-reader de DevilinJake (licence MIT, voir LICENCES-TIERS.txt).

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"strings"
	"sync"
)

const (
	obTree = iota
	obBush
	obRock
	obBuild
	obWall
	obWater
	obOther
)

type Ob struct {
	X, Z float32
	R    uint8 // encombrement approximatif, en mètres
	K    uint8
}

type Terrain struct {
	Size  float32 // côté de la carte, en mètres
	N     int     // points d'altitude par côté
	H     []float32
	Obs   []Ob // rangés par case de 32 m
	Start []int32
	Side  int
	Road  []Ob
	RS    []int32
}

// flux lit un gros fichier par morceaux, plusieurs à la fois.
type flux struct {
	r    io.ReaderAt
	size int64
	off  int64 // début de buf
	buf  []byte
	o    int
}

const fluxChunk = 4 << 20

func (f *flux) need(n int) {
	if f.o+n <= len(f.buf) {
		return
	}
	f.off += int64(f.o)
	left := f.size - f.off
	if int64(n) > left {
		panic(io.ErrUnexpectedEOF)
	}
	want := min(int64(max(n, 8*fluxChunk)), left)
	b := make([]byte, want)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var bad error
	sem := make(chan bool, 8)
	for a := int64(0); a < want; a += fluxChunk {
		wg.Add(1)
		sem <- true
		go func(a int64) {
			defer func() { <-sem; wg.Done() }()
			e := min(a+fluxChunk, want)
			if n, err := f.r.ReadAt(b[a:e], f.off+a); int64(n) < e-a {
				mu.Lock()
				bad = err
				mu.Unlock()
			}
		}(a)
	}
	wg.Wait()
	if bad != nil {
		panic(bad)
	}
	f.buf, f.o = b, 0
}
func (f *flux) take(n int) []byte { f.need(n); f.o += n; return f.buf[f.o-n : f.o] }
func (f *flux) u8() int           { return int(f.take(1)[0]) }
func (f *flux) u32() int          { return int(binary.LittleEndian.Uint32(f.take(4))) }
func (f *flux) f32() float32      { return math.Float32frombits(uint32(f.u32())) }
func (f *flux) skip(n int64) {
	if int64(f.o)+n <= int64(len(f.buf)) {
		f.o += int(n)
		return
	}
	f.off += int64(f.o) + n
	f.buf, f.o = nil, 0
}
func (f *flux) str() string {
	for n := 64; ; n *= 2 {
		left := f.size - f.off - int64(f.o)
		m := int(min(int64(n), left))
		f.need(m)
		if i := bytes.IndexByte(f.buf[f.o:f.o+m], 0); i >= 0 {
			return string(f.take(i + 1)[:i])
		}
		if int64(m) == left || n > 1<<16 {
			panic(errors.New("texte sans fin"))
		}
	}
}
func (f *flux) packed(n int) []byte {
	if n < 1024 {
		return f.take(n)
	}
	m := int(min(int64(n+n/16+128), f.size-f.off-int64(f.o)))
	f.need(m)
	out, used, err := lzo1x(f.buf[f.o:f.o+m], n)
	if err != nil {
		panic(err)
	}
	f.o += used
	return out
}

// quad saute un arbre compacté : un nœud porte 16 bits, un par enfant.
func (f *flux) quad() {
	var node func(int)
	node = func(d int) {
		if d > 12 {
			panic(errors.New("arbre trop profond"))
		}
		b := f.take(2)
		fl := binary.LittleEndian.Uint16(b)
		for i := 0; i < 16; i++ {
			if fl>>i&1 == 1 {
				node(d + 1)
			} else {
				f.take(4)
			}
		}
		_ = bits.Len16(fl)
	}
	if f.u8() != 0 {
		node(0)
	} else {
		f.take(4)
	}
}

// obKind classe un modèle d'après son chemin. Les tailles sont volontairement larges.
func obKind(p string) (k, r uint8, ok bool) {
	p = strings.ToLower(p)
	has := func(l ...string) bool {
		for _, x := range l {
			if strings.Contains(p, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has(`\roads\`, `decal`, `\clutter\`, `_grass`, `footprint`):
		return 0, 0, false
	case has(`\water\`, `pond`, `lake`):
		return obWater, 45, true
	case has(`plants`) && has(`\tree`, `t_`):
		return obTree, 3, true
	case has(`plants`):
		return obBush, 2, true
	case has(`\rocks`, `stone`, `boulder`, `cliff`):
		return obRock, 8, true
	case has(`wall`, `fence`, `gate`, `plot`, `barrier`, `pole`, `lamp`, `sign`, `power`):
		return obWall, 4, true
	case has(`\structures`, `bldr`, `\wrecks`, `ruins`):
		if has(`residential`, `furniture`, `misc`, `wreck`, `garbage`) {
			return obBuild, 11, true
		}
		return obBuild, 20, true
	}
	return obOther, 6, true
}

const cellM = 32

func index(side int, l []Ob) ([]Ob, []int32) {
	st := make([]int32, side*side+1)
	at := func(o Ob) int {
		x, z := min(max(int(o.X)/cellM, 0), side-1), min(max(int(o.Z)/cellM, 0), side-1)
		return z*side + x
	}
	for _, o := range l {
		st[at(o)+1]++
	}
	for i := 1; i < len(st); i++ {
		st[i] += st[i-1]
	}
	pos := append([]int32(nil), st...)
	out := make([]Ob, len(l))
	for _, o := range l {
		c := at(o)
		out[pos[c]] = o
		pos[c]++
	}
	return out, st
}

func readTerrain(r io.ReaderAt, size int64, say func(int)) (t *Terrain, err error) {
	defer func() {
		if e := recover(); e != nil {
			t, err = nil, fmt.Errorf("carte illisible : %v", e)
		}
	}()
	f := &flux{r: r, size: size}
	if string(f.take(4)) != "OPRW" {
		return nil, errors.New("ce n'est pas une carte de DayZ")
	}
	if v := f.u32(); v != 32 {
		return nil, fmt.Errorf("version de carte %d non prise en charge", v)
	}
	f.take(9)
	lx, ly, mx, my := f.u32(), f.u32(), f.u32(), f.u32()
	cell := f.f32()
	if lx != ly || mx != my || lx <= 0 || lx > 4096 || mx <= 0 || mx > 8192 || cell <= 0 {
		return nil, errors.New("dimensions de carte inattendues")
	}
	t = &Terrain{Size: cell * float32(lx), N: mx}
	f.quad()
	f.quad()
	f.take(12 * f.u32())
	f.quad()
	f.packed(f.u32())
	e := f.packed(mx * my * 4)
	t.H = make([]float32, mx*my)
	for i := range t.H {
		t.H[i] = math.Float32frombits(binary.LittleEndian.Uint32(e[i*4:]))
	}
	for n := f.u32(); n > 0; n-- {
		f.str()
		f.u8()
	}
	nm := f.u32()
	kinds := make([]Ob, nm)
	for i := range kinds {
		k, rad, ok := obKind(f.str())
		kinds[i] = Ob{K: k, R: rad}
		if !ok {
			kinds[i].K = 255
		}
	}
	for n := f.u32(); n > 0; n-- {
		f.str()
		f.str()
		f.take(20)
	}
	f.quad()
	so := int64(uint32(f.u32()))
	f.quad()
	f.u32()
	f.packed(lx * ly)
	f.packed(mx * my)
	f.u32()
	rn := int64(uint32(f.u32()))
	base := f.off + int64(f.o)
	var road []Ob
	for c := 0; c < lx*ly; c++ {
		for n := f.u32(); n > 0; n-- {
			b := f.take(2)
			np := int(binary.LittleEndian.Uint16(b))
			var a, z [2]float32
			for i := 0; i < np; i++ {
				x := f.f32()
				f.f32()
				y := f.f32()
				if i < 2 {
					a[i], z[i] = x, y
				}
			}
			f.take(np + 8)
			p := strings.ToLower(f.str())
			w := uint8(3)
			if strings.Contains(p, "asf") || strings.Contains(p, "city") || strings.Contains(p, "runway") {
				w = 6
			}
			f.take(48)
			if np >= 1 {
				k := max(1, int(math.Hypot(float64(a[0]-a[1]), float64(z[0]-z[1]))/6))
				if np == 1 {
					k = 0
				}
				for i := 0; i <= k; i++ {
					q := float32(0)
					if k > 0 {
						q = float32(i) / float32(k)
					}
					road = append(road, Ob{X: a[0] + (a[1]-a[0])*q, Z: z[0] + (z[1]-z[0])*q, R: w})
				}
			}
		}
	}
	if f.off+int64(f.o) != base+rn {
		return nil, errors.New("routes illisibles")
	}
	if so%64 != 0 {
		return nil, errors.New("objets illisibles")
	}
	n := int(so / 64)
	obs := make([]Ob, 0, n)
	for i := 0; i < n; i++ {
		if i%200000 == 0 && say != nil {
			say(i * 100 / n)
		}
		b := f.take(64)
		m := int(binary.LittleEndian.Uint32(b[4:]))
		if m >= nm {
			return nil, errors.New("objets illisibles")
		}
		if kinds[m].K == 255 {
			continue
		}
		o := kinds[m]
		o.X, o.Z = math.Float32frombits(binary.LittleEndian.Uint32(b[44:])), math.Float32frombits(binary.LittleEndian.Uint32(b[52:]))
		obs = append(obs, o)
	}
	t.Side = int(t.Size)/cellM + 1
	t.Obs, t.Start = index(t.Side, obs)
	t.Road, t.RS = index(t.Side, road)
	return t, nil
}

func (t *Terrain) height(x, z float32) float32 {
	c := t.Size / float32(t.N)
	fx, fz := x/c, z/c
	i, j := min(max(int(fx), 0), t.N-2), min(max(int(fz), 0), t.N-2)
	u, v := fx-float32(i), fz-float32(j)
	a := t.H[j*t.N+i : j*t.N+i+2]
	b := t.H[(j+1)*t.N+i : (j+1)*t.N+i+2]
	return (1-u)*(1-v)*a[0] + u*(1-v)*a[1] + (1-u)*v*b[0] + u*v*b[1]
}

// slope : plus grande pente, en degrés, dans un rayon donné.
func (t *Terrain) slope(x, z, r float32) float64 {
	h := t.height(x, z)
	m := 0.
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4
		d := math.Abs(float64(t.height(x+r*float32(math.Cos(a)), z+r*float32(math.Sin(a))) - h))
		m = max(m, d)
	}
	return math.Atan2(m, float64(r)) * 180 / math.Pi
}

// near renvoie la distance au bord du plus proche élément (au plus lim), et sa nature.
func near(side int, l []Ob, st []int32, x, z, lim float32) (float32, int) {
	best, kind := lim, -1
	w := int(lim+45)/cellM + 1
	cx, cz := int(x)/cellM, int(z)/cellM
	for j := max(0, cz-w); j <= min(side-1, cz+w); j++ {
		for i := max(0, cx-w); i <= min(side-1, cx+w); i++ {
			for _, o := range l[st[j*side+i]:st[j*side+i+1]] {
				dx, dz := o.X-x, o.Z-z
				q := best + float32(o.R)
				if dx < q && dx > -q && dz < q && dz > -q {
					if d := float32(math.Hypot(float64(dx), float64(dz))) - float32(o.R); d < best {
						best, kind = d, int(o.K)
					}
				}
			}
		}
	}
	return best, kind
}
func (t *Terrain) clear(x, z, lim float32) (float32, int) {
	return near(t.Side, t.Obs, t.Start, x, z, lim)
}
func (t *Terrain) road(x, z, lim float32) float32 {
	d, _ := near(t.Side, t.Road, t.RS, x, z, lim)
	return d
}
