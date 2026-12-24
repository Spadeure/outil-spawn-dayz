package main

// Contrôle des déclarations : chaque fichier de réglages est-il bien annoncé dans cfgeconomycore.xml ?

import (
	"bytes"
	"path"
	"sort"
	"strings"
)

type DeclFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
	OK   bool   `json:"ok"`
	Text string `json:"text"`
	Made bool   `json:"made"` // créé par l'outil
}

type DeclDir struct {
	Folder string     `json:"folder"`
	OK     bool       `json:"ok"`
	Off    bool       `json:"off"` // vieille copie, non déclarée exprès
	Files  []DeclFile `json:"files"`
}

var typeFR = map[string]string{"types": "objets", "events": "événements", "spawnabletypes": "équipement", "globals": "réglages généraux", "economy": "économie", "messages": "messages"}

// decls fait la liste de tout ce qui est déclaré, et de ce qui devrait l'être.
func (s *Scanner) decls(made []string) []*DeclDir {
	f := s.files[s.m+"/cfgeconomycore.xml"]
	if f == nil || !f.Doc.ok() {
		return nil
	}
	mine := map[string]bool{}
	for _, p := range made {
		mine[p] = true
	}
	by, seen := map[string]*DeclDir{}, map[string]bool{}
	var out []*DeclDir
	dir := func(n string) *DeclDir {
		if by[n] == nil {
			by[n] = &DeclDir{Folder: n, OK: true, Files: []DeclFile{}}
			out = append(out, by[n])
		}
		return by[n]
	}
	got := map[string]int{} // ce que le journal dit avoir lu
	if !s.rep.LogStale && s.rep.Log != "" {
		if l := s.ceList("spawnabletypes", "cfgspawnabletypes.xml"); len(l) == len(s.setups) {
			for i, x := range l {
				got[x.Path] = s.setups[i]
			}
		}
	}
	for _, ce := range f.Doc.Roots[0].kids("ce") {
		folder := strings.Trim(strings.ReplaceAll(ce.Attrs["folder"], "\\", "/"), "/")
		g := dir(folder)
		if _, ok := s.resolveDir(folder); folder == "" || !ok {
			g.OK = false
		}
		for _, k := range ce.kids("file") {
			n, p := k.Attrs["name"], s.m+"/"+folder+"/"+k.Attrs["name"]
			x := DeclFile{Name: n, Type: typeFR[k.Attrs["type"]], OK: true, Text: "Déclaré, présent et bien écrit", Made: mine[p]}
			exact, near, _ := s.find(path.Dir(p), path.Base(p))
			c := (*File)(nil)
			if exact {
				c = s.load(p)
			}
			switch {
			case x.Type == "":
				x.OK, x.Text = false, "Déclaré avec un type inconnu : « "+k.Attrs["type"]+" »"
			case !exact && near != "":
				x.OK, x.Text = false, "Le nom ne correspond pas : le vrai fichier s'appelle « "+near+" »"
			case !exact:
				x.OK, x.Text = false, "Déclaré, mais absent du dossier"
			case c == nil || !c.Doc.ok():
				x.OK, x.Text = false, "Déclaré, mais le fichier est mal écrit"
			case rootOf[c.Doc.Roots[0].Name] != "" && rootOf[c.Doc.Roots[0].Name] != k.Attrs["type"]:
				x.OK, x.Text = false, "Déclaré avec le mauvais type"
			case seen[p]:
				x.Text = "Déclaré deux fois, une seule suffit"
			default:
				if v, ok := got[c.Path]; ok && v > 0 {
					x.Text += ", et lu par le serveur au dernier démarrage"
				}
			}
			seen[p] = true
			g.OK = g.OK && x.OK
			g.Files = append(g.Files, x)
		}
	}
	for d, fs := range s.undecl {
		known := by[d] != nil
		g := dir(d)
		if !known {
			g.OK, g.Off = false, s.oldCopy(d)
		}
		for _, n := range fs {
			b, _, _ := strings.Cut(n, " (")
			if !g.Off {
				g.OK = false
			}
			g.Files = append(g.Files, DeclFile{Name: b, Text: "Pas déclaré : le serveur ne lit pas ce fichier", Made: mine[s.m+"/"+d+"/"+b]})
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		r := func(x *DeclDir) int {
			switch {
			case x.Off:
				return 2
			case x.OK:
				return 1
			}
			return 0
		}
		if r(out[a]) != r(out[b]) {
			return r(out[a]) < r(out[b])
		}
		return out[a].Folder < out[b].Folder
	})
	return out
}

func (a *App) decls() []*DeclDir { return a.scan.decls(a.cfg.Made[a.backupDir()]) }

// proof relit cfgeconomycore.xml sur le serveur et confirme que nos fichiers y sont. "" : rien à dire.
func (a *App) proof() (string, bool) {
	p := a.scan.m + "/cfgeconomycore.xml"
	b, err := a.fs.Read(p, maxXML+1)
	if err != nil {
		return "Attention : je n'ai pas pu relire cfgeconomycore.xml pour contrôler les déclarations.", false
	}
	if f := a.scan.files[p]; f == nil || !bytes.Equal(f.Data, b) {
		return "Attention : cfgeconomycore.xml vient de changer sur le serveur. Refais l'analyse.", false
	}
	n := 0
	var bad []string
	for _, g := range a.decls() {
		own := g.Folder == a.scan.ownDir()
		for _, x := range g.Files {
			if !x.Made && !own {
				continue
			}
			n++
			if !x.OK && !g.Off {
				bad = append(bad, g.Folder+"/"+x.Name)
			}
		}
	}
	if len(bad) > 0 {
		return "Attention, mal déclaré dans cfgeconomycore.xml : " + strings.Join(bad, ", ") + ". Regarde l'onglet « Déclarations ».", false
	}
	if n == 0 {
		return "", true
	}
	return "Contrôlé : " + num(n, "fichier créé par l'outil est bien déclaré", "fichiers créés par l'outil sont bien déclarés") + " dans cfgeconomycore.xml.", true
}
