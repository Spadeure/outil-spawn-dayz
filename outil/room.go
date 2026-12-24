package main

// Place disponible sur la carte, et corrections tirées de la vérification « Sur la carte ».

import (
	"errors"
	"fmt"
	"math"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type room struct {
	cap    map[string]map[string]int // lieu -> catégorie -> places
	total  map[string]int            // lieu -> places, toutes catégories
	need   map[string]map[string]int // demandes qui ne visent que ce lieu
	needT  map[string]int
	proxy  map[string]bool // objets posés sur les épaves prévues par la carte
	usable bool
}

func attrs(n *Node, kid string) (o []string) {
	for _, k := range n.kids(kid) {
		o = append(o, k.Attrs["name"])
	}
	return
}

func (s *Scanner) room() *room {
	r := &room{cap: map[string]map[string]int{}, total: map[string]int{}, need: map[string]map[string]int{}, needT: map[string]int{}, proxy: map[string]bool{}}
	pf, of := s.load(s.m+"/mapgroupproto.xml"), s.load(s.m+"/mapgrouppos.xml")
	for _, t := range s.types {
		if t.Nominal > 0 && len(t.Usage) == 1 {
			u := t.Usage[0]
			if r.need[u] == nil {
				r.need[u] = map[string]int{}
			}
			r.need[u][t.Cat] += t.Nominal
			r.needT[u] += t.Nominal
		}
	}
	if pf == nil || of == nil || !pf.Doc.ok() || !of.Doc.ok() {
		return r
	}
	count := map[string]int{}
	for _, g := range of.Doc.all("group") {
		count[g.Attrs["name"]]++
	}
	cats := s.limits()["category"]
	for _, p := range pf.Doc.all("proxy") {
		r.proxy[strings.ToLower(p.Attrs["type"])] = true
	}
	for _, g := range pf.Doc.all("group") {
		n := count[g.Attrs["name"]]
		us := attrs(g, "usage")
		if n == 0 || len(us) == 0 {
			continue
		}
		lim := atoi(g.Attrs["lootmax"])
		by := map[string]int{}
		for _, c := range g.kids("container") {
			m := len(c.kids("point"))
			if x := atoi(c.Attrs["lootmax"]); x > 0 {
				m = min(m, x)
			}
			cs := attrs(c, "category")
			if len(cs) == 0 {
				for k := range cats {
					by[k] += m
				}
			}
			for _, k := range cs {
				by[k] += m
			}
		}
		for _, u := range us {
			if r.cap[u] == nil {
				r.cap[u] = map[string]int{}
			}
			r.total[u] += lim * n
			for k, m := range by {
				r.cap[u][k] += min(lim, m) * n
			}
		}
	}
	r.usable = len(r.total) > 0
	return r
}

func (r *room) full(u, cat string) bool {
	return r.usable && r.total[u] > 0 && (r.needT[u] > r.total[u] || r.need[u][cat] > r.cap[u][cat])
}

// other propose jusqu'à trois lieux où il reste de la place pour cette catégorie.
func (r *room) other(cat string, cur []string) []string {
	var l []string
	try := []string{"Town", "Village", "Hunting"}
	if cat == "tools" || cat == "containers" {
		try = append(try, "Farm", "Industrial")
	}
	for _, u := range try {
		if !contains(cur, u) && r.cap[u][cat]-r.need[u][cat] > 200 && !r.full(u, cat) {
			l = append(l, u)
		}
	}
	sort.SliceStable(l, func(a, b int) bool { return r.cap[l[a]][cat]-r.need[l[a]][cat] > r.cap[l[b]][cat]-r.need[l[b]][cat] })
	return l[:min(3, len(l))]
}

// relieve choisit assez d'objets en plus pour que les lieux pleins ne débordent plus du tout.
// Sans cela, un tirage différent laisserait d'autres objets dehors à chaque passage.
func (s *Scanner) relieve(r *room, places map[string][]string, zones map[string]bool) (l []string) {
	n := defCopies
	if s.shared != nil {
		n = max(n, s.shared.bal.Copies)
	}
	want := func(t *Item) int { // la quantité une fois les copies en trop retirées
		if r.crowded(t) {
			return min(t.Nominal, s.copiesOf(t.Name, n))
		}
		return t.Nominal
	}
	need := map[string]int{}
	var c []*Item
	for k, t := range s.types {
		if len(t.Usage) != 1 || t.Nominal <= 0 || s.unknown[k] || t.Cat == "lootdispatch" || places[k] != nil {
			continue
		}
		need[t.Usage[0]] += want(t)
		if zones[t.Usage[0]] && path.Dir(t.File) != "db" && !t.crafted && !t.deloot {
			c = append(c, t)
		}
	}
	h := func(n string) uint32 { return nameCode(n) * 2654435761 } // ordre mélangé mais toujours le même
	sort.Slice(c, func(a, b int) bool { return h(c[a].Name) < h(c[b].Name) })
	for _, t := range c {
		u := t.Usage[0]
		if need[u] <= r.total[u]*9/10 {
			continue
		}
		if o := r.other(t.Cat, t.Usage); len(o) > 0 {
			places[strings.ToLower(t.Name)] = o
			need[u] -= want(t)
			l = append(l, t.Name)
		}
	}
	return l
}

var placeFR = map[string]string{"Town": "les villes", "Village": "les villages", "Hunting": "les camps de chasse", "Farm": "les fermes", "Industrial": "les zones industrielles", "Military": "militaires", "Police": "de police", "Prison": "de prison"}

// rewriteTypes change des blocs <type>. Nos propres fichiers sont modifiés sur place ;
// pour ceux de DayZ ou d'un auteur, une copie corrigée va dans notre dossier, qui passe en dernier.
func (s *Scanner) rewriteTypes(names []string, change func(d *Doc, t *Node) []edit) func(getter, int) (map[string][]byte, []string, error) {
	byFile := map[string]map[string]bool{}
	for _, n := range names {
		k := strings.ToLower(n)
		if t := s.types[k]; t != nil {
			if byFile[t.File] == nil {
				byFile[t.File] = map[string]bool{}
			}
			byFile[t.File][k] = true
		}
	}
	return func(get getter, _ int) (map[string][]byte, []string, error) {
		out, order := map[string][]byte{}, []string{}
		var copies strings.Builder
		copied := map[string]bool{}
		var files []string
		for f := range byFile {
			files = append(files, f)
		}
		sort.Strings(files)
		for _, f := range files {
			b, err := get(s.m + "/" + f)
			if err != nil {
				return nil, nil, err
			}
			d := parseDoc(b)
			if !d.ok() {
				return nil, nil, errors.New(path.Base(f) + " est mal écrit")
			}
			own := strings.HasPrefix(path.Base(f), ownPrefix) || strings.HasPrefix(path.Base(f), oldPrefix) || path.Dir(f) == s.ownDir()
			last := map[string]*Node{}
			for _, t := range d.all("type") {
				if k := strings.ToLower(t.Attrs["name"]); byFile[f][k] {
					last[k] = t
				}
			}
			var ks []string
			for k := range last {
				ks = append(ks, k)
			}
			sort.Strings(ks)
			var ed []edit
			for _, k := range ks {
				if own {
					ed = append(ed, change(d, last[k])...)
					continue
				}
				x := parseDoc(append([]byte(nil), d.Data[last[k].Start:last[k].End]...))
				if !x.ok() {
					return nil, nil, errors.New("bloc illisible : " + k)
				}
				copies.WriteString("    " + strings.ReplaceAll(string(splice(x.Data, change(x, x.Roots[0]))), "\r\n", "\n") + "\n")
				copied[k] = true
			}
			if len(ed) > 0 {
				p := s.m + "/" + f
				out[p] = splice(b, ed)
				order = append(order, p)
			}
		}
		if copies.Len() > 0 {
			file := s.ownName(s.m+"/"+s.ownDir(), "lieux_types.xml")
			p := s.m + "/" + s.ownDir() + "/" + file
			old, err := get(p)
			if err != nil || len(old) == 0 {
				old = []byte("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n<!-- Lieux elargis par Lunarkade Loot -->\n<types>\n</types>\n")
			}
			if o := out[p]; o != nil {
				old = o
			} else {
				order = append(order, p)
			}
			d := parseDoc(old)
			if !d.ok() {
				return nil, nil, errors.New(file + " est mal écrit")
			}
			var ed []edit
			for _, t := range d.all("type") {
				if copied[strings.ToLower(t.Attrs["name"])] {
					ed = append(ed, d.wholeLine(t))
				}
			}
			out[p] = splice(old, append(ed, d.appendTo(d.Roots[0], copies.String())))
			core := s.m + "/cfgeconomycore.xml"
			cb, err := get(core)
			if err != nil {
				return nil, nil, err
			}
			nb, err := declare(cb, s.ownDir(), file, "types")
			if err != nil {
				return nil, nil, err
			}
			if nb != nil {
				out[core] = nb
				order = append(order, core)
			}
		}
		if len(order) == 0 {
			return nil, nil, errors.New("rien à corriger : les fichiers ont déjà changé")
		}
		return out, order, nil
	}
}

// afterUsage ajoute des lieux juste après ceux qui existent.
func (d *Doc) afterUsage(t *Node, us []string) edit {
	o := ""
	for _, u := range us {
		o += "\n        <usage name=\"" + esc(u) + "\"/>"
	}
	if l := t.kids("usage"); len(l) > 0 {
		at := l[len(l)-1].End
		return edit{at, at, d.fixNL(o)}
	}
	return d.appendTo(t, strings.TrimPrefix(o, "\n    ")+"\n    ")
}

// removeTypes retire des noms de plusieurs fichiers.
func (s *Scanner) removeTypes(names []string) func(getter, int) (map[string][]byte, []string, error) {
	want := map[string]bool{}
	for _, n := range names {
		want[strings.ToLower(n)] = true
	}
	var ps []string
	for _, f := range s.ceList("types", "db/types.xml") {
		if f.Path != s.m+"/db/types.xml" {
			ps = append(ps, f.Path)
		}
	}
	return func(get getter, _ int) (map[string][]byte, []string, error) {
		out, order := map[string][]byte{}, []string{}
		for _, p := range ps {
			b, err := get(p)
			if err != nil {
				return nil, nil, err
			}
			d := parseDoc(b)
			if !d.ok() {
				continue
			}
			var ed []edit
			for _, t := range d.all("type") {
				if want[strings.ToLower(t.Attrs["name"])] {
					ed = append(ed, d.wholeLine(t))
				}
			}
			if len(ed) > 0 && out[p] == nil {
				out[p] = splice(b, ed)
				order = append(order, p)
			}
		}
		if len(order) == 0 {
			return nil, nil, errors.New("rien à retirer : les fichiers ont déjà changé")
		}
		return out, order, nil
	}
}

// mapIssues transforme ce que la carte montre en problèmes avec leur correction.
func (s *Scanner) mapIssues(c *Check) {
	add := func(i *Issue) {
		i.Map = true
		s.add(i)
	}
	r := c.room
	var full, stuck []string
	places := map[string][]string{}
	zones := map[string]bool{}
	for _, g := range c.Groups {
		for i := range g.Items {
			it := &g.Items[i]
			t := s.types[strings.ToLower(it.Name)]
			if it.State != "absent" || t == nil {
				continue
			}
			if t.Cat == "lootdispatch" && r.usable && !r.proxy[strings.ToLower(it.Name)] {
				if path.Dir(t.File) == "db" { // réglage d'origine de DayZ : ces pièces ne viennent qu'avec leur véhicule
					it.State = "off"
					g.Want--
					g.Absent--
					continue
				}
				it.State = "cale"
				stuck = append(stuck, it.Name)
				continue
			}
			sat := len(t.Usage) > 0
			for _, u := range t.Usage {
				sat = sat && r.full(u, t.Cat)
			}
			if sat {
				it.State = "plein"
				if o := r.other(t.Cat, t.Usage); len(o) > 0 {
					full = append(full, it.Name)
					places[strings.ToLower(it.Name)] = o
					for _, u := range t.Usage {
						zones[u] = true
					}
				}
			}
		}
	}
	// Les pièces dans le même cas mais présentes aujourd'hui (montées sur un véhicule) manqueraient demain : on règle tout d'un coup.
	if len(stuck) > 0 {
		in := map[string]bool{}
		for _, n := range stuck {
			in[strings.ToLower(n)] = true
		}
		for k, t := range s.types {
			if t.Cat == "lootdispatch" && t.Nominal > 0 && !in[k] && !r.proxy[k] && !s.unknown[k] && path.Dir(t.File) != "db" {
				stuck = append(stuck, t.Name)
			}
		}
	}
	absent := len(full)
	if absent > 0 {
		full = append(full, s.relieve(r, places, zones)...)
	}
	sort.Strings(full)
	sort.Strings(stuck)
	if absent >= 10 { // en dessous, c'est le hasard normal du loot
		var zs, nums, to []string
		for _, u := range []string{"Military", "Police", "Prison"} {
			if zones[u] {
				zs = append(zs, placeFR[u])
				nums = append(nums, fmt.Sprintf("%s : %d objets demandés rien que là, pour environ %d places", map[string]string{"Military": "Zones militaires", "Police": "Police", "Prison": "Prison"}[u], r.needT[u], r.total[u]))
			}
		}
		seen := map[string]bool{}
		for _, n := range full {
			for _, u := range places[strings.ToLower(n)] {
				if !seen[u] {
					seen[u] = true
					to = append(to, placeFR[u])
				}
			}
		}
		sort.Strings(to)
		more := "Ceux qui ont déjà trouvé une place ne changent pas."
		if n := len(full) - absent; n > 0 {
			more = fmt.Sprintf("L'outil en déplace aussi %d autres du même genre, juste assez pour que ces zones ne débordent plus. Sinon, d'autres objets manqueraient au prochain passage.", n)
		}
		add(&Issue{Sev: "attention", Title: fmt.Sprintf("Plus de place pour %d objets : les zones %s débordent", absent, strings.Join(zs, " et ")), File: s.m + "/" + s.ownDir(), Items: full, Auto: true,
			Why:     "Leurs réglages sont bons, mais le serveur n'a pas trouvé d'endroit libre où les poser. " + strings.Join(nums, ". ") + ". Plus tu ajoutes de mods d'armes, plus ils se battent pour les mêmes places.",
			How:     "Autoriser ces objets à apparaître aussi ailleurs. Ils gardent leur rareté et leur région : un objet réservé au nord reste au nord. " + more,
			FixText: "Leur ouvrir aussi " + strings.Join(to, ", ") + ", sans toucher aux fichiers d'origine de DayZ.",
			multi: s.rewriteTypes(full, func(d *Doc, t *Node) []edit {
				return []edit{d.afterUsage(t, places[strings.ToLower(t.Attrs["name"])])}
			})})
	}
	if len(stuck) > 0 {
		add(&Issue{Sev: "attention", Title: fmt.Sprintf("%s qui ne peuvent pas être posées au sol", num(len(stuck), "pièce de véhicule", "pièces de véhicules")), File: s.m, Items: stuck, Auto: true,
			Why:     "Elles sont réglées en « lootdispatch ». DayZ garde ce réglage pour quelques épaves précises, et ces pièces n'y sont pas prévues : elles n'apparaîtront jamais seules. Elles sont quand même montées sur les véhicules.",
			How:     "Les ranger avec les outils, pour qu'elles apparaissent dans les garages, les usines et les fermes.",
			FixText: "Changer la catégorie de ces pièces.",
			multi: s.rewriteTypes(stuck, func(d *Doc, t *Node) []edit {
				var ed []edit
				for _, k := range t.kids("category") {
					e, _ := d.setAttr(k, "name", "tools")
					ed = append(ed, e)
				}
				var us []string
				for _, u := range []string{"Industrial", "Farm"} {
					if !contains(attrs(t, "usage"), u) {
						us = append(us, u)
					}
				}
				if len(us) > 0 {
					ed = append(ed, d.afterUsage(t, us))
				}
				return ed
			})})
	}
	s.lootIssue(c, add)
	s.varietyIssue(c, add)
	s.spotIssue(c, add)
	for _, g := range c.Groups {
		if g.Refused > 5 && g.Refused == len(g.Items) && len(g.Vehicles) == 0 && g.Folder != "db" {
			folder := g.Folder
			add(&Issue{Sev: "conseil", Title: "Le dossier « " + folder + " » ne sert à rien : son mod n'est pas chargé", File: s.m + "/cfgeconomycore.xml",
				Why:     fmt.Sprintf("Le serveur a refusé les %d noms de ce dossier, car ils n'existent pas dans le jeu. Le mod n'est pas installé, ou ses noms ont changé.", g.Refused),
				How:     "Si tu n'utilises plus ce mod, retire la déclaration. Sinon, vérifie qu'il est bien dans la liste des mods au démarrage.",
				FixText: "Retirer la déclaration. Le dossier lui-même reste en place.",
				fix: onDoc(func(d *Doc) ([]edit, error) {
					var e []edit
					for _, x := range d.all("ce") {
						if strings.Trim(x.Attrs["folder"], "/") == folder {
							e = append(e, d.wholeLine(x))
						}
					}
					return e, nil
				})})
		}
	}
	for _, g := range c.Groups {
		n := map[string]int{}
		for _, it := range g.Items {
			n[it.State]++
		}
		g.Full, g.Stuck = n["plein"], n["cale"]
		g.Absent = n["absent"]
	}
}

func num(n int, a, b string) string {
	if n > 1 {
		return fmt.Sprintf("%d %s", n, b)
	}
	return fmt.Sprintf("%d %s", n, a)
}

// placeSpots renvoie la correction qui cherche des endroits sur la carte et les écrit : names[i] reçoit want[i] emplacements.
func (s *Scanner) placeSpots(names []string, want []int, drop func(string, pt) bool) func([]byte) ([]byte, error) {
	return func(b []byte) ([]byte, error) {
		t, err := s.terrain()
		if err != nil {
			return nil, err
		}
		av := s.added()
		for i, n := range names {
			d := parseDoc(b)
			if !d.ok() || d.Roots[0].Name != "eventposdef" {
				return nil, errors.New("cfgeventspawns.xml est mal écrit")
			}
			s.say(fmt.Sprintf("Recherche d'endroits libres : %d sur %d", i+1, len(names)))
			used, same, danger := s.spawnPoints(d, n)
			var l []pt
			for _, x := range t.find(rules[ruleOf(n)], want[i], used, same, danger, n+strconv.Itoa(len(same)), av) {
				l = append(l, pt{x.X, x.Z})
			}
			if len(l) == 0 {
				return nil, errors.New("aucun endroit ne convient pour " + n)
			}
			var out func(pt) bool
			if drop != nil {
				out = func(p pt) bool { return drop(n, p) }
			}
			if b, err = addSpots(n, l, out)(b); err != nil {
				return nil, err
			}
		}
		return b, nil
	}
}

var reOurs = regexp.MustCompile(`_(Voitures|Camions|Motos|Bateaux|Helicos)$`)

// spotIssue : les véhicules qui n'ont plus d'emplacement libre, ou dont l'emplacement est bouché.
// Plusieurs groupes partagent souvent les mêmes points : on compte combien de véhicules visent chacun.
// La 0.6.1 et la 0.7.0 reprenaient aussi les sites des hélicoptères écrasés : on les remplace.
func (s *Scanner) spotIssue(c *Check, add func(*Issue)) {
	f := s.load(s.m + "/cfgeventspawns.xml")
	if f == nil || !f.Doc.ok() {
		return
	}
	key := func(p pt) [2]int { return [2]int{int(p.x+1) / 3, int(p.z+1) / 3} }
	pos := map[string][]pt{}
	for _, e := range f.Doc.all("event") {
		for _, k := range e.kids("pos") {
			if p, ok := posOf(k); ok {
				pos[e.Attrs["name"]] = append(pos[e.Attrs["name"]], p)
			}
		}
	}
	crash := pos["StaticHeliCrash"]
	claim, users := map[[2]int]float64{}, map[[2]int]int{}
	for _, v := range s.rep.Vehicles {
		if v.Verdict == "off" || v.Nominal <= 0 {
			continue
		}
		for _, p := range pos[v.Event] {
			claim[key(p)] += float64(v.Nominal) / float64(len(pos[v.Event]))
			users[key(p)]++
		}
	}
	bad := map[string]map[pt]bool{}
	var names, lines []string
	var want []int
	stuck, reuse := 0, 0
	for _, v := range s.rep.Vehicles {
		l := pos[v.Event]
		if v.Verdict == "off" || v.Nominal <= 0 || len(l) == 0 {
			continue
		}
		n := 0
		for _, m := range v.Models {
			n += c.World.n[strings.ToLower(m)]
		}
		// places qui restent pour ce groupe une fois les autres servis
		room, out := 0., map[pt]bool{}
		for _, p := range l {
			if reOurs.MatchString(v.Event) {
				if ruleOf(v.Event) == "helico" && !farFrom(p, crash, 2) {
					out[p] = true
					reuse++
					continue
				}
				if t := s.shared.terr; t != nil && t.Known*3 > t.Kinds*2 && users[key(p)] == 1 { // point à nous seuls : on peut le juger
					if d, k := t.clear(p.x, p.z, 10); d < 2 && k != obBush && k != obWater {
						out[p] = true
						stuck++
						continue
					}
				}
			}
			room += max(0, 1-(claim[key(p)]-float64(v.Nominal)/float64(len(l))))
		}
		goal := float64(max(2*v.Nominal, v.Nominal+4))
		if short := n < v.Nominal && room < goal*.75; !short && len(out) == 0 {
			continue
		}
		k := min(max(int(math.Ceil(goal-room)), len(out), 6), 40)
		if ruleOf(v.Event) == "helico" {
			k = max(k, 12)
		}
		bad[v.Event] = out
		names, want = append(names, v.Event), append(want, k)
		lines = append(lines, fmt.Sprintf("%s : %d sur la carte pour %d voulus, %d emplacement(s) à créer", v.Label, n, v.Nominal, k))
	}
	if len(names) == 0 {
		return
	}
	sum := 0
	for _, k := range want {
		sum += k
	}
	is := &Issue{Sev: "attention", Title: "Des véhicules n'ont plus assez d'emplacements libres", File: f.Path, Vehicle: true, Auto: true, Items: lines, Spots: names,
		Why:     "Plusieurs groupes de véhicules partagent les mêmes points. Quand un point est pris, le véhicule suivant ne peut pas apparaître.",
		How:     "L'outil cherche lui-même sur ta carte. Il mesure la pente et la vraie taille des bâtiments, murs, rochers et arbres autour de chaque point. Il évite aussi les autres points, les zones contaminées, les bases des joueurs et les objets que tu as ajoutés.",
		FixText: fmt.Sprintf("Chercher et ajouter %s.", num(sum, "emplacement libre", "emplacements libres"))}
	if reuse > 0 {
		is.Why += " Certains hélicoptères utilisent aussi les endroits des hélicoptères écrasés, repris par une ancienne version de l'outil : ils seront remplacés."
	}
	if stuck > 0 {
		is.Why += " " + num(stuck, "point est trop collé à un obstacle : il sera remplacé.", "points sont trop collés à un obstacle : ils seront remplacés.")
	}
	is.fix = s.placeSpots(names, want, func(e string, p pt) bool { return bad[e][p] })
	add(is)
}
