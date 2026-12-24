package main

// « Moins de copies, plus de variété » : baisse les quantités trop hautes là où il n'y a plus de place,
// et évite que dix couleurs d'un même véhicule prennent la place des autres modèles.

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

// Balance : les choix de l'utilisateur, pour ne pas reproposer ce qu'il a déjà réglé.
type Balance struct {
	Copies int `json:"copies"`
}

const defCopies = 3

// copiesOf : maximum d'exemplaires pour un objet. Munitions et chargeurs sont utiles en plus grand nombre.
func (s *Scanner) copiesOf(name string, n int) int {
	k := strings.ToLower(name)
	kind := ""
	if s.lib != nil && s.lib.sec(k) != "" {
		kind = s.lib.kind(k)
	}
	switch {
	case kind == "munition", kind == "" && strings.Contains(k, "ammo"):
		return n * 3
	case kind == "chargeur", kind == "" && (strings.HasPrefix(k, "mag_") || strings.Contains(k, "_mag")):
		return n * 2
	}
	return n
}

// crowded : l'objet ne peut apparaître que dans des lieux déjà pleins.
func (r *room) crowded(t *Item) bool {
	if len(t.Usage) == 0 || t.Nominal <= 0 || t.Cat == "lootdispatch" || t.crafted || t.deloot {
		return false
	}
	for _, u := range t.Usage {
		if r.total[u] == 0 || r.needT[u] <= r.total[u] { // le lieu entier déborde, pas seulement une catégorie
			return false
		}
	}
	return true
}

func (s *Scanner) lootIssue(c *Check, add func(*Issue)) {
	r := c.room
	if !r.usable {
		return
	}
	n := defCopies
	if s.shared != nil {
		n = max(n, s.shared.bal.Copies)
	}
	var l []*Item
	zones := map[string]bool{}
	before, after, over := 0, 0, 0
	for k, t := range s.types {
		if s.unknown[k] || !r.crowded(t) {
			continue
		}
		l = append(l, t)
		m := min(t.Nominal, s.copiesOf(t.Name, n))
		before, after = before+t.Nominal, after+m
		if m < t.Nominal {
			over++
		}
		for _, u := range t.Usage {
			zones[u] = true
		}
	}
	if over < 10 || before-after < 100 {
		return
	}
	sort.Slice(l, func(a, b int) bool {
		x, y := c.World.n[strings.ToLower(l[a].Name)], c.World.n[strings.ToLower(l[b].Name)]
		if x != y {
			return x > y
		}
		return l[a].Name < l[b].Name
	})
	var items, zs []string
	for _, t := range l {
		if m := min(t.Nominal, s.copiesOf(t.Name, n)); m < t.Nominal {
			items = append(items, fmt.Sprintf("%s : %d sur la carte, %d voulus → %d", t.Name, c.World.n[strings.ToLower(t.Name)], t.Nominal, m))
		}
	}
	for u := range zones {
		p := placeFR[u]
		if p == "" {
			p = u
		}
		zs = append(zs, fmt.Sprintf("%s : %d objets voulus rien que là, pour %d places", strings.TrimPrefix(p, "les "), r.needT[u], r.total[u]))
	}
	sort.Strings(zs)
	add(&Issue{Sev: "attention", Title: fmt.Sprintf("Loot : trop de copies des mêmes objets (%d)", over), File: s.m + "/" + s.ownDir(), Items: items,
		Why:     "Certains lieux sont pleins (" + strings.Join(zs, " ; ") + "). Les objets demandés en beaucoup d'exemplaires y prennent la place des autres.",
		How:     fmt.Sprintf("Limiter le nombre de copies de chaque objet, seulement dans ces lieux. Aucun objet n'est retiré. Avec %d exemplaires, le serveur y voudrait %d objets au lieu de %d : il y en a moins à gérer, donc pas de charge en plus.", n, after, before),
		FixText: "Limiter les copies. Les objets en trop s'en vont petit à petit, sans rien effacer.",
		Ask:     &Ask{"Combien d'exemplaires au maximum d'un même objet ? (chargeurs : 2 fois plus, munitions : 3 fois plus)", n, 1, 20},
		multi: func(get getter, n int) (map[string][]byte, []string, error) {
			if n < 1 {
				n = defCopies
			}
			var names []string
			lim := map[string]int{}
			for _, t := range l {
				if m := s.copiesOf(t.Name, n); t.Nominal > m {
					names, lim[strings.ToLower(t.Name)] = append(names, t.Name), m
				}
			}
			if len(names) == 0 {
				return nil, nil, errors.New("aucun objet ne dépasse ce nombre")
			}
			out, order, err := s.rewriteTypes(names, func(d *Doc, t *Node) []edit {
				m := lim[strings.ToLower(t.Attrs["name"])]
				var ed []edit
				if k := t.kid("nominal"); k != nil {
					ed = append(ed, d.setChild(t, "nominal", strconv.Itoa(m)))
				}
				if k := t.kid("min"); k != nil && atoi(k.txt()) > m {
					ed = append(ed, d.setChild(t, "min", strconv.Itoa(max(1, m-1))))
				}
				return ed
			})(get, n)
			if err == nil && s.shared != nil {
				s.shared.bal.Copies = n
			}
			return out, order, err
		}})
}

var reTint = regexp.MustCompile(`(?i)_(black|white|red|dark_?red|blue|blueline|dark_?blue|light_?blue|green\d?|light_?green|gr[ae]y|yellow(bright)?|orange?|beige?|wine|cherry|burgundy|lettuce|brown|pink|purple|tan|khaki|sand|lime|bk|desert|winter|snow|zima|camo\d*|camo_?medical|rainbow|(black|white|red|blue|green|gr[ae]y|yellow|wine)?rust|auto(matic)?)$`)

// family réunit les couleurs d'un même véhicule : même modèle 3D, ou même nom sans la couleur.
func (s *Scanner) families(names []string) map[string]string {
	up := map[string]string{}
	var root func(string) string
	root = func(x string) string {
		if up[x] == "" || up[x] == x {
			return x
		}
		up[x] = root(up[x])
		return up[x]
	}
	for _, n := range names {
		b := n
		for reTint.MatchString(b) {
			b = reTint.ReplaceAllString(b, "")
		}
		k := "n:" + strings.ToLower(b)
		up["v:"+strings.ToLower(n)] = root(k)
		if s.lib != nil {
			if sec := s.lib.sec(n); sec != "" {
				if m := modelPath(s.lib.one(sec, n, "model")); m != "" {
					if a, z := root(k), root("m:"+m); a != z {
						up[z] = a
					}
				}
			}
		}
	}
	o := map[string]string{}
	for _, n := range names {
		o[strings.ToLower(n)] = root("v:" + strings.ToLower(n))
	}
	return o
}

type varPlan struct {
	drop map[string]bool // modèles retirés de l'événement
	most map[string]int  // maximum par modèle gardé
	lack int             // modèles gardés qui ne sont pas encore sur la carte
}

func (s *Scanner) varietyIssue(c *Check, add func(*Issue)) {
	here := func(m string) int { return c.World.n[strings.ToLower(m)] }
	var all []string
	for _, v := range s.rep.Vehicles {
		if v.Verdict != "off" && v.Verdict != "ko" && v.Nominal > 0 && s.events[v.Event] != nil {
			all = append(all, v.Models...)
		}
	}
	fam := s.families(all)
	onMap := map[string]bool{}
	for _, m := range all {
		if here(m) > 0 {
			onMap[fam[strings.ToLower(m)]] = true
		}
	}
	plans := map[string]*varPlan{}
	var evs []*Vehicle
	gone, lack, all2 := 0, 0, 0
	taken := map[string]bool{} // familles déjà prévues dans un autre groupe
	var items []string
	for _, v := range s.rep.Vehicles {
		if v.Verdict == "off" || v.Verdict == "ko" || v.Nominal <= 0 || s.events[v.Event] == nil || len(v.Unknown) > 0 {
			continue
		}
		by := map[string][]string{}
		var fs []string
		for _, m := range v.Models {
			f := fam[strings.ToLower(m)]
			if by[f] == nil {
				fs = append(fs, f)
			}
			by[f] = append(by[f], m)
		}
		if len(fs) < 2 || len(v.Models) <= v.Nominal {
			for _, f := range fs {
				taken[f] = true
			}
			continue
		}
		per := 2
		if len(fs) >= v.Nominal {
			per = 1
		}
		fresh := 0 // modèles qu'aucun autre groupe ne propose
		for _, f := range fs {
			if !taken[f] {
				fresh++
			}
		}
		skip := fresh >= v.Nominal
		p := &varPlan{drop: map[string]bool{}, most: map[string]int{}}
		var keep, spare []string
		for i, f := range fs {
			n := 0
			for _, m := range by[f] { // ce qui roule déjà reste toujours dans la liste
				if here(m) > 0 {
					keep = append(keep, m)
					n++
				}
			}
			// la couleur gardée change d'un modèle à l'autre
			for j := range by[f] {
				m := by[f][(j+i)%len(by[f])]
				if here(m) > 0 {
					continue
				}
				if n < per && !(skip && n == 0 && (taken[f] || onMap[f])) {
					keep = append(keep, m)
					n++
				} else {
					spare = append(spare, m)
				}
			}
			taken[f] = true
		}
		if len(spare) == 0 || len(keep) == 0 {
			continue
		}
		each := max(1, int(math.Ceil(float64(v.Nominal)*1.3/float64(len(keep)))))
		for _, m := range keep {
			p.most[strings.ToLower(m)] = max(each, here(m))
			if here(m) == 0 && !onMap[fam[strings.ToLower(m)]] {
				p.lack++
			}
		}
		if p.lack == 0 { // tous ses modèles roulent déjà : les couleurs ne gênent personne
			continue
		}
		for _, m := range spare {
			p.drop[strings.ToLower(m)] = true
		}
		plans[v.Event] = p
		evs = append(evs, v)
		gone += len(spare)
		all2 += len(v.Models)
		lack += p.lack
		items = append(items, fmt.Sprintf("%s : %d modèles, %d versions avec les couleurs, %d places. On garde %d versions, dont %d pas encore sur la carte", v.Label, len(fs), len(v.Models), v.Nominal, len(keep), p.lack))
	}
	// après une correction, il reste toujours plus de modèles que de places : ce n'est plus un problème
	if gone < 10 || lack < 3 || gone*3 < all2 {
		return
	}
	add(&Issue{Sev: "attention", Title: fmt.Sprintf("Véhicules : trop de couleurs, %d modèles n'apparaissent pas", lack), File: s.m, Items: items, Vehicle: true,
		Why:     "Le serveur tire au hasard parmi toutes les versions. Un modèle qui existe en dix couleurs a dix fois plus de chances de sortir, et les autres restent dehors.",
		How:     "Garder une ou deux couleurs par modèle. Les couleurs déjà présentes sur ta carte restent toutes dans la liste, donc aucun véhicule en place n'est touché.",
		FixText: fmt.Sprintf("Retirer %d couleurs en trop et empêcher les doublons.", gone),
		Ask:     &Ask{fmt.Sprintf("Combien de véhicules ajouter pour voir tout de suite des modèles absents ? (il en manque %d ; 0 : attendre que des places se libèrent)", lack), min(10, lack), 0, min(lack, 60)},
		multi: func(get getter, more int) (map[string][]byte, []string, error) {
			extra := map[string]int{}
			for left := min(more, lack); left > 0; { // à tour de rôle entre les groupes
				for _, v := range evs {
					if left > 0 && extra[v.Event] < plans[v.Event].lack {
						extra[v.Event]++
						left--
					}
				}
			}
			return s.applyVariety(get, evs, plans, extra)
		}})
}

func (s *Scanner) applyVariety(get getter, evs []*Vehicle, plans map[string]*varPlan, extra map[string]int) (map[string][]byte, []string, error) {
	files := map[string]bool{}
	for _, v := range evs {
		for _, k := range s.events[v.Event].kids {
			files[k.file] = true
		}
		for _, f := range []string{"nominal", "max"} {
			files[s.events[v.Event].f[f].file] = true
		}
	}
	delete(files, "")
	out, order := map[string][]byte{}, []string{}
	for _, f := range keysOf(files) {
		b, err := get(f)
		if err != nil {
			return nil, nil, err
		}
		d := parseDoc(b)
		if !d.ok() {
			return nil, nil, errors.New(path.Base(f) + " est mal écrit")
		}
		var ed []edit
		for _, e := range d.all("event") {
			p := plans[e.Attrs["name"]]
			if p == nil {
				continue
			}
			ev := s.events[e.Attrs["name"]]
			if x := extra[e.Attrs["name"]]; x > 0 {
				nom := 0
				if k := e.kid("nominal"); k != nil {
					nom = atoi(k.txt()) + x
					if ev.f["nominal"].file == f {
						ed = append(ed, d.setChild(e, "nominal", strconv.Itoa(nom)))
					}
				}
				if k := e.kid("max"); k != nil && ev.f["max"].file == f && atoi(k.txt()) < nom+2 {
					ed = append(ed, d.setChild(e, "max", strconv.Itoa(nom+2)))
				}
			}
			k := e.kid("children")
			if k == nil {
				continue
			}
			for _, c := range k.kids("child") {
				t := strings.ToLower(c.Attrs["type"])
				if p.drop[t] {
					ed = append(ed, d.wholeLine(c))
				} else if m := p.most[t]; m > 0 {
					if atoi(c.Attrs["max"]) != m {
						x, _ := d.setAttr(c, "max", strconv.Itoa(m))
						ed = append(ed, x)
					}
					if atoi(c.Attrs["min"]) > 0 {
						x, _ := d.setAttr(c, "min", "0")
						ed = append(ed, x)
					}
				}
			}
		}
		if len(ed) > 0 {
			out[f] = splice(b, ed)
			order = append(order, f)
		}
	}
	if len(order) == 0 {
		return nil, nil, errors.New("rien à changer")
	}
	return out, order, nil
}
