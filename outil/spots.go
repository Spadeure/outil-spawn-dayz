package main

// Emplacements : une carte du terrain, et la recherche d'endroits plats, dégagés et libres.

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// rule dit ce qu'il faut autour d'un type de véhicule, en mètres et en degrés.
type rule struct {
	name             string
	radius           float32 // rayon où la pente est mesurée
	slope            float64
	free             float32 // distance libre jusqu'au premier arbre, mur ou bâtiment
	roadMin, roadMax float32
	water            bool
}

var rules = map[string]rule{
	"voiture": {"voiture", 4, 5, 5, 1, 20, false},
	"moto":    {"moto", 3, 6, 3, 1, 25, false},
	"camion":  {"camion", 6, 4, 8, 2, 28, false},
	"helico":  {"hélicoptère", 9, 3.5, 16, 8, 450, false},
	"bateau":  {"bateau", 3, 40, 6, -1, 0, true},
}

var reHeli = regexp.MustCompile(`(?i)heli|gyro|copter|mh6|uh1h|merlin`)
var rePlaceBoat = regexp.MustCompile(`(?i)boat|bateau|zodiac|lhd`)
var reTruck = regexp.MustCompile(`(?i)truck|camion|bus|vodnik|tractor|btr|bmp|tank`)
var reBike = regexp.MustCompile(`(?i)moto|bike|quad`)

func ruleOf(event string) string {
	switch {
	case reHeli.MatchString(event):
		return "helico"
	case rePlaceBoat.MatchString(event):
		return "bateau"
	case reTruck.MatchString(event):
		return "camion"
	case reBike.MatchString(event):
		return "moto"
	}
	return "voiture"
}

type pt struct{ x, z float32 }

func posOf(n *Node) (pt, bool) {
	x, e1 := strconv.ParseFloat(strings.TrimSpace(n.Attrs["x"]), 32)
	z, e2 := strconv.ParseFloat(strings.TrimSpace(n.Attrs["z"]), 32)
	return pt{float32(x), float32(z)}, e1 == nil && e2 == nil
}

func dist(a, b pt) float32 { return float32(math.Hypot(float64(a.x-b.x), float64(a.z-b.z))) }

func farFrom(p pt, l []pt, d float32) bool {
	for _, q := range l {
		if dist(p, q) < d {
			return false
		}
	}
	return true
}

type Spot struct {
	X     float32 `json:"x"`
	Z     float32 `json:"z"`
	Slope float64 `json:"slope"`
	Free  float32 `json:"free"`
	Alt   float32 `json:"alt"`
	OK    bool    `json:"ok"`
	Why   string  `json:"why"`
}

// judge regarde un point précis.
func (t *Terrain) judge(p pt, r rule) Spot {
	s := Spot{X: p.x, Z: p.z}
	if p.x < 250 || p.z < 250 || p.x > t.Size-250 || p.z > t.Size-250 {
		s.Why = "trop près du bord de la carte"
		return s
	}
	s.Alt = t.height(p.x, p.z)
	if r.water {
		if s.Alt > -.8 || s.Alt < -3 {
			s.Why = "il faut un peu d'eau, près du rivage"
			return s
		}
		shore := false
		for i := 0; i < 16 && !shore; i++ {
			a := float64(i) * math.Pi / 8
			for _, d := range []float64{15, 30, 45} {
				shore = shore || t.height(p.x+float32(d*math.Cos(a)), p.z+float32(d*math.Sin(a))) > .5
			}
		}
		if !shore {
			s.Why = "trop loin du rivage"
			return s
		}
	} else if s.Alt < 2 {
		s.Why = "dans l'eau ou sur la plage"
		return s
	}
	s.Slope = math.Round(t.slope(p.x, p.z, r.radius)*10) / 10
	if s.Slope > r.slope {
		s.Why = fmt.Sprintf("trop en pente (%.0f°)", s.Slope)
		return s
	}
	d, k := t.clear(p.x, p.z, max(r.free*2, 40))
	s.Free = float32(math.Round(float64(d)))
	if d < r.free {
		s.Why = "trop près d" + map[int]string{obTree: "'un arbre", obBush: "'un buisson", obRock: "'un rocher", obBuild: "'un bâtiment", obWall: "'un mur ou d'une clôture", obWater: "'un étang"}[k]
		if k == obOther || k < 0 {
			s.Why = "trop près d'un objet"
		}
		return s
	}
	if r.roadMin >= 0 {
		if rd := t.road(p.x, p.z, r.roadMax+1); rd < r.roadMin {
			s.Why = "sur la route"
			return s
		} else if rd > r.roadMax {
			s.Why = "trop loin d'une route"
			return s
		}
	}
	s.OK = true
	return s
}

// find cherche n emplacements bien répartis, loin de tous ceux qui servent déjà.
func (t *Terrain) find(r rule, n int, used, same, danger []pt, seed string, av *avoid) []Spot {
	h := fnv.New64a()
	h.Write([]byte(seed))
	rnd := rand.New(rand.NewSource(int64(h.Sum64())))
	// on réunit beaucoup de bons endroits, puis on prend à chaque fois le plus éloigné des autres
	var pool, out []Spot
	for i := 0; i < 1500000 && len(pool) < max(600, n*30); i++ {
		p := pt{250 + rnd.Float32()*(t.Size-500), 250 + rnd.Float32()*(t.Size-500)}
		if a := t.height(p.x, p.z); r.water && (a > -.8 || a < -3) || !r.water && a < 2 {
			continue
		}
		s := t.judge(p, r)
		if !s.OK || !r.water && !t.mainland(p.x, p.z) || !farFrom(p, used, 60) || !farFrom(p, danger, 250) || av.near(p) {
			continue
		}
		s.X, s.Z = float32(math.Round(float64(p.x)*10)/10), float32(math.Round(float64(p.z)*10)/10)
		pool = append(pool, s)
	}
	gap := make([]float32, len(pool))
	for i, s := range pool {
		gap[i] = 1e9
		for _, q := range same {
			gap[i] = min(gap[i], dist(pt{s.X, s.Z}, q))
		}
	}
	for len(out) < n {
		best := -1
		for i := range pool {
			if gap[i] >= 100 && (best < 0 || gap[i] > gap[best]) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		out = append(out, pool[best])
		for i, s := range pool {
			gap[i] = min(gap[i], dist(pt{s.X, s.Z}, pt{pool[best].X, pool[best].Z}))
		}
	}
	return out
}

// draw dessine la carte vue de dessus, le nord en haut.
func (t *Terrain) draw(px int) string {
	im := image.NewNRGBA(image.Rect(0, 0, px, px))
	m := t.Size / float32(px)
	trees, build, water := make([]uint16, px*px), make([]bool, px*px), make([]bool, px*px)
	at := func(o Ob) int {
		x, y := int(o.X/m), px-1-int(o.Z/m)
		if x < 0 || y < 0 || x >= px || y >= px {
			return -1
		}
		return y*px + x
	}
	for _, o := range t.Obs {
		if i := at(o); i >= 0 {
			switch o.K {
			case obTree:
				trees[i]++
			case obBuild:
				build[i] = true
			case obWater:
				water[i] = true
			}
		}
	}
	mix := func(a, b [3]float32, q float32) [3]float32 {
		return [3]float32{a[0] + (b[0]-a[0])*q, a[1] + (b[1]-a[1])*q, a[2] + (b[2]-a[2])*q}
	}
	for y := 0; y < px; y++ {
		for x := 0; x < px; x++ {
			wx, wz := (float32(x)+.5)*m, (float32(px-1-y)+.5)*m
			h := t.height(wx, wz)
			var c [3]float32
			if h < 0 {
				c = mix([3]float32{70, 112, 150}, [3]float32{28, 48, 84}, min(-h/40, 1))
			} else {
				c = mix([3]float32{126, 139, 92}, [3]float32{168, 160, 128}, min(h/600, 1))
				i := y*px + x
				c = mix(c, [3]float32{46, 78, 48}, min(float32(trees[i])/(m*m*.018+.5), 1)*.85)
				sh := (t.height(wx-m, wz) - t.height(wx+m, wz) + t.height(wx, wz+m) - t.height(wx, wz-m)) / (2 * m)
				q := min(max(1-sh*1.1, .55), 1.45)
				c = [3]float32{c[0] * q, c[1] * q, c[2] * q}
				if water[i] {
					c = [3]float32{70, 112, 150}
				}
				if build[i] {
					c = [3]float32{214, 200, 190}
				}
			}
			im.SetNRGBA(x, y, color.NRGBA{uint8(min(c[0], 255)), uint8(min(c[1], 255)), uint8(min(c[2], 255)), 255})
		}
	}
	for _, o := range t.Road {
		if i := at(o); i >= 0 {
			c := color.NRGBA{176, 150, 112, 255}
			if o.R > 3 {
				c = color.NRGBA{236, 224, 196, 255}
			}
			im.SetNRGBA(i%px, i/px, c)
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, im, &jpeg.Options{Quality: 88})
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

const terrainMagic = "LKTERR03"

func (t *Terrain) save(p string) {
	os.MkdirAll(filepath.Dir(p), 0o700)
	f, err := os.Create(p + ".tmp")
	if err != nil {
		return
	}
	w := bufio.NewWriterSize(f, 1<<20)
	w.WriteString(terrainMagic)
	var b [16]byte
	u := func(v uint32) { binary.LittleEndian.PutUint32(b[:4], v); w.Write(b[:4]) }
	u(math.Float32bits(t.Size))
	u(uint32(t.N))
	u(uint32(t.Kinds))
	u(uint32(t.Known))
	for _, h := range t.H {
		u(math.Float32bits(h))
	}
	for _, l := range [][]Ob{t.Obs, t.Road} {
		u(uint32(len(l)))
		for _, o := range l {
			binary.LittleEndian.PutUint32(b[0:], math.Float32bits(o.X))
			binary.LittleEndian.PutUint32(b[4:], math.Float32bits(o.Z))
			binary.LittleEndian.PutUint16(b[8:], o.W)
			binary.LittleEndian.PutUint16(b[10:], o.L)
			binary.LittleEndian.PutUint16(b[12:], o.A)
			b[14], b[15] = o.R, o.K
			w.Write(b[:])
		}
	}
	err = w.Flush()
	if e := f.Close(); err != nil || e != nil {
		os.Remove(p + ".tmp")
		return
	}
	os.Remove(p)
	os.Rename(p+".tmp", p)
}

func loadTerrain(p string) (t *Terrain) {
	defer func() {
		if recover() != nil {
			t = nil
		}
	}()
	b, err := os.ReadFile(p)
	if err != nil || len(b) < 20 || string(b[:8]) != terrainMagic {
		return nil
	}
	o := 8
	u := func() uint32 { o += 4; return binary.LittleEndian.Uint32(b[o-4:]) }
	t = &Terrain{Size: math.Float32frombits(u()), N: int(u()), Kinds: int(u()), Known: int(u())}
	t.H = make([]float32, t.N*t.N)
	for i := range t.H {
		t.H[i] = math.Float32frombits(u())
	}
	rd := func() []Ob {
		l := make([]Ob, u())
		for i := range l {
			l[i] = Ob{X: math.Float32frombits(binary.LittleEndian.Uint32(b[o:])), Z: math.Float32frombits(binary.LittleEndian.Uint32(b[o+4:])),
				W: binary.LittleEndian.Uint16(b[o+8:]), L: binary.LittleEndian.Uint16(b[o+10:]), A: binary.LittleEndian.Uint16(b[o+12:]), R: b[o+14], K: b[o+15]}
			o += 16
		}
		return l
	}
	t.Side = int(t.Size)/cellM + 1
	t.Obs, t.Start = index(t.Side, rd())
	t.Road, t.RS = index(t.Side, rd())
	if o != len(b) {
		return nil
	}
	return t
}

// terrain charge la carte de la mission : depuis le PC si elle a déjà été lue, sinon depuis le serveur.
func (s *Scanner) terrain() (*Terrain, error) {
	name := strings.ToLower(s.m[strings.LastIndex(s.m, ".")+1:])
	if s.shared.terr != nil && s.shared.terrName == name {
		return s.shared.terr, nil
	}
	type cand struct {
		p string
		i Info
	}
	var cs []cand
	look := func(d string) {
		for _, i := range s.list(d) {
			n := strings.ToLower(i.Name)
			if !i.Dir && strings.HasSuffix(n, ".pbo") && strings.Contains(n, name) && !strings.Contains(n, "_nav") && !strings.Contains(n, "_ce") && !strings.Contains(n, "_data") {
				cs = append(cs, cand{d + "/" + i.Name, i})
			}
		}
	}
	for _, i := range s.list("/") {
		if i.Dir && strings.EqualFold(i.Name, "addons") {
			look("/" + i.Name)
		} else if i.Dir && strings.HasPrefix(i.Name, "@") {
			for _, j := range s.list("/" + i.Name) {
				if j.Dir && strings.EqualFold(j.Name, "addons") {
					look("/" + i.Name + "/" + j.Name)
				}
			}
		}
	}
	sort.SliceStable(cs, func(a, b int) bool { return cs[a].i.Size > cs[b].i.Size })
	last := errors.New("Je ne trouve pas le terrain de cette carte sur ton serveur.")
	for _, c := range cs {
		cache := filepath.Join(s.shared.dir, "cache", fmt.Sprintf("terrain_%s_%d_%d.bin", reBad.ReplaceAllString(name, "_"), c.i.Size, c.i.Mtime))
		s.say("Ouverture de la carte")
		t := loadTerrain(cache)
		if t == nil {
			var err error
			if t, err = s.fetchTerrain(c.p, c.i.Size); err != nil {
				if err != errNoWorld {
					last = err
				}
				continue
			}
			old, _ := filepath.Glob(filepath.Join(s.shared.dir, "cache", "terrain_"+reBad.ReplaceAllString(name, "_")+"_*.bin"))
			for _, o := range old {
				os.Remove(o)
			}
			t.save(cache)
		}
		s.shared.terr, s.shared.terrName, s.shared.terrImg = t, name, ""
		return t, nil
	}
	return nil, last
}

var errNoWorld = errors.New("pas de terrain")

func (s *Scanner) fetchTerrain(p string, size int64) (*Terrain, error) {
	f, err := s.fs.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := readPBO(f, size)
	if err != nil {
		return nil, err
	}
	for i := range b.Entries {
		e := &b.Entries[i]
		if strings.HasSuffix(strings.ToLower(e.Name), ".wrp") && !e.Pack {
			mb := e.Size >> 20
			s.say(fmt.Sprintf("Lecture du terrain (%d Mo, une seule fois)", mb))
			return readTerrain(io.NewSectionReader(f, e.Off, e.Size), e.Size, func(q int) {
				s.say(fmt.Sprintf("Lecture du terrain : %d %% (une seule fois)", q))
			}, func(names []string) map[string]Box { return s.boxes(names, p[:strings.LastIndex(p, "/")]) })
		}
	}
	return nil, errNoWorld
}

// spawnPoints lit cfgeventspawns.xml : tous les points, ceux de l'événement, et les zones contaminées.
func (s *Scanner) spawnPoints(d *Doc, event string) (used, same, danger []pt) {
	for _, e := range d.all("event") {
		n := e.Attrs["name"]
		for _, k := range e.kids("pos") {
			if p, ok := posOf(k); ok {
				used = append(used, p)
				if n == event {
					same = append(same, p)
				}
				if strings.Contains(n, "Contaminated") {
					danger = append(danger, p)
				}
			}
		}
	}
	return
}

func (s *Scanner) spotsFor(event string, n int) ([]Spot, error) {
	f := s.load(s.m + "/cfgeventspawns.xml")
	if f == nil || !f.Doc.ok() {
		return nil, errors.New("cfgeventspawns.xml est illisible.")
	}
	t, err := s.terrain()
	if err != nil {
		return nil, err
	}
	used, same, danger := s.spawnPoints(f.Doc, event)
	s.say("Recherche d'endroits plats et dégagés")
	l := t.find(rules[ruleOf(event)], n, used, same, danger, event+strconv.Itoa(len(same)), s.added())
	if len(l) == 0 {
		return nil, errors.New("Je n'ai trouvé aucun endroit qui convienne.")
	}
	return l, nil
}

func posLines(l []pt) string {
	o := ""
	for _, p := range l {
		a := int(p.x*7+p.z*13) % 360
		o += fmt.Sprintf("\n        <pos x=\"%.1f\" z=\"%.1f\" a=\"%d\"/>", p.x, p.z, a)
	}
	return strings.TrimPrefix(o, "\n    ") + "\n    "
}

// addSpots ajoute des emplacements à un événement ; drop en retire.
func addSpots(event string, add []pt, drop func(pt) bool) func([]byte) ([]byte, error) {
	return onDoc(func(d *Doc) ([]edit, error) {
		var ed []edit
		found := false
		for _, e := range d.all("event") {
			if e.Attrs["name"] != event {
				continue
			}
			if drop != nil {
				for _, k := range e.kids("pos") {
					if p, ok := posOf(k); ok && drop(p) {
						ed = append(ed, d.wholeLine(k))
					}
				}
			}
			if !found && len(add) > 0 {
				ed = append(ed, d.appendTo(e, posLines(add)))
			}
			found = true
		}
		if !found && len(add) > 0 {
			ed = append(ed, d.appendTo(d.Roots[0], "    <event name=\""+esc(event)+"\">\n    "+posLines(add)+"</event>\n"))
		}
		return ed, nil
	})
}

type Place struct {
	Event string       `json:"event"`
	Label string       `json:"label"`
	Kind  string       `json:"kind"`
	Want  int          `json:"want"`
	N     int          `json:"n"`
	Pos   [][2]float32 `json:"pos"`
	Found [][2]int     `json:"found"`
}

func (s *Scanner) places(c *Check) []Place {
	by := map[string][][2]float32{}
	if f := s.load(s.m + "/cfgeventspawns.xml"); f != nil {
		for _, e := range f.Doc.all("event") {
			for _, k := range e.kids("pos") {
				if p, ok := posOf(k); ok {
					by[e.Attrs["name"]] = append(by[e.Attrs["name"]], [2]float32{p.x, p.z})
				}
			}
		}
	}
	o := []Place{}
	for _, v := range s.rep.Vehicles {
		p := Place{Event: v.Event, Label: v.Label, Kind: ruleOf(v.Event), Want: v.Nominal, Pos: by[v.Event], Found: [][2]int{}}
		if p.Pos == nil {
			p.Pos = [][2]float32{}
		}
		if c != nil && c.World != nil {
			for _, m := range v.Models {
				p.N += c.World.n[strings.ToLower(m)]
				p.Found = append(p.Found, c.World.pos[strings.ToLower(m)]...)
			}
		}
		o = append(o, p)
	}
	return o
}
