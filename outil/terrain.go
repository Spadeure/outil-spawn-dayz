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
	W, L uint16 // demi-largeur et demi-longueur réelles, en cm (0 : inconnues, c'est R qui compte)
	A    uint16 // orientation, un tour = 65536
	R    uint8  // rayon qui contient tout l'objet, en mètres
	K    uint8
}

// Box : demi-dimensions réelles d'un modèle, en mètres, autour de sa position.
type Box [3]float32

type Terrain struct {
	Size  float32 // côté de la carte, en mètres
	N     int     // points d'altitude par côté
	H     []float32
	Obs   []Ob // rangés par case de 32 m
	Start []int32
	Side  int
	Road  []Ob
	RS    []int32
	Kinds int // modèles utilisés par la carte
	Known int // ceux dont la vraie taille a été lue
	main  []bool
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
	case has(`\roads\bridges\`, `\roads\tunnels\`, `sidewalk_stairs`):
		return obBuild, 15, true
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

// standing : arbres debout et buissons. Leur boîte couvre tout le feuillage, on garde donc le tronc.
func standing(k uint8, p string) bool {
	return k == obBush || k == obTree && !strings.Contains(p, "fallen") && !strings.Contains(p, "stump")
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

// foot calcule l'emprise au sol d'un objet tourné et parfois penché ; m : 9 rotation, 3 position.
func foot(m *[12]float32, b Box) (hw, hl, hy, ang float64) {
	ax, az := float64(m[0]), float64(m[2]) // axe de la largeur, vu de dessus
	if math.Hypot(ax, az) < .3 {
		ax, az = float64(m[8]), -float64(m[6])
	}
	n := math.Hypot(ax, az)
	if n < 1e-6 {
		ax, az, n = 1, 0, 1
	}
	ax, az = ax/n, az/n
	for i := 0; i < 3; i++ {
		x, y, z, h := float64(m[3*i]), float64(m[3*i+1]), float64(m[3*i+2]), float64(b[i])
		hw += math.Abs(x*ax+z*az) * h
		hl += math.Abs(z*ax-x*az) * h
		hy += math.Abs(y) * h
	}
	return hw, hl, hy, math.Atan2(az, ax)
}

// pieces découpe les grands objets, pour que chaque morceau tienne dans un rayon de 40 m.
func pieces(l []Ob, o Ob, hw, hl, ang float64) []Ob {
	const top = 25
	nw, nl := int(math.Ceil(hw/top)), int(math.Ceil(hl/top))
	nw, nl = min(max(nw, 1), 60), min(max(nl, 1), 60)
	w, h := hw/float64(nw), hl/float64(nl)
	c, s := math.Cos(ang), math.Sin(ang)
	x, z := float64(o.X), float64(o.Z)
	o.W, o.L = uint16(min(w*100, 65000)+1), uint16(min(h*100, 65000)+1)
	o.R = uint8(min(math.Ceil(math.Hypot(w, h)+.1), 250))
	o.A = uint16(int(math.Round(ang/(2*math.Pi)*65536)) & 65535)
	for i := 0; i < nw; i++ {
		for j := 0; j < nl; j++ {
			u, v := (float64(2*i+1)-float64(nw))*w, (float64(2*j+1)-float64(nl))*h
			o.X, o.Z = float32(x+u*c-v*s), float32(z+u*s+v*c)
			l = append(l, o)
		}
	}
	return l
}

func readTerrain(r io.ReaderAt, size int64, say func(int), sizes func([]string) map[string]Box) (t *Terrain, err error) {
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
	kinds, boxes := make([]Ob, nm), make([]Box, nm)
	var names []string
	for i := range kinds {
		nn := strings.ToLower(f.str())
		k, rad, ok := obKind(nn)
		kinds[i] = Ob{K: k, R: rad}
		if !ok {
			kinds[i].K, nn = 255, ""
		}
		names = append(names, nn)
	}
	if sizes != nil {
		bb := sizes(names)
		for i, n := range names {
			if n == "" {
				continue
			}
			t.Kinds++
			if b, ok := bb[n]; ok {
				boxes[i] = b
				t.Known++
			}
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
		var tr [12]float32
		for j := range tr {
			tr[j] = math.Float32frombits(binary.LittleEndian.Uint32(b[8+4*j:]))
		}
		o.X, o.Z = tr[9], tr[11]
		if bx := boxes[m]; bx != (Box{}) && !standing(o.K, names[m]) {
			hw, hl, hy, ang := foot(&tr, bx)
			if o.K != obWater && (hy < .1 || float64(tr[10])+hy < float64(t.height(o.X, o.Z))-.3 && max(hw, hl) < 8) {
				continue // posé à plat, ou enterré
			}
			obs = pieces(obs, o, hw, hl, ang)
			continue
		}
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
					h := float32(math.Hypot(float64(dx), float64(dz)))
					d := h - float32(o.R)
					if d < best && o.W > 0 { // vraie forme : un rectangle tourné
						sn, cs := math.Sincos(float64(o.A) * 2 * math.Pi / 65536)
						u := math.Abs(float64(dx)*cs+float64(dz)*sn) - float64(o.W)/100
						v := math.Abs(float64(dz)*cs-float64(dx)*sn) - float64(o.L)/100
						d = float32(math.Hypot(max(u, 0), max(v, 0)))
					}
					if d < best {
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

// mainland : le point est sur la grande terre, donc accessible sans bateau.
func (t *Terrain) mainland(x, z float32) bool {
	if t.main == nil {
		id, best, big := make([]int32, len(t.H)), 0, int32(-1)
		var q []int32
		for i := range t.H {
			if id[i] != 0 || t.H[i] < .5 {
				continue
			}
			n := int32(i + 1)
			id[i], q = n, append(q[:0], int32(i))
			for k := 0; k < len(q); k++ {
				c := int(q[k])
				for _, d := range [4]int{-1, 1, -t.N, t.N} {
					j := c + d
					if j < 0 || j >= len(t.H) || (d == -1 && c%t.N == 0) || (d == 1 && j%t.N == 0) || id[j] != 0 || t.H[j] < .5 {
						continue
					}
					id[j] = n
					q = append(q, int32(j))
				}
			}
			if len(q) > best {
				best, big = len(q), n
			}
		}
		t.main = make([]bool, len(t.H))
		for i := range id {
			t.main[i] = id[i] == big
		}
	}
	c := t.Size / float32(t.N)
	return t.main[min(max(int(z/c), 0), t.N-1)*t.N+min(max(int(x/c), 0), t.N-1)]
}
