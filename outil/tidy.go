package main

// Ménage : ce que l'outil a écrit en trop au fil des corrections (doublons, objets refusés, déclarations répétées).
// On ne touche qu'aux fichiers créés par l'outil, aux lignes en double de cfgeconomycore.xml et aux positions répétées.

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
)

var reSpace = regexp.MustCompile(`(?s)<!--.*?-->|\s+`)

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
		Why:     "À force de corrections, l'outil a laissé des doublons ou des objets que ton serveur refuse. Ce n'est pas dangereux, mais ça ne sert à rien.",
		How:     "Les retirer. Seuls les fichiers créés par l'outil sont nettoyés, plus les déclarations et les emplacements écrits deux fois.",
		FixText: fmt.Sprintf("Retirer %s en trop.", num(t.n, "ligne", "lignes")),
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
