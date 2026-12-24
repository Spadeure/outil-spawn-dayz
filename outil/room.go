package main

// Place disponible sur la carte, et corrections tirées de la vérification « Sur la carte ».

import (
	"errors"
	"fmt"
	"path"
	"sort"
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
	sort.Strings(full)
	sort.Strings(stuck)
	if len(full) > 0 {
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
		add(&Issue{Sev: "attention", Title: fmt.Sprintf("Plus de place pour %d objets : les zones %s débordent", len(full), strings.Join(zs, " et ")), File: s.m + "/" + s.ownDir(), Items: full, Auto: true,
			Why:     "Leurs réglages sont bons, mais le serveur n'a pas trouvé d'endroit libre où les poser. " + strings.Join(nums, ". ") + ". Plus tu ajoutes de mods d'armes, plus ils se battent pour les mêmes places.",
			How:     "Autoriser ces objets à apparaître aussi ailleurs. Ils gardent leur rareté et leur région : un objet réservé au nord reste au nord. Ceux qui ont déjà trouvé une place ne changent pas.",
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
	s.heliIssue(c, add)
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

// heliIssue : nos hélicoptères partagent les rares emplacements d'Expansion ; quand tous sont pris, on en crée.
// La 0.6.1 et la 0.7.0 reprenaient les sites des hélicoptères écrasés : on propose de les remplacer.
func (s *Scanner) heliIssue(c *Check, add func(*Issue)) {
	f := s.load(s.m + "/cfgeventspawns.xml")
	if f == nil || !f.Doc.ok() {
		return
	}
	var crash []pt
	for _, e := range f.Doc.all("event") {
		if e.Attrs["name"] == "StaticHeliCrash" {
			for _, k := range e.kids("pos") {
				if p, ok := posOf(k); ok {
					crash = append(crash, p)
				}
			}
		}
	}
	borrowed := func(p pt) bool { return !farFrom(p, crash, 2) }
	var miss, reuse []string
	for _, v := range s.rep.Vehicles {
		if !strings.HasSuffix(v.Event, "_Helicos") || v.Verdict == "off" {
			continue
		}
		_, same, _ := s.spawnPoints(f.Doc, v.Event)
		took := false
		for _, p := range same {
			took = took || borrowed(p)
		}
		n := 0
		for _, m := range v.Models {
			n += c.World.n[strings.ToLower(m)]
		}
		if took {
			reuse = append(reuse, v.Event)
		} else if n == 0 && v.Nominal > 0 && v.Pos < 12 {
			miss = append(miss, v.Event)
		}
	}
	names := append(append([]string{}, reuse...), miss...)
	if len(names) == 0 {
		return
	}
	is := &Issue{Sev: "attention", Title: "Des hélicoptères n'ont plus d'emplacement libre", File: f.Path, Vehicle: true, Auto: true, Items: names,
		Why:     "Ils partagent les quelques emplacements prévus par Expansion, et les autres hélicoptères les occupent déjà tous.",
		How:     "Leur créer de nouveaux emplacements. L'outil lit le terrain et choisit des endroits plats, dégagés, et qui ne servent à rien d'autre. Tu peux aussi les choisir toi-même dans l'onglet Emplacements.",
		FixText: "Créer 12 nouveaux emplacements plats et dégagés."}
	if len(reuse) > 0 {
		is.Title = "Des hélicoptères utilisent les endroits des hélicoptères écrasés"
		is.Why = "Une ancienne version de l'outil avait repris ces endroits. Un hélicoptère en état et une épave peuvent donc tomber au même endroit."
		is.FixText = "Les remplacer par 12 nouveaux emplacements plats et dégagés."
	}
	is.fix = func(b []byte) ([]byte, error) {
		for _, n := range names {
			d := parseDoc(b)
			if !d.ok() {
				return nil, errors.New("cfgeventspawns.xml est mal écrit")
			}
			t, err := s.terrain()
			if err != nil {
				return nil, err
			}
			s.say("Recherche d'endroits plats et dégagés")
			used, same, danger := s.spawnPoints(d, n)
			var l []pt
			for _, x := range t.find(rules["helico"], 12, used, same, danger, n) {
				l = append(l, pt{x.X, x.Z})
			}
			if len(l) == 0 {
				return nil, errors.New("aucun endroit ne convient")
			}
			if b, err = addSpots(n, l, borrowed)(b); err != nil {
				return nil, err
			}
		}
		return b, nil
	}
	add(is)
}
