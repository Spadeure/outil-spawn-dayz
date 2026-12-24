package main

// Ménage : ce que l'outil a écrit en trop au fil des corrections (doublons, objets refusés, déclarations répétées).
// On ne touche qu'aux fichiers créés par l'outil, aux lignes en double de cfgeconomycore.xml et aux positions répétées.

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var reSpace = regexp.MustCompile(`(?s)<!--.*?-->|\s+`)

// placed : objets que le jeu crée lui-même (housse de véhicule rangé, coffre de quête, construction posée avec son kit).
// En loot, ils provoquent des erreurs ou ne restent pas. Leur durée de vie doit rester longue, sinon les constructions disparaissent.
var rePlaced = regexp.MustCompile(`(?i)(_cover|quest(containerbase|container|seachest|drybag_\w+|drybag))$`)

func (s *Scanner) placed(name string) string {
	if rePlaced.MatchString(name) {
		return "objet technique, créé par le jeu lui-même"
	}
	k := strings.ToLower(name) + "kit"
	if s.types[k] != nil || s.lib != nil && s.lib.sec(k) != "" {
		return "construction posée : on l'obtient avec son kit"
	}
	return ""
}

const longLife = "3888000" // 45 jours, comme les clôtures de DayZ

func ownFile(p string) bool {
	n := strings.ToLower(path.Base(p))
	return strings.HasPrefix(n, ownPrefix) || strings.HasPrefix(n, oldPrefix)
}

type tidyPlan struct {
	out   map[string][]byte
	order []string
	items []string // ce qui sera retiré, en clair
	n     int
}

func (s *Scanner) tidy(get getter) (*tidyPlan, error) {
	t := &tidyPlan{out: map[string][]byte{}}
	doc := func(p string) (*Doc, error) {
		b, err := get(p)
		if err != nil {
			return nil, err
		}
		if d := parseDoc(b); d.ok() {
			return d, nil
		}
		return nil, errors.New(path.Base(p) + " est mal écrit")
	}
	save := func(p string, d *Doc, ed []edit) {
		if len(ed) > 0 {
			t.out[p] = splice(d.Data, ed)
			t.order = append(t.order, p)
		}
	}
	say := func(p, what string, n int) {
		if n > 0 {
			t.n += n
			t.items = append(t.items, fmt.Sprintf("%s : %d %s", strings.TrimPrefix(p, s.m+"/"), n, what))
		}
	}
	core := s.m + "/cfgeconomycore.xml"
	d, err := doc(core)
	if err != nil {
		return nil, err
	}

	// 1. le même fichier déclaré deux fois
	var ed []edit
	seen, typ, files := map[string]bool{}, map[string]string{}, []string{}
	twice := 0
	for _, ce := range d.Roots[0].kids("ce") {
		fs, bad := ce.kids("file"), []*Node{}
		for _, f := range fs {
			p := s.m + "/" + strings.Trim(ce.Attrs["folder"], "/") + "/" + f.Attrs["name"]
			if seen[p] {
				bad = append(bad, f)
				continue
			}
			seen[p], typ[p] = true, f.Attrs["type"]
			files = append(files, p)
		}
		twice += len(bad)
		if len(bad) == len(fs) && len(fs) > 0 {
			ed = append(ed, d.wholeLine(ce))
			continue
		}
		for _, f := range bad {
			ed = append(ed, d.wholeLine(f))
		}
	}
	say(core, "déclaration(s) en double", twice)
	save(core, d, ed)

	ignored := map[string]bool{}
	if f := s.load(s.m + "/cfgignorelist.xml"); f != nil && f.Doc.ok() {
		for _, n := range f.Doc.all("type") {
			ignored[strings.ToLower(n.Attrs["name"])] = true
		}
	}

	// 2. objets et équipements dans nos fichiers
	for _, kind := range []string{"types", "spawnabletypes"} {
		base := map[string]string{"types": "db/types.xml", "spawnabletypes": "cfgspawnabletypes.xml"}[kind]
		list := []string{s.m + "/" + base}
		for _, p := range files {
			if typ[p] == kind {
				list = append(list, p)
			}
		}
		type def struct {
			p    string
			n    *Node
			text string
		}
		docs, before, drop := map[string]*Doc{}, map[string]def{}, map[string]map[*Node]string{}
		mark := func(x def, why string) {
			if drop[x.p] == nil {
				drop[x.p] = map[*Node]string{}
			}
			drop[x.p][x.n] = why
		}
		for _, p := range list {
			d, err := doc(p)
			if err != nil {
				if ownFile(p) {
					return nil, err
				}
				continue // un fichier d'auteur mal écrit a déjà son propre avertissement
			}
			docs[p] = d
			for _, n := range d.all("type") {
				k := strings.ToLower(n.Attrs["name"])
				x := def{p, n, strings.ToLower(reSpace.ReplaceAllString(string(d.Data[n.Start:n.End]), ""))}
				if ownFile(p) && s.refused[k] {
					mark(x, "objet(s) que le serveur refuse")
					continue
				}
				if o, ok := before[k]; ok {
					switch {
					case ownFile(p) && o.text == x.text:
						mark(x, "ligne(s) identique(s) à une autre")
						continue
					case ownFile(o.p) && ownFile(p) && kind == "types":
						mark(o, "ancien(s) réglage(s) remplacé(s) depuis") // seul le dernier compte
					}
				}
				before[k] = x
			}
		}
		for _, p := range list {
			var ed []edit
			by := map[string]int{}
			for n, why := range drop[p] {
				ed = append(ed, docs[p].wholeLine(n))
				by[why]++
			}
			if d := docs[p]; d != nil && ownFile(p) {
				for _, n := range d.all("type") {
					if drop[p][n] != "" {
						continue
					}
					if kind == "types" {
						nom, life := n.kid("nominal"), n.kid("lifetime")
						if s.placed(n.Attrs["name"]) == "" || nom == nil || atoi(nom.txt()) <= 0 {
							continue
						}
						ed = append(ed, d.setChild(n, "nominal", "0"))
						if n.kid("min") != nil {
							ed = append(ed, d.setChild(n, "min", "0"))
						}
						if life != nil && atoi(life.txt()) < atoi(longLife) {
							ed = append(ed, d.setChild(n, "lifetime", longLife))
						}
						by["objet(s) technique(s) à ne pas mettre en loot"]++
						continue
					}
					for _, g := range append(n.kids("attachments"), n.kids("cargo")...) { // pièces que DayZ ignore exprès
						l, bad := g.kids("item"), []*Node{}
						for _, i := range l {
							if ignored[strings.ToLower(i.Attrs["name"])] {
								bad = append(bad, i)
							}
						}
						by["pièce(s) que DayZ ignore"] += len(bad)
						if len(bad) > 0 && len(bad) == len(l) {
							ed = append(ed, d.wholeLine(g))
							continue
						}
						for _, i := range bad {
							ed = append(ed, d.wholeLine(i))
						}
					}
				}
			}
			for _, w := range keysInt(by) {
				say(p, w, by[w])
			}
			save(p, docs[p], ed)
		}
	}

	// 3. un modèle cité deux fois dans le même groupe de véhicules
	for _, p := range files {
		if typ[p] != "events" || !ownFile(p) {
			continue
		}
		d, err := doc(p)
		if err != nil {
			return nil, err
		}
		var ed []edit
		for _, e := range d.all("event") {
			c := map[string]bool{}
			for _, x := range e.kids("children") {
				for _, k := range x.kids("child") {
					if n := strings.ToLower(k.Attrs["type"]); c[n] {
						ed = append(ed, d.wholeLine(k))
					} else {
						c[n] = true
					}
				}
			}
		}
		say(p, "véhicule(s) en double", len(ed))
		save(p, d, ed)
	}

	// 4. le même emplacement écrit deux fois pour le même véhicule
	sp := s.m + "/cfgeventspawns.xml"
	if d, err := doc(sp); err == nil {
		var ed []edit
		for _, e := range d.all("event") {
			c := map[string]bool{}
			for _, k := range e.kids("pos") {
				t := reSpace.ReplaceAllString(string(d.Data[k.Start:k.End]), "")
				if c[t] {
					ed = append(ed, d.wholeLine(k))
				}
				c[t] = true
			}
		}
		say(sp, "emplacement(s) en double", len(ed))
		save(sp, d, ed)
	}
	return t, nil
}

func keysInt(m map[string]int) []string {
	b := map[string]bool{}
	for k := range m {
		b[k] = true
	}
	return keysOf(b)
}

const tidyTitle = "Ménage : lignes en trop écrites par l'outil"

// tidyIssue ajoute le ménage à la liste des problèmes, s'il y a quelque chose à ranger.
func (a *App) tidyIssue() {
	defer a.extraVehicles()
	s := a.scan
	keep := []*Issue{}
	for _, i := range s.rep.Issues {
		if !strings.HasPrefix(i.Title, tidyTitle) {
			keep = append(keep, i)
		}
	}
	s.rep.Issues = keep
	t, err := s.tidy(func(p string) ([]byte, error) {
		if f := s.load(p); f != nil {
			return f.Data, nil
		}
		return nil, errors.New(path.Base(p) + " est introuvable")
	})
	if err != nil || t.n == 0 {
		return
	}
	s.add(&Issue{Sev: "attention", Title: fmt.Sprintf("%s (%d)", tidyTitle, t.n), File: s.m, Items: t.items, Auto: true,
		Why:     "À force de corrections, l'outil a laissé des doublons, des objets que ton serveur refuse, ou des objets techniques qui ne sont pas du loot. Ça remplit le journal d'erreurs pour rien.",
		How:     "Les retirer, ou mettre leur quantité à 0 pour les objets techniques. Seuls les fichiers créés par l'outil sont nettoyés, plus les déclarations et les emplacements écrits deux fois.",
		FixText: fmt.Sprintf("Nettoyer %s.", num(t.n, "ligne", "lignes")),
		multi: func(get getter, _ int) (map[string][]byte, []string, error) {
			t, err := s.tidy(get)
			if err == nil && t.n == 0 {
				err = errors.New("tout est déjà propre")
			}
			if err != nil {
				return nil, nil, err
			}
			return t.out, t.order, nil
		}})
}

// clean fait le ménage juste après une correction : la sauvegarde vient d'être faite. Renvoie une phrase pour l'utilisateur.
func (a *App) clean() (string, error) {
	n := 0
	for round := 0; round < 3; round++ {
		var is *Issue
		for _, i := range a.scan.rep.Issues {
			if strings.HasPrefix(i.Title, tidyTitle) {
				is = i
			}
		}
		if is == nil {
			break
		}
		a.say("Ménage")
		for _, l := range is.Items {
			a.note("Ménage : " + l)
		}
		if err := a.applyOne(is, 0); err != nil {
			return "Le ménage n'a pas pu être fait : " + err.Error() + ".", nil
		}
		n++
		if err := a.rescan(); err != nil {
			return "", err
		}
	}
	if n == 0 {
		return "Aucun doublon.", nil
	}
	return "Ménage fait : les lignes en trop ont été retirées.", nil
}

// extraVehicles : jusqu'à la 0.12, chaque passage sur « trop de couleurs » ajoutait des véhicules.
// On compare avec la sauvegarde faite avant le premier passage.
func (a *App) extraVehicles() {
	const title = "Véhicules ajoutés en trop par l'outil"
	s := a.scan
	keep := []*Issue{}
	for _, i := range s.rep.Issues {
		if !strings.HasPrefix(i.Title, title) {
			keep = append(keep, i)
		}
	}
	s.rep.Issues = keep
	first, n := "", 0
	for _, b := range a.backups() { // de la plus récente à la plus ancienne
		if strings.Contains(b.Label, "trop de couleurs") {
			first = b.ID
			n++
		}
	}
	if n < 2 {
		return
	}
	z, err := zip.OpenReader(filepath.Join(a.backupDir(), first+".zip"))
	if err != nil {
		return
	}
	defer z.Close()
	type num2 struct{ nom, max int }
	old := map[string]map[string]num2{} // fichier -> groupe
	for _, f := range z.File {
		p := "/" + f.Name
		if !strings.HasPrefix(p, s.m+"/") || !strings.HasSuffix(p, ".xml") || !strings.Contains(p, "events") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return
		}
		b, err := io.ReadAll(io.LimitReader(r, maxXML))
		r.Close()
		if d := parseDoc(b); err == nil && d.ok() && d.Roots[0].Name == "events" {
			old[p] = map[string]num2{}
			for _, e := range d.all("event") {
				if x, y := e.kid("nominal"), e.kid("max"); x != nil && y != nil && strings.HasPrefix(e.Attrs["name"], "Vehicle") {
					old[p][e.Attrs["name"]] = num2{atoi(x.txt()), atoi(y.txt())}
				}
			}
		}
	}
	var items []string
	more := 0
	files := map[string]bool{}
	for _, v := range s.rep.Vehicles {
		for p, m := range old {
			if o, ok := m[v.Event]; ok && p == s.m+"/"+v.File && v.Nominal > o.nom {
				items = append(items, fmt.Sprintf("%s : %d voulus, %d avant", v.Label, v.Nominal, o.nom))
				more += v.Nominal - o.nom
				files[p] = true
			}
		}
	}
	if more < 5 {
		return
	}
	s.add(&Issue{Sev: "attention", Title: fmt.Sprintf("%s (%d)", title, more), File: s.m, Items: items, Vehicle: true,
		Why:     "Une ancienne version ajoutait des véhicules à chaque fois que tu corrigeais « trop de couleurs ». Plus de véhicules, c'est plus de travail pour le serveur.",
		How:     "Revenir au nombre d'avant. Les véhicules déjà sur la carte restent : il en réapparaîtra simplement moins.",
		FixText: fmt.Sprintf("Remettre les quantités d'avant (%d véhicules de moins).", more),
		multi: func(get getter, _ int) (map[string][]byte, []string, error) {
			out, order := map[string][]byte{}, []string{}
			for _, p := range keysOf(files) {
				b, err := get(p)
				if err != nil {
					return nil, nil, err
				}
				d := parseDoc(b)
				if !d.ok() {
					return nil, nil, errors.New(path.Base(p) + " est mal écrit")
				}
				var ed []edit
				for _, e := range d.all("event") {
					o, ok := old[p][e.Attrs["name"]]
					if x := e.kid("nominal"); ok && x != nil && atoi(x.txt()) > o.nom {
						ed = append(ed, d.setChild(e, "nominal", strconv.Itoa(o.nom)))
						if y := e.kid("max"); y != nil && atoi(y.txt()) > o.max {
							ed = append(ed, d.setChild(e, "max", strconv.Itoa(max(o.max, o.nom))))
						}
					}
				}
				if len(ed) > 0 {
					out[p] = splice(b, ed)
					order = append(order, p)
				}
			}
			if len(order) == 0 {
				return nil, nil, errors.New("rien à changer")
			}
			return out, order, nil
		}})
}
