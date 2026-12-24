package main

// Ce que les mods contiennent vraiment : objets, armes, véhicules, et ce qui s'emboîte.

import (
	"bytes"
	"compress/gzip"
	"encoding/gob"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Mod struct {
	ID, Name, Dir, Slug string
	PBOs                []*PBO
	XML                 []string // chemins des fichiers XML fournis par l'auteur
}

type cls struct {
	*Class
	mod  *Mod // nil : DayZ d'origine
	more []*Class
}

type fileRef struct {
	p *PBO
	e *Entry
}

type Lib struct {
	Mods   []*Mod
	c      map[string]map[string]*cls
	files  map[string]fileRef
	pref   map[string]bool
	slots  map[string][]string // emplacement -> objets qui s'y montent
	proxy  map[string][]string // modèle repère -> emplacements
	author map[string]string   // objet -> bloc <type> de l'auteur
	Bad    []string
	Read   int     // archives lues sur le réseau, les autres viennent du PC
	Secs   float64 // durée de cette lecture
	// résultats gardés : ces questions reviennent des milliers de fois
	mKind  map[string]string
	mAside map[string]string
	mPub   map[*Mod][]string
	mEquip map[string]bool
}

var reVehPart = regexp.MustCompile(`(driver|cargo\d?)doors|(hood|trunk)$`)
var reWear = regexp.MustCompile(`(^| )(vest|headgear|body|legs|feet|gloves|mask|eyewear|hips|armband)( |$)`)

var reSkipVan = regexp.MustCompile(`^(worlds_|sounds_|structures_|plants|rocks|surfaces|water|anims_|ai|ui|server_data|modules|animals)`)
var reModArg = regexp.MustCompile(`-(?:mod|serverMod)=(\S+)`)
var reModName = regexp.MustCompile(`(?i)name\s*=\s*"([^"]+)"`)

func slugOf(n string) string {
	r := strings.NewReplacer("é", "e", "è", "e", "ê", "e", "à", "a", "ç", "c", "'", "", "’", "")
	s := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(r.Replace(n)), "_"), "_")
	if len(s) > 28 {
		s = strings.Trim(s[:28], "_")
	}
	if s == "" {
		s = "mod"
	}
	return s
}

func (s *Scanner) activeMods() []string {
	var out []string
	for _, l := range s.logRaw {
		for _, m := range reModArg.FindAllStringSubmatch(l, -1) {
			for _, x := range strings.Split(m[1], ";") {
				if x = strings.Trim(x, `/"' `); x != "" && !contains(out, x) {
					if ok, near, _ := s.find("/", x); ok {
						out = append(out, x)
					} else if near != "" {
						out = append(out, near)
					}
				}
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	for _, i := range s.list("/") {
		if i.Dir && strings.HasPrefix(i.Name, "@") {
			out = append(out, i.Name)
		}
	}
	return out
}

// loadLib lit les en-têtes et configurations des mods ; ce qui n'a pas changé vient du cache du PC.
func (s *Scanner) loadLib(cacheFile string) error {
	old := map[string]*PBO{}
	if b, err := os.ReadFile(cacheFile); err == nil {
		if z, err := gzip.NewReader(bytes.NewReader(b)); err == nil {
			gob.NewDecoder(z).Decode(&old)
		}
	}
	l := &Lib{c: map[string]map[string]*cls{}, files: map[string]fileRef{}, pref: map[string]bool{}, slots: map[string][]string{}, proxy: map[string][]string{}, author: map[string]string{},
		mKind: map[string]string{}, mAside: map[string]string{}, mEquip: map[string]bool{}}
	for k := range sections {
		l.c[k] = map[string]*cls{}
	}
	type job struct {
		path string
		inf  Info
		mod  *Mod
		res  *PBO
	}
	var jobs []*job
	addDir := func(dir string, m *Mod) {
		for _, i := range s.list(dir) {
			if !i.Dir && strings.HasSuffix(strings.ToLower(i.Name), ".pbo") && (m != nil || !reSkipVan.MatchString(strings.ToLower(i.Name))) {
				jobs = append(jobs, &job{path: dir + "/" + i.Name, inf: i, mod: m})
			}
		}
	}
	for _, i := range s.list("/") {
		if i.Dir && strings.EqualFold(i.Name, "addons") {
			addDir("/"+i.Name, nil)
		}
	}
	if len(jobs) == 0 {
		l.Bad = append(l.Bad, "Dossier addons de DayZ introuvable : les pièces d'origine ne seront pas proposées.")
	}
	used := map[string]bool{}
	for _, d := range s.activeMods() {
		m := &Mod{ID: strings.TrimPrefix(d, "@"), Dir: "/" + d, Name: strings.TrimPrefix(d, "@")}
		for _, i := range s.list(m.Dir) {
			n := strings.ToLower(i.Name)
			if !i.Dir && (n == "meta.cpp" || n == "mod.cpp") {
				if b, err := s.fs.Read(m.Dir+"/"+i.Name, 64<<10); err == nil {
					if x := reModName.FindSubmatch(b); x != nil && !strings.HasPrefix(string(x[1]), "#") && !strings.HasPrefix(string(x[1]), "$") && (n == "meta.cpp" || m.Name == m.ID) {
						m.Name = strings.TrimSpace(string(x[1]))
					}
				}
			}
			if i.Dir && n == "addons" {
				addDir(m.Dir+"/"+i.Name, m)
			}
		}
		m.Slug = slugOf(m.Name)
		for used[m.Slug] {
			m.Slug += "_2"
		}
		used[m.Slug] = true
		s.modXML(m, m.Dir, 0)
		l.Mods = append(l.Mods, m)
	}
	tLoad := time.Now()
	var wg sync.WaitGroup
	var mu sync.Mutex
	sem := make(chan struct{}, 6)
	done := 0
	for _, j := range jobs {
		if o := old[j.path]; o != nil && o.Size == j.inf.Size && o.Mtime == j.inf.Mtime {
			j.res = o
			done++
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(j *job) {
			defer func() { <-sem; wg.Done() }()
			var p *PBO
			f, err := s.fs.Open(j.path)
			if err == nil {
				p, err = readPBO(f, j.inf.Size)
				f.Close()
			}
			if p == nil {
				p = &PBO{}
			}
			if err != nil {
				p.Err = err.Error()
			}
			p.Path, p.Size, p.Mtime = j.path, j.inf.Size, j.inf.Mtime
			j.res = p
			mu.Lock()
			done++
			s.say(fmt.Sprintf("Lecture des mods : %d sur %d", done, len(jobs)))
			mu.Unlock()
		}(j)
	}
	wg.Wait()
	l.Read, l.Secs = 0, time.Since(tLoad).Seconds()
	s.say("Comparaison avec ton serveur")
	neu := map[string]*PBO{}
	for _, j := range jobs {
		neu[j.path] = j.res
		if old[j.path] != j.res {
			l.Read++
		}
		if j.res.Err != "" {
			l.Bad = append(l.Bad, path.Base(j.path)+" : "+j.res.Err)
		}
		l.add(j.res, j.mod)
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if gob.NewEncoder(z).Encode(neu) == nil && z.Close() == nil {
		os.MkdirAll(filepath.Dir(cacheFile), 0o700)
		os.WriteFile(cacheFile, buf.Bytes(), 0o600)
	}
	l.index()
	s.lib = l
	s.readAuthor()
	s.explain()
	return nil
}

func (s *Scanner) modXML(m *Mod, dir string, depth int) {
	for _, i := range s.list(dir) {
		p := dir + "/" + i.Name
		n := strings.ToLower(i.Name)
		if i.Dir && depth < 4 && n != "addons" && n != "keys" && n != "key" {
			s.modXML(m, p, depth+1)
		} else if !i.Dir && i.Size < maxXML && (strings.HasSuffix(n, ".xml") || strings.Contains(n, "types") && strings.HasSuffix(n, ".txt")) {
			m.XML = append(m.XML, p)
		}
	}
}

func (l *Lib) add(p *PBO, m *Mod) {
	if m != nil {
		m.PBOs = append(m.PBOs, p)
	}
	if p.Prefix != "" {
		l.pref[p.Prefix] = true
	}
	for i := range p.Entries {
		n := p.Entries[i].Name
		if strings.HasSuffix(n, ".p3d") || strings.HasSuffix(n, ".paa") {
			l.files[n] = fileRef{p, &p.Entries[i]}
		}
	}
	for _, c := range p.Classes {
		k := strings.ToLower(c.Name)
		if o := l.c[c.Sec][k]; o != nil {
			o.more = append(o.more, c)
		} else if c.Parent != "" || len(c.V) > 0 {
			l.c[c.Sec][k] = &cls{Class: c, mod: m}
		}
	}
}

// val cherche une valeur en remontant l'héritage.
func (l *Lib) val(sec, name, key string) []string {
	var add []string
	for d := 0; d < 40; d++ {
		c := l.c[sec][strings.ToLower(name)]
		if c == nil {
			return add
		}
		var own []string
		has := false
		for _, x := range append([]*Class{c.Class}, c.more...) {
			if v, ok := x.V[key]; ok {
				own, has = v, true
			}
			if v, ok := x.Add[key]; ok {
				add = append(append([]string{}, v...), add...)
			}
		}
		if has {
			return append(append([]string{}, own...), add...)
		}
		name = c.Parent
		if name == "" {
			for _, x := range c.more {
				if x.Parent != "" {
					name = x.Parent
				}
			}
		}
	}
	return add
}
func (l *Lib) one(sec, name, key string) string {
	if v := l.val(sec, name, key); len(v) > 0 {
		return v[0]
	}
	return ""
}

// chain renvoie la lignée d'une classe, en minuscules, elle comprise.
func (l *Lib) chain(sec, name string) []string {
	var o []string
	for d := 0; d < 40 && name != ""; d++ {
		k := strings.ToLower(name)
		o = append(o, k)
		c := l.c[sec][k]
		if c == nil {
			break
		}
		name = c.Parent
	}
	return o
}

func (l *Lib) sec(name string) string {
	k := strings.ToLower(name)
	for _, s := range []string{"cfgweapons", "cfgmagazines", "cfgvehicles"} {
		if l.c[s][k] != nil {
			return s
		}
	}
	return ""
}
func (l *Lib) proper(name string) string {
	if c := l.c[l.sec(name)][strings.ToLower(name)]; c != nil {
		return c.Name
	}
	return name
}

func modelPath(m string) string {
	m = strings.ToLower(strings.Trim(strings.ReplaceAll(m, "/", "\\"), "\\ "))
	return strings.TrimSuffix(m, ".p3d")
}

func (l *Lib) index() {
	for k, c := range l.c["cfgvehicles"] {
		if l.one("cfgvehicles", k, "scope") != "2" {
			continue
		}
		for _, sl := range l.val("cfgvehicles", k, "inventoryslot") {
			sl = strings.ToLower(sl)
			l.slots[sl] = append(l.slots[sl], c.Name)
		}
	}
	for _, v := range l.slots {
		sort.Slice(v, func(a, b int) bool { return strings.ToLower(v[a]) < strings.ToLower(v[b]) })
	}
	for k := range l.c["cfgnonaivehicles"] {
		m := modelPath(l.one("cfgnonaivehicles", k, "model"))
		for _, sl := range l.val("cfgnonaivehicles", k, "inventoryslot") {
			if m != "" {
				l.proxy[m] = append(l.proxy[m], strings.ToLower(sl))
			}
		}
	}
}

var excluded = map[string]bool{"house": true, "housenodestruct": true, "housedestructible": true, "static": true, "building": true, "buildingsuper": true, "zombiebase": true, "zombiemalebase": true, "zombiefemalebase": true,
	"dz_lightai": true, "survivorbase": true, "survivormale_base": true, "survivorfemale_base": true, "man": true, "animalbase": true, "scriptedentity": true, "effect": true, "effectarea": true, "treehard": true, "treesoft": true, "nonstrategic": true, "strategic": true, "thing": true, "logic": true, "lightai": true, "allvehicles_static": true, "scriptedlight": true, "camera": true, "wreck_base": true, "crashbase": true}

// kind dit de quel genre d'objet il s'agit ; "" si ce n'est pas un objet à trouver.
func (l *Lib) kind(name string) string {
	k := strings.ToLower(name)
	v, ok := l.mKind[k]
	if !ok {
		v = l.findKind(name)
		l.mKind[k] = v
	}
	return v
}

func (l *Lib) findKind(name string) string {
	sec := l.sec(name)
	ch := l.chain(sec, name)
	has := func(xs ...string) bool {
		for _, c := range ch {
			for _, x := range xs {
				if c == x {
					return true
				}
			}
		}
		return false
	}
	switch sec {
	case "cfgweapons":
		if has("defaultweapon") && len(ch) <= 2 {
			return ""
		}
		return "arme"
	case "cfgmagazines":
		if has("ammunition_base") || strings.HasPrefix(ch[0], "ammo_") {
			return "munition"
		}
		return "chargeur"
	case "cfgvehicles":
	default:
		return ""
	}
	for _, c := range ch {
		if strings.Contains(c, "helicopter") && strings.HasSuffix(c, "script") {
			return "helico"
		}
		if c == "boatscript" || strings.HasPrefix(c, "expansionboat") {
			return "bateau"
		}
	}
	if has("carscript", "motorbikescript", "car", "truck_01_base", "bikescript", "expansionvehiclebase", "expansionvehiclescript") {
		if reAir.MatchString(ch[0]) {
			return "helico"
		}
		if reBoat.MatchString(ch[0]) || strings.Contains(ch[0], "jet_ski") {
			return "bateau"
		}
		return "vehicule"
	}
	// tout vrai objet descend d'Inventory_Base ; sinon c'est un décor, un animal, un infecté...
	if !has("inventory_base") {
		if l.c[sec][ch[len(ch)-1]] != nil || ch[len(ch)-1] == "all" {
			return ""
		}
		for _, c := range ch {
			if excluded[c] || strings.HasPrefix(c, "land_") || strings.HasPrefix(c, "staticobj_") {
				return ""
			}
		}
	}
	sl := strings.ToLower(strings.Join(l.val(sec, name, "inventoryslot"), " "))
	switch {
	case has("cardoor", "carwheel", "bikewheel"), strings.Contains(sl, "wheel"), strings.Contains(sl, "_doors_"), strings.Contains(sl, "door_"), reVehPart.MatchString(sl):
		return "piece"
	case strings.Contains(sl, "optics"):
		return "viseur"
	case strings.HasPrefix(sl, "weapon"), strings.HasPrefix(sl, "pistol"), strings.Contains(sl, "suppressor"), strings.Contains(sl, "muzzle"), strings.Contains(sl, "buttstock"), strings.Contains(sl, "handguard"):
		return "accessoire"
	case strings.Contains(sl, "back"), reWear.MatchString(sl) && !strings.Contains(sl, "shoulder"):
		return "vetement"
	case has("grenade_base", "explosivesbase", "trapbase", "expansionexplosive"):
		return "explosif"
	case has("edible_base", "bottle_base", "sodacan_colorbase", "mushroombase", "fruit", "foodcan_260g_roundwhite_colorbase"):
		return "nourriture"
	case has("clothing", "clothing_base", "clothingbase"):
		return "vetement"
	}
	for _, c := range ch {
		if strings.HasPrefix(c, "sodacan") || strings.HasPrefix(c, "foodcan") || strings.HasSuffix(c, "beanscan") || strings.Contains(c, "food") && l.one(sec, name, "varquantitymax") != "" {
			return "nourriture"
		}
	}
	for _, c := range ch {
		if strings.Contains(c, "grenade") || strings.Contains(c, "landmine") {
			return "explosif"
		}
	}
	if strings.HasPrefix(ch[len(ch)-1], "proxy") {
		return ""
	}
	return "objet"
}

var isVehKind = map[string]bool{"vehicule": true, "bateau": true, "helico": true}

var reAside = []struct {
	re  *regexp.Regexp
	why string
}{
	{regexp.MustCompile(`(?i)(_ruined|_destroyed|_broken|wreck)$`), "version détruite"},
	{regexp.MustCompile(`(?i)(_base|base_?color|colorbase)$|^base_`), "modèle de base, pas un vrai objet"},
	{regexp.MustCompile(`(?i)(^|_)test($|_|\d)`), "objet de test du créateur"},
	{regexp.MustCompile(`(?i)(_opened|_open)$`), "version déjà ouverte"},
	{regexp.MustCompile(`(?i)(placing|_holo|hologram|proxy|dummy)`), "objet technique"},
	{regexp.MustCompile(`(?i)(_cylinder|_ejector|_scopemount)$`), "morceau d'arme, pas un objet seul"},
}

// aside dit pourquoi un objet est mis de côté, "" s'il est bon.
func (l *Lib) aside(name string) string {
	k := strings.ToLower(name)
	v, ok := l.mAside[k]
	if !ok {
		v = l.findAside(name)
		l.mAside[k] = v
	}
	return v
}

func (l *Lib) findAside(name string) string {
	for _, a := range reAside {
		if a.re.MatchString(name) {
			return a.why
		}
	}
	m := modelPath(l.one(l.sec(name), name, "model"))
	if m == "" {
		ch := l.chain(l.sec(name), name)
		if l.c[l.sec(name)][ch[len(ch)-1]] == nil {
			return "" // la classe parente n'est pas lue : on ne peut rien affirmer
		}
		return "aucun modèle 3D"
	}
	if _, ok := l.files[m+".p3d"]; ok || strings.HasPrefix(m, "dz\\") || !strings.Contains(m, "\\") {
		return ""
	}
	return "modèle 3D introuvable (" + m + ".p3d)"
}

// public liste les vrais objets d'un mod ; tous les mods sont triés en un seul passage.
func (l *Lib) public(m *Mod) []string {
	if l.mPub == nil {
		l.mPub = map[*Mod][]string{}
		for _, sec := range []string{"cfgvehicles", "cfgweapons", "cfgmagazines"} {
			for k, c := range l.c[sec] {
				if c.mod != nil && l.one(sec, k, "scope") == "2" && l.kind(k) != "" {
					l.mPub[c.mod] = append(l.mPub[c.mod], c.Name)
				}
			}
		}
		for _, o := range l.mPub {
			sort.Slice(o, func(a, b int) bool { return strings.ToLower(o[a]) < strings.ToLower(o[b]) })
		}
	}
	return l.mPub[m]
}

// equips dit si un équipement peut être prévu pour cette arme ou ce véhicule.
func (l *Lib) equips(name string) bool {
	k := strings.ToLower(name)
	v, ok := l.mEquip[k]
	if !ok {
		sec := l.sec(name)
		for _, m := range l.val(sec, name, "magazines") {
			v = v || l.one("cfgmagazines", m, "scope") == "2"
		}
		veh := isVehKind[l.kind(name)]
		for _, sl := range l.val(sec, name, "attachments") {
			sk := strings.ToLower(sl)
			if v || !veh && strings.Contains(sk, "wrap") {
				continue
			}
			for _, it := range l.slots[sk] {
				if l.aside(it) == "" && (!veh || engine[sk] || strings.HasSuffix(sk, "_tent") || l.kind(it) == "piece") {
					v = true
					break
				}
			}
		}
		l.mEquip[k] = v
	}
	return v
}

// readAuthor récupère les réglages fournis avec les mods, même quand il leur manque le bloc principal.
func (s *Scanner) readAuthor() {
	for _, m := range s.lib.Mods {
		if len(m.XML) > 60 {
			m.XML = m.XML[:60]
		}
		for _, p := range m.XML {
			f := s.cache[p]
			_, _, inf := s.find(path.Dir(p), path.Base(p))
			if f == nil || f.Size != inf.Size && inf.Size != 0 {
				b, err := s.fs.Read(p, maxXML)
				if err != nil {
					continue
				}
				f = &File{Path: p, Data: b, Size: int64(len(b))}
				s.cache[p] = f
			}
			d := parseDoc(f.Data)
			if !d.ok() || d.Roots[0].Name == "type" {
				o, root := wrap(f.Data)
				if o == nil || root != "types" {
					continue
				}
				d = parseDoc(o)
			}
			if d.Roots[0].Name != "types" {
				continue
			}
			for _, t := range d.all("type") {
				if k := strings.ToLower(t.Attrs["name"]); k != "" && t.End > t.OpenEnd {
					s.lib.author[k] = string(d.Data[t.Start:t.End])
				}
			}
		}
	}
}

// openFile lit une portion d'un fichier contenu dans un mod.
func (s *Scanner) modFile(ref fileRef, off, n int64) ([]byte, error) {
	f, err := s.fs.Open(ref.p.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if ref.e.Pack {
		b, err := ref.e.read(f)
		if err != nil || off > int64(len(b)) {
			return nil, err
		}
		return b[off:min(off+n, int64(len(b)))], nil
	}
	b := make([]byte, n)
	k, err := f.ReadAt(b, ref.e.Off+off)
	if err == io.EOF && int64(k) == n {
		err = nil
	}
	return b, err
}

func atoiS(x string) int { n, _ := strconv.Atoi(x); return n }
