package main

// Ce qui gêne un véhicule : la vraie taille des modèles de la carte, et ce qui a été ajouté
// par l'administrateur (bâtiments, marchands) ou par les joueurs (bases).

import (
	"encoding/binary"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// readBox lit la taille d'un modèle dans son en-tête. DayZ centre chaque modèle : la boîte est symétrique.
func readBox(h []byte) (b Box, ok bool) {
	if len(h) < 12 || string(h[:4]) != "ODOL" {
		return
	}
	v, n := binary.LittleEndian.Uint32(h[4:]), int(binary.LittleEndian.Uint32(h[8:]))
	if v < 52 || v > 56 || n > 60 || len(h) < 12+4*n+72 {
		return
	}
	for i := range b {
		o := 12 + 4*n + 48 + 4*i
		lo, hi := math.Float32frombits(binary.LittleEndian.Uint32(h[o:])), math.Float32frombits(binary.LittleEndian.Uint32(h[o+12:]))
		b[i] = max(-lo, hi)
		if !(b[i] >= 0 && b[i] < 500) {
			return Box{}, false
		}
	}
	return b, b[0] > 0 || b[2] > 0
}

var reNoShape = regexp.MustCompile(`^(worlds_|sounds_|anims_|ai|ui|server_data|modules|scripts|languagecore)`)

// boxes cherche la taille des modèles dans les archives du jeu et du mod de la carte.
func (s *Scanner) boxes(names []string, mapDir string) map[string]Box {
	want := map[string]bool{}
	for _, n := range names {
		if n != "" {
			want[n] = true
		}
	}
	type src struct {
		p string
		i Info
	}
	var l []src
	dirs := []string{mapDir}
	for _, i := range s.list("/") {
		if i.Dir && strings.EqualFold(i.Name, "addons") && "/"+i.Name != mapDir {
			dirs = append(dirs, "/"+i.Name)
		}
	}
	for _, d := range dirs {
		for _, i := range s.list(d) {
			if n := strings.ToLower(i.Name); !i.Dir && strings.HasSuffix(n, ".pbo") && !reNoShape.MatchString(n) {
				l = append(l, src{d + "/" + i.Name, i})
			}
		}
	}
	s.say("Lecture de la taille des bâtiments et des rochers (une seule fois)")
	out := map[string]Box{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan bool, 4)
	for _, c := range l {
		wg.Add(1)
		sem <- true
		go func(c src) {
			defer func() { <-sem; wg.Done() }()
			f, err := s.fs.Open(c.p)
			if err != nil {
				return
			}
			defer f.Close()
			p := &PBO{}
			if p.toc(f, c.i.Size) != nil {
				return
			}
			var in sync.WaitGroup
			q := make(chan bool, 8)
			for i := range p.Entries {
				e := &p.Entries[i]
				if !want[e.Name] || e.Pack || e.Size < 100 {
					continue
				}
				in.Add(1)
				q <- true
				go func() {
					defer func() { <-q; in.Done() }()
					h := make([]byte, min(e.Size, 512))
					if n, _ := f.ReadAt(h, e.Off); n < len(h) {
						return
					}
					if b, ok := readBox(h); ok {
						mu.Lock()
						out[e.Name] = b
						mu.Unlock()
					}
				}()
			}
			in.Wait()
		}(c)
	}
	wg.Wait()
	return out
}

// avoid : points à ne pas approcher, rangés par cases de 100 m.
type avoid struct{ m map[[2]int][]pt3 }
type pt3 struct{ x, z, r float32 }

func (a *avoid) add(x, z, r float32) {
	if x > 1 && z > 1 && x < 30000 && z < 30000 {
		k := [2]int{int(x) / 100, int(z) / 100}
		if l := a.m[k]; len(l) < 400 {
			a.m[k] = append(l, pt3{x, z, r})
		}
	}
}

// near : r vaut 200 m au plus, on regarde donc deux cases autour.
func (a *avoid) near(p pt) bool {
	if a == nil {
		return false
	}
	i, j := int(p.x)/100, int(p.z)/100
	for u := i - 2; u <= i+2; u++ {
		for v := j - 2; v <= j+2; v++ {
			for _, q := range a.m[[2]int{u, v}] {
				if dist(p, pt{q.x, q.z}) < q.r {
					return true
				}
			}
		}
	}
	return false
}

var reTriple = regexp.MustCompile(`(-?\d+(?:\.\d+)?)\s*[ ,]\s*(-?\d+(?:\.\d+)?)\s*[ ,]\s*(-?\d+(?:\.\d+)?)`)
var reBase = regexp.MustCompile(`^(fence|watchtower|territoryflag|expansion.*(wall|floor|roof|ramp|stair|foundation|gate|flag|hesco|barrier).*)$`)
var reNoCustom = regexp.MustCompile(`(?i)^(storage_-?\d+|db|env|.*_ce|.*backup.*)$`)
var reTrade = regexp.MustCompile(`(?i)safezone|trader`)

// added réunit ce que la carte d'origine ne contient pas : objets posés par l'admin, marchands, bases.
func (s *Scanner) added() *avoid {
	if s.av != nil {
		return s.av
	}
	a := &avoid{m: map[[2]int][]pt3{}}
	left := 400
	var look func(string, int)
	look = func(d string, deep int) {
		for _, i := range s.list(d) {
			p, n := d+"/"+i.Name, strings.ToLower(i.Name)
			if i.Dir {
				if deep < 4 && !reNoCustom.MatchString(n) {
					look(p, deep+1)
				}
				continue
			}
			if !strings.HasSuffix(n, ".map") && !strings.HasSuffix(n, ".json") && !strings.HasSuffix(n, ".c") || i.Size > 6<<20 || left <= 0 {
				continue
			}
			left--
			b, err := s.fs.Read(p, 6<<20)
			if err != nil {
				continue
			}
			s.say("Lecture des objets ajoutés : " + i.Name)
			r := float32(40)
			if reTrade.MatchString(p) {
				r = 200
			}
			for _, m := range reTriple.FindAllSubmatch(b, -1) {
				x, _ := strconv.ParseFloat(string(m[1]), 32)
				z, _ := strconv.ParseFloat(string(m[3]), 32)
				if x > 360 || z > 360 { // sinon c'est une orientation
					a.add(float32(x), float32(z), r)
				}
			}
		}
	}
	look(s.m, 0)
	for _, p := range s.shared.bases {
		a.add(p.x, p.z, 150)
	}
	s.av = a
	return a
}
