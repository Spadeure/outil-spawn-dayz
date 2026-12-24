package main

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func objs(n int) string {
	if n > 1 {
		return fmt.Sprintf("%d objets", n)
	}
	return "1 objet"
}
func atoi(x string) int { n, _ := strconv.Atoi(strings.TrimSpace(x)); return n }

// near trouve le nom connu le plus proche (faute de frappe).
func nearest(x string, known map[string]bool) string {
	best, bd := "", 3
	for k := range known {
		if d := lev(strings.ToLower(x), strings.ToLower(k)); d < bd && d < len(k)/2 || d == bd && best != "" && k < best {
			best, bd = k, d
		}
	}
	return best
}
func lev(a, b string) int {
	p := make([]int, len(b)+1)
	for j := range p {
		p[j] = j
	}
	for i := 1; i <= len(a); i++ {
		prev := p[0]
		p[0] = i
		for j := 1; j <= len(b); j++ {
			c := prev
			if a[i-1] != b[j-1] {
				c++
			}
			prev = p[j]
			p[j] = min(c, p[j]+1, p[j-1]+1)
		}
	}
	return p[len(b)]
}

func (s *Scanner) readTypes() {
	lim := map[string]map[string]bool{"category": {}, "tag": {}, "usage": {}, "value": {}}
	user := map[string]map[string]bool{"usage": {}, "value": {}}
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
	if f := s.load(s.m + "/cfglimitsdefinitionuser.xml"); f != nil {
		for g, k := range map[string]string{"usageflags": "usage", "valueflags": "value"} {
			for _, b := range f.Doc.all(g) {
				for _, u := range b.kids("user") {
					user[k][u.Attrs["name"]] = true
				}
			}
		}
	}
	fr := map[string]string{"category": "Catégorie inconnue", "tag": "Étiquette inconnue", "usage": "Zone inconnue", "value": "Palier inconnu"}
	for _, f := range s.ceList("types", "db/types.xml") {
		if f.Doc.Err != "" {
			continue
		}
		type bad struct{ kind, attr, val string }
		bads := map[bad][]string{}
		blines := map[bad]int{}
		var order []bad
		seen := map[string]bool{}
		var dup, minmax, nan []string
		dupLine, mmLine, nanLine := 0, 0, 0
		for _, t := range f.Doc.all("type") {
			name := t.Attrs["name"]
			key := strings.ToLower(name)
			if seen[key] {
				dup = append(dup, name)
				if dupLine == 0 {
					dupLine = f.Doc.line(t)
				}
			}
			seen[key] = true
			it := s.types[key]
			if it == nil {
				it = &Item{Name: name}
				s.types[key] = it
			}
			it.File = strings.TrimPrefix(f.Path, s.m+"/")
			for _, k := range []string{"nominal", "min"} {
				c := t.kid(k)
				if c == nil {
					continue
				}
				v, err := strconv.Atoi(c.txt())
				if err != nil {
					nan = append(nan, name)
					if nanLine == 0 {
						nanLine = f.Doc.line(c)
					}
				}
				if k == "nominal" {
					it.Nominal = v
				} else {
					it.Min = v
				}
			}
			if it.Nominal > 0 && it.Min > it.Nominal {
				minmax = append(minmax, name)
				if mmLine == 0 {
					mmLine = f.Doc.line(t)
				}
			}
			if fl := t.kid("flags"); fl != nil {
				it.crafted, it.deloot = fl.Attrs["crafted"] == "1", fl.Attrs["deloot"] == "1"
			}
			first := map[string]bool{}
			for _, k := range t.Kids {
				if lim[k.Name] == nil {
					continue
				}
				if !first[k.Name] {
					first[k.Name] = true
					switch k.Name {
					case "usage":
						it.Usage = nil
					case "value":
						it.Value = nil
					}
				}
				attr, v, set := "name", k.Attrs["name"], lim[k.Name]
				if u, ok := k.Attrs["user"]; ok && user[k.Name] != nil {
					attr, v, set = "user", u, user[k.Name]
				}
				switch k.Name {
				case "category":
					it.Cat = v
				case "usage":
					it.Usage = append(it.Usage, v)
				case "value":
					it.Value = append(it.Value, v)
				}
				if v != "" && len(set) > 0 && !set[v] {
					b := bad{k.Name, attr, v}
					if bads[b] == nil {
						order = append(order, b)
						blines[b] = f.Doc.line(k)
					}
					bads[b] = append(bads[b], name)
				}
			}
		}
		base := path.Base(path.Dir(f.Path)) + "/" + path.Base(f.Path)
		for _, b := range order {
			b := b
			set := lim[b.kind]
			if b.attr == "user" {
				set = user[b.kind]
			}
			near := nearest(b.val, set)
			is := &Issue{Sev: "attention", Title: fmt.Sprintf("%s : « %s » (%s)", fr[b.kind], b.val, objs(len(bads[b]))), File: f.Path, Line: blines[b], Items: bads[b], Auto: near != "",
				Why: "Ce nom n'existe pas dans cfglimitsdefinition.xml. Le serveur ignore ce réglage, donc ces objets risquent d'apparaître au mauvais endroit ou pas du tout."}
			spawns := false
			for _, x := range bads[b] {
				spawns = spawns || s.types[strings.ToLower(x)].Nominal > 0
			}
			if !spawns {
				is.Sev = "conseil"
				is.Why = "Ce nom n'existe pas dans cfglimitsdefinition.xml, donc le serveur l'ignore. C'est sans danger ici : ces objets ont une quantité à 0. Les fichiers officiels d'Expansion en contiennent aussi."
			}
			if near != "" {
				is.How = "Le nom le plus proche est « " + near + " » : c'est sans doute une faute de frappe."
				is.FixText = "Remplacer « " + b.val + " » par « " + near + " »."
			} else {
				is.How = "Retirer ce réglage, ou l'ajouter dans cfglimitsdefinition.xml si le mod le demande dans ses instructions."
				is.FixText = "Retirer ce réglage inconnu de ces objets."
			}
			is.fix = onDoc(func(d *Doc) ([]edit, error) {
				var e []edit
				for _, t := range d.all("type") {
					for _, k := range t.kids(b.kind) {
						if k.Attrs[b.attr] == b.val {
							if near != "" {
								x, _ := d.setAttr(k, b.attr, near)
								e = append(e, x)
							} else {
								e = append(e, d.wholeLine(k))
							}
						}
					}
				}
				return e, nil
			})
			s.add(is)
		}
		if len(minmax) > 0 {
			set := map[string]bool{}
			for _, x := range minmax {
				set[x] = true
			}
			// Les fichiers officiels en contiennent aussi : simple conseil.
			s.add(&Issue{Sev: "conseil", Title: fmt.Sprintf("Minimum plus grand que la quantité voulue dans %s (%s)", base, objs(len(minmax))), File: f.Path, Line: mmLine, Items: minmax,
				Why: "« min » ne devrait pas dépasser « nominal » : le serveur ne sait plus quelle quantité viser.", How: "Mettre « min » à la même valeur que « nominal ».", FixText: "Baisser « min » au niveau de « nominal » pour ces objets.",
				fix: onDoc(func(d *Doc) ([]edit, error) {
					var e []edit
					for _, t := range d.all("type") {
						a, b := t.kid("nominal"), t.kid("min")
						if set[t.Attrs["name"]] && a != nil && b != nil && atoi(b.txt()) > atoi(a.txt()) {
							e = append(e, d.setChild(t, "min", a.txt()))
						}
					}
					return e, nil
				})})
		}
		if len(nan) > 0 {
			s.add(&Issue{Sev: "erreur", Title: "Une quantité n'est pas un nombre dans " + base, File: f.Path, Line: nanLine, Items: nan, Edit: true,
				Why: "« nominal » et « min » doivent être des nombres entiers.", How: "Ouvre le fichier et corrige la valeur."})
		}
		if len(dup) > 0 {
			s.add(&Issue{Sev: "conseil", Title: fmt.Sprintf("Objets écrits deux fois dans %s (%d)", base, len(dup)), File: f.Path, Line: dupLine, Items: dup,
				Why: "Quand un objet est présent deux fois dans le même fichier, c'est la dernière version qui compte. L'autre ne sert à rien et peut te tromper.", How: "Garde une seule version de chaque objet.", FixText: "Garder la dernière version, celle que le serveur utilise.",
				fix: onDoc(func(d *Doc) ([]edit, error) {
					last := map[string]*Node{}
					var ed []edit
					for _, t := range d.all("type") {
						k := strings.ToLower(t.Attrs["name"])
						if o := last[k]; o != nil {
							ed = append(ed, d.wholeLine(o))
						}
						last[k] = t
					}
					return ed, nil
				})})
		}
	}
}

func (s *Scanner) readEvents() {
	for _, f := range s.ceList("events", "db/events.xml") {
		if f.Doc.Err != "" {
			continue
		}
		for _, n := range f.Doc.all("event") {
			name := n.Attrs["name"]
			e := s.events[name]
			if e == nil {
				e = &event{name: name, f: map[string]field{}}
				s.events[name] = e
				s.order = append(s.order, name)
			}
			e.lastFile, e.line = f.Path, f.Doc.line(n)
			e.files = append(e.files, f.Path)
			for _, k := range n.Kids {
				if k.Name == "children" {
					for _, c := range k.kids("child") {
						ch := child{c.Attrs["type"], atoi(c.Attrs["min"]), atoi(c.Attrs["max"]), f.Path}
						rep := false
						for i := range e.kids {
							if strings.EqualFold(e.kids[i].typ, ch.typ) {
								e.kids[i], rep = ch, true
							}
						}
						if !rep {
							e.kids = append(e.kids, ch)
						}
					}
				} else if len(k.Kids) == 0 && k.Name != "flags" {
					e.f[k.Name] = field{k.txt(), f.Path, f.Doc.line(k)}
				}
			}
		}
	}
}

func setEvent(name string, vals [][2]string) func([]byte) ([]byte, error) {
	return onDoc(func(d *Doc) ([]edit, error) {
		var last *Node
		for _, n := range d.all("event") {
			if n.Attrs["name"] == name {
				last = n
			}
		}
		if last == nil {
			return nil, errors.New("événement introuvable")
		}
		var e []edit
		for _, v := range vals {
			e = append(e, d.setChild(last, v[0], v[1]))
		}
		return e, nil
	})
}

var labels = map[string]string{
	"VehicleCivilianSedan": "Berline (Olga)", "VehicleSedan02": "Berline (Sarka)", "VehicleHatchback02": "Compacte (Gunter)", "VehicleOffroadHatchback": "4x4 Lada (Ada)",
	"VehicleOffroad02": "Humvee", "VehicleTruck01": "Camion M3S", "VehicleMotorbike": "Moto", "VehicleBoat": "Bateau",
	"VehicleUAZ": "UAZ", "VehicleVodnik": "Vodnik (blindé)", "VehicleBus": "Bus", "VehicleTractor": "Tracteur", "VehicleLandRover": "Land Rover",
	"VehicleMH6Helicopter": "Hélicoptère MH-6", "VehicleMerlinHelicopter": "Hélicoptère Merlin", "VehicleUh1hHelicopter": "Hélicoptère UH-1H", "VehicleGyroHelicopter": "Gyrocoptère",
	"VehicleUtilityBoat": "Bateau utilitaire", "VehicleZodiacBoat": "Zodiac",
}
var reBoat = regexp.MustCompile(`(?i)boat|zodiac|lhd|ship|jetski`)
var reAir = regexp.MustCompile(`(?i)heli|gyro|copter|plane|merlin|uh1|uh60|mh6|c130|avion|littlebird`)

func (s *Scanner) checkVehicles() {
	sp := s.m + "/cfgeventspawns.xml"
	sf := s.load(sp)
	posOK := sf != nil && sf.Doc.ok()
	pos := map[string]int{}
	other := map[string]bool{} // event présent avec autre chose que des pos (zones)
	blocks := map[string][]*Node{}
	if posOK {
		for _, n := range sf.Doc.all("event") {
			nm := n.Attrs["name"]
			blocks[nm] = append(blocks[nm], n)
			pos[nm] += len(n.kids("pos"))
			other[nm] = other[nm] || len(n.kids("zone")) > 0
		}
	}
	// positions oubliées dans un dossier de mod
	local := map[string]string{}
	for _, d := range s.list(s.m) {
		if !d.Dir || strings.HasPrefix(d.Name, "storage") || d.Name == "db" || d.Name == "env" {
			continue
		}
		for _, x := range s.list(s.m + "/" + d.Name) {
			if x.Dir || !strings.HasSuffix(strings.ToLower(x.Name), ".xml") {
				continue
			}
			f := s.load(s.m + "/" + d.Name + "/" + x.Name)
			if f != nil && f.Doc.ok() && f.Doc.Roots[0].Name == "eventposdef" {
				for _, n := range f.Doc.all("event") {
					if len(n.kids("pos")) > 0 {
						local[n.Attrs["name"]] = string(f.Data[n.Start:n.End]) + "\x00" + d.Name + "/" + x.Name
					}
				}
			}
		}
	}
	mapSize := map[string]float64{"chernarusplus": 15360, "enoch": 12800, "sakhal": 15360}[strings.ToLower(s.m[strings.LastIndex(s.m, ".")+1:])]

	for _, name := range s.order {
		e := s.events[name]
		isVeh := strings.HasPrefix(name, "Vehicle")
		if !isVeh && !strings.HasPrefix(name, "Static") && !strings.HasPrefix(name, "Item") {
			continue
		}
		active := e.f["active"].val != "0"
		fixed := e.f["position"].val == "fixed"
		nom, hasNom := e.num("nominal")
		lab := labels[name]
		if lab == "" {
			lab = groupLabel(name)
		}
		v := &Vehicle{Event: name, Label: lab, Nominal: nom, Pos: pos[name], Verdict: "ok", File: strings.TrimPrefix(e.lastFile, s.m+"/"), Models: []string{}, Unknown: []string{}, Reasons: []string{}}
		for _, c := range e.kids {
			v.Models = append(v.Models, c.typ)
		}
		note := func(verdict, why string) {
			rank := map[string]int{"ok": 0, "inconnu": 1, "attention": 2, "off": 3, "ko": 4}
			if rank[verdict] > rank[v.Verdict] {
				v.Verdict = verdict
			}
			v.Reasons = append(v.Reasons, why)
		}
		if isVeh {
			s.rep.Vehicles = append(s.rep.Vehicles, v)
		}
		if !active {
			if isVeh {
				a := e.f["active"]
				note("off", "désactivé dans "+path.Base(a.file))
				s.add(&Issue{Sev: "attention", Title: lab + " : désactivé", File: a.file, Line: a.line, Vehicle: true,
					Why: "L'événement « " + name + " » est sur active=0 : le serveur l'ignore complètement.", How: "Passe-le à 1 si tu veux ce véhicule. Si tu l'as coupé exprès, ne touche à rien.",
					FixText: "Activer ce véhicule.", fix: setEvent(name, [][2]string{{"active", "1"}})})
			}
			continue
		}
		if isVeh && (!hasNom || nom <= 0) {
			at := e.f["nominal"]
			if at.file == "" {
				at = field{file: e.lastFile, line: e.line}
			}
			sum := 0
			for _, c := range e.kids {
				sum += c.max
			}
			n := min(max(sum, 1), 5)
			if pos[name] > 0 {
				n = min(n, pos[name])
			}
			why := "La quantité voulue (« nominal ») est à 0 : le serveur ne cherche pas à en faire apparaître."
			if !hasNom {
				why = "La quantité voulue (« nominal ») est absente ou n'est pas un nombre."
			}
			vals := [][2]string{{"nominal", strconv.Itoa(n)}}
			if m, _ := e.num("max"); m < n {
				vals = append(vals, [2]string{"max", strconv.Itoa(n)})
			}
			note("ko", "quantité voulue à 0")
			s.add(&Issue{Sev: "erreur", Title: lab + " : quantité à 0", File: at.file, Line: at.line, Vehicle: true, Why: why, How: "Mets le nombre de véhicules que tu veux sur la carte.",
				FixText: fmt.Sprintf("Mettre la quantité à %d.", n), Auto: true, fix: setEvent(name, vals)})
		}
		if isVeh && len(e.kids) == 0 {
			note("ko", "aucun modèle indiqué")
			s.add(&Issue{Sev: "erreur", Title: lab + " : aucun modèle de véhicule", File: e.lastFile, Line: e.line, Vehicle: true, Edit: true,
				Why: "L'événement « " + name + " » existe, mais il ne dit pas quel véhicule créer (bloc <children> vide).", How: "Ajoute les noms des véhicules, donnés dans les instructions du mod."})
		} else if isVeh {
			zero := true
			for _, c := range e.kids {
				zero = zero && c.max == 0
			}
			if zero {
				note("ko", "tous les modèles limités à 0")
				ln := strconv.Itoa(max(nom, 1))
				s.add(&Issue{Sev: "erreur", Title: lab + " : tous les modèles sont limités à 0", File: e.lastFile, Line: e.line, Vehicle: true, Auto: true,
					Why: "Chaque modèle a max=\"0\" : le serveur n'a le droit d'en créer aucun.", How: "Mettre un maximum supérieur à 0.", FixText: "Mettre max=\"" + ln + "\" pour chaque modèle.",
					fix: onDoc(func(d *Doc) ([]edit, error) {
						var ed []edit
						for _, n := range d.all("event") {
							if n.Attrs["name"] == name && n.kid("children") != nil {
								for _, c := range n.kid("children").kids("child") {
									x, _ := d.setAttr(c, "max", ln)
									ed = append(ed, x)
								}
							}
						}
						return ed, nil
					})})
			}
		}
		if !fixed {
			continue
		}
		if !posOK {
			note("inconnu", "positions illisibles")
			continue
		}
		if pos[name] == 0 && !other[name] {
			note("ko", "aucune position sur la carte")
			// nom écrit avec d'autres majuscules ?
			alt := ""
			for k := range blocks {
				if strings.EqualFold(k, name) && k != name {
					alt = k
				}
			}
			is := &Issue{Sev: "erreur", Title: lab + " : aucune position sur la carte", File: sp, Vehicle: isVeh, Auto: true,
				Why: "Le serveur sait quoi créer (« " + name + " » dans " + path.Base(e.lastFile) + "), mais cfgeventspawns.xml ne dit pas où. Dans ce cas, il désactive l'événement au démarrage."}
			if !isVeh {
				is.Sev = "attention"
				is.Title = name + " : aucune position sur la carte"
			}
			if alt != "" {
				is.Line = sf.Doc.line(blocks[alt][0])
				is.How = "Les positions existent, mais sous le nom « " + alt + " ». Les majuscules doivent être identiques."
				is.FixText = "Renommer « " + alt + " » en « " + name + " »."
				is.fix = onDoc(func(d *Doc) ([]edit, error) {
					var ed []edit
					for _, n := range d.all("event") {
						if n.Attrs["name"] == alt {
							x, _ := d.setAttr(n, "name", name)
							ed = append(ed, x)
						}
					}
					return ed, nil
				})
				s.add(is)
				continue
			}
			raw, from := "", ""
			if x := local[name]; x != "" {
				p := strings.SplitN(x, "\x00", 2)
				raw, from = p[0], "celles du fichier "+p[1]
			}
			if raw == "" {
				if d := s.offPos(); d != nil {
					for _, n := range d.all("event") {
						if n.Attrs["name"] == name && len(n.kids("pos")) > 0 {
							raw, from = string(d.Data[n.Start:n.End]), "les positions officielles d'Expansion"
						}
					}
				}
			}
			if raw == "" && isVeh {
				k := min(max(2*nom, 8), 40)
				is.How = "L'outil cherche lui-même sur ta carte des endroits plats, dégagés et libres, adaptés à ce véhicule."
				is.FixText = fmt.Sprintf("Chercher et ajouter %d emplacements libres.", k)
				is.fix = s.placeSpots([]string{name}, []int{k}, nil)
				s.add(is)
				continue
			}
			if raw != "" {
				is.How = "Ajouter les positions dans cfgeventspawns.xml, à la racine de la mission. Ce fichier ne peut pas être déclaré dans cfgeconomycore.xml : il faut donc y recopier les positions du mod à la main, ou laisser l'outil le faire."
				is.FixText = "Ajouter " + from + "."
				is.fix = onDoc(func(d *Doc) ([]edit, error) {
					if d.Roots[0].Name != "eventposdef" {
						return nil, errors.New("cfgeventspawns.xml n'a pas le bon contenu")
					}
					for _, n := range d.all("event") {
						if n.Attrs["name"] == name {
							if len(n.kids("pos")) > 0 {
								return nil, nil
							}
							return []edit{{n.Start, n.End, d.fixNL(raw)}}, nil
						}
					}
					return []edit{d.appendTo(d.Roots[0], "\t"+raw+"\n")}, nil
				})
			} else {
				is.How = "Ajoute les positions données par le mod dans cfgeventspawns.xml, à la racine de la mission."
				is.Auto = false
			}
			s.add(is)
			continue
		}
		if !isVeh {
			continue
		}
		if len(blocks[name]) > 1 {
			s.add(&Issue{Sev: "attention", Title: lab + " : positions écrites en plusieurs blocs", File: sp, Line: sf.Doc.line(blocks[name][1]), Vehicle: true, Auto: true,
				Why: "« " + name + " » apparaît " + strconv.Itoa(len(blocks[name])) + " fois dans cfgeventspawns.xml. Le serveur peut n'en lire qu'un seul.", How: "Regrouper toutes les positions dans un seul bloc.", FixText: "Fusionner les blocs sans perdre de position.",
				fix: onDoc(func(d *Doc) ([]edit, error) {
					var ns []*Node
					for _, n := range d.all("event") {
						if n.Attrs["name"] == name && n.CloseStart > n.OpenEnd {
							ns = append(ns, n)
						}
					}
					if len(ns) < 2 {
						return nil, nil
					}
					add := ""
					var ed []edit
					for _, n := range ns[1:] {
						add += string(d.Data[n.OpenEnd:n.CloseStart])
						ed = append(ed, d.wholeLine(n))
					}
					return append(ed, d.appendTo(ns[0], add)), nil
				})})
		}
		if pos[name] < nom {
			note("attention", fmt.Sprintf("%d voulus, mais %d position(s)", nom, pos[name]))
			n := pos[name]
			at := e.f["nominal"]
			s.add(&Issue{Sev: "attention", Title: fmt.Sprintf("%s : %d voulus pour %d position(s)", lab, nom, n), File: at.file, Line: at.line, Vehicle: true,
				Why: "Un véhicule a besoin d'une place libre. Il ne pourra jamais y en avoir plus que de positions.", How: "Ajoute des positions dans cfgeventspawns.xml, ou baisse la quantité.",
				FixText: fmt.Sprintf("Baisser la quantité à %d.", n), fix: setEvent(name, [][2]string{{"nominal", strconv.Itoa(n)}})})
		}
		var bad int
		badLine := 0
		for _, b := range blocks[name] {
			for _, p := range b.kids("pos") {
				x, e1 := strconv.ParseFloat(strings.TrimSpace(p.Attrs["x"]), 64)
				z, e2 := strconv.ParseFloat(strings.TrimSpace(p.Attrs["z"]), 64)
				if e1 != nil || e2 != nil || x <= 0 || z <= 0 || mapSize > 0 && (x > mapSize || z > mapSize) {
					bad++
					if badLine == 0 {
						badLine = sf.Doc.line(p)
					}
				}
			}
		}
		if bad > 0 {
			why := fmt.Sprintf("%d position(s) hors de la carte", bad)
			if bad >= pos[name] {
				note("ko", why)
			} else {
				note("attention", why)
			}
			s.add(&Issue{Sev: "attention", Title: lab + " : " + why, File: sp, Line: badLine, Vehicle: true, Edit: true,
				Why: "Ces coordonnées sont vides ou tombent en dehors de la carte. Souvent, elles viennent d'une autre carte.", How: "Remplace-les par des coordonnées relevées en jeu, par exemple avec VPP Admin Tools."})
		}
	}
	// véhicules décrits dans un fichier que le serveur ne lit pas
	read := map[string]bool{}
	for _, f := range s.ceList("events", "db/events.xml") {
		read[f.Path] = true
	}
	var left []string
	for p, f := range s.files {
		if f != nil && !read[p] && f.Doc.ok() && f.Doc.Roots[0].Name == "events" {
			left = append(left, p)
		}
	}
	sort.Strings(left)
	for _, p := range left {
		for _, n := range s.files[p].Doc.all("event") {
			name := n.Attrs["name"]
			if s.events[name] != nil || !strings.HasPrefix(name, "Vehicle") {
				continue
			}
			lab := labels[name]
			if lab == "" {
				lab = groupLabel(name)
			}
			v := &Vehicle{Event: name, Label: lab, Pos: pos[name], Verdict: "ko", File: strings.TrimPrefix(p, s.m+"/"), Models: []string{}, Unknown: []string{}, Reasons: []string{"le serveur ne lit pas ce fichier (mal déclaré)"}}
			if k := n.kid("nominal"); k != nil {
				v.Nominal = atoi(k.txt())
			}
			if k := n.kid("children"); k != nil {
				for _, c := range k.kids("child") {
					v.Models = append(v.Models, c.Attrs["type"])
				}
			}
			s.events[name] = &event{name: name, f: map[string]field{}, lastFile: p}
			s.rep.Vehicles = append(s.rep.Vehicles, v)
		}
	}
	// véhicules avec une quantité dans types.xml
	for _, v := range s.rep.Vehicles {
		for _, m := range v.Models {
			if it := s.types[strings.ToLower(m)]; it != nil && it.Nominal > 0 {
				p := s.m + "/" + it.File
				s.add(&Issue{Sev: "attention", Title: m + " : un véhicule réglé comme un objet", File: p, Vehicle: true,
					Why: "Il a une quantité dans " + it.File + ". Un véhicule se règle dans events.xml ; ici, il peut apparaître n'importe où (dans un wagon, un bâtiment) ou pas du tout.",
					How: "Mettre nominal et min à 0 dans ce fichier.", FixText: "Mettre nominal et min à 0 pour ce véhicule.", Auto: true,
					fix: onDoc(func(d *Doc) ([]edit, error) {
						var ed []edit
						for _, t := range d.all("type") {
							if strings.EqualFold(t.Attrs["name"], m) {
								for _, k := range []string{"nominal", "min"} {
									if t.kid(k) != nil {
										ed = append(ed, d.setChild(t, k, "0"))
									}
								}
							}
						}
						return ed, nil
					})})
			}
		}
	}
	// véhicules livrés sans pièces
	parts := map[string]bool{}
	readable := true
	for _, f := range s.ceList("spawnabletypes", "cfgspawnabletypes.xml") {
		readable = readable && f.Doc.Err == ""
		for _, t := range f.Doc.all("type") {
			parts[strings.ToLower(t.Attrs["name"])] = true
		}
	}
	var naked []string
	for _, v := range s.rep.Vehicles {
		for _, m := range v.Models {
			if v.Verdict != "off" && !parts[strings.ToLower(m)] {
				naked = append(naked, m)
			}
		}
	}
	if len(naked) > 0 && readable && len(parts) > 0 {
		s.add(&Issue{Sev: "conseil", Title: fmt.Sprintf("Véhicules sans pièces prévues (%d)", len(naked)), Items: naked, File: s.m + "/cfgspawnabletypes.xml", Vehicle: true,
			Why: "Ces modèles n'ont aucun réglage de pièces (roues, batterie, bougie). Ils peuvent apparaître, mais nus. Même les fichiers officiels d'Expansion en oublient quelques-uns.",
			How: "Si ça te gêne, copie le bloc d'un modèle proche dans le fichier spawnabletypes du mod, en changeant le nom."})
	}
}

var (
	reIgn   = regexp.MustCompile(`Type '([^']+)' will be ignored`)
	reChild = regexp.MustCompile(`Unable to create child \(([^)]+)\) as the type does not exist`)
	reSaved = regexp.MustCompile(`vehicles\.bin" (\d+) items`)
	reDis   = regexp.MustCompile(`DynamicEvent "([^"]+)" setup is invalid`)
	reClock = regexp.MustCompile(`^\s*(\d{1,2}):(\d\d):(\d\d)`)
	reSetup = regexp.MustCompile(`\[TypeSetup\] :: (\d+) classes setuped`)
	reEvs   = regexp.MustCompile(`Loaded (\d+) dynamic events`)
	reTrace = regexp.MustCompile(`(?i)\bVehicle[A-Z]\w+`)
)

func (s *Scanner) readLog() {
	var best Info
	dir := ""
	look := func(d string) {
		for _, i := range s.list(d) {
			if !i.Dir && strings.HasSuffix(strings.ToLower(i.Name), ".rpt") && i.Mtime > best.Mtime {
				best, dir = i, d
			}
		}
	}
	look("/")
	for _, i := range s.list("/") {
		if i.Dir && !strings.HasPrefix(i.Name, "@") && !strings.HasPrefix(i.Name, ".") && !contains([]string{"addons", "dta", "steamapps", "steamcmd", "mpmissions", "keys", "battleye"}, i.Name) {
			look("/" + i.Name)
		}
	}
	if dir == "" {
		return
	}
	p := path.Join(dir, best.Name)
	s.rep.Log, s.rep.LogTime = p, best.Mtime
	b, err := s.fs.Read(p, maxRPT)
	if err != nil {
		s.rep.Log = ""
		return
	}
	unknown, disabled := s.unknown, map[string]bool{}
	var block, firstBlock []string
	inBlock := false
	seen := map[string]bool{}
	first, last, days := -1, -1, 0
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimRight(l, "\r")
		if m := reClock.FindStringSubmatch(l); m != nil {
			t := atoi(m[1])*3600 + atoi(m[2])*60 + atoi(m[3])
			if first < 0 {
				first = t
			}
			if last >= 0 && t < last-43200 {
				days++
			}
			last = t
		}
		if strings.Contains(l, "DynamicEvent Types (") {
			if firstBlock == nil && block != nil {
				firstBlock = block
			}
			block, inBlock = []string{l}, true
			continue
		} else if inBlock {
			// le tableau s'arrête à la première ligne d'un autre sujet
			if strings.Contains(l, "[CE]") || strings.Contains(l, "SCRIPT") || len(block) > 600 {
				inBlock = false
			} else if strings.TrimSpace(l) != "" {
				block = append(block, l)
				continue
			}
		}
		if strings.Contains(l, "Wrong inventory shape") || strings.Contains(l, "Trying to access error value") {
			continue
		}
		if m := reSetup.FindStringSubmatch(l); m != nil {
			s.setups = append(s.setups, atoi(m[1]))
		}
		if m := reEvs.FindStringSubmatch(l); m != nil {
			t := 0
			for _, n := range s.evLoads {
				t += n
			}
			s.evLoads = append(s.evLoads, atoi(m[1])-t)
		}
		if m := reSaved.FindStringSubmatch(l); m != nil {
			s.rep.Saved = atoi(m[1])
		}
		if m := reChild.FindStringSubmatch(l); m != nil {
			unknown[strings.ToLower(m[1])] = true
		}
		if len(s.logRaw) < 8000 && (strings.Contains(l, "[CE]") || strings.Contains(l, "!!!") || strings.Contains(l, "-mod=") || strings.Contains(strings.ToLower(l), "error")) {
			s.logRaw = append(s.logRaw, l)
		}
		if m := reIgn.FindStringSubmatch(l); m != nil {
			if strings.Contains(l, "Scope is not public") {
				s.noScope[strings.ToLower(m[1])] = true
			}
			unknown[strings.ToLower(m[1])] = true
			continue
		}
		if m := reDis.FindStringSubmatch(l); m != nil {
			disabled[m[1]] = true
		}
		if strings.Contains(l, "!!!") && strings.Contains(l, "[CE]") {
			k := l
			if i := strings.Index(l, "!!!"); i >= 0 {
				k = l[i:]
			}
			if !seen[k] && len(s.rep.LogLines) < 60 {
				seen[k] = true
				s.rep.LogLines = append(s.rep.LogLines, k)
			}
		} else if s.rep.TraceOn && strings.Contains(l, "[CE]") && reTrace.MatchString(l) {
			s.rep.Trace = append(s.rep.Trace, l)
			if len(s.rep.Trace) > 300 {
				s.rep.Trace = s.rep.Trace[1:]
			}
		}
	}
	if len(block) > 1 || len(firstBlock) > 1 {
		s.rep.Trace = block
	}
	s.logRaw = append(append(append(s.logRaw, "", "=== PREMIER TABLEAU DES EVENEMENTS ==="), firstBlock...), "", "=== DERNIER TABLEAU DES EVENEMENTS ===")
	s.logRaw = append(s.logRaw, block...)
	// Démarrage du serveur, sans dépendre du fuseau horaire : dernière écriture moins durée du journal.
	if first >= 0 && int64(len(b)) < maxRPT {
		start := best.Mtime - int64(last-first+days*86400)
		s.logStart = start
		for _, f := range s.files {
			if f != nil && f.Mtime >= start {
				s.rep.LogStale = true
			}
		}
	}
	old := ""
	if s.rep.LogStale {
		old = " Attention : tu as modifié des fichiers depuis ce démarrage, relance le serveur puis refais l'analyse pour confirmer."
	}
	for _, v := range s.rep.Vehicles {
		var ok int
		for _, m := range v.Models {
			if unknown[strings.ToLower(m)] {
				v.Unknown = append(v.Unknown, m)
			} else {
				ok++
			}
		}
		if len(v.Unknown) > 0 && v.Verdict != "off" {
			r := fmt.Sprintf("%d modèle(s) inconnu(s) du serveur", len(v.Unknown))
			sev := "attention"
			if ok == 0 {
				sev = "erreur"
				v.Verdict = "ko"
			} else if v.Verdict == "ok" {
				v.Verdict = "attention"
			}
			v.Reasons = append(v.Reasons, r)
			hint := ""
			if reOld.MatchString(strings.Join(v.Unknown, " ")) {
				hint = " Pour RUSForma, l'auteur a coupé son mod en deux : les vieux modèles (Willys, T-34, Opel Blitz, Mercedes G4...) sont sans doute dans un mod à part, « RUSForma_vehicles_historical »."
			}
			if strings.HasPrefix(v.Event, pseudo) {
				for _, i := range s.rep.Issues {
					if i.multi != nil && i.File == s.events[v.Event].lastFile {
						i.Why += fmt.Sprintf(" En plus, %d modèles sont inconnus du serveur : %s.", len(v.Unknown), strings.Join(v.Unknown, ", ")) + hint
					}
				}
				continue
			}
			bad := map[string]bool{}
			for _, m := range v.Unknown {
				bad[strings.ToLower(m)] = true
			}
			ev, file := v.Event, ""
			for _, c := range s.events[ev].kids {
				if bad[strings.ToLower(c.typ)] {
					file = c.file
				}
			}
			is := &Issue{Sev: sev, Title: v.Label + " : modèle inconnu du serveur", File: file, Items: v.Unknown, unk: v.Unknown, Vehicle: true,
				Why: "Au démarrage, le serveur a écrit que ces modèles n'existent pas. Soit le mod qui les contient n'est pas chargé, soit il a été mis à jour et le nom a changé, soit c'est une faute de frappe." + old,
				How: "Vérifie d'abord que le mod est bien dans ta liste de mods et qu'il se charge."}
			if ok > 0 {
				is.FixText = "Retirer ces modèles de l'événement et garder les autres."
				is.fix = onDoc(func(d *Doc) ([]edit, error) {
					var ed []edit
					for _, n := range d.all("event") {
						if n.Attrs["name"] == ev && n.kid("children") != nil {
							for _, c := range n.kid("children").kids("child") {
								if bad[strings.ToLower(c.Attrs["type"])] {
									ed = append(ed, d.wholeLine(c))
								}
							}
						}
					}
					return ed, nil
				})
			}
			s.add(is)
		}
		if disabled[v.Event] && v.Verdict != "ko" && v.Verdict != "off" {
			if s.rep.LogStale {
				v.Reasons = append(v.Reasons, "refusé au dernier démarrage, à revérifier après redémarrage")
				if v.Verdict == "ok" {
					v.Verdict = "attention"
				}
			} else {
				v.Verdict = "ko"
				v.Reasons = append(v.Reasons, "refusé par le serveur au démarrage")
				s.add(&Issue{Sev: "erreur", Title: v.Label + " : refusé par le serveur au démarrage", File: s.events[v.Event].lastFile, Line: s.events[v.Event].line, Vehicle: true, Edit: true,
					Why: "Le journal dit que l'événement « " + v.Event + " » est invalide et désactivé, alors que ses réglages semblent corrects.", How: "Regarde les messages du journal (onglet Journal) et compare avec les instructions du mod."})
			}
		}
	}
	var lost []string
	vm := map[string]bool{}
	for _, v := range s.rep.Vehicles {
		for _, m := range v.Models {
			vm[strings.ToLower(m)] = true
		}
	}
	for k := range unknown {
		if it := s.types[k]; it != nil {
			it.Verdict = "ko"
			if !vm[k] {
				lost = append(lost, it.Name)
			}
		}
	}
	sort.Strings(lost)
	if len(lost) > 0 {
		var mine []string
		for _, n := range lost {
			if !strings.HasPrefix(s.types[strings.ToLower(n)].File, "db/") {
				mine = append(mine, n)
			}
		}
		is := &Issue{Sev: "conseil", Title: fmt.Sprintf("Objets inconnus du serveur (%d)", len(lost)), File: p, Items: lost, unk: lost,
			Why: "Ces objets sont dans tes fichiers types, mais le serveur dit qu'ils n'existent pas : ils n'apparaîtront jamais. DayZ lui-même en laisse quelques-uns, c'est sans danger." + old,
			How: "Si tu reconnais les objets d'un mod que tu utilises, vérifie que ce mod se charge bien. Sinon, tu peux les retirer pour alléger le démarrage."}
		if len(mine) > 0 {
			is.FixText = fmt.Sprintf("Retirer %s des fichiers de mods. Ceux de DayZ ne sont pas touchés.", num(len(mine), "nom inutile", "noms inutiles"))
			is.multi = s.removeTypes(mine)
		}
		s.add(is)
	}
}

// Items cherche des objets et explique s'ils peuvent apparaître.
func (s *Scanner) Items(q, filter string) ([]*Item, int) {
	q = strings.ToLower(strings.TrimSpace(q))
	veh, all := map[string]*Vehicle{}, map[string]*Item{}
	for k, it := range s.types {
		all[k] = it
	}
	for _, v := range s.rep.Vehicles {
		for _, m := range v.Models {
			veh[strings.ToLower(m)] = v
			if all[strings.ToLower(m)] == nil {
				all[strings.ToLower(m)] = &Item{Name: m, File: v.File}
			}
		}
	}
	var out []*Item
	for k, it := range all {
		if q != "" && !strings.Contains(k, q) && !strings.Contains(strings.ToLower(it.File), q) {
			continue
		}
		c := *it
		switch v := veh[k]; {
		case it.Verdict == "ko":
			c.Text = "Refusé par le serveur"
			if w := s.why[k]; w != nil {
				c.Text, c.Why, c.Link, c.LinkT = w.Short, w.Long, w.Link, w.LinkT
			}
		case v != nil:
			c.Verdict = v.Verdict
			c.Text = "Véhicule : voir l'onglet Véhicules (" + v.Label + ")"
		case it.Nominal > 0 && it.deloot && len(it.Usage) == 0:
			c.Verdict, c.Text = "attention", "Seulement dans les événements (hélico écrasé, convoi...)"
		case it.Nominal > 0:
			c.Verdict, c.Text = "ok", fmt.Sprintf("Peut apparaître : %d voulus sur la carte", it.Nominal)
			if len(it.Usage) == 0 && it.Cat == "" {
				c.Verdict, c.Text = "attention", "Quantité réglée, mais ni zone ni catégorie : placement incertain"
			}
		case it.crafted:
			c.Verdict, c.Text = "off", "Objet à fabriquer : n'apparaît pas au sol"
		default:
			c.Verdict, c.Text = "off", "Quantité à 0 : n'apparaît pas tout seul (normal s'il est vendu ou accroché à un autre objet)"
		}
		if filter != "" && c.Verdict != filter {
			continue
		}
		out = append(out, &c)
	}
	sort.Slice(out, func(a, b int) bool { return strings.ToLower(out[a].Name) < strings.ToLower(out[b].Name) })
	n := len(out)
	if n > 200 {
		out = out[:200]
	}
	return out, n
}

var groupNames = map[string]string{"Voitures": "Voitures", "Camions": "Camions", "Motos": "Motos", "Bateaux": "Bateaux", "Helicos": "Hélicoptères"}
var modNames = map[string]string{"dayzexpansionbundle": "Expansion Bundle", "dayzexpansionlicensed": "Expansion Licensed", "rusforma": "RUSForma",
	"rusformavehicles": "RUSForma Vehicles", "rusformamotorcycles": "RUSForma Motorcycles"}

// groupLabel : « VehicleRusforma_Motos » devient « Motos (mod RUSForma) ».
func groupLabel(event string) string {
	n := strings.TrimPrefix(event, "Vehicle")
	if i := strings.LastIndex(n, "_"); i > 0 && groupNames[n[i+1:]] != "" {
		m := n[:i]
		if x := modNames[strings.ToLower(m)]; x != "" {
			m = x
		}
		return groupNames[n[i+1:]] + " (mod " + m + ")"
	}
	return strings.ReplaceAll(n, "_", " ")
}
