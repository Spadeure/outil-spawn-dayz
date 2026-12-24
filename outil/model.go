package main

// Lecture des modèles 3D (ODOL) et des textures (PAA) pour l'aperçu.

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"strings"
)

// lzo1x décompresse n octets et renvoie aussi le nombre d'octets lus.
func lzo1x(in []byte, n int) (out []byte, used int, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("données compressées abîmées")
		}
	}()
	out = make([]byte, 0, n)
	ip := 0
	lit := func(k int) { out = append(out, in[ip:ip+k]...); ip += k }
	cp := func(d, l int) {
		if d <= 0 || d > len(out) || len(out)+l > n {
			panic(0)
		}
		p := len(out) - d
		for i := 0; i < l; i++ {
			out = append(out, out[p+i])
		}
	}
	ext := func(base int) int {
		k := 0
		for in[ip] == 0 {
			k += 255
			ip++
		}
		k += int(in[ip]) + base
		ip++
		return k
	}
	state := 0 // littéraux copiés avant l'instruction : 0, 1 à 3, ou 4 et plus
	if in[0] > 17 {
		t := int(in[0]) - 17
		ip = 1
		lit(t)
		state = min(t, 4)
	}
	for {
		t := int(in[ip])
		ip++
		var d, l, tail int
		switch {
		case t < 16:
			if state == 0 {
				k := t + 3
				if t == 0 {
					k = ext(15) + 3
				}
				lit(k)
				state = 4
				continue
			}
			h := int(in[ip])
			ip++
			tail = t & 3
			if state == 4 {
				d, l = (h<<2)+(t>>2)+2049, 3
			} else {
				d, l = (h<<2)+(t>>2)+1, 2
			}
		case t >= 64:
			h := int(in[ip])
			ip++
			tail = t & 3
			d, l = (h<<3)+((t>>2)&7)+1, (t>>5)+1
		case t >= 32:
			l = t & 31
			if l == 0 {
				l = ext(31)
			}
			l += 2
			v := int(in[ip]) | int(in[ip+1])<<8
			ip += 2
			tail, d = v&3, (v>>2)+1
		default:
			l = t & 7
			if l == 0 {
				l = ext(7)
			}
			l += 2
			v := int(in[ip]) | int(in[ip+1])<<8
			ip += 2
			tail = v & 3
			d = ((t & 8) << 11) + (v >> 2)
			if d == 0 {
				if len(out) != n {
					return out, ip, errors.New("taille inattendue")
				}
				return out, ip, nil
			}
			d += 16384
		}
		cp(d, l)
		lit(tail)
		state = tail
	}
}

type rd struct {
	b   []byte
	o   int
	ver int
}

func (r *rd) need(n int) {
	if n < 0 || r.o+n > len(r.b) {
		panic(errShort)
	}
}

var errShort = errors.New("fin de fichier inattendue")

func (r *rd) skip(n int)   { r.need(n); r.o += n }
func (r *rd) u8() int      { r.need(1); r.o++; return int(r.b[r.o-1]) }
func (r *rd) u16() int     { r.need(2); r.o += 2; return int(binary.LittleEndian.Uint16(r.b[r.o-2:])) }
func (r *rd) u32() int     { r.need(4); r.o += 4; return int(binary.LittleEndian.Uint32(r.b[r.o-4:])) }
func (r *rd) f32() float32 { return math.Float32frombits(uint32(r.u32())) }
func (r *rd) str() string {
	i := bytes.IndexByte(r.b[r.o:], 0)
	if i < 0 {
		panic(errShort)
	}
	s := string(r.b[r.o : r.o+i])
	r.o += i + 1
	return s
}
func (r *rd) cnt(size int) int {
	n := r.u32()
	if n > 8<<20 || size > 0 && n*size > len(r.b)-r.o {
		panic(fmt.Errorf("nombre incohérent (%d)", n))
	}
	return n
}
func (r *rd) arr(n, size int) []byte {
	t := n * size
	if t > 256<<20 {
		panic(errors.New("tableau trop grand"))
	}
	if t < 1024 {
		r.need(t)
		r.o += t
		return r.b[r.o-t : r.o]
	}
	out, used, err := lzo1x(r.b[r.o:], t)
	if err != nil {
		panic(err)
	}
	r.o += used
	return out
}
func (r *rd) condensed(size int) ([]byte, int, bool) {
	n := r.cnt(0)
	if r.u8() != 0 {
		return r.arr(1, size), n, true
	}
	return r.arr(n, size), n, false
}

type Proxy struct {
	Model string      `json:"model"`
	M     [12]float32 `json:"m"` // 9 rotation (lignes), 3 position
}
type Part struct {
	First int    `json:"first"`
	Count int    `json:"count"`
	Tex   string `json:"tex"`
}
type Mesh struct {
	Pos, Nor, UV []float32
	Idx          []uint32
	Parts        []Part
	Proxies      []Proxy
	Sel          map[string][]int // sélection -> sections
}

// readModel lit un niveau de détail adapté à l'affichage. get lit une portion du fichier.
func readModel(size int64, get func(off, n int64) ([]byte, error)) (m *Mesh, err error) {
	defer func() {
		if e := recover(); e != nil {
			m, err = nil, fmt.Errorf("modèle illisible : %v", e)
		}
	}()
	head, err := get(0, min(size, 1<<20))
	if err != nil {
		return nil, err
	}
	r := &rd{b: head}
	if len(head) < 12 || string(head[:4]) != "ODOL" {
		return nil, errors.New("format 3D non pris en charge")
	}
	r.o = 4
	r.ver = r.u32()
	if r.ver < 52 || r.ver > 56 {
		return nil, fmt.Errorf("version 3D %d non prise en charge", r.ver)
	}
	nl := r.cnt(4)
	res := make([]float32, nl)
	for i := range res {
		res[i] = r.f32()
	}
	// informations générales
	r.skip(48 + 24)
	mid, idx, tail := 48, 13, 1 // variantes selon la version du format
	switch r.ver {
	case 52, 53:
		mid, idx, tail = 44, 12, 0
	case 54:
		mid, idx, tail = 44, 13, 0
	case 55:
		mid = 44
	}
	r.skip(24 + 36 + 36 + mid)
	if r.str() != "" {
		r.u8()
		for n := r.cnt(2); n > 0; n-- {
			r.str()
			r.str()
		}
		r.str()
	}
	r.u8()
	r.arr(r.cnt(0), 4)
	r.skip(16 + idx + 5)
	r.str()
	r.str()
	r.u8()
	for n := r.cnt(1); n > 0; n-- {
		r.str()
	}
	r.skip(tail)
	if r.u8() != 0 { // animations
		n := r.cnt(0)
		kinds := make([]int, n)
		for i := range kinds {
			k := r.u32()
			kinds[i] = k
			r.str()
			r.str()
			r.skip(20)
			switch {
			case k <= 7:
				r.skip(8)
			case k == 8:
				r.skip(32)
			case k == 9:
				r.skip(4)
			default:
				panic(fmt.Errorf("animation %d inconnue", k))
			}
		}
		b := r.cnt(0)
		for i := 0; i < b; i++ {
			for q := r.cnt(4); q > 0; q-- {
				r.skip(4 * r.cnt(4))
			}
		}
		for i := 0; i < b; i++ {
			for _, k := range kinds {
				if v := r.u32(); v != math.MaxUint32 && k != 8 && k != 9 {
					r.skip(24)
				}
			}
		}
	}
	st, en := make([]int, nl), make([]int, nl)
	for i := range st {
		st[i] = r.u32()
	}
	for i := range en {
		en[i] = r.u32()
	}
	// niveaux visibles (résolution sous 1000), du plus fin au plus grossier
	var last error
	for i := 0; i < nl; i++ {
		if res[i] >= 900 || en[i] <= st[i] || int64(en[i]) > size {
			continue
		}
		if en[i]-st[i] > 3<<20 && i+1 < nl && res[i+1] < 900 {
			continue
		}
		b, err := get(int64(st[i]), int64(en[i]-st[i]))
		if err != nil {
			return nil, err
		}
		m, err := readLOD(b, r.ver)
		if err == nil && len(m.Idx) > 0 {
			return m, nil
		}
		if err == nil && len(m.Proxies) > 0 {
			return m, nil
		}
		if err != nil {
			last = err
		}
	}
	if last == nil {
		last = errors.New("aucune forme visible dans ce modèle")
	}
	return nil, last
}

func readLOD(b []byte, ver int) (m *Mesh, err error) {
	defer func() {
		if e := recover(); e != nil {
			m, err = nil, fmt.Errorf("modèle illisible : %v", e)
		}
	}()
	r := &rd{b: b, ver: ver}
	m = &Mesh{Sel: map[string][]int{}}
	for n := r.cnt(65); n > 0; n-- {
		p := Proxy{Model: r.str()}
		for i := range p.M {
			p.M[i] = r.f32()
		}
		r.skip(16)
		m.Proxies = append(m.Proxies, p)
	}
	r.skip(4 * r.cnt(4))
	for n := r.cnt(4); n > 0; n-- {
		r.skip(4 * r.cnt(4))
	}
	r.u32()
	r.skip(52)
	tex := make([]string, r.cnt(1))
	for i := range tex {
		tex[i] = r.str()
	}
	stage := func() { r.skip(4); r.str(); r.skip(5) }
	for n := r.cnt(8); n > 0; n-- { // matériaux
		r.str()
		switch v := r.u32(); v {
		case 20:
			r.skip(220)
		case 16:
			r.skip(172)
		default:
			panic(fmt.Errorf("matériau version %d", v))
		}
		r.str()
		r.skip(8)
		a, t := r.cnt(0), r.cnt(0)
		for ; a > 0; a-- {
			stage()
		}
		r.skip(52 * t)
		stage()
	}
	r.arr(r.cnt(0), 2)
	r.arr(r.cnt(0), 2)
	nf := r.cnt(7)
	r.u32()
	r.skip(2)
	fs, ts, dec := make([]int, nf), make([]int, nf), 0
	for i := 0; i < nf; i++ {
		n := r.u8()
		if n != 3 && n != 4 {
			panic(errors.New("face invalide"))
		}
		var c [4]uint32
		for k := 0; k < n; k++ {
			c[k] = uint32(r.u16())
		}
		fs[i], ts[i] = dec, len(m.Idx)
		m.Idx = append(m.Idx, c[0], c[1], c[2])
		if n == 4 {
			m.Idx = append(m.Idx, c[0], c[2], c[3])
		}
		dec += n*2 + 2
	}
	at := func(off int) int {
		lo, hi := 0, nf
		for lo < hi {
			if k := (lo + hi) / 2; fs[k] < off {
				lo = k + 1
			} else {
				hi = k
			}
		}
		if lo == nf {
			return len(m.Idx)
		}
		return ts[lo]
	}
	for n := r.cnt(34); n > 0; n-- {
		a, z := at(r.u32()), at(r.u32())
		r.skip(12)
		t := int(int16(r.u16()))
		r.skip(4)
		if r.u32() == math.MaxUint32 {
			r.str()
		}
		r.skip(4 * r.cnt(4))
		p := Part{First: a, Count: max(0, z-a)}
		if t >= 0 && t < len(tex) {
			p.Tex = tex[t]
		}
		m.Parts = append(m.Parts, p)
	}
	for n := r.cnt(22); n > 0; n-- {
		nm := strings.ToLower(r.str())
		r.arr(r.cnt(0), 2)
		r.skip(5)
		k := r.cnt(0)
		s := r.arr(k, 4)
		for i := 0; i < k; i++ {
			m.Sel[nm] = append(m.Sel[nm], int(binary.LittleEndian.Uint32(s[i*4:])))
		}
		r.arr(r.cnt(0), 2)
		r.arr(r.cnt(0), 1)
	}
	for n := r.cnt(2); n > 0; n-- {
		r.str()
		r.str()
	}
	for n := r.cnt(8); n > 0; n-- {
		r.skip(4)
		r.skip(12 * r.cnt(0))
	}
	r.skip(17)
	r.condensed(4)
	uv := func() ([]byte, int, bool, [4]float32) {
		q := [4]float32{r.f32(), r.f32(), r.f32(), r.f32()}
		b, n, f := r.condensed(4)
		return b, n, f, q
	}
	ub, un, uf, q := uv()
	for n := r.cnt(0); n > 1; n-- {
		uv()
	}
	nv := r.cnt(0)
	pb := r.arr(nv, 12)
	m.Pos = make([]float32, nv*3)
	for i := range m.Pos {
		m.Pos[i] = math.Float32frombits(binary.LittleEndian.Uint32(pb[i*4:]))
	}
	nb, nn, nfill := r.condensed(4)
	if nn == nv {
		m.Nor = make([]float32, nv*3)
		for i := 0; i < nv; i++ {
			j := i
			if nfill {
				j = 0
			}
			v := int32(binary.LittleEndian.Uint32(nb[j*4:]))
			for k := 0; k < 3; k++ {
				x := (v >> (10 * k)) & 1023
				if x > 511 {
					x -= 1024
				}
				m.Nor[i*3+k] = -float32(x) / 511
			}
		}
	}
	if un == nv {
		m.UV = make([]float32, nv*2)
		for i := 0; i < nv; i++ {
			j := i
			if uf {
				j = 0
			}
			for k := 0; k < 2; k++ {
				x := float32(int16(binary.LittleEndian.Uint16(ub[j*4+k*2:])))
				m.UV[i*2+k] = q[k] + (x+32767)/65534*(q[k+2]-q[k])
			}
		}
	}
	// les repères de pièces sont des triangles sans texture : on ne les montre pas
	vis := m.Parts[:0]
	for _, p := range m.Parts {
		if p.Tex != "" || len(tex) == 0 {
			vis = append(vis, p)
		} else {
			p.Count = 0
			vis = append(vis, p)
		}
	}
	m.Parts = vis
	for _, i := range m.Idx {
		if int(i) >= nv {
			panic(errors.New("face hors du modèle"))
		}
	}
	return m, nil
}

func b64f(v []float32) string {
	b := make([]byte, len(v)*4)
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(x))
	}
	return base64.StdEncoding.EncodeToString(b)
}
func b64u(v []uint32) string {
	b := make([]byte, len(v)*4)
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[i*4:], x)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// readTexture convertit une texture PAA en PNG, en prenant une taille raisonnable.
func readTexture(b []byte, want int) (out []byte, err error) {
	defer func() {
		if e := recover(); e != nil {
			out, err = nil, fmt.Errorf("texture illisible : %v", e)
		}
	}()
	r := &rd{b: b}
	typ := r.u16()
	if typ != 0xff01 && typ != 0xff05 && typ != 0xff03 && typ != 0xff02 && typ != 0xff04 {
		return nil, fmt.Errorf("texture de type %x", typ)
	}
	for r.o+8 <= len(b) && string(b[r.o:r.o+4]) == "GGAT" {
		r.skip(8)
		r.skip(r.u32())
	}
	r.skip(3 * r.u16())
	for {
		w, h := r.u16(), r.u16()
		if w == 0 {
			return nil, errors.New("aucune image")
		}
		n := r.u8() | r.u8()<<8 | r.u8()<<16
		lzo := w&0x8000 != 0
		w &= 0x7fff
		if max(w, h) > want {
			r.skip(n)
			continue
		}
		bs := 16
		if typ == 0xff01 {
			bs = 8
		}
		sz := ((w + 3) / 4) * ((h + 3) / 4) * bs
		r.need(n)
		d := b[r.o : r.o+n]
		if lzo {
			if d, _, err = lzo1x(d, sz); err != nil {
				return nil, err
			}
		}
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		dxt(d, w, h, typ, img.Pix)
		var o bytes.Buffer
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&o, img)
		return o.Bytes(), err
	}
}

func dxt(d []byte, w, h, typ int, pix []byte) {
	o := 0
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += 4 {
			var al [16]byte
			for i := range al {
				al[i] = 255
			}
			if typ != 0xff01 {
				if typ >= 0xff04 {
					a0, a1 := int(d[o]), int(d[o+1])
					var t [8]int
					t[0], t[1] = a0, a1
					for i := 1; i < 7; i++ {
						if a0 > a1 {
							t[i+1] = ((7-i)*a0 + i*a1) / 7
						} else if i < 5 {
							t[i+1] = ((5-i)*a0 + i*a1) / 5
						}
					}
					if a0 <= a1 {
						t[6], t[7] = 0, 255
					}
					var bits uint64
					for i := 0; i < 6; i++ {
						bits |= uint64(d[o+2+i]) << (8 * i)
					}
					for i := range al {
						al[i] = byte(t[bits>>(3*i)&7])
					}
				} else {
					for i := range al {
						al[i] = (d[o+i/2] >> (4 * (i & 1)) & 15) * 17
					}
				}
				o += 8
			}
			c0, c1 := int(d[o])|int(d[o+1])<<8, int(d[o+2])|int(d[o+3])<<8
			bits := binary.LittleEndian.Uint32(d[o+4:])
			o += 8
			var c [4][4]int
			for i, v := range []int{c0, c1} {
				c[i] = [4]int{(v >> 11) * 255 / 31, (v >> 5 & 63) * 255 / 63, (v & 31) * 255 / 31, 255}
			}
			for k := 0; k < 3; k++ {
				if c0 > c1 || typ != 0xff01 {
					c[2][k], c[3][k] = (2*c[0][k]+c[1][k])/3, (c[0][k]+2*c[1][k])/3
				} else {
					c[2][k] = (c[0][k] + c[1][k]) / 2
				}
			}
			c[2][3], c[3][3] = 255, 255
			if c0 <= c1 && typ == 0xff01 {
				c[3][3] = 0
			}
			for i := 0; i < 16; i++ {
				px, py := x+i&3, y+i>>2
				if x+(i&3) >= w || y+(i>>2) >= h {
					continue
				}
				px, py = x+(i&3), y+(i>>2)
				q := c[bits>>(2*i)&3]
				p := (py*w + px) * 4
				pix[p], pix[p+1], pix[p+2] = byte(q[0]), byte(q[1]), byte(q[2])
				pix[p+3] = byte(min(q[3], int(al[i])))
			}
		}
	}
}
