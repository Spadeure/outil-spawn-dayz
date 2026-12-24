package main

// Fabrication du dossier nomdumod_ce : objets, armes équipées, véhicules avec leurs pièces.

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Choice : ce que l'utilisateur choisit pour un mod.
type Choice struct {
	Rarity   string `json:"rarity"`   // rare, normal, frequent
	State    string `json:"state"`    // epave, use, pret
	Vehicles int    `json:"vehicles"` // nombre total sur la carte
	Mag      int    `json:"mag"`      // chance en %
	Optic    int    `json:"optic"`
	Author   bool   `json:"author"` // garder les quantités de l'auteur quand il y en a
}

type SlotCfg struct {
	Slot   string    `json:"slot"`
	Label  string    `json:"label"`
	Chance int       `json:"chance"` // %
	Items  []SlotOpt `json:"items"`
}
type SlotOpt struct {
	Name string `json:"name"`
	W    int    `json:"w"`   // poids, 0 = pas choisi
	Src  string `json:"src"` // mod d'origine
}

var engine = map[string]bool{"carbattery": true, "truckbattery": true, "sparkplug": true, "glowplug": true, "carradiator": true, "reflector_1_1": true, "reflector_2_1": true, "expansionhelicopterbattery": true, "expansionaircraftbattery": true, "expansionigniterplug": true, "expansionhydraulichoses": true}

func (l *Lib) modName(n string) string {
	if c := l.c[l.sec(n)][strings.ToLower(n)]; c != nil && c.mod != nil {
		return c.mod.Name
	}
	return "DayZ"
}

var slotFr = [][2]string{{"magazine", "Chargeur"}, {"optics", "Viseur"}, {"muzzle", "Embout de canon"}, {"suppressor", "Silencieux"}, {"flashlight", "Lampe"}, {"wrap", "Camouflage"}, {"buttstock", "Crosse"}, {"handguard", "Garde-main"}, {"bayonet", "Baïonnette"}, {"bipod", "Bipied"},
	{"carbattery", "Batterie"}, {"truckbattery", "Batterie de camion"}, {"sparkplug", "Bougie"}, {"glowplug", "Bougie de préchauffage"}, {"radiator", "Radiateur"}, {"reflector_1", "Phare gauche"}, {"reflector_2", "Phare droit"},
	{"doors_driver", "Porte conducteur"}, {"driverdoor", "Porte conducteur"}, {"doors_codriver", "Porte passager"}, {"codriverdoor", "Porte passager"}, {"doors_cargo1", "Porte arrière gauche"}, {"doors_cargo2", "Porte arrière droite"}, {"doors_cargo", "Porte de chargement"}, {"hood", "Capot"}, {"trunk", "Coffre"}, {"spare", "Roue de secours"}, {"wheel", "Roue"}, {"tent", "Bâche"}, {"number", "Plaque"}, {"canister", "Jerrican"}, {"back", "Sac"}, {"shoulder", "Arme rangée"}, {"melee", "Outil rangé"}, {"cassette", "Cassette"}, {"camonet", "Filet de camouflage"}, {"crate", "Caisse"}, {"battery", "Batterie"}, {"igniter", "Allumage"}, {"door", "Porte"}, {"light", "Lampe"}}

func slotLabel(s string) string {
	k := strings.ToLower(s)
	for _, x := range slotFr {
		if strings.Contains(k, x[0]) {
			if x[0] == "wheel" {
				if m := regexp.MustCompile(`(\d)_(\d)$`).FindStringSubmatch(k); m != nil {
					return "Roue " + m[1] + "-" + m[2]
				}
			}
			return x[1]
		}
	}
	return s
}

// slotsOf liste les emplacements d'une arme ou d'un véhicule et ce qui s'y monte, avec un réglage conseillé.
func (l *Lib) slotsOf(name string, ch Choice) []SlotCfg {
	sec, kind := l.sec(name), l.kind(name)
	src := l.modName(name)
	var out []SlotCfg
	if ch.State == "" {
		ch.State = "use"
	}
	if kind == "arme" {
		var o []SlotOpt
		for _, m := range l.val(sec, name, "magazines") {
			if l.one("cfgmagazines", m, "scope") == "2" {
				o = append(o, SlotOpt{l.proper(m), 1, l.modName(m)})
			}
		}
		if len(o) > 0 {
			out = append(out, SlotCfg{"magazine", "Chargeur", ch.Mag, o})
		}
	}
	base, best := strings.ToLower(name), strings.ToLower(name)
	for _, c := range l.chain(sec, name) {
		if strings.HasPrefix(best, c) {
			base = c
		}
	}
	suffix := strings.TrimPrefix(best, base)
	for _, sl := range l.val(sec, name, "attachments") {
		k := strings.ToLower(sl)
		var o []SlotOpt
		same := false
		for _, it := range l.slots[k] {
			if l.aside(it) != "" {
				continue
			}
			s := l.modName(it)
			same = same || s == src
			o = append(o, SlotOpt{it, 0, s})
		}
		if len(o) == 0 {
			continue
		}
		c := SlotCfg{Slot: sl, Label: slotLabel(sl), Items: o}
		pick := func(i int) { c.Items[i].W = 1 }
		if isVehKind[kind] {
			own := 0
			for _, x := range o {
				if l.kind(x.Name) == "piece" || engine[k] || strings.HasSuffix(k, "_tent") {
					own++
				}
			}
			if own == 0 {
				out = append(out, c) // coffre, bidon, sac : proposé, mais vide
				continue
			}
			bi, bs := 0, -1<<30 // la pièce de la même couleur, sinon la plus simple
			for i, x := range o {
				n := strings.ToLower(x.Name)
				sc := -len(n)
				if suffix != "" && strings.HasSuffix(n, suffix) {
					sc += 1000
				}
				if x.Src == src {
					sc += 500
				}
				if sc > bs {
					bi, bs = i, sc
				}
			}
			pick(bi)
			moving := engine[k]
			switch ch.State {
			case "pret":
				c.Chance = 100
			case "epave":
				c.Chance = 25
				if moving {
					c.Chance = 5
				}
			default:
				c.Chance = 65
				if moving {
					c.Chance = 35
				}
			}
		} else {
			for i := range o {
				if !same || o[i].Src == src || o[i].Src == "DayZ" {
					pick(i)
				}
			}
			switch {
			case strings.Contains(k, "optics"):
				c.Chance = ch.Optic
			case strings.Contains(k, "buttstock"), strings.Contains(k, "handguard"):
				c.Chance = 100
			case strings.Contains(k, "wrap"):
				c.Chance = 0
			case strings.Contains(k, "flashlight"):
				c.Chance = 15
			default:
				c.Chance = 10
			}
		}
		out = append(out, c)
	}
	return out
}

func blockOf(name string, cfg []SlotCfg, dmin, dmax float64, cargo []string) string {
	var b strings.Builder
	n := 0
	fmt.Fprintf(&b, "    <type name=\"%s\">\n", esc(name))
	if dmax >= 0 {
		fmt.Fprintf(&b, "        <damage min=\"%.2f\" max=\"%.2f\"/>\n", dmin, dmax)
		n++
	}
	for _, c := range cfg {
		tot := 0
		for _, i := range c.Items {
			tot += max(0, i.W)
		}
		if tot == 0 || c.Chance <= 0 {
			continue
		}
		n++
		fmt.Fprintf(&b, "        <attachments chance=\"%.2f\">\n", float64(min(c.Chance, 100))/100)
		for _, i := range c.Items {
			if i.W > 0 {
				fmt.Fprintf(&b, "            <item name=\"%s\" chance=\"%.2f\"/>\n", esc(i.Name), max(.01, float64(i.W)/float64(tot)))
			}
		}
		b.WriteString("        </attachments>\n")
	}
	for _, c := range cargo {
		fmt.Fprintf(&b, "        <cargo chance=\"1.00\">\n            <item name=\"%s\" chance=\"1.00\"/>\n        </cargo>\n", esc(c))
		n++
	}
	if n == 0 {
		return ""
	}
	b.WriteString("    </type>\n")
	return b.String()
}

func damageOf(kind, state string) (float64, float64) {
	if !isVehKind[kind] {
		return 0, -1
	}
	switch state {
	case "pret":
		return 0, .1
	case "epave":
		return .5, .85
	}
	return .15, .55
}

func (l *Lib) loadout(name string, ch Choice) string {
	if l.sec(name) == "" {
		return ""
	}
	k := l.kind(name)
	a, b := damageOf(k, ch.State)
	var cargo []string
	if isVehKind[k] && ch.State == "pret" {
		cargo = []string{"CanisterGasoline"}
	}
	return blockOf(l.proper(name), l.slotsOf(name, ch), a, b, cargo)
}

type profile struct {
	cat    string
	usage  []string
	value  []string
	nom    int
	budget int
	life   int
}

var profiles = map[string]profile{
	"arme":       {"weapons", []string{"Military"}, []string{"Tier3", "Tier4"}, 3, 120, 28800},
	"chargeur":   {"weapons", []string{"Military"}, []string{"Tier3", "Tier4"}, 6, 160, 14400},
	"munition":   {"weapons", []string{"Military", "Police"}, []string{"Tier2", "Tier3", "Tier4"}, 15, 200, 14400},
	"explosif":   {"explosives", []string{"Military"}, []string{"Tier3", "Tier4"}, 2, 60, 14400},
	"viseur":     {"weapons", []string{"Military"}, []string{"Tier3", "Tier4"}, 3, 80, 14400},
	"accessoire": {"weapons", []string{"Military"}, []string{"Tier3", "Tier4"}, 3, 80, 14400},
	"nourriture": {"food", []string{"Town", "Village"}, nil, 6, 350, 14400},
	"vetement":   {"clothes", []string{"Town", "Village"}, nil, 4, 250, 14400},
	"piece":      {"tools", []string{"Industrial", "Farm"}, nil, 1, 80, 28800},
	"objet":      {"tools", []string{"Industrial", "Town"}, nil, 3, 150, 14400},
}

// limits renvoie les noms autorisés par cfglimitsdefinition.xml.
func (s *Scanner) limits() map[string]map[string]bool {
	lim := map[string]map[string]bool{"category": {}, "tag": {}, "usage": {}, "value": {}}
	if f := s.load(s.m + "/cfglimitsdefinition.xml"); f != nil {
		for _, g := range []string{"categories", "tags", "usageflags", "valueflags"} {
			for _, b := range f.Doc.all(g) {
				for _, k := range b.Kids {
					if lim[k.Name] != nil {
						lim[k.Name][k.Attrs["name"]] = true
					}
				}
			}
		}
	}
	return lim
}

func typeBlock(name string, nom int, p profile, lim map[string]map[string]bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "    <type name=\"%s\">\n        <nominal>%d</nominal>\n        <lifetime>%d</lifetime>\n        <restock>0</restock>\n        <min>%d</min>\n        <quantmin>-1</quantmin>\n        <quantmax>-1</quantmax>\n        <cost>100</cost>\n        <flags count_in_cargo=\"0\" count_in_hoarder=\"0\" count_in_map=\"1\" count_in_player=\"0\" crafted=\"0\" deloot=\"0\"/>\n", esc(name), nom, p.life, (nom+1)/2)
	if lim["category"][p.cat] {
		fmt.Fprintf(&b, "        <category name=\"%s\"/>\n", p.cat)
	}
	for _, u := range p.usage {
		if lim["usage"][u] {
			fmt.Fprintf(&b, "        <usage name=\"%s\"/>\n", u)
		}
	}
	for _, v := range p.value {
		if lim["value"][v] {
			fmt.Fprintf(&b, "        <value name=\"%s\"/>\n", v)
		}
	}
	b.WriteString("    </type>\n")
	return b.String()
}

// authorBlock reprend le bloc de l'auteur en retirant ce que le serveur ne connaît pas.
func authorBlock(raw string, nom int, lim map[string]map[string]bool) string {
	d := parseDoc([]byte(raw))
	if !d.ok() {
		return ""
	}
	r := d.Roots[0]
	var ed []edit
	for _, k := range r.Kids {
		if s := lim[k.Name]; s != nil {
			if _, user := k.Attrs["user"]; !user && !s[k.Attrs["name"]] {
				ed = append(ed, d.wholeLine(k))
			}
		}
	}
	if nom >= 0 {
		ed = append(ed, d.setChild(r, "nominal", fmt.Sprint(nom)), d.setChild(r, "min", fmt.Sprint((nom+1)/2)))
	}
	return "    " + strings.TrimSpace(string(splice(d.Data, ed))) + "\n"
}

type ModItem struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Decl   bool   `json:"decl"`   // déjà dans les fichiers du serveur
	Aside  string `json:"aside"`  // raison de la mise de côté
	Author bool   `json:"author"` // réglage fourni par l'auteur
	Naked  bool   `json:"naked"`  // arme ou véhicule sans équipement prévu
	Event  bool   `json:"event"`  // véhicule déjà dans un événement
	Alt    string `json:"alt"`    // couleur laissée de côté : ce modèle apparaît déjà dans une autre
}

type ModInfo struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Slug    string         `json:"slug"`
	New     bool           `json:"new"`
	Total   int            `json:"total"`
	Missing int            `json:"missing"`
	Aside   int            `json:"aside"`
	Broken  int            `json:"broken"`
	Naked   int            `json:"naked"`
	VehOut  int            `json:"vehOut"`
	Kinds   map[string]int `json:"kinds"`
	Folder  string         `json:"folder"`
}

func (s *Scanner) spawnable() map[string]bool {
	if s.spMemo != nil {
		return s.spMemo
	}
	o := map[string]bool{}
	s.spMemo = o
	for _, f := range s.ceList("spawnabletypes", "cfgspawnabletypes.xml") {
		for _, t := range f.Doc.all("type") {
			o[strings.ToLower(t.Attrs["name"])] = true
		}
	}
	return o
}
func (s *Scanner) inEvents() map[string]bool {
	o := map[string]bool{}
	for n, e := range s.events {
		if n == "" || strings.HasPrefix(n, pseudo) {
			continue
		}
		for _, k := range e.kids {
			o[strings.ToLower(k.typ)] = true
		}
	}
	return o
}

func (s *Scanner) modItems(m *Mod) []ModItem {
	sp, ev := s.spawnable(), s.inEvents()
	var o []ModItem
	for _, n := range s.lib.public(m) {
		k := strings.ToLower(n)
		it := ModItem{Name: n, Kind: s.lib.kind(n), Decl: s.types[k] != nil, Aside: s.lib.aside(n), Author: s.lib.author[k] != "", Event: ev[k]}
		if it.Aside == "" {
			it.Aside = s.placed(n)
		}
		if s.refused[k] && it.Aside == "" {
			it.Aside = "déjà refusé par ton serveur : il est cassé dans le mod, l'ajouter ne servirait à rien"
		}
		it.Naked = (it.Kind == "arme" || isVehKind[it.Kind]) && !sp[k] && s.lib.equips(n)
		o = append(o, it)
	}
	var vs []string
	for _, e := range s.events {
		for _, k := range e.kids {
			vs = append(vs, k.typ)
		}
	}
	sort.Strings(vs)
	n := len(vs)
	for _, i := range o {
		if isVehKind[i.Kind] && !i.Event && i.Decl {
			vs = append(vs, i.Name)
		}
	}
	if len(vs) == n {
		return o
	}
	fam, has := s.families(vs), map[string]string{}
	for _, v := range vs[:n] {
		if f := fam[strings.ToLower(v)]; has[f] == "" {
			has[f] = v
		}
	}
	for j := range o {
		if i := &o[j]; isVehKind[i.Kind] && !i.Event && i.Decl {
			i.Alt = has[fam[strings.ToLower(i.Name)]]
		}
	}
	return o
}

func (s *Scanner) modInfo(m *Mod, isNew bool) ModInfo {
	i := ModInfo{ID: m.ID, Name: m.Name, Slug: m.Slug, New: isNew, Kinds: map[string]int{}, Folder: s.folderFor(m)}
	for _, x := range s.modItems(m) {
		i.Total++
		i.Kinds[x.Kind]++
		if x.Aside != "" {
			i.Aside++
			if strings.Contains(x.Aside, "3D") {
				i.Broken++
			}
			continue
		}
		if !x.Decl {
			i.Missing++
		}
		if x.Naked {
			i.Naked++
		}
		if isVehKind[x.Kind] && !x.Event && x.Alt == "" {
			i.VehOut++
		}
	}
	return i
}

// folderFor : le dossier _ce qui contient déjà ce mod, sinon un nouveau.
func (s *Scanner) folderFor(m *Mod) string {
	cnt := map[string]int{}
	for _, n := range s.lib.public(m) {
		if t := s.types[strings.ToLower(n)]; t != nil {
			if d := path.Dir(t.File); d != "db" && d != "." {
				cnt[d]++
			}
		}
	}
	best := ""
	for d, n := range cnt {
		if n > cnt[best] || n == cnt[best] && d < best {
			best = d
		}
	}
	if best != "" {
		return best
	}
	return m.Slug + "_ce"
}

// joinEvents ajoute des modèles aux groupes de véhicules d'un fichier déjà créé.
func joinEvents(old, add []byte) ([]byte, error) {
	d, x := parseDoc(old), parseDoc(add)
	if !d.ok() || !x.ok() {
		return nil, errors.New("fichier mal écrit")
	}
	by := map[string]*Node{}
	for _, e := range d.all("event") {
		by[e.Attrs["name"]] = e
	}
	var ed []edit
	for _, e := range x.all("event") {
		o, k := by[e.Attrs["name"]], e.kid("children")
		if k == nil {
			continue
		}
		if o == nil || o.kid("children") == nil {
			return nil, errors.New("le groupe " + e.Attrs["name"] + " n'y est pas, je préfère ne rien modifier. Envoie un export à Claude")
		}
		t := ""
		for _, c := range k.kids("child") {
			t += "            " + string(x.Data[c.Start:c.End]) + "\n"
		}
		ed = append(ed, d.appendTo(o.kid("children"), t))
	}
	return splice(old, ed), nil
}

// buildMod prépare tous les fichiers d'un mod, sans rien écrire.
func (s *Scanner) buildMod(get getter, m *Mod, ch Choice, only map[string]bool) (map[string][]byte, []string, []string, error) {
	lim := s.limits()
	rm := s.room()
	folder := s.folderFor(m)
	dir := s.m + "/" + folder
	var notes []string
	items := s.modItems(m)
	want := func(i ModItem) bool {
		if only != nil {
			return only[strings.ToLower(i.Name)]
		}
		return i.Aside == ""
	}
	count := map[string]int{}
	for _, i := range items {
		if want(i) && !i.Decl {
			count[i.Kind]++
		}
	}
	mul := map[string]float64{"rare": .5, "frequent": 2}[ch.Rarity]
	if mul == 0 {
		mul = 1
	}
	var ty, sp strings.Builder
	nt, ns, placed := 0, 0, 0
	var veh []string
	reVariant := regexp.MustCompile(`(?i)_(black|white|red|blue|green|yellow|camo\w*|rust\w*|grey|gray|beige|orange|brown|winter|zima)$`)
	for _, i := range items {
		if !want(i) {
			continue
		}
		k := strings.ToLower(i.Name)
		if !i.Decl {
			nt++
			p := profiles[i.Kind]
			nom := 0
			switch {
			case isVehKind[i.Kind]:
				p = profile{life: 3888000}
			case i.Kind == "piece":
				if ch.State != "pret" && !reVariant.MatchString(i.Name) {
					nom = 1
				}
			default:
				nom = max(1, min(int(float64(p.nom)*mul+.5), int(float64(p.budget)*mul)/max(1, count[i.Kind])))
			}
			block := ""
			if raw := s.lib.author[k]; raw != "" {
				if d := parseDoc([]byte(raw)); d.ok() {
					an := 0
					if c := d.Roots[0].kid("nominal"); c != nil {
						an = atoi(c.txt())
					}
					if ch.Author && an > 0 && !isVehKind[i.Kind] {
						nom = an
					}
					zone := len(d.Roots[0].kids("usage")) > 0
					if c := d.Roots[0].kid("category"); nom > 0 && c != nil && c.Attrs["name"] == "lootdispatch" && !rm.proxy[k] {
						zone = false // réservé aux épaves de DayZ : cette pièce ne serait jamais posée
					}
					if zone || nom == 0 {
						block = authorBlock(raw, nom, lim)
						if nom > 0 && !strings.Contains(block, "<usage") {
							block = ""
						}
					}
				}
			}
			if block == "" {
				block = typeBlock(i.Name, nom, p, lim)
			}
			placed += nom
			ty.WriteString(block)
		}
		if i.Naked {
			if b := s.lib.loadout(i.Name, ch); b != "" {
				sp.WriteString(b)
				ns++
			}
		}
		if isVehKind[i.Kind] && !i.Event && i.Alt == "" {
			veh = append(veh, i.Name)
		}
	}
	out := map[string][]byte{}
	var order []string
	const head = "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n"
	core := s.m + "/cfgeconomycore.xml"
	cb, err := get(core)
	if err != nil {
		return nil, nil, nil, err
	}
	changed := false
	put := func(name, root, typ, body string) error {
		p := dir + "/" + name
		full := head + "<!-- " + strings.ReplaceAll(m.Name, "--", "-") + " : cree par Lunarkade Loot -->\n<" + root + ">\n" + body + "</" + root + ">\n"
		if old, e := get(p); e == nil && len(old) > 0 { // déjà créé une première fois : on complète
			d := parseDoc(old)
			if !d.ok() {
				return errors.New(name + " est mal écrit")
			}
			full = string(splice(old, []edit{d.appendTo(d.Roots[0], body)}))
		}
		out[p] = []byte(full)
		order = append(order, p)
		nb, e := declare(cb, folder, name, typ)
		if e != nil {
			return e
		}
		if nb != nil {
			cb, changed = nb, true
		}
		return nil
	}
	if nt > 0 {
		if err := put(s.ownName(dir, m.Slug+"_types.xml"), "types", "types", ty.String()); err != nil {
			return nil, nil, nil, err
		}
		notes = append(notes, fmt.Sprintf("%s à déclarer, soit environ %d à trouver sur la carte", objs(nt), placed))
	}
	if ns > 0 {
		if err := put(s.ownName(dir, m.Slug+"_spawnabletypes.xml"), "spawnabletypes", "spawnabletypes", sp.String()); err != nil {
			return nil, nil, nil, err
		}
		notes = append(notes, fmt.Sprintf("équipement de %d arme(s) ou véhicule(s)", ns))
	}
	if len(veh) > 0 && ch.Vehicles > 0 {
		sb, err := get(s.m + "/cfgeventspawns.xml")
		if err != nil {
			return nil, nil, nil, err
		}
		safe := strings.ReplaceAll(m.Slug, "_", "")
		evx, spx, kept, nn, err := s.vehicleEvents(sb, strings.ToUpper(safe[:1])+safe[1:], veh, ch.Vehicles, s.lib.kind)
		notes = append(notes, nn...)
		if err != nil {
			notes = append(notes, "véhicules non placés : "+err.Error())
		} else {
			p := dir + "/" + s.ownName(dir, m.Slug+"_events.xml")
			if old, e := get(p); e == nil && len(old) > 0 {
				nw, e := joinEvents(old, evx)
				if e != nil {
					return nil, nil, nil, fmt.Errorf("%s : %w", path.Base(p), e)
				}
				evx, spx = nw, sb // les groupes existent déjà, avec leurs positions
			}
			out[p] = evx
			nb, e := declare(cb, folder, path.Base(p), "events")
			if e != nil {
				return nil, nil, nil, e
			}
			if nb != nil {
				cb, changed = nb, true
			}
			if string(spx) != string(sb) {
				out[s.m+"/cfgeventspawns.xml"] = spx
				order = append(order, s.m+"/cfgeventspawns.xml")
				notes = append(notes, fmt.Sprintf("%d modèle(s) de véhicules, %d au total sur la carte", len(kept), ch.Vehicles))
			} else {
				notes = append(notes, fmt.Sprintf("%d modèle(s) ajouté(s) aux groupes de véhicules existants, sans changer le nombre total", len(kept)))
			}
			order = append(order, p)
		}
	}
	if len(out) == 0 {
		return nil, nil, notes, errors.New("rien à ajouter pour ce mod")
	}
	if changed {
		out[core] = cb
		order = append(order, core)
	}
	return out, order, notes, nil
}

// --- Atelier : réglage d'un seul objet, dans un dossier à part ---

type Piece struct {
	Name    string    `json:"name"`
	Kind    string    `json:"kind"`
	Mod     string    `json:"mod"`
	Slots   []SlotCfg `json:"slots"`
	From    string    `json:"from"` // fichier d'où vient le réglage actuel
	Nominal int       `json:"nominal"`
	Usage   []string  `json:"usage"`
	Value   []string  `json:"value"`
	Usages  []string  `json:"usages"`
	Values  []string  `json:"values"`
	Aside   string    `json:"aside"`
	Decl    bool      `json:"decl"`
	State   string    `json:"state"`
	Event   bool      `json:"event"`
}

func keysOf(m map[string]bool) []string {
	var o []string
	for k := range m {
		o = append(o, k)
	}
	sort.Strings(o)
	return o
}

func (s *Scanner) piece(name string) (*Piece, error) {
	l := s.lib
	if l == nil || l.sec(name) == "" {
		return nil, errors.New("Cet objet n'est dans aucun mod chargé par le serveur.")
	}
	k := strings.ToLower(name)
	lim := s.limits()
	p := &Piece{Name: l.proper(name), Kind: l.kind(name), Mod: l.modName(name), Aside: l.aside(name), Usages: keysOf(lim["usage"]), Values: keysOf(lim["value"]), State: "garder", Event: s.inEvents()[k]}
	p.Slots = l.slotsOf(name, Choice{Mag: 50, Optic: 25, State: "use"})
	if t := s.types[k]; t != nil {
		p.Decl, p.Nominal, p.Usage, p.Value = true, t.Nominal, t.Usage, t.Value
	}
	var cur *Node
	for _, f := range s.ceList("spawnabletypes", "cfgspawnabletypes.xml") {
		for _, t := range f.Doc.all("type") {
			if strings.EqualFold(t.Attrs["name"], name) && len(t.kids("attachments")) > 0 {
				cur, p.From = t, strings.TrimPrefix(f.Path, s.m+"/")
			}
		}
	}
	if cur == nil {
		return p, nil
	}
	// on reporte le réglage actuel du serveur sur les emplacements
	for i := range p.Slots {
		p.Slots[i].Chance = 0
		for j := range p.Slots[i].Items {
			p.Slots[i].Items[j].W = 0
		}
	}
	used := map[int]bool{}
	for _, a := range cur.kids("attachments") {
		if a.Attrs["preset"] != "" {
			continue
		}
		cf := func(x string) float64 { var f float64; fmt.Sscanf(x, "%g", &f); return f }
		ch := cf(a.Attrs["chance"])
		its := a.kids("item")
		for i := range p.Slots {
			hit := 0
			for j := range p.Slots[i].Items {
				for _, it := range its {
					if strings.EqualFold(it.Attrs["name"], p.Slots[i].Items[j].Name) {
						hit++
					}
				}
			}
			if used[i] || hit == 0 {
				continue
			}
			used[i] = true
			c := ch
			if len(its) == 1 {
				c *= cf(its[0].Attrs["chance"])
			}
			p.Slots[i].Chance = int(c*100 + .5)
			for j := range p.Slots[i].Items {
				for _, it := range its {
					if strings.EqualFold(it.Attrs["name"], p.Slots[i].Items[j].Name) {
						p.Slots[i].Items[j].W = max(1, int(cf(it.Attrs["chance"])*100+.5))
						if len(its) == 1 {
							p.Slots[i].Items[j].W = 1
						}
					}
				}
			}
			break
		}
	}
	return p, nil
}

// Jusqu'à la 0.6.1, nos fichiers commençaient par « stryx_ ». Ceux qui existent gardent leur nom,
// sinon le même réglage serait écrit deux fois ; les nouveaux commencent par « lunarkade_ ».
const ownPrefix, oldPrefix = "lunarkade_", "stryx_"

func (s *Scanner) ownName(dir, rest string) string {
	if ok, _, _ := s.find(dir, oldPrefix+rest); ok {
		return oldPrefix + rest
	}
	return ownPrefix + rest
}

func (s *Scanner) ownDir() string {
	if ok, _, i := s.find(s.m, oldPrefix+"ce"); ok || i.Dir {
		return oldPrefix + "ce"
	}
	return ownPrefix + "ce"
}

func (s *Scanner) buildPiece(get getter, p *Piece) (map[string][]byte, []string, error) {
	if s.lib == nil || s.lib.sec(p.Name) == "" {
		return nil, nil, errors.New("objet inconnu")
	}
	for i := range p.Slots {
		for _, x := range p.Slots[i].Items {
			if s.lib.sec(x.Name) == "" {
				return nil, nil, errors.New("pièce inconnue : " + x.Name)
			}
		}
	}
	core := s.m + "/cfgeconomycore.xml"
	cb, err := get(core)
	if err != nil {
		return nil, nil, err
	}
	out := map[string][]byte{}
	var order []string
	changed := false
	put := func(file, root, typ, block string) error {
		fp := s.m + "/" + s.ownDir() + "/" + file
		old, e := get(fp)
		if e != nil || len(old) == 0 {
			old = []byte("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n<!-- Reglages faits dans l'atelier de Lunarkade Loot -->\n<" + root + ">\n</" + root + ">\n")
		}
		d := parseDoc(old)
		if !d.ok() {
			return errors.New(file + " est mal écrit")
		}
		var ed []edit
		for _, t := range d.all("type") {
			if strings.EqualFold(t.Attrs["name"], p.Name) {
				ed = append(ed, d.wholeLine(t))
			}
		}
		ed = append(ed, d.appendTo(d.Roots[0], block))
		out[fp] = splice(old, ed)
		order = append(order, fp)
		nb, e := declare(cb, s.ownDir(), file, typ)
		if e == nil && nb != nil {
			cb, changed = nb, true
		}
		return e
	}
	kind := s.lib.kind(p.Name)
	if kind == "arme" || isVehKind[kind] {
		a, b := 0.0, -1.0
		var cargo []string
		if p.State != "garder" {
			a, b = damageOf(kind, p.State)
			if p.State == "pret" && isVehKind[kind] {
				cargo = []string{"CanisterGasoline"}
			}
		}
		bl := blockOf(p.Name, p.Slots, a, b, cargo)
		if bl == "" { // tout enlever : un groupe vide remplace l'ancien réglage
			bl = "    <type name=\"" + esc(p.Name) + "\">\n        <attachments chance=\"0.00\">\n        </attachments>\n    </type>\n"
		}
		if err := put("atelier_spawnabletypes.xml", "spawnabletypes", "spawnabletypes", bl); err != nil {
			return nil, nil, err
		}
	}
	if !isVehKind[kind] {
		pr := profiles[kind]
		var us, vs []string
		lim := s.limits()
		for _, u := range p.Usage {
			if lim["usage"][u] {
				us = append(us, u)
			}
		}
		for _, v := range p.Value {
			if lim["value"][v] {
				vs = append(vs, v)
			}
		}
		pr.usage, pr.value = us, vs
		if t := s.types[strings.ToLower(p.Name)]; t != nil && t.Cat != "" {
			pr.cat = t.Cat
		}
		nom := min(max(p.Nominal, 0), 500)
		full := typeBlock(p.Name, nom, pr, lim)
		if s.types[strings.ToLower(p.Name)] != nil { // déjà déclaré : on ne change que l'essentiel
			var b strings.Builder
			fmt.Fprintf(&b, "    <type name=\"%s\">\n        <nominal>%d</nominal>\n        <min>%d</min>\n", esc(p.Name), nom, (nom+1)/2)
			for _, u := range us {
				fmt.Fprintf(&b, "        <usage name=\"%s\"/>\n", u)
			}
			for _, v := range vs {
				fmt.Fprintf(&b, "        <value name=\"%s\"/>\n", v)
			}
			full = b.String() + "    </type>\n"
		}
		if err := put("atelier_types.xml", "types", "types", full); err != nil {
			return nil, nil, err
		}
	}
	if changed {
		out[core] = cb
		order = append(order, core)
	}
	return out, order, nil
}

type Found struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Mod  string `json:"mod"`
}

// search cherche dans tout ce qui existe, déclaré ou non.
func (l *Lib) search(q, kind string) []Found {
	q = strings.ToLower(strings.TrimSpace(q))
	o := []Found{}
	for _, sec := range []string{"cfgweapons", "cfgvehicles", "cfgmagazines"} {
		for k, c := range l.c[sec] {
			if !strings.Contains(k, q) || l.one(sec, k, "scope") != "2" {
				continue
			}
			kd := l.kind(k)
			if kd == "" || kind == "vehicule" && !isVehKind[kd] || kind != "" && kind != "vehicule" && kd != kind || l.aside(k) != "" {
				continue
			}
			o = append(o, Found{c.Name, kd, l.modName(k)})
		}
	}
	sort.Slice(o, func(a, b int) bool {
		x, y := o[a].Mod == "DayZ", o[b].Mod == "DayZ"
		if x != y {
			return y
		}
		return strings.ToLower(o[a].Name) < strings.ToLower(o[b].Name)
	})
	if len(o) > 300 {
		o = o[:300]
	}
	return o
}
