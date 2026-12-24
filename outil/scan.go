package main

// Lecture des fichiers du serveur et recherche des pannes d'apparition.

import (
	"bytes"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	maxXML = 12 << 20
	maxRPT = 40 << 20
)

type File struct {
	Path  string
	Data  []byte
	Doc   *Doc
	Size  int64
	Mtime int64
}

type Issue struct {
	ID       string   `json:"id"`
	Sev      string   `json:"sev"` // erreur, attention, conseil
	Title    string   `json:"title"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Excerpt  string   `json:"excerpt"`
	Why      string   `json:"why"`
	How      string   `json:"how"`
	FixText  string   `json:"fixText"` // ce que fera le bouton
	Auto     bool     `json:"auto"`    // inclus dans « Tout corriger »
	Items    []string `json:"items"`
	Spots    []string `json:"spots,omitempty"` // événements qui recevront des emplacements
	Link     string   `json:"link,omitempty"`
	LinkText string   `json:"linkText,omitempty"`
	unk      []string // noms refusés par le serveur, à expliquer
	Edit     bool     `json:"edit"` // proposer l'éditeur
	Vehicle  bool     `json:"vehicle"`
	Map      bool     `json:"map"` // trouvé en lisant la carte
	Del      bool     `json:"del"` // le bouton supprime ce fichier
	Ask      *Ask     `json:"ask"`
	fix      func([]byte) ([]byte, error)
	multi    func(getter, int) (map[string][]byte, []string, error) // correction sur plusieurs fichiers
}

type Vehicle struct {
	Event   string   `json:"event"`
	Label   string   `json:"label"`
	Models  []string `json:"models"`
	Unknown []string `json:"unknown"`
	Nominal int      `json:"nominal"`
	Pos     int      `json:"pos"`
	Verdict string   `json:"verdict"` // ok, attention, ko, off, inconnu
	Reasons []string `json:"reasons"`
	File    string   `json:"file"`
}

type Item struct {
	Name    string   `json:"name"`
	Nominal int      `json:"nominal"`
	Min     int      `json:"min"`
	Cat     string   `json:"cat"`
	Usage   []string `json:"usage"`
	Value   []string `json:"value"`
	File    string   `json:"file"`
	Verdict string   `json:"verdict"`
	Text    string   `json:"text"`
	Why     string   `json:"why,omitempty"`
	Link    string   `json:"link,omitempty"`
	LinkT   string   `json:"linkText,omitempty"`
	crafted bool
	deloot  bool
}

type Report struct {
	Mission  string     `json:"mission"`
	Missions []string   `json:"missions"`
	Issues   []*Issue   `json:"issues"`
	Vehicles []*Vehicle `json:"vehicles"`
	Folders  []string   `json:"folders"`
	Files    []string   `json:"files"`
	NItems   int        `json:"nItems"`
	Log      string     `json:"log"`
	LogTime  int64      `json:"logTime"`
	LogStale bool       `json:"logStale"`
	Saved    int        `json:"saved"`
	LogLines []string   `json:"logLines"`
	Trace    []string   `json:"trace"`
	TraceOn  bool       `json:"traceOn"`
	Time     int64      `json:"time"`
}

type field struct {
	val  string
	file string
	line int
}
type child struct {
	typ      string
	min, max int
	file     string
}
type event struct {
	name     string
	f        map[string]field
	kids     []child
	files    []string
	lastFile string
	line     int
}

func (e *event) num(k string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(e.f[k].val))
	return n, err == nil
}

// Shared garde ce qui coûte cher à lire, d'une analyse à l'autre.
type Shared struct {
	dir      string
	terr     *Terrain
	terrName string
	terrImg  string
	bal      Balance
	bases    []pt // constructions des joueurs, vues dans la sauvegarde
}

type Scanner struct {
	av       *avoid
	noScope  map[string]bool
	seen     map[string]int  // ce qui est posé sur la carte
	refused  map[string]bool // objets de mods déjà refusés par le serveur
	why      map[string]*Cause
	fs       FS
	cache    map[string]*File
	files    map[string]*File
	dirs     map[string][]Info
	say      func(string)
	m        string // dossier de la mission
	rep      *Report
	types    map[string]*Item // clé en minuscules
	events   map[string]*event
	order    []string
	official *Doc
	offTried bool
	unknown  map[string]bool
	lib      *Lib
	shared   *Shared
	spMemo   map[string]bool // objets ayant déjà un équipement, pour cette analyse
	meshes   map[string]*Mesh
	setups   []int               // « classes setuped », un nombre par fichier d'équipement
	evLoads  []int               // événements ajoutés par chaque fichier
	logStart int64               // démarrage du serveur d'après le journal
	undecl   map[string][]string // fichiers présents mais non déclarés, par dossier
	logRaw   []string            // lignes utiles du journal, pour l'export
}

func (s *Scanner) list(d string) []Info {
	if l, ok := s.dirs[d]; ok {
		return l
	}
	l, _ := s.fs.List(d)
	s.dirs[d] = l
	return l
}

// find cherche un nom dans un dossier : exact, puis sans tenir compte des majuscules.
func (s *Scanner) find(dir, name string) (exact bool, near string, inf Info) {
	for _, i := range s.list(dir) {
		if i.Name == name {
			return true, "", i
		}
		if strings.EqualFold(i.Name, name) {
			near, inf = i.Name, i
		}
	}
	return false, near, inf
}

func (s *Scanner) load(p string) *File {
	if f, ok := s.files[p]; ok {
		return f
	}
	exact, _, inf := s.find(path.Dir(p), path.Base(p))
	if !exact || inf.Dir {
		return nil
	}
	if c := s.cache[p]; c != nil && c.Size == inf.Size && c.Mtime == inf.Mtime {
		s.files[p] = c
		return c
	}
	if inf.Size > maxXML {
		return nil
	}
	s.say("Lecture de " + path.Base(p))
	b, err := s.fs.Read(p, maxXML)
	if err != nil {
		s.add(&Issue{Sev: "erreur", Title: "Impossible de lire " + path.Base(p), File: p, Why: "Le serveur refuse la lecture : " + err.Error(), How: "Vérifie dans Pelican que ton compte a le droit de lire les fichiers."})
		return nil
	}
	f := &File{Path: p, Data: b, Doc: parseDoc(b), Size: inf.Size, Mtime: inf.Mtime}
	s.files[p], s.cache[p] = f, f
	return f
}

func (s *Scanner) add(i *Issue) {
	h := sha1.Sum([]byte(i.Title + "|" + i.File + "|" + strings.Join(i.Items, ",")))
	i.ID = fmt.Sprintf("%x", h[:6])
	for _, o := range s.rep.Issues {
		if o.ID == i.ID {
			return
		}
	}
	if f := s.files[i.File]; f != nil && i.Line > 0 && i.Excerpt == "" {
		i.Excerpt = excerpt(f.Data, i.Line)
	}
	s.rep.Issues = append(s.rep.Issues, i)
}

func excerpt(b []byte, line int) string {
	ls := strings.Split(string(b), "\n")
	var o strings.Builder
	for n := max(1, line-2); n <= min(len(ls), line+2); n++ {
		l := strings.TrimRight(strings.ReplaceAll(ls[n-1], "\t", "    "), "\r")
		if r := []rune(l); len(r) > 160 {
			l = string(r[:160]) + "…"
		}
		mark := "  "
		if n == line {
			mark = "> "
		}
		fmt.Fprintf(&o, "%s%4d  %s\n", mark, n, l)
	}
	return o.String()
}

var rootOf = map[string]string{"types": "types", "events": "events", "spawnabletypes": "spawnabletypes", "economy": "economy", "variables": "globals", "messages": "messages"}

func onDoc(fn func(*Doc) ([]edit, error)) func([]byte) ([]byte, error) {
	return func(b []byte) ([]byte, error) {
		d := parseDoc(b)
		if !d.ok() {
			return nil, errors.New("le fichier est mal écrit : " + d.Err)
		}
		e, err := fn(d)
		if err != nil {
			return nil, err
		}
		if len(e) == 0 {
			return nil, errors.New("rien à corriger : le fichier a déjà changé")
		}
		return splice(b, e), nil
	}
}

var reCore = regexp.MustCompile(`^core\.\d+$`)
var reTemplate = regexp.MustCompile(`(?m)^\s*template\s*=\s*"([^"]+)"`)
var reAmp = regexp.MustCompile(`&([a-zA-Z]+;|#[0-9]+;|#x[0-9a-fA-F]+;)?`)

func Scan(fs FS, cache map[string]*File, mission string, say func(string)) (*Scanner, error) {
	s := &Scanner{fs: fs, cache: cache, files: map[string]*File{}, dirs: map[string][]Info{}, say: say,
		rep: &Report{Time: time.Now().Unix(), Issues: []*Issue{}, Vehicles: []*Vehicle{}}, types: map[string]*Item{}, events: map[string]*event{}, undecl: map[string][]string{}, unknown: map[string]bool{}, noScope: map[string]bool{}}
	say("Recherche de la mission")
	if err := s.findMission(mission); err != nil {
		return nil, err
	}
	s.core()
	s.others()
	s.economy()
	s.readTypes()
	s.readEvents()
	s.checkVehicles()
	s.brokenEvents()
	s.unwrapped()
	say("Lecture du journal du serveur")
	s.readLog()
	rank := map[string]int{"erreur": 0, "attention": 1, "conseil": 2}
	sort.SliceStable(s.rep.Issues, func(a, b int) bool {
		x, y := s.rep.Issues[a], s.rep.Issues[b]
		if rank[x.Sev] != rank[y.Sev] {
			return rank[x.Sev] < rank[y.Sev]
		}
		return x.Vehicle && !y.Vehicle
	})
	for p, f := range s.files {
		if f != nil {
			s.rep.Files = append(s.rep.Files, p)
		}
	}
	sort.Strings(s.rep.Files)
	s.rep.NItems = len(s.types)
	return s, nil
}

func (s *Scanner) findMission(want string) error {
	root := s.list("/")
	var dirs []string
	for _, i := range s.list("/mpmissions") {
		if i.Dir {
			dirs = append(dirs, i.Name)
		}
	}
	if len(dirs) == 0 {
		var n []string
		for _, i := range root {
			n = append(n, i.Name)
		}
		if len(n) > 12 {
			n = n[:12]
		}
		return fmt.Errorf("Connexion réussie, mais je ne trouve pas de dossier « mpmissions » : ce n'est sans doute pas ton serveur DayZ. J'ai vu : %s. Vérifie le code du serveur dans l'identifiant.", strings.Join(n, ", "))
	}
	s.rep.Missions = dirs
	var core int64
	cn := ""
	for _, i := range root {
		if !i.Dir && strings.HasPrefix(i.Name, "core.") && i.Size > core {
			core, cn = i.Size, i.Name
		}
	}
	if core > 100<<20 {
		s.add(&Issue{Sev: "conseil", Title: fmt.Sprintf("Un fichier de plantage prend %.1f Go sur ton serveur", float64(core)/1e9), File: "/" + cn,
			Why: "DayZ a planté un jour et Linux a gardé une copie de sa mémoire. Ce fichier ne sert pas au jeu.", How: "Le supprimer pour récupérer la place.", Del: reCore.MatchString(cn)})
	}
	tpl, cfg := "", ""
	for _, i := range root {
		if !i.Dir && strings.HasSuffix(strings.ToLower(i.Name), ".cfg") && i.Size < 1<<20 {
			b, _ := s.fs.Read("/"+i.Name, 1<<20)
			if m := reTemplate.FindSubmatch(b); m != nil && (tpl == "" || strings.EqualFold(i.Name, "serverDZ.cfg")) {
				tpl, cfg = string(m[1]), i.Name
			}
		}
	}
	has := func(n string) bool {
		for _, d := range dirs {
			if d == n {
				return true
			}
		}
		return false
	}
	pick := ""
	switch {
	case has(want):
		pick = want
	case has(tpl):
		pick = tpl
	default:
		for _, d := range dirs {
			if ok, _, _ := s.find("/mpmissions/"+d, "cfgeconomycore.xml"); ok && pick == "" {
				pick = d
			}
		}
		if pick == "" {
			pick = dirs[0]
		}
	}
	s.rep.Mission, s.m = pick, "/mpmissions/"+pick
	if tpl != "" && !has(tpl) {
		s.add(&Issue{Sev: "erreur", Title: "La mission « " + tpl + " » n'existe pas", File: "/" + cfg,
			Why: "Le fichier " + cfg + " demande au serveur de charger la mission « " + tpl + " », mais ce dossier n'est pas dans mpmissions. J'ai trouvé : " + strings.Join(dirs, ", ") + ".",
			How: "Écris dans " + cfg + ", à la ligne « template », le nom exact du dossier (majuscules comprises)."})
	} else if tpl != "" && pick != tpl {
		s.add(&Issue{Sev: "attention", Title: "Tu regardes une mission que ton serveur n'utilise pas", File: "/" + cfg,
			Why: "Ton serveur charge « " + tpl + " », alors que l'analyse porte sur « " + pick + " ».", How: "Choisis « " + tpl + " » dans la liste en haut de l'écran."})
	}
	return nil
}

type ceFile struct{ path, typ string }

var ceFiles = []string{"types", "spawnabletypes", "globals", "economy", "events", "messages"}

func contains(l []string, x string) bool {
	for _, v := range l {
		if v == x {
			return true
		}
	}
	return false
}

const classesBlock = `
	<classes>
		<rootclass name="DefaultWeapon" /> <!-- armes -->
		<rootclass name="DefaultMagazine" /> <!-- chargeurs -->
		<rootclass name="Inventory_Base" /> <!-- objets -->
		<rootclass name="HouseNoDestruct" reportMemoryLOD="no" /> <!-- maisons, epaves -->
		<rootclass name="SurvivorBase" act="character" reportMemoryLOD="no" /> <!-- joueurs -->
		<rootclass name="DZ_LightAI" act="character" reportMemoryLOD="no" /> <!-- infectes, animaux -->
		<rootclass name="CarScript" act="car" reportMemoryLOD="no" /> <!-- voitures -->
		<rootclass name="BoatScript" act="car" reportMemoryLOD="no" /> <!-- bateaux -->
	</classes>
`

// core vérifie cfgeconomycore.xml et les dossiers *_ce qu'il déclare.
func (s *Scanner) core() {
	p := s.m + "/cfgeconomycore.xml"
	f := s.load(p)
	if f == nil {
		s.add(&Issue{Sev: "erreur", Title: "Le fichier cfgeconomycore.xml est introuvable", File: p, Vehicle: true,
			Why: "C'est lui qui dit au serveur quels dossiers lire (expansion_ce et les autres). Sans lui, rien de tes mods n'apparaît.", How: "Remets le fichier cfgeconomycore.xml d'origine dans le dossier de la mission."})
		return
	}
	if !s.wellFormed(f, true) {
		return
	}
	d := f.Doc
	// classes de base : souvent perdues quand on remplace le fichier par celui d'Expansion
	classes := map[string]bool{}
	for _, c := range d.all("classes") {
		for _, r := range c.kids("rootclass") {
			classes[r.Attrs["name"]] = true
		}
	}
	if len(classes) == 0 {
		s.add(&Issue{Sev: "erreur", Title: "Les classes de base manquent dans cfgeconomycore.xml", File: p, Line: d.line(d.Roots[0]), Vehicle: true, Auto: true,
			Why:     "Ce bloc dit au serveur ce qu'est une arme, un objet ou une voiture. Il disparaît quand on remplace le fichier d'origine par celui d'Expansion au lieu de les fusionner.",
			How:     "Il faut remettre le bloc <classes> d'origine au début du fichier.",
			FixText: "Remettre les classes de base de DayZ, sans toucher à tes dossiers déclarés.",
			fix: onDoc(func(d *Doc) ([]edit, error) {
				r := d.Roots[0]
				return []edit{{r.OpenEnd, r.OpenEnd, d.fixNL(classesBlock)}}, nil
			})})
	} else {
		for _, c := range [][2]string{{"CarScript", "voitures"}, {"BoatScript", "bateaux"}} {
			if !classes[c[0]] {
				name := c[0]
				s.add(&Issue{Sev: "erreur", Title: "Les " + c[1] + " ne sont pas suivis par le serveur (" + name + ")", File: p, Line: d.line(d.all("classes")[0]), Vehicle: true, Auto: true,
					Why: "Le serveur ne suit que les familles d'objets déclarées ici. Il manque celle des " + c[1] + ".", How: "Ajouter la ligne « " + name + " » dans le bloc <classes>.",
					FixText: "Ajouter la ligne manquante.",
					fix: onDoc(func(d *Doc) ([]edit, error) {
						c := d.all("classes")
						if len(c) == 0 {
							return nil, errors.New("bloc <classes> introuvable")
						}
						return []edit{d.appendTo(c[0], "\t<rootclass name=\""+name+"\" act=\"car\" reportMemoryLOD=\"no\" />\n\t")}, nil
					})})
			}
		}
	}
	for _, df := range d.all("defaults") {
		for _, x := range df.kids("default") {
			if x.Attrs["name"] == "log_ce_vehicle" && x.Attrs["value"] == "true" {
				s.rep.TraceOn = true
			}
		}
	}

	declared := map[string]map[string]bool{}
	for _, ce := range d.all("ce") {
		folder := strings.Trim(strings.ReplaceAll(ce.Attrs["folder"], "\\", "/"), "/")
		real, okDir := s.resolveDir(folder)
		if folder == "" || !okDir {
			is := &Issue{Sev: "erreur", File: p, Line: d.line(ce), Vehicle: true}
			raw := ce.Attrs["folder"]
			if real != "" {
				is.Title = "Dossier mal écrit : « " + folder + " »"
				is.Why = "Le vrai dossier s'appelle « " + real + " ». Ton serveur est sous Linux : une majuscule différente suffit pour qu'il ne trouve pas le dossier."
				is.How = "Écrire le nom exactement comme le dossier."
				is.FixText, is.Auto = "Remplacer « "+folder+" » par « "+real+" ».", true
				is.fix = onDoc(func(d *Doc) ([]edit, error) {
					var e []edit
					for _, c := range d.all("ce") {
						if c.Attrs["folder"] == raw {
							x, _ := d.setAttr(c, "folder", real)
							e = append(e, x)
						}
					}
					return e, nil
				})
				s.add(is)
				folder = real
			} else {
				is.Title = "Le dossier « " + folder + " » est déclaré mais n'existe pas"
				is.Why = "Le serveur cherche ce dossier dans la mission et ne le trouve pas : tout ce qu'il devait contenir (véhicules, objets) est ignoré."
				is.How = "Remets le dossier « " + folder + " » dans " + s.m + ". Si tu n'utilises plus ce mod, retire la déclaration."
				is.FixText = "Retirer cette déclaration (à faire seulement si tu n'utilises plus ce mod)."
				is.fix = onDoc(func(d *Doc) ([]edit, error) {
					var e []edit
					for _, c := range d.all("ce") {
						if c.Attrs["folder"] == raw {
							e = append(e, d.wholeLine(c))
						}
					}
					return e, nil
				})
				s.add(is)
				continue
			}
		}
		if declared[folder] == nil {
			declared[folder] = map[string]bool{}
			s.rep.Folders = append(s.rep.Folders, folder)
		}
		dir := s.m + "/" + folder
		for _, fn := range ce.kids("file") {
			name, typ := fn.Attrs["name"], fn.Attrs["type"]
			rawName := name // le nom écrit dans le fichier, même si on le corrige plus bas
			setFile := func(attr, val string) func([]byte) ([]byte, error) {
				rawF := ce.Attrs["folder"]
				return onDoc(func(d *Doc) ([]edit, error) {
					var e []edit
					for _, c := range d.all("ce") {
						for _, k := range c.kids("file") {
							if c.Attrs["folder"] == rawF && k.Attrs["name"] == rawName {
								if attr == "" {
									e = append(e, d.wholeLine(k))
								} else {
									x, _ := d.setAttr(k, attr, val)
									e = append(e, x)
								}
							}
						}
					}
					return e, nil
				})
			}
			exact, near, _ := s.find(path.Dir(dir+"/"+name), path.Base(name))
			if !exact && near != "" {
				s.add(&Issue{Sev: "erreur", Title: "Nom de fichier mal écrit : « " + name + " »", File: p, Line: d.line(fn), Vehicle: true, Auto: true,
					Why: "Dans « " + folder + " », le fichier s'appelle « " + near + " ». Sous Linux, les majuscules comptent : le serveur ne le trouve pas.",
					How: "Écrire le nom exactement comme le fichier.", FixText: "Remplacer « " + name + " » par « " + near + " ».", fix: setFile("name", near)})
				name = near
			} else if !exact {
				s.add(&Issue{Sev: "erreur", Title: "Fichier déclaré mais absent : " + folder + "/" + name, File: p, Line: d.line(fn), Vehicle: typ == "events",
					Why: "cfgeconomycore.xml demande de lire ce fichier, mais il n'est pas dans le dossier.", How: "Remets le fichier dans « " + folder + " », ou retire la ligne si tu ne l'utilises plus.",
					FixText: "Retirer cette ligne (à faire seulement si tu n'as plus besoin du fichier).", fix: setFile("", "")})
				declared[folder][name] = true
				continue
			}
			declared[folder][name] = true
			full := dir + "/" + name
			cf := s.load(full)
			if cf == nil {
				continue
			}
			if !s.wellFormed(cf, typ == "events") {
				continue
			}
			real := rootOf[cf.Doc.Roots[0].Name]
			if real != "" && typ != real {
				s.add(&Issue{Sev: "erreur", Title: "Mauvais type pour " + folder + "/" + name, File: p, Line: d.line(fn), Vehicle: real == "events", Auto: true,
					Why: "Il est déclaré comme « " + typ + " », alors que son contenu est de type « " + real + " ». Le serveur le lit donc de travers.",
					How: "Corriger le mot après « type= ».", FixText: "Écrire type=\"" + real + "\".", fix: setFile("type", real)})
			}
		}
	}
	// fichiers présents mais jamais déclarés
	for _, i := range s.list(s.m) {
		n := i.Name
		if !i.Dir || n == "db" || n == "env" || n == "expansion" || strings.HasPrefix(n, "storage") || strings.HasPrefix(n, ".") {
			continue
		}
		var miss [][2]string
		for _, x := range s.list(s.m + "/" + n) {
			if x.Dir || !strings.HasSuffix(strings.ToLower(x.Name), ".xml") || declared[n][x.Name] {
				continue
			}
			cf := s.load(s.m + "/" + n + "/" + x.Name)
			if cf == nil || !cf.Doc.ok() {
				continue
			}
			r := rootOf[cf.Doc.Roots[0].Name]
			if contains(ceFiles, r) {
				miss = append(miss, [2]string{x.Name, r})
			} else if cf.Doc.Roots[0].Name == "type" && declared[n] == nil { // morceau livré sans en-tête
				s.undecl[n] = append(s.undecl[n], x.Name)
			}
		}
		if len(miss) == 0 {
			continue
		}
		var names []string
		veh := false
		for _, m := range miss {
			names = append(names, m[0]+" ("+m[1]+")")
			veh = veh || m[1] == "events"
		}
		s.undecl[n] = append(s.undecl[n], names...)
		is := &Issue{Sev: "attention", File: p, Items: names, Vehicle: veh, FixText: "Ajouter la déclaration dans cfgeconomycore.xml."}
		known := declared[n] != nil
		if known {
			is.Title = "Des fichiers de « " + n + " » ne sont pas déclarés"
			is.Why = "Ils sont bien dans le dossier, mais cfgeconomycore.xml n'en parle pas : le serveur ne les lit pas."
		} else {
			is.Title = "Le dossier « " + n + " » n'est pas déclaré"
			is.Why = "Le dossier existe et contient des réglages, mais cfgeconomycore.xml n'en parle pas : le serveur l'ignore complètement."
		}
		is.How = "Si tu veux que ces fichiers comptent, il faut les déclarer. Si c'est une vieille copie, ne touche à rien."
		is.fix = onDoc(func(d *Doc) ([]edit, error) {
			lines := ""
			for _, m := range miss {
				lines += "\t\t<file name=\"" + esc(m[0]) + "\" type=\"" + m[1] + "\" />\n"
			}
			if known {
				for _, c := range d.all("ce") {
					if strings.Trim(c.Attrs["folder"], "/") == n {
						return []edit{d.appendTo(c, strings.TrimPrefix(lines, "\t")+"\t")}, nil
					}
				}
			}
			return []edit{d.appendTo(d.Roots[0], "\t<ce folder=\""+esc(n)+"\">\n"+lines+"\t</ce>\n")}, nil
		})
		s.add(is)
	}
}

// resolveDir : ("", true) si le dossier existe tel quel ; (vrai nom, false) si seules les majuscules diffèrent.
func (s *Scanner) resolveDir(folder string) (string, bool) {
	cur, real, same := s.m, []string{}, true
	for _, part := range strings.Split(folder, "/") {
		ex, near, inf := s.find(cur, part)
		if ex && inf.Dir {
			real = append(real, part)
		} else if near != "" && inf.Dir {
			real, same = append(real, near), false
		} else {
			return "", false
		}
		cur += "/" + real[len(real)-1]
	}
	if same {
		return "", true
	}
	return strings.Join(real, "/"), false
}

// ceList renvoie les fichiers lus par le serveur pour un type donné, dans l'ordre.
func (s *Scanner) ceList(typ, base string) []*File {
	var out []*File
	if f := s.load(s.m + "/" + base); f != nil {
		out = append(out, f)
	}
	c := s.files[s.m+"/cfgeconomycore.xml"]
	if c == nil || !c.Doc.ok() {
		return out
	}
	for _, ce := range c.Doc.all("ce") {
		for _, fn := range ce.kids("file") {
			if fn.Attrs["type"] == typ {
				if f := s.load(s.m + "/" + strings.Trim(ce.Attrs["folder"], "/") + "/" + fn.Attrs["name"]); f != nil {
					out = append(out, f)
				}
			}
		}
	}
	return out
}

// wellFormed signale un fichier mal écrit.
func (s *Scanner) wellFormed(f *File, veh bool) bool {
	d, base := f.Doc, path.Base(f.Path)
	if d.Err != "" {
		is := &Issue{Sev: "erreur", Title: "Le fichier " + base + " est mal écrit", File: f.Path, Line: d.ErrLine, Vehicle: veh, Edit: true,
			Why: "À la ligne " + strconv.Itoa(d.ErrLine) + ", " + d.Err + ". Le serveur risque d'ignorer tout le fichier.",
			How: "Ouvre le fichier avec le bouton ci-dessous et corrige la ligne marquée. L'outil vérifie l'écriture avant d'enregistrer."}
		fixAmp := func(b []byte) ([]byte, error) {
			o := reAmp.ReplaceAllFunc(b, func(m []byte) []byte {
				if len(m) == 1 {
					return []byte("&amp;")
				}
				return m
			})
			if x := parseDoc(o); !x.ok() {
				return nil, errors.New("il reste une autre erreur : " + x.Err)
			}
			return o, nil
		}
		if _, err := fixAmp(f.Data); err == nil {
			is.fix, is.Auto, is.FixText = fixAmp, true, "Remplacer les « & » seuls par &amp;."
		}
		s.add(is)
		return false
	}
	if len(d.Roots) > 1 {
		is := &Issue{Sev: "erreur", Title: base + " contient plusieurs blocs collés à la suite", File: f.Path, Line: d.line(d.Roots[1]), Vehicle: veh, Edit: true,
			Why: "Un fichier ne doit avoir qu'un seul bloc <" + d.Roots[0].Name + ">. Ici, un deuxième commence après la fin du premier : le serveur ne lit pas la suite. Ça arrive quand on colle les lignes d'un mod tout en bas.",
			How: "Tout regrouper dans un seul bloc."}
		same := true
		for _, r := range d.Roots {
			same = same && r.Name == d.Roots[0].Name && r.CloseStart > r.OpenEnd
		}
		if same {
			is.FixText, is.Auto = "Fusionner les blocs en un seul, sans rien perdre.", true
			is.fix = onDoc(func(d *Doc) ([]edit, error) {
				var e []edit
				for i := 1; i < len(d.Roots); i++ {
					e = append(e, edit{d.Roots[i-1].CloseStart, d.Roots[i].OpenEnd, ""})
				}
				return e, nil
			})
		}
		s.add(is)
	}
	if d.Stray >= 0 {
		l := lineAt(d.Data, d.Stray+len(d.Data[d.Stray:])-len(bytes.TrimLeft(d.Data[d.Stray:], " \t\r\n\xef\xbb\xbf")))
		s.add(&Issue{Sev: "attention", Title: "Du texte traîne en dehors des balises dans " + base, File: f.Path, Line: l, Edit: true, Vehicle: veh,
			Why: "Ce texte n'a rien à faire là et peut bloquer la lecture du fichier.", How: "Ouvre le fichier et efface ce texte."})
	}
	if d.Dashes {
		s.add(&Issue{Sev: "conseil", Title: "Un commentaire de " + base + " contient « -- »", File: f.Path,
			Why: "Deux tirets à l'intérieur d'un commentaire sont interdits en XML. DayZ les accepte souvent, mais pas toujours.", How: "Si ce fichier semble ignoré, remplace ces tirets par autre chose."})
	}
	return true
}

func (s *Scanner) others() {
	for _, dir := range []string{s.m, s.m + "/db"} {
		for _, i := range s.list(dir) {
			l := strings.ToLower(i.Name)
			if i.Dir || !strings.HasSuffix(l, ".xml") || strings.HasPrefix(l, "mapgroupcluster") || strings.HasPrefix(l, "mapcluster") || i.Name == "cfgeconomycore.xml" {
				continue
			}
			if f := s.load(dir + "/" + i.Name); f != nil {
				s.wellFormed(f, l == "events.xml" || l == "cfgeventspawns.xml")
			}
		}
	}
	for _, n := range []string{"cfgeventspawns.xml", "db/events.xml", "db/types.xml"} {
		if ok, near, _ := s.find(path.Dir(s.m+"/"+n), path.Base(n)); !ok {
			w := "Le serveur a besoin de ce fichier."
			if near != "" {
				w = "J'ai trouvé « " + near + " », mais sous Linux les majuscules comptent."
			}
			s.add(&Issue{Sev: "erreur", Title: "Le fichier " + n + " est introuvable", File: s.m + "/" + n, Vehicle: n != "db/types.xml", Why: w, How: "Remets ce fichier avec exactement ce nom."})
		}
	}
}

func (s *Scanner) economy() {
	type st struct {
		v string
		f *File
		n *Node
	}
	cur := map[string]st{}
	for _, f := range s.ceList("economy", "db/economy.xml") {
		for _, v := range f.Doc.all("vehicles") {
			for k, x := range v.Attrs {
				cur[k] = st{x, f, v}
			}
		}
	}
	why := map[string]string{
		"init":    "Le serveur ne crée pas de véhicules au démarrage.",
		"respawn": "Le serveur ne remplace jamais les véhicules détruits ou manquants.",
		"load":    "Le serveur oublie les véhicules à chaque redémarrage.",
		"save":    "Les véhicules ne sont pas sauvegardés : ils sont perdus à chaque redémarrage.",
	}
	for _, k := range []string{"init", "respawn", "load", "save"} {
		c, ok := cur[k]
		if !ok || c.v != "0" {
			continue
		}
		sev := "attention"
		if k == "init" || k == "respawn" {
			sev = "erreur"
		}
		k := k
		s.add(&Issue{Sev: sev, Title: "Véhicules : l'option « " + k + " » est coupée dans economy.xml", File: c.f.Path, Line: c.f.Doc.line(c.n), Vehicle: true, Auto: sev == "erreur",
			Why: why[k], How: "Remettre " + k + "=\"1\" sur la ligne <vehicles>.", FixText: "Remettre " + k + "=\"1\".",
			fix: onDoc(func(d *Doc) ([]edit, error) {
				var e []edit
				for _, v := range d.all("vehicles") {
					x, _ := d.setAttr(v, k, "1")
					e = append(e, x)
				}
				return e, nil
			})})
	}
}

// offPos télécharge le cfgeventspawns.xml officiel d'Expansion pour la carte.
func (s *Scanner) offPos() *Doc {
	if s.offTried {
		return s.official
	}
	s.offTried = true
	i := strings.LastIndex(s.m, ".")
	dir := map[string]string{"chernarusplus": "Chernarus", "enoch": "Enoch", "takistanplus": "TakistanPlus", "chiemsee": "Chiemsee", "namalsk": "Namalsk/Regular"}[strings.ToLower(s.m[i+1:])]
	if dir == "" {
		return nil
	}
	s.say("Téléchargement des positions officielles d'Expansion")
	u := offBase + dir + "/cfgeventspawns.xml"
	r, err := (&http.Client{Timeout: 15 * time.Second}).Get(u)
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, maxXML))
	if err != nil || r.StatusCode != 200 {
		return nil
	}
	if d := parseDoc(b); d.ok() && d.Roots[0].Name == "eventposdef" {
		s.official = d
	}
	return s.official
}

var offBase = "https://raw.githubusercontent.com/ExpansionModTeam/DayZ-Expansion-Missions/master/Template/"
