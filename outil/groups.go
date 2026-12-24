package main

// Pannes trouvées sur de vrais serveurs : événements au nom mal écrit, fichiers sans bloc principal.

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

type Ask struct {
	Label string `json:"label"`
	Def   int    `json:"def"`
	Min   int    `json:"min"`
	Max   int    `json:"max"`
}

type getter func(p string) ([]byte, error)

var (
	reMoto  = regexp.MustCompile(`(?i)moto|bike|harley|jawa|izh_|ural_m|dnepr|atv|buran|vino_|moped|scooter|quad`)
	reTrack = regexp.MustCompile(`(?i)btr|brdm|mtlb|t_34|bmp|tank|artillery`)
	reHeavy = regexp.MustCompile(`(?i)btr|brdm|mtlb|t_34|bmp|tank|artillery|zil|kamaz|kraz|ural_|gaz_?(66|51|53|33081)|liaz|paz_|kavz|kubang|tractor|zis|blitz|uaz_33094|truck|bus|matador|vbl|scout`)
	rePart  = regexp.MustCompile(`(?i)^(doors_(driver|codriver|cargo\d+|hood\d*|trunk\d*)|tent)$`)
	reOld   = regexp.MustCompile(`(?i)mercedes_g4|opel_blitz|willys|t_34|m3a1|m4_tractor|zis5|aec_matador`)
	reDecl  = regexp.MustCompile(`<\?xml[^>]*\?>`)
	reTName = regexp.MustCompile(`<type\s+name\s*=\s*"([^"]+)"`)
)

const pseudo = "\x00" // préfixe des lignes qui représentent tout un fichier

// brokenEvents repère les <event><name>X</name>, que DayZ n'accepte pas : il faut <event name="X">.
func (s *Scanner) brokenEvents() {
	for _, f := range s.ceList("events", "db/events.xml") {
		if !f.Doc.ok() {
			continue
		}
		var models, names []string
		line, n := 0, 0
		seen := map[string]bool{}
		for _, e := range f.Doc.all("event") {
			if e.Attrs["name"] != "" {
				continue
			}
			n++
			if line == 0 {
				line = f.Doc.line(e)
			}
			if k := e.kid("name"); k != nil {
				names = append(names, k.txt())
			}
			if k := e.kid("children"); k != nil {
				for _, c := range k.kids("child") {
					if t := c.Attrs["type"]; t != "" && !seen[strings.ToLower(t)] {
						seen[strings.ToLower(t)] = true
						models = append(models, t)
					}
				}
			}
		}
		if n == 0 {
			continue
		}
		ie, left := s.inEvents(), 0
		for _, m := range models {
			if !ie[strings.ToLower(m)] {
				left++
			}
		}
		if left == 0 { // vieux fichier : tous ses véhicules sont déjà placés ailleurs
			continue
		}
		rel := strings.TrimPrefix(f.Path, s.m+"/")
		mod := strings.TrimSuffix(strings.Split(rel, "/")[0], "_ce")
		if mod != "" {
			mod = strings.ToUpper(mod[:1]) + mod[1:]
		}
		ev := &event{name: pseudo + rel, f: map[string]field{}, lastFile: f.Path, line: line}
		for _, m := range models {
			ev.kids = append(ev.kids, child{typ: m, file: f.Path})
		}
		s.events[ev.name] = ev
		s.rep.Vehicles = append(s.rep.Vehicles, &Vehicle{Event: ev.name, Label: fmt.Sprintf("%s (%d véhicules)", mod, len(models)), Models: models, Unknown: []string{}, Nominal: n, Verdict: "ko", File: rel, Reasons: []string{"événements mal écrits, ignorés par le serveur"}})
		is := &Issue{Sev: "erreur", Title: fmt.Sprintf("%s (%d véhicules) : le serveur ignore tout le fichier", mod, len(models)), File: f.Path, Line: line, Vehicle: true, Items: models,
			Why: "Le nom est écrit sur sa propre ligne (<name>…</name>). DayZ l'attend dans la balise : <event name=\"…\">. Sans ça, il lit le fichier sans erreur visible, mais n'en retient rien."}
		if len(names) == n && n <= 15 {
			is.How = "Remettre chaque nom à sa place."
			is.FixText, is.Auto = "Réécrire les noms comme DayZ les attend.", true
			is.fix = onDoc(func(d *Doc) ([]edit, error) {
				var ed []edit
				for _, e := range d.all("event") {
					if k := e.kid("name"); e.Attrs["name"] == "" && k != nil {
						x, _ := d.setAttr(e, "name", k.txt())
						ed = append(ed, x, d.wholeLine(k))
					}
				}
				return ed, nil
			})
		} else {
			is.How = fmt.Sprintf("Réparer seulement les noms ne suffit pas : il y a un événement par modèle, donc %d véhicules en plus sur la carte, sans aucune position. Mieux vaut trois groupes (voitures, camions et blindés, motos), avec un nombre total raisonnable et un modèle tiré au hasard.", n)
			is.FixText = "Créer les groupes, leurs positions et leurs pièces (roues, portes, batterie), sans les modèles inconnus du serveur."
			is.Ask = &Ask{"Combien de véhicules " + mod + " veux-tu en tout sur la carte ?", 40, 3, 120}
			fp := f.Path
			is.multi = func(get getter, total int) (map[string][]byte, []string, error) {
				return s.regroup(get, fp, mod, models, total)
			}
		}
		s.add(is)
	}
}

// vehicleEvents range les modèles par groupes et prépare events.xml et les positions.
func (s *Scanner) vehicleEvents(sb []byte, safe string, models []string, total int, kindOf func(string) string) (evx []byte, spx []byte, kept, notes []string, err error) {
	type grp struct {
		id     string
		share  float64
		donors []string
		list   []string
	}
	groups := []*grp{
		{id: "Voitures", share: .5, donors: []string{"VehicleCivilianSedan", "VehicleSedan02", "VehicleHatchback02", "VehicleOffroadHatchback"}},
		{id: "Camions", share: .3, donors: []string{"VehicleTruck01", "VehicleOffroad02"}},
		{id: "Motos", share: .2, donors: []string{"VehicleMotorbike", "VehicleOffroadHatchback"}},
		{id: "Bateaux", share: .2, donors: []string{"VehicleBoat", "VehicleZodiacBoat"}},
		{id: "Helicos", share: .1, donors: []string{"VehicleUh1hHelicopter", "VehicleMH6Helicopter", "VehicleMerlinHelicopter", "VehicleGyroHelicopter"}},
	}
	placed := s.inEvents()
	for _, m := range models {
		if s.unknown[strings.ToLower(m)] || placed[strings.ToLower(m)] {
			continue
		}
		g, k := 0, ""
		if kindOf != nil {
			k = kindOf(m)
		}
		switch {
		case k == "bateau" || k == "" && (reBoat.MatchString(m) || strings.Contains(strings.ToLower(m), "jet_ski")):
			g = 3
		case k == "helico" || k == "" && reAir.MatchString(m):
			g = 4
		case reMoto.MatchString(m):
			g = 2
		case reHeavy.MatchString(m):
			g = 1
		}
		groups[g].list = append(groups[g].list, m)
	}
	sd := parseDoc(sb)
	if !sd.ok() || sd.Roots[0].Name != "eventposdef" {
		return nil, nil, nil, nil, errors.New("cfgeventspawns.xml est mal écrit, corrige-le d'abord")
	}
	by := map[string][]*Node{}
	for _, e := range sd.all("event") {
		by[e.Attrs["name"]] = append(by[e.Attrs["name"]], e)
	}
	posOf := map[*grp]string{}
	npos := map[*grp]int{}
	sum := 0.0
	for _, g := range groups {
		if len(g.list) == 0 {
			continue
		}
		seen := map[string]bool{}
		var pp strings.Builder
		for _, dn := range g.donors {
			if g.id == "Motos" && len(seen) > 20 {
				break
			}
			for _, b := range by[dn] {
				for _, p := range b.kids("pos") {
					x, _ := strconv.ParseFloat(strings.TrimSpace(p.Attrs["x"]), 64)
					z, _ := strconv.ParseFloat(strings.TrimSpace(p.Attrs["z"]), 64)
					k := fmt.Sprintf("%.0f/%.0f", x, z)
					if !seen[k] && x > 0 && z > 0 {
						seen[k] = true
						pp.WriteString("\t\t" + string(sd.Data[p.Start:p.End]) + "\n")
					}
				}
			}
		}
		if len(seen) == 0 {
			notes = append(notes, fmt.Sprintf("%s laissés de côté (%d) : aucune position connue pour eux sur cette carte", g.id, len(g.list)))
			g.list = nil
			continue
		}
		posOf[g], npos[g] = pp.String(), len(seen)
		sum += g.share
	}
	if sum == 0 {
		return nil, nil, nil, notes, errors.New("aucun véhicule à placer : soit le serveur ne connaît pas ces modèles, soit je ne trouve aucune position à réutiliser")
	}
	var ev, ps strings.Builder
	ev.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n<!-- Cree par Lunarkade Loot -->\n<events>\n")
	var ed []edit
	for _, g := range groups {
		if len(g.list) == 0 {
			continue
		}
		name := "Vehicle" + safe + "_" + g.id
		for _, old := range by[name] {
			ed = append(ed, sd.wholeLine(old))
		}
		n := max(1, int(math.Round(float64(total)*g.share/sum)))
		n = min(n, npos[g], len(g.list)*3)
		per := max(1, (n+len(g.list)-1)/len(g.list)+1)
		fmt.Fprintf(&ps, "\t<event name=\"%s\">\n%s\t</event>\n", name, posOf[g])
		fmt.Fprintf(&ev, "    <event name=\"%s\">\n        <nominal>%d</nominal>\n        <min>%d</min>\n        <max>%d</max>\n        <lifetime>300</lifetime>\n        <restock>0</restock>\n        <saferadius>500</saferadius>\n        <distanceradius>500</distanceradius>\n        <cleanupradius>200</cleanupradius>\n        <flags deletable=\"0\" init_random=\"0\" remove_damaged=\"1\"/>\n        <position>fixed</position>\n        <limit>mixed</limit>\n        <active>1</active>\n        <children>\n", name, n, max(1, n*2/3), n+max(1, n/4))
		for _, m := range g.list {
			fmt.Fprintf(&ev, "            <child lootmax=\"0\" lootmin=\"0\" max=\"%d\" min=\"0\" type=\"%s\"/>\n", per, esc(m))
			kept = append(kept, m)
		}
		ev.WriteString("        </children>\n    </event>\n")
	}
	ev.WriteString("</events>\n")
	ed = append(ed, sd.appendTo(sd.Roots[0], ps.String()))
	return []byte(ev.String()), splice(sb, ed), kept, notes, nil
}

func (s *Scanner) regroup(get getter, fp, mod string, models []string, total int) (map[string][]byte, []string, error) {
	core, spawns := s.m+"/cfgeconomycore.xml", s.m+"/cfgeventspawns.xml"
	sb, err := get(spawns)
	if err != nil {
		return nil, nil, err
	}
	evx, spx, kept, _, err := s.vehicleEvents(sb, reBad.ReplaceAllString(mod, ""), models, total, nil)
	if err != nil {
		return nil, nil, err
	}
	out := map[string][]byte{fp: evx, spawns: spx}
	order := []string{spawns}
	// pièces
	have := map[string]bool{}
	for _, f := range s.ceList("spawnabletypes", "cfgspawnabletypes.xml") {
		for _, t := range f.Doc.all("type") {
			have[strings.ToLower(t.Attrs["name"])] = true
		}
	}
	var sp strings.Builder
	sp.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n<!-- Pieces des vehicules, cree par Lunarkade Loot -->\n<spawnabletypes>\n")
	np := 0
	for _, m := range kept {
		b := s.partsFor(m)
		if s.lib != nil {
			if x := s.lib.loadout(m, Choice{State: "use"}); x != "" {
				b = x
			}
		}
		if b != "" && !have[strings.ToLower(m)] {
			sp.WriteString(b)
			np++
		}
	}
	sp.WriteString("</spawnabletypes>\n")
	folder := path.Dir(fp)
	if np > 0 && folder != s.m+"/db" {
		pf := folder + "/" + s.ownName(folder, "pieces_vehicules.xml")
		out[pf] = []byte(sp.String())
		order = append(order, pf)
		cb, err := get(core)
		if err != nil {
			return nil, nil, err
		}
		nb, err := declare(cb, strings.TrimPrefix(folder, s.m+"/"), path.Base(pf), "spawnabletypes")
		if err != nil {
			return nil, nil, err
		}
		if nb != nil {
			out[core] = nb
			order = append(order, core)
		}
	}
	return out, append(order, fp), nil
}

// declare ajoute un fichier dans cfgeconomycore.xml ; nil s'il y est déjà.
func declare(b []byte, folder, name, typ string) ([]byte, error) {
	d := parseDoc(b)
	if !d.ok() {
		return nil, errors.New("cfgeconomycore.xml est mal écrit, corrige-le d'abord")
	}
	line := "\t<file name=\"" + esc(name) + "\" type=\"" + typ + "\" />\n\t"
	for _, c := range d.all("ce") {
		if strings.Trim(c.Attrs["folder"], "/") == folder {
			for _, k := range c.kids("file") {
				if k.Attrs["name"] == name {
					return nil, nil
				}
			}
			return splice(b, []edit{d.appendTo(c, line)}), nil
		}
	}
	return splice(b, []edit{d.appendTo(d.Roots[0], "\t<ce folder=\""+esc(folder)+"\">\n\t"+line+"</ce>\n")}), nil
}

// partsFor devine les pièces d'un véhicule d'après les noms présents dans les fichiers types du mod.
// Une pièce qui ne va pas sur le véhicule n'est simplement pas montée.
func (s *Scanner) partsFor(m string) string {
	base, suffix := m, ""
	for s.types[strings.ToLower(base+"_wheel")] == nil {
		i := strings.LastIndex(base, "_")
		if i <= 0 {
			base = ""
			break
		}
		base = base[:i]
	}
	if base != "" {
		suffix = m[len(base):]
	} else { // UAZ_27722_red n'a pas UAZ_27722_wheel, mais UAZ_27722_mchs_wheel : on prend le cousin le plus proche
		best := 6
		var ks []string
		for k := range s.types {
			if strings.HasSuffix(k, "_wheel") && !s.unknown[k] {
				ks = append(ks, k)
			}
		}
		sort.Strings(ks)
		for _, k := range ks {
			n, lm := 0, strings.ToLower(m)
			for n < len(k) && n < len(lm) && k[n] == lm[n] {
				n++
			}
			if n > best {
				best, base = n, s.types[k].Name[:len(k)-len("_wheel")]
			}
		}
		if base == "" {
			return ""
		}
	}
	lb := strings.ToLower(base) + "_"
	var slots []string
	for k, it := range s.types {
		if strings.HasPrefix(k, lb) && rePart.MatchString(k[len(lb):]) && !s.unknown[k] {
			slots = append(slots, it.Name)
		}
	}
	sort.Strings(slots)
	var b strings.Builder
	fmt.Fprintf(&b, "    <type name=\"%s\">\n", esc(m))
	add := func(item, chance string) {
		fmt.Fprintf(&b, "        <attachments chance=\"1.00\">\n            <item name=\"%s\" chance=\"%s\"/>\n        </attachments>\n", esc(item), chance)
	}
	heavy, moto := reHeavy.MatchString(m) && !reMoto.MatchString(m), reMoto.MatchString(m)
	common := []string{"CarBattery", "SparkPlug", "HeadlightH7"}
	if !moto {
		common = append(common, "HeadlightH7", "CarRadiator")
	}
	if heavy {
		common = append(common, "TruckBattery", "GlowPlug")
	}
	for _, c := range common {
		add(c, "0.30")
	}
	for _, p := range slots {
		if v := s.types[strings.ToLower(p+suffix)]; suffix != "" && v != nil && !s.unknown[strings.ToLower(p+suffix)] {
			p = v.Name
		}
		add(p, "0.60")
	}
	w, dbl := s.types[lb+"wheel"], s.types[lb+"wheeldouble"]
	n := 5
	switch {
	case dbl != nil && !s.unknown[lb+"wheeldouble"]:
		n = 2
		for i := 0; i < 4; i++ {
			add(dbl.Name, "0.60")
		}
	case reTrack.MatchString(m):
		n = 12
	case heavy:
		n = 7
	case moto:
		n = 4
	}
	if !s.unknown[lb+"wheel"] {
		for i := 0; i < n; i++ {
			add(w.Name, "0.60")
		}
	}
	b.WriteString("    </type>\n")
	return b.String()
}

// wrap ajoute le bloc principal manquant autour d'une liste de <type>.
func wrap(b []byte) ([]byte, string) {
	t := reDecl.ReplaceAllString(strings.TrimPrefix(string(b), "\xef\xbb\xbf"), "")
	if len(reTName.FindAllStringIndex(t, 3)) == 0 {
		return nil, ""
	}
	i := strings.Index(t, "<")
	t = t[i:]
	for _, r := range []string{"types", "spawnabletypes"} {
		if !strings.Contains(t, "<"+r+">") {
			t = strings.ReplaceAll(t, "</"+r+">", "")
		}
	}
	root := "types"
	if !strings.Contains(t, "<nominal>") && !strings.Contains(t, "<lifetime>") && (strings.Contains(t, "<attachments") || strings.Contains(t, "<cargo") || strings.Contains(t, "<hoarder")) {
		root = "spawnabletypes"
	}
	o := []byte("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n<" + root + ">\n" + strings.TrimSpace(t) + "\n</" + root + ">\n")
	d := parseDoc(o)
	if !d.ok() || len(d.Roots) != 1 {
		return nil, ""
	}
	for _, k := range d.Roots[0].Kids {
		if k.Name != "type" {
			return nil, ""
		}
	}
	return o, root
}

// unwrapped cherche dans les dossiers de mods les listes d'objets sans bloc principal, donc jamais lues.
func (s *Scanner) unwrapped() {
	known := map[string]map[string]bool{"types": {}, "spawnabletypes": {}}
	read := map[string]bool{}
	for k, base := range map[string]string{"types": "db/types.xml", "spawnabletypes": "cfgspawnabletypes.xml"} {
		for _, f := range s.ceList(k, base) {
			read[f.Path] = true
			for _, t := range f.Doc.all("type") {
				known[k][strings.ToLower(t.Attrs["name"])] = true
			}
		}
	}
	var fs []*File
	for p, f := range s.files {
		if f != nil && !read[p] && strings.Count(strings.TrimPrefix(p, s.m+"/"), "/") == 1 && !strings.HasPrefix(p, s.m+"/db/") && (!f.Doc.ok() || f.Doc.Roots[0].Name == "type") {
			fs = append(fs, f)
		}
	}
	sort.Slice(fs, func(a, b int) bool { return len(fs[a].Data) > len(fs[b].Data) })
	for _, f := range fs {
		o, root := wrap(f.Data)
		if o == nil {
			continue
		}
		var fresh []string
		spawns := 0
		all := parseDoc(o).all("type")
		for _, t := range all {
			n := t.Attrs["name"]
			if !known[root][strings.ToLower(n)] {
				known[root][strings.ToLower(n)] = true
				fresh = append(fresh, n)
				if k := t.kid("nominal"); k != nil && atoi(k.txt()) > 0 {
					spawns++
				}
			}
		}
		if len(fresh)*10 < len(all) { // vieille copie : presque tout est déjà déclaré ailleurs, la déclarer écraserait les bons réglages
			continue
		}
		rel := strings.TrimPrefix(f.Path, s.m+"/")
		is := &Issue{Sev: "attention", Title: fmt.Sprintf("%s n'est pas utilisé par le serveur (%s)", rel, objs(len(fresh))), File: f.Path, Items: fresh,
			How: "Ajouter le bloc <" + root + "> autour de la liste, puis déclarer le fichier.", FixText: "Ajouter le bloc manquant et déclarer le fichier dans cfgeconomycore.xml."}
		if root == "spawnabletypes" {
			is.Why = "Ce fichier dit quels accessoires (chargeur, lunette) vont sur les armes. Il lui manque le bloc principal <spawnabletypes> et il n'est pas déclaré : ces armes apparaissent donc nues."
		} else if spawns*20 < len(fresh) {
			is.Sev = "conseil"
			is.Why = fmt.Sprintf("Il manque le bloc principal <types> et le fichier n'est pas déclaré. L'effet est faible : %d objet(s) seulement ont une quantité au-dessus de 0. Si tu veux trouver les autres au sol, il faudra aussi leur donner une quantité.", spawns)
		} else {
			is.Why = "Il manque le bloc principal <types> et le fichier n'est pas déclaré : aucun de ces objets n'apparaît tout seul."
		}
		fp, core := f.Path, s.m+"/cfgeconomycore.xml"
		is.multi = func(get getter, _ int) (map[string][]byte, []string, error) {
			b, err := get(fp)
			if err != nil {
				return nil, nil, err
			}
			o, root := wrap(b)
			if o == nil {
				return nil, nil, errors.New("le fichier a changé, relance l'analyse")
			}
			c, err := get(core)
			if err != nil {
				return nil, nil, err
			}
			nb, err := declare(c, path.Dir(rel), path.Base(rel), root)
			if err != nil {
				return nil, nil, err
			}
			out, order := map[string][]byte{fp: o}, []string{fp}
			if nb != nil {
				out[core] = nb
				order = append(order, core)
			}
			return out, order, nil
		}
		s.add(is)
	}
}
