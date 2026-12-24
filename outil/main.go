package main

// Lunarkade Loot : petit serveur web local (127.0.0.1) affiché dans une fenêtre.

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const version = "0.14.0"

//go:embed ui.html
var ui []byte

type Config struct {
	Host    string                      `json:"host"`
	Port    int                         `json:"port"`
	User    string                      `json:"user"`
	Keys    map[string]string           `json:"keys"`
	Pend    bool                        `json:"pend"`
	Seen    map[string][]string         `json:"seen"`              // mods déjà connus, par serveur
	Refused map[string]map[string]int64 `json:"refused,omitempty"` // objets de mods refusés, par serveur
	Bal     map[string]Balance          `json:"bal"`               // équilibrage choisi, par serveur
	Made    map[string][]string         `json:"made"`              // fichiers créés par l'outil, par serveur
}

type App struct {
	oldLogs bool       // anciens journaux déjà relus
	mu      sync.Mutex // une seule opération serveur à la fois
	fs      FS
	pass    string
	cfg     Config
	dir     string
	cache   map[string]*File
	scan    *Scanner
	shared  *Shared
	check   *Check // dernière vérification sur la carte
	want    string
	hist    []string

	smu  sync.Mutex
	subs map[chan string]bool
	any  bool
}

func (a *App) say(s string) {
	a.smu.Lock()
	defer a.smu.Unlock()
	for c := range a.subs {
		select {
		case c <- s:
		default:
		}
	}
}

func (a *App) saveCfg() {
	b, _ := json.MarshalIndent(a.cfg, "", " ")
	os.WriteFile(filepath.Join(a.dir, "reglages.json"), b, 0o600)
}

var reBad = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (a *App) backupDir() string {
	return filepath.Join(a.dir, "sauvegardes", reBad.ReplaceAllString(a.cfg.Host+"_"+a.cfg.User, "_"))
}

func (a *App) dial() error {
	fs, key, err := dialSFTP(a.cfg.Host, a.cfg.Port, a.cfg.User, a.pass, a.cfg.Keys[a.cfg.Host])
	if err != nil {
		a.note("Connexion, message technique : " + err.Error())
		return errors.New(frConnErr(err, a.cfg.Host, a.cfg.Port))
	}
	a.cfg.Keys[a.cfg.Host] = key
	a.fs = fs
	return nil
}

// alive reconnecte si la liaison a été coupée.
func (a *App) alive() error {
	if a.pass == "" {
		return errors.New("Tu n'es plus connecté.")
	}
	if a.fs != nil {
		if _, err := a.fs.List("/"); err == nil {
			return nil
		}
		a.fs.Close()
	}
	a.say("Reconnexion")
	return a.dial()
}

func (a *App) rescan() error {
	s, err := Scan(a.fs, a.cache, a.want, a.say)
	if err != nil {
		return err
	}
	if a.scan != nil && a.scan.lib != nil {
		s.lib, s.meshes = a.scan.lib, a.scan.meshes
	}
	if a.shared == nil {
		a.shared = &Shared{dir: a.dir}
	}
	a.shared.bal = a.cfg.Bal[filepath.Base(a.backupDir())]
	s.shared = a.shared
	s.explain()
	had := a.check != nil
	a.scan, a.check = s, nil
	a.refusals()
	a.tidyIssue()
	if had {
		a.inspect()
	}
	// le journal a démarré après la dernière modification : le serveur a donc été relancé
	if a.cfg.Pend && s.rep.Log != "" && !s.rep.LogStale {
		a.cfg.Pend = false
		a.saveCfg()
	}
	return nil
}

// inspect lit la carte, puis revoit les objets refusés et le ménage avec ce qu'elle contient.
func (a *App) inspect() {
	a.check = a.scan.check()
	a.refusals()
	a.tidyIssue()
}

func (a *App) loadLib() error {
	if err := a.scan.loadLib(filepath.Join(a.dir, "cache", filepath.Base(a.backupDir())+".gob")); err != nil {
		return err
	}
	a.refusals()
	a.tidyIssue()
	return nil
}

type Backup struct {
	ID    string `json:"id"`
	Time  int64  `json:"time"`
	Label string `json:"label"`
	N     int    `json:"n"`
}

// backup copie tous les fichiers de réglages sur le PC.
func (a *App) backup(label string) (string, error) {
	a.say("Sauvegarde")
	d := a.backupDir()
	if err := os.MkdirAll(d, 0o700); err != nil {
		return "", err
	}
	if l := a.backups(); len(l) == 0 {
		label = "État d'origine"
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	n := 0
	for _, p := range a.scan.rep.Files {
		b, err := a.fs.Read(p, maxXML+1)
		if err != nil {
			return "", fmt.Errorf("lecture de %s : %w", p, err)
		}
		w, err := z.Create(strings.TrimPrefix(p, "/"))
		if err != nil {
			return "", err
		}
		if _, err = w.Write(b); err != nil {
			return "", err
		}
		n++
	}
	now := time.Now()
	z.SetComment(fmt.Sprintf("%d|%d|%s", now.Unix(), n, label))
	if err := z.Close(); err != nil {
		return "", err
	}
	id := now.Format("2006-01-02_15-04-05.000")
	return id, os.WriteFile(filepath.Join(d, id+".zip"), buf.Bytes(), 0o600)
}

func (a *App) backups() []Backup {
	out := []Backup{}
	l, _ := filepath.Glob(filepath.Join(a.backupDir(), "*.zip"))
	sort.Sort(sort.Reverse(sort.StringSlice(l)))
	for _, p := range l {
		z, err := zip.OpenReader(p)
		if err != nil {
			continue
		}
		c := strings.SplitN(z.Comment, "|", 3)
		z.Close()
		if len(c) == 3 {
			t, _ := strconv.ParseInt(c[0], 10, 64)
			out = append(out, Backup{strings.TrimSuffix(filepath.Base(p), ".zip"), t, c[2], atoi(c[1])})
		}
	}
	return out
}

// put écrit un fichier ; en cas d'échec, remet l'ancien contenu.
func (a *App) put(p string, old, data []byte) error {
	if err := a.fs.Write(p, data); err != nil {
		if e := a.fs.Write(p, old); e != nil {
			return fmt.Errorf("l'écriture de %s a échoué et l'ancien contenu n'a pas pu être remis (%v). Utilise l'onglet Sauvegardes", p, err)
		}
		return fmt.Errorf("l'écriture de %s a échoué (%v). L'ancien contenu a été remis", p, err)
	}
	delete(a.cache, p)
	a.cfg.Pend = true
	a.saveCfg()
	return nil
}

func (a *App) applyOne(i *Issue, n int) (err error) {
	defer func() {
		if err != nil {
			a.note("Correction ratée : " + i.Title + " [" + i.File + "] : " + err.Error())
		} else {
			a.note("Correction écrite : " + i.Title + " [" + i.File + "]")
		}
	}()
	if i.multi != nil {
		return a.applyMulti(i, n)
	}
	old, err := a.fs.Read(i.File, maxXML+1)
	if err != nil {
		return err
	}
	neu, err := i.fix(old)
	if err != nil {
		return err
	}
	if !parseDoc(neu).ok() {
		return errors.New("la correction donnerait un fichier mal écrit, je n'ai rien changé")
	}
	return a.put(i.File, old, neu)
}

// applyMulti écrit plusieurs fichiers ; si l'un échoue, tous reviennent à leur état d'avant.
func (a *App) applyMulti(i *Issue, n int) error {
	if i.Ask != nil {
		n = min(max(n, i.Ask.Min), i.Ask.Max)
	}
	out, order, err := i.multi(func(p string) ([]byte, error) { return a.fs.Read(p, maxXML+1) }, n)
	if err != nil {
		return err
	}
	for p, b := range out {
		if !parseDoc(b).ok() {
			return errors.New("la correction donnerait un fichier mal écrit (" + filepath.Base(p) + "), je n'ai rien changé")
		}
	}
	type done struct {
		p   string
		old []byte
	}
	var ok []done
	for _, p := range order {
		l, err := a.fs.List(path.Dir(p))
		if err != nil { // nouveau dossier de mod
			if err = a.fs.Mkdir(path.Dir(p)); err == nil {
				l = nil
			}
		}
		exists := false
		for _, x := range l {
			exists = exists || x.Name == path.Base(p)
		}
		var old []byte
		if err == nil && exists {
			old, err = a.fs.Read(p, maxXML+1)
		}
		if err == nil && !exists {
			k := a.backupDir()
			if !contains(a.cfg.Made[k], p) {
				a.cfg.Made[k] = append(a.cfg.Made[k], p)
				a.saveCfg()
			}
		}
		if err == nil {
			a.say("Écriture de " + path.Base(p))
			err = a.put(p, old, out[p])
		}
		if err != nil {
			for j := len(ok) - 1; j >= 0; j-- {
				if ok[j].old == nil {
					a.fs.Remove(ok[j].p)
					if l, e := a.fs.List(path.Dir(ok[j].p)); e == nil && len(l) == 0 {
						a.fs.Rmdir(path.Dir(ok[j].p))
					}
				} else {
					a.fs.Write(ok[j].p, ok[j].old)
				}
				delete(a.cache, ok[j].p)
			}
			return err
		}
		if !exists {
			old = nil
		}
		ok = append(ok, done{p, old})
	}
	return nil
}

func (a *App) restore(id string) (int, error) {
	if id != filepath.Base(id) || strings.ContainsAny(id, `/\`) {
		return 0, errors.New("sauvegarde inconnue")
	}
	z, err := zip.OpenReader(filepath.Join(a.backupDir(), id+".zip"))
	if err != nil {
		return 0, errors.New("sauvegarde introuvable")
	}
	defer z.Close()
	if _, err := a.backup("Avant restauration"); err != nil {
		return 0, err
	}
	n := 0
	for _, f := range z.File {
		p := "/" + f.Name
		if !strings.HasPrefix(p, "/mpmissions/") || strings.Contains(p, "..") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return n, err
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return n, err
		}
		cur, err := a.fs.Read(p, maxXML+1)
		if err == nil && bytes.Equal(cur, b) {
			continue
		}
		a.say("Restauration de " + filepath.Base(p))
		if err := a.put(p, cur, b); err != nil {
			return n, err
		}
		n++
	}
	in := map[string]bool{}
	for _, f := range z.File {
		in["/"+f.Name] = true
	}
	for _, p := range a.cfg.Made[a.backupDir()] {
		if in[p] || !strings.HasPrefix(p, "/mpmissions/") {
			continue
		}
		if _, err := a.fs.Read(p, 1); err != nil {
			continue
		}
		if err := a.fs.Remove(p); err != nil {
			return n, fmt.Errorf("les fichiers sont restaurés, mais je n'ai pas pu supprimer %s, créé par l'outil : %w", p, err)
		}
		delete(a.cache, p)
		if l, err := a.fs.List(path.Dir(p)); err == nil && len(l) == 0 {
			a.fs.Rmdir(path.Dir(p))
		}
		n++
	}
	return n, nil
}

func (a *App) state() map[string]any {
	return map[string]any{"report": a.scan.rep, "check": a.check, "own": a.scan.ownDir(), "decl": a.decls(), "backups": a.backups(), "pend": a.cfg.Pend, "host": a.cfg.Host}
}

type req struct {
	Host, User, Pass, ID, Mission, Q, Filter, Path, Text, Orig string
	Port, N                                                    int
	Pos                                                        [][2]float32
	X, Z                                                       float32
	NewKey, On                                                 bool
	Opts                                                       Choice
	Names                                                      []string
	Parts                                                      map[string]string
	Piece                                                      *Piece
}

func (a *App) handle(op string, q req) (any, error) {
	switch op {
	case "config":
		return map[string]any{"host": a.cfg.Host, "port": a.cfg.Port, "user": a.cfg.User, "version": version}, nil
	case "find":
		return findServers(max(q.Port, 1)), nil
	case "connect":
		q.Host, q.User = strings.TrimSpace(q.Host), strings.TrimSpace(q.User)
		if q.Host == "" || q.User == "" || q.Pass == "" {
			return nil, errors.New("Il manque l'adresse, l'identifiant ou le mot de passe.")
		}
		if q.Port <= 0 || q.Port > 65535 {
			q.Port = 2022
		}
		if a.fs != nil {
			a.fs.Close()
			a.fs = nil
		}
		same := a.cfg.Host == q.Host && a.cfg.User == q.User
		a.cfg.Host, a.cfg.Port, a.cfg.User, a.pass = q.Host, q.Port, q.User, q.Pass
		if !same {
			a.cfg.Pend = false
		}
		a.cache, a.want, a.check = map[string]*File{}, "", nil
		if q.NewKey {
			delete(a.cfg.Keys, q.Host)
		}
		a.say("Connexion au serveur")
		if err := a.dial(); err != nil {
			a.pass = ""
			return nil, err
		}
		if err := a.rescan(); err != nil {
			a.pass = ""
			return nil, err
		}
		a.saveCfg()
		return a.state(), nil
	case "maj":
		if err := a.update(); err != nil {
			return nil, err
		}
		go func() { // la réponse part, puis l'ancienne version se ferme
			time.Sleep(1500 * time.Millisecond)
			os.Exit(0)
		}()
		return true, nil
	case "export":
		p, err := a.export()
		if err != nil {
			return nil, err
		}
		return map[string]any{"path": p}, nil
	case "note":
		a.note("Interface : " + q.Text)
		return true, nil
	case "logout":
		if a.fs != nil {
			a.fs.Close()
		}
		a.fs, a.pass, a.scan = nil, "", nil
		return true, nil
	case "folder":
		os.MkdirAll(a.backupDir(), 0o700)
		if runtime.GOOS == "windows" {
			exec.Command("explorer.exe", a.backupDir()).Start()
		}
		return true, nil
	}
	if a.scan == nil {
		return nil, errors.New("Connecte-toi d'abord.")
	}
	if op == "items" {
		l, n := a.scan.Items(q.Q, q.Filter)
		return map[string]any{"items": l, "total": n}, nil
	}
	if op == "mods" && (a.scan.lib == nil || q.On) || a.scan.lib == nil && (op == "piece" || op == "scene") {
		if err := a.alive(); err != nil {
			return nil, err
		}
		if err := a.loadLib(); err != nil {
			return nil, err
		}
	}
	if l := a.scan.lib; l != nil {
		var mod *Mod
		for _, m := range l.Mods {
			if m.ID == q.ID {
				mod = m
			}
		}
		get := func(p string) ([]byte, error) {
			if ok, _, _ := a.scan.find(path.Dir(p), path.Base(p)); !ok {
				return nil, os.ErrNotExist
			}
			return a.fs.Read(p, maxXML+1)
		}
		switch op {
		case "mods":
			k := filepath.Base(a.backupDir())
			seen, first := a.cfg.Seen[k], a.cfg.Seen[k] == nil
			out := []ModInfo{}
			for _, m := range l.Mods {
				nw := !first && !contains(seen, m.ID)
				if i := a.scan.modInfo(m, nw); i.Total > 0 {
					out = append(out, i)
				}
			}
			return map[string]any{"mods": out, "bad": l.Bad, "report": a.scan.rep}, nil
		case "seen":
			var ids []string
			for _, m := range l.Mods {
				ids = append(ids, m.ID)
			}
			a.cfg.Seen[filepath.Base(a.backupDir())] = ids
			a.saveCfg()
			return true, nil
		case "mod":
			if mod == nil {
				return nil, errors.New("Mod introuvable.")
			}
			return map[string]any{"info": a.scan.modInfo(mod, false), "items": a.scan.modItems(mod)}, nil
		case "piece":
			return a.scan.piece(q.Q)
		case "find3d":
			return l.search(q.Q, q.Filter), nil
		case "scene":
			if err := a.alive(); err != nil {
				return nil, err
			}
			return a.scan.scene(q.Q, q.Parts)
		case "mesh":
			return a.scan.meshJSON(q.Q)
		case "tex":
			return a.scan.texture(q.Q)
		case "modplan", "modfix", "piecesave":
			if err := a.alive(); err != nil {
				return nil, err
			}
			var notes []string
			title := ""
			build := func(get getter, _ int) (map[string][]byte, []string, error) {
				return nil, nil, errors.New("rien à faire")
			}
			if op == "piecesave" {
				if q.Piece == nil {
					return nil, errors.New("Aucun réglage reçu.")
				}
				title = "Atelier : " + q.Piece.Name
				build = func(get getter, _ int) (map[string][]byte, []string, error) { return a.scan.buildPiece(get, q.Piece) }
			} else {
				if mod == nil {
					return nil, errors.New("Mod introuvable.")
				}
				title = "Mod : " + mod.Name
				var only map[string]bool
				if q.Names != nil {
					only = map[string]bool{}
					for _, n := range q.Names {
						only[strings.ToLower(n)] = true
					}
				}
				build = func(get getter, _ int) (map[string][]byte, []string, error) {
					o, r, n, e := a.scan.buildMod(get, mod, q.Opts, only)
					notes = n
					return o, r, e
				}
			}
			if op == "modplan" {
				o, r, err := build(get, 0)
				if err != nil {
					return nil, err
				}
				var fs []string
				for _, p := range r {
					if !parseDoc(o[p]).ok() {
						return nil, errors.New("Le fichier " + path.Base(p) + " serait mal écrit, je m'arrête là.")
					}
					fs = append(fs, strings.TrimPrefix(p, a.scan.m+"/"))
				}
				return map[string]any{"files": fs, "notes": notes}, nil
			}
			if _, err := a.backup("Avant : " + title); err != nil {
				return nil, fmt.Errorf("Je n'ai rien modifié, car la sauvegarde a échoué : %w", err)
			}
			if err := a.applyOne(&Issue{Title: title, File: a.scan.m, multi: func(_ getter, n int) (map[string][]byte, []string, error) { return build(get, n) }}, 0); err != nil {
				return nil, fmt.Errorf("Rien n'a été changé : %w", err)
			}
			if err := a.rescan(); err != nil {
				return nil, err
			}
			neat, err := a.clean()
			if err != nil {
				return nil, err
			}
			st := a.state()
			st["msg"] = "C'est fait : " + strings.ReplaceAll(strings.Join(notes, ", "), " à déclarer", " déclaré(s)") + ". Redémarre ton serveur DayZ pour que ça compte."
			if len(notes) == 0 {
				st["msg"] = "Réglage enregistré. Redémarre ton serveur DayZ pour que ça compte."
			}
			st["msg"] = st["msg"].(string) + " " + neat
			if t, _ := a.proof(); t != "" {
				st["msg"] = st["msg"].(string) + " " + t
			}
			return st, nil
		}
	}
	switch op {
	case "lieux":
		if err := a.alive(); err != nil {
			return nil, err
		}
		t, err := a.scan.terrain()
		if err != nil {
			return nil, err
		}
		if a.shared.terrImg == "" {
			a.say("Dessin de la carte")
			a.shared.terrImg = t.draw(1536)
		}
		r := map[string]any{"places": a.scan.places(a.check), "size": t.Size, "kinds": t.Kinds, "known": t.Known}
		if q.On {
			r["img"] = a.shared.terrImg
		}
		return r, nil
	case "chercher":
		if err := a.alive(); err != nil {
			return nil, err
		}
		return a.scan.spotsFor(q.Q, min(max(q.N, 1), 60))
	case "juger":
		t, err := a.scan.terrain()
		if err != nil {
			return nil, err
		}
		s := t.judge(pt{q.X, q.Z}, rules[ruleOf(q.Q)])
		if f := a.scan.load(a.scan.m + "/cfgeventspawns.xml"); s.OK && f != nil {
			if used, _, _ := a.scan.spawnPoints(f.Doc, q.Q); !farFrom(pt{q.X, q.Z}, used, 60) {
				s.OK, s.Why = false, "un autre emplacement est juste à côté"
			} else if a.scan.added().near(pt{q.X, q.Z}) {
				s.OK, s.Why = false, "trop près d'une base de joueur ou d'un objet que tu as ajouté"
			}
		}
		return s, nil
	}
	if op == "restarted" {
		a.cfg.Pend = false
		a.saveCfg()
	}
	if err := a.alive(); err != nil {
		return nil, err
	}
	msg := ""
	switch op {
	case "verify":
		a.check = nil
		if err := a.rescan(); err != nil {
			return nil, err
		}
		if a.scan.lib == nil { // les mods donnent les noms des objets non déclarés
			if err := a.loadLib(); err != nil {
				a.note("Mods non lus pendant la vérification : " + err.Error())
			}
		}
		a.inspect()
		return a.state(), nil
	case "supprimer":
		var is *Issue
		for _, i := range a.scan.rep.Issues {
			if i.ID == q.ID && i.Del {
				is = i
			}
		}
		if is == nil || path.Dir(is.File) != "/" || !reCore.MatchString(path.Base(is.File)) {
			return nil, errors.New("Ce fichier n'existe plus, relance l'analyse.")
		}
		if err := a.fs.Remove(is.File); err != nil {
			return nil, fmt.Errorf("Le serveur refuse de supprimer ce fichier : %w", err)
		}
		a.note("Supprimé : " + is.File)
		msg = "Fichier de plantage supprimé."
	case "scan", "restarted":
		if q.Mission != "" {
			a.want = q.Mission
		}
	case "fix":
		var is *Issue
		for _, i := range a.scan.rep.Issues {
			if i.ID == q.ID && (i.fix != nil || i.multi != nil) {
				is = i
			}
		}
		if is == nil {
			return nil, errors.New("Ce problème n'existe plus, relance l'analyse.")
		}
		if _, err := a.backup("Avant : " + is.Title); err != nil {
			return nil, fmt.Errorf("Je n'ai rien modifié, car la sauvegarde a échoué : %w", err)
		}
		a.say("Correction")
		if err := a.applyOne(is, q.N); err != nil {
			return nil, fmt.Errorf("Correction impossible : %w", err)
		}
		if k := filepath.Base(a.backupDir()); a.shared != nil && a.cfg.Bal[k] != a.shared.bal {
			if a.cfg.Bal == nil {
				a.cfg.Bal = map[string]Balance{}
			}
			a.cfg.Bal[k] = a.shared.bal
			a.saveCfg()
		}
		if err := a.rescan(); err != nil {
			return nil, err
		}
		neat, err := a.clean()
		if err != nil {
			return nil, err
		}
		msg = "Corrigé. Redémarre ton serveur DayZ pour que ça compte. " + neat
		for _, i := range a.scan.rep.Issues {
			if i.ID == q.ID {
				a.note("Toujours signalé après correction : " + i.Title)
				msg = "Le fichier a été modifié, mais le problème est toujours signalé. Tu peux restaurer la sauvegarde."
			}
		}
	case "fixall":
		if _, err := a.backup("Avant : tout corriger"); err != nil {
			return nil, fmt.Errorf("Je n'ai rien modifié, car la sauvegarde a échoué : %w", err)
		}
		n := 0
		tried := map[string]bool{}
		var fails []string
		for round := 0; round < 6; round++ {
			did := 0
			for _, i := range a.scan.rep.Issues {
				if i.Auto && (i.fix != nil || i.multi != nil && i.Ask == nil) && !tried[i.ID] {
					tried[i.ID] = true
					a.say("Correction : " + i.Title)
					if err := a.applyOne(i, 0); err != nil {
						fails = append(fails, i.Title+" ("+err.Error()+")")
						continue
					}
					did++
				}
			}
			n += did
			if err := a.rescan(); err != nil {
				return nil, err
			}
			if did == 0 {
				break
			}
		}
		neat, err := a.clean()
		if err != nil {
			return nil, err
		}
		msg = fmt.Sprintf("%d correction(s) faite(s). Redémarre ton serveur DayZ pour que ça compte. %s", n, neat)
		if len(fails) > 0 {
			msg += " Non corrigé : " + strings.Join(fails, " ; ")
		}
	case "restore":
		n, err := a.restore(q.ID)
		if err != nil {
			return nil, err
		}
		msg = fmt.Sprintf("Sauvegarde restaurée : %d fichier(s) remis en place. Redémarre ton serveur DayZ.", n)
		if n == 0 {
			msg = "Rien à restaurer : les fichiers sont déjà identiques à cette sauvegarde."
		}
	case "poser", "oter":
		label := ""
		for _, v := range a.scan.rep.Vehicles {
			if v.Event == q.Q {
				label = v.Label
			}
		}
		if label == "" || len(q.Pos) == 0 || len(q.Pos) > 200 {
			return nil, errors.New("Choisis un véhicule et au moins un emplacement.")
		}
		var l []pt
		for _, p := range q.Pos {
			l = append(l, pt{p[0], p[1]})
		}
		fn := addSpots(q.Q, l, nil)
		msg = fmt.Sprintf("%s pour « %s ». Redémarre ton serveur DayZ pour que ça compte.", num(len(l), "emplacement ajouté", "emplacements ajoutés"), label)
		if op == "oter" {
			fn = addSpots(q.Q, nil, func(p pt) bool { return !farFrom(p, l, .6) })
			msg = fmt.Sprintf("%s pour « %s ». Redémarre ton serveur DayZ pour que ça compte.", num(len(l), "emplacement retiré", "emplacements retirés"), label)
		}
		if _, err := a.backup("Avant : emplacements de " + label); err != nil {
			return nil, fmt.Errorf("Je n'ai rien modifié, car la sauvegarde a échoué : %w", err)
		}
		if err := a.applyOne(&Issue{File: a.scan.m + "/cfgeventspawns.xml", fix: fn}, 0); err != nil {
			return nil, err
		}
	case "backup":
		if _, err := a.backup("Sauvegarde manuelle"); err != nil {
			return nil, err
		}
		msg = "Sauvegarde faite."
	case "read", "write":
		if !contains(a.scan.rep.Files, q.Path) {
			return nil, errors.New("Ce fichier n'est pas modifiable ici.")
		}
		cur, err := a.fs.Read(q.Path, maxXML+1)
		if err != nil {
			return nil, err
		}
		if op == "read" {
			return map[string]any{"text": string(cur)}, nil
		}
		d := &Doc{Data: cur}
		norm := strings.ReplaceAll(string(cur), "\r\n", "\n")
		if norm != strings.ReplaceAll(q.Orig, "\r\n", "\n") {
			return nil, errors.New("Le fichier a changé sur le serveur entre-temps. Ferme et rouvre-le.")
		}
		neu := []byte(d.fixNL(q.Text))
		if x := parseDoc(neu); !x.ok() {
			return nil, fmt.Errorf("Pas enregistré : à la ligne %d, %s.", x.ErrLine, x.Err)
		}
		if _, err := a.backup("Avant modification de " + filepath.Base(q.Path)); err != nil {
			return nil, err
		}
		if err := a.put(q.Path, cur, neu); err != nil {
			return nil, err
		}
		msg = "Fichier enregistré. Redémarre ton serveur DayZ pour que ça compte."
	case "trace":
		p := a.scan.m + "/cfgeconomycore.xml"
		val := strconv.FormatBool(q.On)
		is := &Issue{File: p, fix: onDoc(func(d *Doc) ([]edit, error) {
			var ed []edit
			df := d.all("defaults")
			add := ""
			for _, k := range []string{"log_ce_vehicle", "log_ce_dynamicevent"} {
				hit := false
				for _, b := range df {
					for _, x := range b.kids("default") {
						if x.Attrs["name"] == k {
							e, _ := d.setAttr(x, "value", val)
							ed, hit = append(ed, e), true
						}
					}
				}
				if !hit {
					add += "\t\t<default name=\"" + k + "\" value=\"" + val + "\"/>\n"
				}
			}
			if add != "" && len(df) > 0 {
				ed = append(ed, d.appendTo(df[0], add+"\t"))
			} else if add != "" {
				ed = append(ed, d.appendTo(d.Roots[0], "\t<defaults>\n"+add+"\t</defaults>\n"))
			}
			return ed, nil
		})}
		if _, err := a.backup("Avant : suivi des véhicules"); err != nil {
			return nil, err
		}
		if err := a.applyOne(is, 0); err != nil {
			return nil, err
		}
		msg = "Suivi désactivé."
		if q.On {
			msg = "Suivi activé. Redémarre ton serveur DayZ, attends 5 minutes, puis refais l'analyse."
		}
	default:
		return nil, errors.New("action inconnue")
	}
	if op != "fix" && op != "fixall" {
		if err := a.rescan(); err != nil {
			return nil, err
		}
	}
	st := a.state()
	if op == "fix" || op == "fixall" || op == "restore" {
		if t, _ := a.proof(); t != "" {
			msg += " " + t
		}
	}
	st["msg"] = msg
	return st, nil
}

func main() {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	if v := os.Getenv("LOOT_DIR"); v != "" {
		base = v
	}
	moved := takeOver(filepath.Join(base, "StryxDoctor"), filepath.Join(base, "Lunarkade Loot"))
	a := &App{dir: filepath.Join(base, "Lunarkade Loot"), cache: map[string]*File{}, subs: map[chan string]bool{}}
	if v := os.Getenv("LOOT_OFFICIAL"); v != "" {
		offBase = v
	}
	go cleanOld()
	os.MkdirAll(a.dir, 0o700)
	if b, err := os.ReadFile(filepath.Join(a.dir, "reglages.json")); err == nil {
		json.Unmarshal(b, &a.cfg)
	}
	if a.cfg.Keys == nil {
		a.cfg.Keys = map[string]string{}
	}
	if a.cfg.Seen == nil {
		a.cfg.Seen = map[string][]string{}
	}
	if a.cfg.Made == nil {
		a.cfg.Made = map[string][]string{}
	}
	if a.cfg.Port == 0 {
		a.cfg.Port = 2022
	}
	if moved != "" {
		a.note(moved)
	}
	a.fixMade(filepath.Join(base, "StryxDoctor"))
	rb := make([]byte, 16)
	rand.Read(rb)
	token := hex.EncodeToString(rb)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.Exit(1)
	}
	addr := ln.Addr().String()
	guard := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Host != addr || (r.Header.Get("X-Token") != token && r.URL.Query().Get("t") != token) {
			http.Error(w, "refusé", 403)
			return false
		}
		return true
	}
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; img-src data:")
		w.Write(ui)
	})
	http.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		c := make(chan string, 32)
		a.smu.Lock()
		a.subs[c], a.any = true, true
		a.smu.Unlock()
		defer func() { a.smu.Lock(); delete(a.subs, c); a.smu.Unlock() }()
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, ": ok\n\n")
		fl.Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case s := <-c:
				b, _ := json.Marshal(s)
				fmt.Fprintf(w, "data: %s\n\n", b)
			case <-time.After(15 * time.Second):
				fmt.Fprint(w, ": ping\n\n")
			}
			fl.Flush()
		}
	})
	http.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || !guard(w, r) {
			return
		}
		var q req
		json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&q)
		op := strings.TrimPrefix(r.URL.Path, "/api/")
		if op == "majvoir" { // sans attendre les autres opérations
			w.Header().Set("Content-Type", "application/json")
			o, err := lastRelease()
			if err != nil {
				json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"ok": map[string]any{"actuelle": version, "derniere": o}})
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		t0 := time.Now()
		out, err := a.handle(op, q)
		if d := time.Since(t0); d > 2*time.Second && op != "find" {
			a.note(fmt.Sprintf("Durée de « %s » : %.1f s", op, d.Seconds()))
		}
		if err != nil {
			a.note("Erreur (" + op + ") : " + err.Error())
		} else if op == "connect" || op == "scan" || op == "restore" {
			a.note("Réussi : " + op)
		}
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": out})
	})
	u := "http://" + addr + "/?t=" + url.QueryEscape(token)
	go openWindow(u, filepath.Join(a.dir, "fenetre"))
	go func() { // on quitte quand la fenêtre est fermée
		idle, born := 0, time.Now()
		for range time.Tick(time.Second) {
			a.smu.Lock()
			n, any := len(a.subs), a.any
			a.smu.Unlock()
			if n > 0 {
				idle = 0
			} else if idle++; any && idle > 6 || !any && time.Since(born) > 3*time.Minute {
				a.mu.Lock() // attend la fin d'une écriture en cours
				os.Exit(0)
			}
		}
	}()
	http.Serve(ln, nil)
}

func openWindow(u, profile string) {
	if runtime.GOOS != "windows" {
		fmt.Println(u)
		return
	}
	for _, b := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		for _, x := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			p := filepath.Join(os.Getenv(b), x)
			if _, err := os.Stat(p); err == nil {
				if exec.Command(p, "--app="+u, "--user-data-dir="+profile, "--window-size=1180,820", "--no-first-run", "--no-default-browser-check").Start() == nil {
					return
				}
			}
		}
	}
	exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
}
