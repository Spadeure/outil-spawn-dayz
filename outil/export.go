package main

// Export : un zip à envoyer à Claude, sans mot de passe, adresse ni identifiant.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

var (
	reIP    = regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}(:\d+)?\b`)
	reSteam = regexp.MustCompile(`\b7656\d{13}\b`)
	reGUID  = regexp.MustCompile(`(?i)\bid=\S+`)
	reWho   = regexp.MustCompile(`(?i)(player\s+)"[^"]*"`)
	reSec   = regexp.MustCompile(`(?i)(password\w*\s*[=:]\s*)\S+`)
)

func clean(s string) string {
	s = reWho.ReplaceAllString(s, `${1}"(joueur)"`)
	s = reSec.ReplaceAllString(s, "${1}(masqué)")
	s = reGUID.ReplaceAllString(s, "id=(masqué)")
	s = reSteam.ReplaceAllString(s, "(steam)")
	return reIP.ReplaceAllString(s, "(ip)")
}

// note garde l'historique de ce que l'outil a fait ou raté.
func (a *App) note(s string) {
	for _, x := range []string{a.pass, a.cfg.User, a.cfg.Host} {
		if len(x) > 2 {
			s = strings.ReplaceAll(s, x, "(masqué)")
		}
	}
	a.hist = append(a.hist, time.Now().Format("02/01/2006 15:04:05")+"  "+clean(s))
	if len(a.hist) > 500 {
		a.hist = a.hist[1:]
	}
}

func (a *App) export() (string, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	var zerr error
	put := func(name string, b []byte) {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write(b)
		}
		if err != nil && zerr == nil {
			zerr = err
		}
	}
	var t strings.Builder
	fmt.Fprintf(&t, "LUNARKADE LOOT %s, export du %s, %s\r\n", version, time.Now().Format("02/01/2006 15:04"), runtime.GOOS)
	if a.scan == nil {
		t.WriteString("\r\nAucune analyse : la connexion n'a pas abouti.\r\n")
	} else {
		r := a.scan.rep
		fmt.Fprintf(&t, "Mission : %s\r\nDossiers lus : %s\r\nJournal : %s (ancien : %v)\r\nRedémarrage en attente : %v\r\n", r.Mission, strings.Join(r.Folders, ", "), r.Log, r.LogStale, a.cfg.Pend)
		if x := a.shared.terr; x != nil {
			fmt.Fprintf(&t, "Terrain : %d obstacles, vraie taille lue pour %d modèles sur %d\r\n", len(x.Obs), x.Known, x.Kinds)
		}
		t.WriteString("\r\n=== VÉHICULES ===\r\n")
		for _, v := range r.Vehicles {
			fmt.Fprintf(&t, "[%s] %s (%s) voulus=%d positions=%d fichier=%s %s\r\n", v.Verdict, v.Label, v.Event, v.Nominal, v.Pos, v.File, strings.Join(v.Reasons, " ; "))
		}
		t.WriteString("\r\n=== PROBLÈMES ===\r\n")
		for _, i := range r.Issues {
			fix := "AUCUNE CORRECTION AUTOMATIQUE"
			if i.fix != nil || i.multi != nil {
				fix = "bouton : " + i.FixText
			}
			fmt.Fprintf(&t, "[%s] %s\r\n  où : %s ligne %d\r\n  pourquoi : %s\r\n  %s\r\n", i.Sev, i.Title, i.File, i.Line, i.Why, fix)
			if len(i.Items) > 0 {
				fmt.Fprintf(&t, "  liste : %s\r\n", strings.Join(i.Items, ", "))
			}
			t.WriteString("\r\n")
		}
		j, _ := json.MarshalIndent(r, "", " ")
		put("rapport.json", []byte(clean(string(j))))
		for _, p := range r.Files {
			if f := a.scan.files[p]; f != nil {
				put("fichiers"+p, f.Data)
			}
		}
		if l := a.scan.lib; l != nil {
			var ms []any
			for _, m := range l.Mods {
				ms = append(ms, map[string]any{"mod": a.scan.modInfo(m, false), "objets": a.scan.modItems(m)})
			}
			j, _ := json.MarshalIndent(map[string]any{"mods": ms, "illisibles": l.Bad, "archives_lues": l.Read, "secondes_reseau": l.Secs}, "", " ")
			put("mods.json", j)
		}
		if a.check == nil && a.fs != nil && a.alive() == nil {
			a.check = a.scan.check()
		}
		if a.check != nil {
			j, _ := json.MarshalIndent(a.check, "", " ")
			put("carte.json", j)
		}
		var tree strings.Builder
		var ds []string
		for d := range a.scan.dirs {
			ds = append(ds, d)
		}
		sort.Strings(ds)
		for _, d := range ds {
			fmt.Fprintf(&tree, "%s\r\n", d)
			for _, i := range a.scan.dirs[d] {
				k := ""
				if i.Dir {
					k = "/"
				}
				fmt.Fprintf(&tree, "   %s%s  %d\r\n", i.Name, k, i.Size)
			}
		}
		put("dossiers.txt", []byte(tree.String()))
		put("journal_serveur.txt", []byte(clean(strings.Join(a.scan.logRaw, "\r\n"))))
	}
	t.WriteString("\r\n=== CE QUE L'OUTIL A FAIT ===\r\n" + strings.Join(a.hist, "\r\n") + "\r\n")
	put("rapport.txt", append([]byte("\xef\xbb\xbf"), clean(t.String())...))
	if err := z.Close(); err != nil {
		return "", err
	}
	if zerr != nil {
		return "", zerr
	}
	home, _ := os.UserHomeDir()
	name := "Lunarkade_Loot_export_" + time.Now().Format("2006-01-02_15-04-05") + ".zip"
	for _, base := range []string{filepath.Join(home, "Downloads"), filepath.Join(home, "Desktop"), a.dir} {
		if st, err := os.Stat(base); err != nil || !st.IsDir() {
			continue
		}
		d := filepath.Join(base, "Lunarkade Loot")
		if os.MkdirAll(d, 0o755) != nil {
			continue
		}
		p := filepath.Join(d, name)
		if os.WriteFile(p, buf.Bytes(), 0o644) == nil {
			if runtime.GOOS == "windows" {
				exec.Command("explorer.exe", d).Start()
			}
			return p, nil
		}
	}
	return "", errors.New("Impossible d'enregistrer l'export sur ce PC.")
}
