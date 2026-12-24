package main

// Vérification « sur la carte » : ce que les fichiers déclarent, ce que le serveur
// dit avoir chargé, et ce qui est vraiment posé dans la sauvegarde de la carte.
//
// Format des sauvegardes (storage_N/data/*.bin), vérifié sur de vraies sauvegardes :
// en-tête, nom « STORAGE_… », nombre d'enregistrements, puis pour chacun :
// adresse du suivant, drapeaux, code du nom, [code de l'événement si drapeau 0x20], position.
// Les pièces montées et le contenu suivent, avec le même trio adresse, drapeaux, code.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"path"
	"regexp"
	"sort"
	"strings"
)

// nameCode est le code que DayZ enregistre à la place d'un nom.
func nameCode(n string) uint32 {
	var x uint32
	for _, c := range []byte(strings.ToLower(n)) {
		x = x*37 + uint32(c)
	}
	return x
}

type mapFile struct {
	Name    string `json:"name"`
	Size    int    `json:"size"`
	Version uint32 `json:"version"`
	Count   int    `json:"count"`
	Known   int    `json:"known"`
	Start   int    `json:"start"`
	Shift   int    `json:"shift"`
	Err     string `json:"err,omitempty"`
	Head    string `json:"head,omitempty"`
}

type World struct {
	Folder  string     `json:"folder"`
	Time    int64      `json:"time"`
	Objects int        `json:"objects"`
	Unknown int        `json:"unknown"`
	Files   []*mapFile `json:"files"`
	n       map[string]int
	pos     map[string][][2]int
	bases   []pt
}

type CheckItem struct {
	Name    string   `json:"name"`
	Nominal int      `json:"nominal"`
	N       int      `json:"n"`
	Event   string   `json:"event,omitempty"`
	State   string   `json:"state"` // present, absent, refuse, off
	Pos     [][2]int `json:"pos,omitempty"`
	Why     string   `json:"why,omitempty"`
}

type CheckLoad struct {
	File string `json:"file"`
	Kind string `json:"kind"`
	Want int    `json:"want"`
	Got  int    `json:"got"` // -1 : le journal ne le dit pas
}

type CheckGroup struct {
	Folder   string      `json:"folder"`
	Declared bool        `json:"declared"`
	Files    []string    `json:"files"` // présents mais non déclarés
	Loads    []CheckLoad `json:"loads"`
	Items    []CheckItem `json:"items"`
	Vehicles []CheckItem `json:"vehicles"`
	Want     int         `json:"want"`
	Present  int         `json:"present"`
	Absent   int         `json:"absent"`
	Refused  int         `json:"refused"`
	Off      int         `json:"off"`
	Full     int         `json:"full"`  // pas de place libre
	Stuck    int         `json:"stuck"` // réglage qui empêche de le poser
	Old      bool        `json:"old"`   // ancienne copie, déjà déclarée ailleurs
	Sev      string      `json:"sev"`
}

type Check struct {
	World  *World        `json:"world"`
	Err    string        `json:"err"`
	Groups []*CheckGroup `json:"groups"`
	Warn   []string      `json:"warn"`
	Log    bool          `json:"log"`
	room   *room
}

func u32(b []byte, o int) int { return int(binary.LittleEndian.Uint32(b[o:])) }

type rec struct{ at, next, flags int }

// walk suit la chaîne d'enregistrements ; elle doit finir pile à la fin du fichier.
func walk(b []byte, start int) ([]rec, bool) {
	if start+4 > len(b) {
		return nil, false
	}
	n, o := u32(b, start), start+4
	if n > len(b)/12 {
		return nil, false
	}
	out := make([]rec, 0, n)
	for k := 0; k < n; k++ {
		if o+24 > len(b) {
			return nil, false
		}
		nx := u32(b, o)
		if nx <= o+12 || nx > len(b) {
			return nil, false
		}
		out = append(out, rec{o, nx, u32(b, o+4)})
		o = nx
	}
	return out, len(b)-o <= 64
}

func (w *World) read(name string, b []byte, known map[uint32]string) *mapFile {
	f := &mapFile{Name: name, Size: len(b)}
	i := bytes.Index(b[:min(len(b), 96)], []byte("STORAGE_"))
	if i < 2 || len(b) < 24 {
		f.Err = "en-tête inconnu"
		f.Head = fmt.Sprintf("%x", b[:min(len(b), 512)])
		return f
	}
	f.Version = uint32(u32(b, 0))
	end := i + int(binary.LittleEndian.Uint16(b[i-2:]))
	var rs []rec
	ok := false
	for d := 0; d <= 32 && !ok; d++ {
		if rs, ok = walk(b, end+d); ok {
			f.Start = end + d
		}
	}
	if !ok {
		f.Err = "contenu illisible"
		f.Head = fmt.Sprintf("%x", b[:min(len(b), 2048)])
		return f
	}
	f.Count = len(rs)
	// le code du nom suit les drapeaux ; on essaie les places voisines si le format a bougé
	best, shift := -1, 8
	for _, sh := range []int{8, 12, 4, 16} {
		n := 0
		for _, r := range rs {
			if r.at+sh+4 <= r.next && known[uint32(u32(b, r.at+sh))] != "" {
				n++
			}
		}
		if n > best {
			best, shift = n, sh
		}
	}
	f.Known, f.Shift = best, shift
	if len(rs) > 20 && best*2 < len(rs) {
		f.Err = "noms illisibles"
		f.Head = fmt.Sprintf("%x", b[:min(len(b), 2048)])
		return f
	}
	w.Objects += len(rs)
	w.Unknown += len(rs) - best
	for _, r := range rs {
		at := r.at + shift
		nm := known[uint32(u32(b, at))]
		p := at + 4
		if r.flags&0x20 != 0 {
			p += 4
		}
		if nm != "" {
			w.n[nm]++
			if p+12 <= r.next {
				x := math.Float32frombits(uint32(u32(b, p)))
				z := math.Float32frombits(uint32(u32(b, p+8)))
				if x > 0 && z > 0 && x < 21000 && z < 21000 && len(w.pos[nm]) < 30 {
					w.pos[nm] = append(w.pos[nm], [2]int{int(x), int(z)})
				}
				if reBase.MatchString(nm) {
					w.bases = append(w.bases, pt{x, z})
				}
			}
		}
		for j := p + 12; j+shift+4 <= r.next; {
			nx := u32(b, j)
			if nx > j && nx <= r.next && u32(b, j+4) < 0x1000 {
				if in := known[uint32(u32(b, j+shift))]; in != "" {
					w.n[in]++
					j += shift + 4
					continue
				}
			}
			j++
		}
	}
	return f
}

var reStorage = regexp.MustCompile(`^storage_-?\d+$`)
var reWorld = regexp.MustCompile(`^(dynamic_\d+|vehicles|animals)\.bin$`)

func (s *Scanner) readWorld(known map[uint32]string) (*World, error) {
	ds, err := s.fs.List(s.m)
	if err != nil {
		return nil, err
	}
	w := &World{n: map[string]int{}, pos: map[string][][2]int{}}
	var files []Info
	for _, d := range ds {
		if !d.Dir || !reStorage.MatchString(d.Name) {
			continue
		}
		l, err := s.fs.List(s.m + "/" + d.Name + "/data")
		if err != nil {
			continue
		}
		var t int64
		for _, i := range l {
			if reWorld.MatchString(i.Name) {
				t = max(t, i.Mtime)
			}
		}
		if t > w.Time {
			w.Folder, w.Time, files = d.Name, t, l
		}
	}
	if w.Folder == "" {
		return nil, fmt.Errorf("Pas encore de sauvegarde de la carte dans « %s ». Démarre le serveur, attends quelques minutes, puis recommence.", path.Base(s.m))
	}
	for _, i := range files {
		if !reWorld.MatchString(i.Name) {
			continue
		}
		s.say("Lecture de la carte : " + i.Name)
		p := s.m + "/" + w.Folder + "/data/" + i.Name
		var f *mapFile
		// le serveur peut écrire pendant la lecture : on recommence, puis on prend sa copie précédente
		for _, q := range []string{p, p, strings.TrimSuffix(p, ".bin") + ".001"} {
			b, err := s.fs.Read(q, 200<<20)
			if err != nil || len(b) == 0 {
				if f == nil {
					f = &mapFile{Name: i.Name, Err: "lecture impossible"}
				}
				continue
			}
			if g := w.read(path.Base(q), b, known); g.Err == "" || f == nil {
				f = g
			}
			if f.Err == "" {
				break
			}
		}
		w.Files = append(w.Files, f)
	}
	return w, nil
}

func countNamed(f *File, tag string) int {
	seen := map[string]bool{}
	if len(f.Doc.Roots) == 0 {
		return 0
	}
	for k, n := range f.Doc.Roots[0].kids(tag) {
		x := strings.ToLower(n.Attrs["name"])
		if x == "" {
			x = fmt.Sprint(k)
		}
		seen[x] = true
	}
	return len(seen)
}

func (s *Scanner) check() *Check {
	c := &Check{Groups: []*CheckGroup{}, Warn: []string{}, Log: s.rep.Log != ""}
	by := map[string]*CheckGroup{}
	group := func(file string) *CheckGroup {
		d := "db"
		if i := strings.LastIndex(file, "/"); i > 0 {
			d = file[:i]
		}
		if by[d] == nil {
			by[d] = &CheckGroup{Folder: d, Declared: true, Loads: []CheckLoad{}, Items: []CheckItem{}, Vehicles: []CheckItem{}}
			c.Groups = append(c.Groups, by[d])
		}
		return by[d]
	}
	group("db/")
	for _, f := range s.rep.Folders {
		group(f + "/")
	}
	known := map[uint32]string{}
	if s.lib != nil {
		for k := range s.lib.c["cfgvehicles"] {
			known[nameCode(k)] = k
		}
		for k := range s.lib.c["cfgweapons"] {
			known[nameCode(k)] = k
		}
		for k := range s.lib.c["cfgmagazines"] {
			known[nameCode(k)] = k
		}
	}
	for k := range s.types {
		known[nameCode(k)] = k
	}
	for _, v := range s.rep.Vehicles {
		for _, m := range v.Models {
			known[nameCode(m)] = strings.ToLower(m)
		}
	}
	for _, k := range []string{"fence", "watchtower", "territoryflag"} {
		known[nameCode(k)] = k
	}
	w, err := s.readWorld(known)
	if err != nil {
		c.Err = err.Error()
	} else {
		bad := 0
		for _, f := range w.Files {
			if f.Err != "" {
				bad++
			}
		}
		if bad == len(w.Files) {
			c.Err = "Je n'arrive pas à lire la sauvegarde de ta carte : son format a sans doute changé. Envoie-moi un export, je l'adapterai."
		} else if bad > 0 {
			c.Warn = append(c.Warn, fmt.Sprintf("%d fichier(s) de la carte sur %d n'ont pas pu être lus : les nombres sont donc trop bas.", bad, len(w.Files)))
		}
	}
	if w == nil {
		w = &World{}
	}
	c.World = w
	s.seen = w.n
	s.shared.bases, s.av = w.bases, nil
	if s.rep.LogStale {
		c.Warn = append(c.Warn, "Des fichiers ont changé depuis le dernier démarrage. Redémarre le serveur, sinon les nouveaux réglages ne comptent pas.")
	} else if w.Time > 0 && s.logStart > 0 && w.Time < s.logStart {
		c.Warn = append(c.Warn, "Le serveur n'a pas encore sauvegardé la carte depuis son démarrage : ce que tu vois date d'avant. Attends quelques minutes et recommence.")
	}

	// 1. ce que le journal dit avoir chargé, fichier par fichier, dans l'ordre de lecture
	loads := func(kind, base, tag string, got []int) {
		fs := s.ceList(kind, base)
		for k, f := range fs {
			rel := strings.TrimPrefix(f.Path, s.m+"/")
			g := group(rel)
			if !strings.Contains(rel, "/") {
				g = group("db/")
			}
			l := CheckLoad{File: path.Base(rel), Kind: kind, Want: countNamed(f, tag), Got: -1}
			if len(got) == len(fs) && !s.rep.LogStale {
				l.Got = got[k]
			}
			g.Loads = append(g.Loads, l)
		}
	}
	loads("spawnabletypes", "cfgspawnabletypes.xml", "type", s.setups)
	ev := s.evLoads
	if n := len(s.ceList("events", "db/events.xml")); len(ev) > n { // le serveur répète parfois le total
		ev = ev[:n]
	}
	loads("events", "db/events.xml", "event", ev)

	// 2. les véhicules, événement par événement
	inEvent := map[string]bool{}
	for _, v := range s.rep.Vehicles {
		it := CheckItem{Name: v.Label, Nominal: v.Nominal, Event: v.Event}
		for _, m := range v.Models {
			k := strings.ToLower(m)
			inEvent[k] = true
			it.N += w.n[k]
			for _, p := range w.pos[k] {
				if len(it.Pos) < 12 {
					it.Pos = append(it.Pos, p)
				}
			}
		}
		switch {
		case it.N > 0:
			it.State = "present"
		case v.Verdict == "off":
			it.State = "off"
		case v.Verdict == "ko":
			it.State = "refuse"
		default:
			it.State = "absent"
		}
		g := group(v.File)
		g.Vehicles = append(g.Vehicles, it)
	}

	// 3. les objets
	for k, t := range s.types {
		if inEvent[k] {
			continue
		}
		it := CheckItem{Name: t.Name, Nominal: t.Nominal, N: w.n[k]}
		g := group(t.File)
		switch {
		case it.N > 0:
			it.State = "present"
		case s.unknown[k]:
			it.State = "refuse"
			if x := s.why[k]; x != nil {
				it.Why = x.Short
			}
		case t.Nominal <= 0 || t.crafted || t.deloot:
			it.State = "off"
		default:
			it.State = "absent"
		}
		if s.unknown[k] && it.N == 0 {
			g.Refused++
		} else if t.Nominal > 0 && it.State != "off" {
			g.Want++
			if it.N > 0 {
				g.Present++
			} else {
				g.Absent++
			}
		} else {
			g.Off++
		}
		g.Items = append(g.Items, it)
	}
	for d, fs := range s.undecl {
		g := group(d + "/")
		g.Files = fs
		if len(g.Items)+len(g.Vehicles)+len(g.Loads) == 0 {
			g.Declared = false
		}
	}
	for d := range s.undecl {
		if g := group(d + "/"); !g.Declared {
			g.Old = s.oldCopy(d)
		}
	}
	c.room = s.room()
	if c.Err == "" {
		s.mapIssues(c)
	}
	rank := map[string]int{"refuse": 4, "absent": 2, "cale": 0, "plein": 1, "present": 3, "off": 5}
	for _, g := range c.Groups {
		sort.Slice(g.Items, func(a, b int) bool {
			x, y := g.Items[a], g.Items[b]
			if rank[x.State] != rank[y.State] {
				return rank[x.State] < rank[y.State]
			}
			return strings.ToLower(x.Name) < strings.ToLower(y.Name)
		})
		g.Sev = "ok"
		noVeh := false
		for _, v := range g.Vehicles {
			noVeh = noVeh || v.State == "absent" || v.State == "refuse"
		}
		if g.Absent+g.Full+g.Stuck > 0 || noVeh || len(g.Files) > 0 || g.Refused > 5 && g.Refused*2 > len(g.Items) {
			g.Sev = "attention"
		}
		for _, l := range g.Loads {
			if l.Got == 0 && l.Want > 0 {
				g.Sev = "ko"
			}
		}
		if !g.Declared || g.Want > 0 && g.Present == 0 && c.Err == "" && !s.rep.LogStale {
			g.Sev = "ko"
		}
		if g.Old {
			g.Sev = "off"
		}
	}
	return c
}

// oldCopy : presque tout le contenu de ce dossier non déclaré l'est déjà ailleurs.
func (s *Scanner) oldCopy(d string) bool {
	if d == s.ownDir() {
		return false
	}
	for _, x := range s.list(s.m + "/" + d) { // un dossier où l'outil a écrit n'est jamais une vieille copie
		if n := strings.ToLower(x.Name); strings.HasPrefix(n, ownPrefix) || strings.HasPrefix(n, oldPrefix) {
			return false
		}
	}
	n, in := 0, 0
	for p, f := range s.files {
		if f == nil || path.Dir(p) != s.m+"/"+d {
			continue
		}
		d := f.Doc
		if o, _ := wrap(f.Data); o != nil {
			d = parseDoc(o)
		}
		for _, t := range d.all("type") {
			n++
			if s.types[strings.ToLower(t.Attrs["name"])] != nil {
				in++
			}
		}
	}
	return n > 0 && in*10 >= n*9
}
