package main

// Enquête sur les noms refusés par le serveur : pour chacun, on cherche la vraie cause dans les mods chargés.

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Cause : ce que l'enquête a trouvé pour un nom.
type Cause struct {
	Cat   string // scope, parent, renomme, variante, deplace, retire, modabsent, origine, inconnu
	Short string // en une ligne
	Long  string // l'explication et la preuve
	Mod   string
	Key   string // regroupe les noms qui ont la même cause
	New   string // nouveau nom probable
	Link  string
	LinkT string
}

// moved : objets que l'auteur a lui-même déplacés dans un autre mod (vérifié sur le Workshop).
var moved = []struct {
	re             *regexp.Regexp
	from, to, id   string
	when, evidence string
}{{regexp.MustCompile(`(?i)^(aec_matado|m3a1_scout|mercedes_g4|opel_blitz|t_34_|willys_mb|zis5_|m4_tractor)`), "2536888090", "RUSForma_vehicles_historical", "3351368240", "19 octobre 2024",
	"C'est un véhicule de l'époque de la guerre, donc il en fait très probablement partie."}}

var reCap = regexp.MustCompile(`([a-z0-9])([A-Z])`)
var reNotAZ = regexp.MustCompile(`[^a-z0-9]`)
var reDigits = regexp.MustCompile(`\d+`)
var reModLine = regexp.MustCompile(`(?i)-mod=(\S+)`)

// words découpe un nom en mots : « MassImprovArmor_Red » donne mass, improv, armor, red.
func words(n string) []string {
	n = reCap.ReplaceAllString(n, "${1}_$2")
	return strings.FieldsFunc(strings.ToLower(n), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func startsWith(w, p []string) bool {
	if len(w) < len(p) {
		return false
	}
	for i := range p {
		if w[i] != p[i] {
			return false
		}
	}
	return true
}

type known struct {
	name, flat, dig string
	mod             *Mod
	w               []string
}

type inquiry struct {
	s     *Scanner
	all   []known
	byW   map[string][]*known // premier mot
	fine  map[string]bool     // parents introuvables d'objets que le serveur accepte pourtant
	files map[string]map[*Mod]int
	total map[string]int
}

func (s *Scanner) inquire() *inquiry {
	q := &inquiry{s: s, byW: map[string][]*known{}, fine: map[string]bool{}, files: map[string]map[*Mod]int{}, total: map[string]int{}}
	seen := map[string]bool{}
	for _, sec := range []string{"cfgvehicles", "cfgweapons", "cfgmagazines"} {
		for k, c := range s.lib.c[sec] {
			if seen[k] || s.unknown[k] || s.lib.one(sec, k, "scope") != "2" {
				continue
			}
			seen[k] = true
			q.all = append(q.all, known{name: c.Name, flat: reNotAZ.ReplaceAllString(k, ""), dig: strings.Join(reDigits.FindAllString(k, -1), "-"), mod: c.mod, w: words(c.Name)})
		}
	}
	sort.Slice(q.all, func(a, b int) bool { return q.all[a].name < q.all[b].name })
	for i := range q.all {
		if k := &q.all[i]; len(k.w) > 0 {
			q.byW[k.w[0]] = append(q.byW[k.w[0]], k)
		}
	}
	for k, t := range s.types {
		q.total[t.File]++
		if s.unknown[k] {
			continue
		}
		if sec := s.lib.sec(k); sec != "" {
			if q.files[t.File] == nil {
				q.files[t.File] = map[*Mod]int{}
			}
			q.files[t.File][s.lib.c[sec][k].mod]++
			if p := q.broken(sec, k); p != "" {
				q.fine[p] = true
			}
		}
	}
	return q
}

// broken renvoie le premier ancêtre que DayZ ne connaît pas.
func (q *inquiry) broken(sec, name string) string {
	ch := q.s.lib.chain(sec, name)
	for _, p := range ch[1:] {
		if q.s.unknown[p] && !q.fine[p] || q.s.lib.c[sec][p] == nil && !q.fine[p] && p != "all" {
			return p
		}
	}
	return ""
}

// owner : le mod d'où viennent la plupart des autres noms du même fichier.
func (q *inquiry) owner(file string) (m *Mod, n int, any bool) {
	for k, c := range q.files[file] {
		any = true
		if k != nil && (c > n || c == n && m != nil && k.Name < m.Name) {
			m, n = k, c
		}
	}
	return
}

// renamed cherche un nom presque identique. Les chiffres doivent être les mêmes : 2107 n'est pas 2109.
func (q *inquiry) renamed(name string, own *Mod, vanilla bool) string {
	k := strings.ToLower(name)
	flat, dig, w := reNotAZ.ReplaceAllString(k, ""), strings.Join(reDigits.FindAllString(k, -1), "-"), words(name)
	var near, ins []string
	for i := range q.all {
		c := &q.all[i]
		if vanilla != (c.mod == nil) || !vanilla && own != nil && c.mod != own {
			continue
		}
		if c.flat == flat {
			return c.name
		}
		if d := len(c.flat) - len(flat); c.dig == dig && d >= -1 && d <= 1 && len(flat) >= 8 && c.flat[0] == flat[0] && lev(c.flat, flat) == 1 {
			near = append(near, c.name)
		}
		if len(w) >= 2 && len(flat) >= 7 && len(c.w) == len(w)+1 && c.w[len(w)] == w[len(w)-1] { // un mot de plus au début ou au milieu
			for j := 0; j < len(w); j++ {
				if startsWith(c.w, w[:j]) && strings.Join(c.w[j+1:], " ") == strings.Join(w[j:], " ") {
					ins = append(ins, c.name)
					break
				}
			}
		}
	}
	if n := len(w); n > 2 && w[n-1] == w[n-2] { // dernier mot écrit deux fois
		for _, c := range q.byW[w[0]] {
			if strings.Join(c.w, " ") == strings.Join(w[:n-1], " ") {
				return c.name
			}
		}
	}
	if len(near) == 1 {
		return near[0]
	}
	if len(near) == 0 && len(ins) == 1 {
		return ins[0]
	}
	return ""
}

// variants : l'objet existe, mais pas dans cette couleur ou cette version.
func (q *inquiry) variants(name string) (base string, vs []string, m *Mod) {
	w := words(name)
	for n := len(w) - 1; n >= 1 && n >= len(w)-2; n-- {
		self := false
		vs, m = nil, nil
		for _, c := range q.byW[w[0]] {
			if !startsWith(c.w, w[:n]) || c.mod == nil {
				continue
			}
			if len(c.w) == n {
				self, m, base = true, c.mod, c.name
			} else if len(c.w) == len(w) && c.w[n] != "doors" && c.w[n] != "wheel" {
				vs, m = append(vs, strings.Join(c.w[n:], " ")), c.mod
			}
		}
		if self && len(strings.Join(w[:n], "")) >= 6 || n >= 2 && n == len(w)-1 && len(vs) >= 2 {
			if base == "" {
				base = cutWords(name, w[n:])
			}
			return base, vs, m
		}
	}
	return "", nil, nil
}

// cutWords enlève les derniers mots d'un nom, sans toucher aux majuscules.
func cutWords(n string, last []string) string {
	for i := len(last) - 1; i >= 0; i-- {
		if j := strings.LastIndex(strings.ToLower(n), last[i]); j > 0 {
			n = strings.TrimRight(n[:j], "_ ")
		}
	}
	return n
}

// nice retrouve l'écriture exacte d'un ancêtre, telle que le mod l'emploie.
func (q *inquiry) nice(sec, name, p string) string {
	for d := 0; d < 40; d++ {
		c := q.s.lib.c[sec][strings.ToLower(name)]
		if c == nil || c.Parent == "" {
			break
		}
		if name = c.Parent; strings.EqualFold(name, p) {
			return name
		}
	}
	return p
}

func search(n string) string {
	return "https://steamcommunity.com/workshop/browse/?appid=221100&searchtext=" + url.QueryEscape(n)
}

// rootName garde le début parlant d'un nom : « AEC_Matador_doors_hood » donne « AEC_Matador ».
func rootName(n string) string {
	p := strings.Split(n, "_")
	if len(p) > 2 {
		p = p[:2]
	}
	return strings.Join(p, "_")
}

func (q *inquiry) cause(name, file string) *Cause {
	s, k := q.s, strings.ToLower(name)
	vanilla := strings.HasPrefix(file, "db/")
	own, n, any := q.owner(file)
	if s.noScope[k] {
		return &Cause{Cat: "scope", Key: "scope", Short: "Existe, mais son créateur interdit qu'il apparaisse au sol",
			Long: "Le jeu connaît bien cet objet, mais il est marqué comme non posable (« scope » non public). Aucun réglage de tes fichiers ne peut le faire apparaître."}
	}
	if sec := s.lib.sec(k); sec != "" && (!vanilla || s.lib.c[sec][k].mod != nil && s.lib.one(sec, k, "scope") == "2") {
		m := "DayZ"
		if x := s.lib.c[sec][k].mod; x != nil {
			m = x.Name
		}
		if p := q.broken(sec, k); p != "" {
			p = q.nice(sec, name, p)
			now := ""
			if x := q.renamed(p, nil, true); x != "" {
				now = " Dans DayZ, il s'appelle sans doute maintenant « " + x + " »."
			}
			return &Cause{Cat: "parent", Mod: m, Key: "parent|" + m, Short: "Le mod " + m + " n'est plus à jour : l'objet dépend de « " + p + " », que DayZ n'a plus",
				Long: "Cet objet est bien dans le mod " + m + ", mais il est fabriqué à partir de « " + p + " », introuvable dans ta version de DayZ." + now + " Seul l'auteur du mod peut le réparer."}
		}
		return &Cause{Cat: "charge", Mod: m, Key: "charge|" + m, Short: "Présent dans le mod " + m + ", mais refusé par le serveur",
			Long: "Je trouve cet objet dans le mod " + m + ", avec tout ce dont il dépend. Le mod a peut-être été mis à jour après le démarrage du serveur : redémarre, puis refais l'analyse."}
	}
	for _, m := range moved {
		if m.re.MatchString(name) && !vanilla {
			has := false
			for _, x := range s.lib.Mods {
				has = has || x.ID == m.id
			}
			if !has {
				return &Cause{Cat: "deplace", Mod: m.to, Key: "deplace|" + m.id, Short: "Retiré de RUSForma_vehicles. Il est sans doute dans « " + m.to + " », que ton serveur ne charge pas",
					Long: "Le " + m.when + ", l'auteur a retiré ses véhicules historiques de RUSForma_vehicles et les a mis dans un autre mod, « " + m.to + " » (numéro " + m.id + "). Ce mod n'est pas dans ta liste. " + m.evidence,
					Link: "https://steamcommunity.com/sharedfiles/filedetails/?id=" + m.id, LinkT: "Voir ce mod sur le Workshop"}
			}
		}
	}
	if own == nil && !any && !vanilla && q.total[file] >= 3 {
		d, root := path.Base(file), rootName(name)
		if i := strings.Index(root, "_"); i >= 6 {
			root = root[:i]
		}
		return &Cause{Cat: "modabsent", Key: "modabsent|" + file, Short: "Le mod de ce fichier n'est pas chargé",
			Long: fmt.Sprintf("Aucun des %d noms de %s n'existe, ni dans DayZ ni dans les %d mods que ton serveur charge. Ce n'est donc pas une faute de frappe : c'est le mod entier qui manque.", q.total[file], d, len(s.lib.Mods)),
			Link: search(root), LinkT: "Chercher « " + root + " » sur le Workshop"}
	}
	if x := q.renamed(name, own, vanilla); x != "" {
		c := &Cause{Cat: "renomme", New: x, Key: "renomme", Short: "Nom changé : c'est sans doute « " + x + " »", Long: "Ce nom n'existe pas, mais « " + x + " » existe et lui ressemble presque lettre pour lettre."}
		if s.types[strings.ToLower(x)] != nil {
			c.Short = "Mauvais nom : le bon est sans doute « " + x + " », déjà dans tes fichiers"
			c.Long += " Il est déjà dans tes fichiers : cette ligne est donc en trop."
		}
		return c
	}
	if b, vs, m := q.variants(name); b != "" && m != nil {
		c := &Cause{Cat: "variante", Mod: m.Name, Key: "variante|" + m.Name, Short: "Le mod " + m.Name + " a « " + b + " », mais pas cette version",
			Long: "« " + b + " » existe bien dans le mod " + m.Name + ", mais pas dans cette couleur ou cette version."}
		if len(vs) > 0 {
			sort.Strings(vs)
			c.Long += " Celles qui existent : " + strings.Join(vs[:min(len(vs), 12)], ", ") + "."
		}
		return c
	}
	if vanilla {
		return &Cause{Cat: "origine", Key: "origine", Short: "Reste du fichier d'origine : cet objet n'existe pas dans ta version de DayZ",
			Long: "Ce nom est dans le fichier de base (db/types.xml), mais le jeu ne contient pas d'objet de ce nom, et je n'en trouve aucun qui lui ressemble vraiment. C'est sans danger."}
	}
	if own != nil {
		c := &Cause{Cat: "retire", Mod: own.Name, Key: "retire|" + own.Name, Short: "N'existe pas dans la version installée du mod " + own.Name,
			Long: fmt.Sprintf("Le mod %s est bien chargé : %d autres noms du même fichier y sont. Mais il ne contient rien qui s'appelle « %s », même en cherchant les noms proches. L'auteur l'a retiré, ou ce fichier a été écrit pour une autre version du mod.", own.Name, n, rootName(name)),
			Link: search(rootName(name)), LinkT: "Chercher « " + rootName(name) + " » sur le Workshop"}
		if s.lib.author[k] != "" {
			c.Long += " L'auteur le cite pourtant encore dans le fichier fourni avec son mod : c'est un oubli de sa part."
		}
		return c
	}
	return &Cause{Cat: "inconnu", Key: "inconnu", Short: "Introuvable dans DayZ et dans tous tes mods", Long: "Je n'ai trouvé ce nom, ni aucun nom vraiment proche, dans DayZ et dans tes mods chargés.",
		Link: search(rootName(name)), LinkT: "Chercher « " + rootName(name) + " » sur le Workshop"}
}

// explain remplace le constat « inconnu du serveur » par la vraie cause, une fois les mods lus.
func (s *Scanner) explain() {
	if s.lib == nil || len(s.unknown) == 0 {
		return
	}
	s.why = map[string]*Cause{}
	q := s.inquire()
	file := map[string]string{}
	name := map[string]string{}
	for k := range s.unknown {
		if t := s.types[k]; t != nil {
			file[k], name[k] = t.File, t.Name
		}
	}
	for _, v := range s.rep.Vehicles {
		for _, m := range v.Unknown {
			if k := strings.ToLower(m); name[k] == "" {
				file[k], name[k] = v.File, m
			}
		}
	}
	holes := false
	for _, m := range s.lib.Mods {
		for _, p := range m.PBOs {
			holes = holes || p.Err != ""
		}
	}
	for k, n := range name {
		c := q.cause(n, file[k])
		if holes && c.Cat != "scope" && c.Cat != "deplace" {
			c.Long += " Attention : une partie de tes mods n'a pas pu être lue, donc c'est à confirmer."
		}
		s.why[k] = c
	}
	keep := []*Issue{}
	var gen *Issue
	for _, i := range s.rep.Issues {
		if i.unk == nil {
			keep = append(keep, i)
			continue
		}
		if !i.Vehicle {
			gen = i
			continue
		}
		var why, l []string
		seen := map[string]bool{}
		for _, n := range i.unk {
			c := s.why[strings.ToLower(n)]
			if c == nil {
				continue
			}
			l = append(l, n+" : "+c.Short)
			if !seen[c.Key] {
				seen[c.Key] = true
				why = append(why, c.Long)
				if i.Link == "" {
					i.Link, i.LinkText = c.Link, c.LinkT
				}
			}
		}
		if len(l) > 0 {
			i.Items, i.Why = l, "Le serveur a refusé ces modèles au démarrage. "+strings.Join(why, " ")
			i.How = "Si le véhicule est dans un autre mod, ajoute ce mod. Sinon, retire ces modèles : les autres continueront d'apparaître."
		}
		keep = append(keep, i)
	}
	s.rep.Issues = keep
	if gen == nil {
		return
	}
	by := map[string][]string{}
	for _, n := range gen.unk {
		if c := s.why[strings.ToLower(n)]; c != nil {
			by[c.Key] = append(by[c.Key], n)
		}
	}
	var ks []string
	for k := range by {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(a, b int) bool {
		if len(by[ks[a]]) != len(by[ks[b]]) {
			return len(by[ks[a]]) > len(by[ks[b]])
		}
		return ks[a] < ks[b]
	})
	for _, k := range ks {
		if i := s.causeIssue(by[k], gen.File); i != nil {
			s.add(i)
		}
	}
}

func (s *Scanner) causeIssue(l []string, log string) *Issue {
	c := s.why[strings.ToLower(l[0])]
	var items, mine []string
	ren := map[string]string{}
	want, longs := 0, map[string]bool{}
	for _, n := range l {
		x, t := s.why[strings.ToLower(n)], s.types[strings.ToLower(n)]
		longs[x.Long] = true
		if t.Nominal > 0 {
			want++
		}
		if x.New != "" && s.types[strings.ToLower(x.New)] == nil && !strings.HasPrefix(t.File, "db/") {
			ren[strings.ToLower(n)] = x.New
		} else if !strings.HasPrefix(t.File, "db/") {
			mine = append(mine, n)
		}
	}
	for _, n := range l {
		x := s.why[strings.ToLower(n)]
		switch {
		case x.New != "":
			n += " → " + x.New
		case x.Cat == "variante" || x.Cat == "parent":
			n += " : " + x.Long
		}
		items = append(items, n)
	}
	t := map[string]string{
		"scope":     "Objets que leur créateur interdit de poser au sol",
		"parent":    "Objets cassés dans le mod " + c.Mod + " (mod plus à jour)",
		"charge":    "Objets du mod " + c.Mod + " refusés sans raison visible",
		"deplace":   "Objets partis dans un autre mod : " + c.Mod,
		"modabsent": "Mod pas chargé : tout " + s.types[strings.ToLower(l[0])].File + " est inutile",
		"renomme":   "Mauvais noms, avec un bon nom trouvé",
		"variante":  "Couleurs ou versions qui n'existent pas dans le mod " + c.Mod,
		"retire":    "Objets absents de la version installée du mod " + c.Mod,
		"origine":   "Restes sans effet dans le fichier d'origine de DayZ",
		"inconnu":   "Noms introuvables partout",
	}[c.Cat]
	why := c.Long
	if len(longs) > 1 {
		switch c.Cat {
		case "retire":
			c = &Cause{Cat: c.Cat, Mod: c.Mod} // plusieurs noms : pas de recherche unique
			why = "Le mod " + c.Mod + " est bien chargé, mais il ne contient pas ces noms, même en cherchant les noms proches. L'auteur les a retirés, ou ton fichier a été écrit pour une autre version du mod."
		case "variante":
			why = "Ces objets existent dans le mod " + c.Mod + ", mais pas dans cette couleur ou cette version. La liste ci-dessous donne celles qui existent."
		case "parent":
			why = "Ces objets sont bien dans le mod " + c.Mod + ", mais ils sont fabriqués à partir d'objets que DayZ n'a plus. Seul l'auteur du mod peut les réparer."
		case "renomme":
			why = "Ces noms n'existent pas, mais un nom presque identique existe. Vérifie la liste avant de corriger."
		case "inconnu":
			why = "Je n'ai trouvé ces noms, ni aucun nom vraiment proche, dans DayZ et dans tes mods chargés."
		}
	}
	if len(l) > 1 {
		why = strings.Replace(why, "C'est un véhicule de l'époque de la guerre, donc il en fait très probablement partie.", "Ce sont des véhicules de l'époque de la guerre, avec leurs pièces : ils en font donc très probablement partie.", 1)
	}
	eff := " Effet en jeu : aucun, leur quantité est à 0."
	if want > 0 {
		eff = fmt.Sprintf(" Effet en jeu : %s, et ça n'arrivera pas.", num(want, "de ces objets devait apparaître", "de ces objets devaient apparaître"))
	}
	how := map[string]string{
		"deplace":   "Tu veux ces véhicules : ajoute ce mod à ton serveur. Tu n'en veux pas : retire les lignes.",
		"modabsent": "Tu utilises ce mod : ajoute-le à ton serveur. Sinon, retire les lignes.",
		"renomme":   "Remplacer par le bon nom, ou retirer la ligne si le bon nom est déjà là.",
		"origine":   "Rien à faire.", "scope": "Rien à faire. Tu peux retirer les lignes pour alléger le journal.",
		"charge": "Redémarre le serveur, puis refais l'analyse. Si rien ne change, envoie un export.",
	}[c.Cat]
	if how == "" {
		how = "Retirer ces lignes : elles ne servent à rien et remplissent le journal. L'outil s'en souvient et ne proposera plus de les ajouter."
	}
	is := &Issue{Sev: "conseil", Title: fmt.Sprintf("%s (%d)", t, len(l)), File: log, Items: items, Why: why + eff, How: how, Link: c.Link, LinkText: c.LinkT}
	if len(mine)+len(ren) == 0 { // rien que des lignes d'origine de DayZ : rien à corriger, l'explication reste dans « Objets »
		return nil
	}
	if c.Cat == "charge" {
		return is
	}
	var tx []string
	if len(ren) > 0 {
		tx = append(tx, "Remplacer "+num(len(ren), "nom", "noms"))
	}
	if len(mine) > 0 {
		tx = append(tx, "Retirer "+num(len(mine), "ligne inutile", "lignes inutiles"))
	}
	is.FixText = strings.Join(tx, ". ") + ". Les fichiers d'origine de DayZ ne sont pas touchés."
	is.multi = s.cleanTypes(mine, ren)
	return is
}

// cleanTypes retire des noms et en remplace d'autres dans les fichiers des mods.
func (s *Scanner) cleanTypes(drop []string, ren map[string]string) func(getter, int) (map[string][]byte, []string, error) {
	rm := s.removeTypes(drop)
	return func(get getter, n int) (map[string][]byte, []string, error) {
		out, order := map[string][]byte{}, []string{}
		if len(drop) > 0 {
			var err error
			if out, order, err = rm(get, n); err != nil {
				return nil, nil, err
			}
		}
		for _, f := range s.ceList("types", "db/types.xml") {
			if f.Path == s.m+"/db/types.xml" || len(ren) == 0 {
				continue
			}
			b, had := out[f.Path]
			if !had {
				var err error
				if b, err = get(f.Path); err != nil {
					return nil, nil, err
				}
			}
			d := parseDoc(b)
			if !d.ok() {
				continue
			}
			var ed []edit
			for _, t := range d.all("type") {
				if x := ren[strings.ToLower(t.Attrs["name"])]; x != "" {
					e, _ := d.setAttr(t, "name", x)
					ed = append(ed, e)
				}
			}
			if len(ed) > 0 {
				out[f.Path] = splice(d.Data, ed)
				if !had {
					order = append(order, f.Path)
				}
			}
		}
		if len(out) == 0 {
			return nil, nil, errors.New("il n'y a plus rien à changer")
		}
		return out, order, nil
	}
}
