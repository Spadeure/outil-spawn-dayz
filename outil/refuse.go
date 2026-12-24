package main

// Mémoire des refus : un objet cassé dans son mod ne doit pas être proposé à l'ajout après avoir été retiré.

import (
	"io"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

func (m *Mod) time() (t int64) {
	for _, p := range m.PBOs {
		t = max(t, p.Mtime)
	}
	return
}

// learn note les objets d'un mod que le serveur a refusés. at : heure du journal.
func (a *App) learn(names map[string]bool, at int64) bool {
	k, l := filepath.Base(a.backupDir()), a.scan.lib
	if a.cfg.Refused == nil {
		a.cfg.Refused = map[string]map[string]int64{}
	}
	if a.cfg.Refused[k] == nil {
		a.cfg.Refused[k] = map[string]int64{}
	}
	neu := false
	for n := range names {
		sec := l.sec(n)
		if sec == "" || l.c[sec][n].mod == nil {
			continue
		}
		if t := l.c[sec][n].mod.time(); at >= t && a.cfg.Refused[k][n] != t {
			a.cfg.Refused[k][n], neu = t, true
		}
	}
	return neu
}

// refusals met à jour la mémoire avec le journal actuel, et une fois avec les anciens.
func (a *App) refusals() {
	s := a.scan
	if s == nil || s.lib == nil {
		return
	}
	neu := a.learn(s.unknown, s.rep.LogTime)
	if !a.oldLogs && s.rep.Log != "" {
		a.oldLogs = true
		d := path.Dir(s.rep.Log)
		var l []Info
		for _, i := range s.list(d) {
			if !i.Dir && strings.HasSuffix(strings.ToLower(i.Name), ".rpt") && path.Join(d, i.Name) != s.rep.Log {
				l = append(l, i)
			}
		}
		sort.Slice(l, func(a, b int) bool { return l[a].Mtime > l[b].Mtime })
		for _, i := range l[:min(len(l), 8)] {
			f, err := a.fs.Open(path.Join(d, i.Name))
			if err != nil {
				continue
			}
			b := make([]byte, min(i.Size, 3<<20)) // les refus sont écrits au démarrage, donc au début
			n, err := f.ReadAt(b, 0)
			f.Close()
			if err != nil && err != io.EOF {
				continue
			}
			names := map[string]bool{}
			for _, x := range strings.Split(string(b[:n]), "\n") {
				if m := reIgn.FindStringSubmatch(x); m != nil {
					names[strings.ToLower(m[1])] = true
				}
			}
			neu = a.learn(names, i.Mtime) || neu
		}
	}
	kids := map[string]bool{}
	// un objet fabriqué à partir d'un nom que le serveur dit inconnu sera refusé lui aussi
	gone := map[string]bool{}
	if s.seen != nil { // il faut savoir ce qui est vraiment sur la carte pour ne pas condamner un objet qui marche
		for n := range s.unknown {
			gone[n] = !s.noScope[n]
		}
	}
	above := func(sec, k string) (l []string) {
		for _, p := range s.lib.chain(sec, k)[1:] {
			if gone[p] {
				l = append(l, p)
			}
		}
		return
	}
	for _, sec := range []string{"cfgvehicles", "cfgweapons", "cfgmagazines"} {
		for k := range s.lib.c[sec] { // sauf si un objet du même genre est bien là
			if s.seen[k] > 0 {
				for _, p := range above(sec, k) {
					gone[p] = false
				}
			}
		}
		for k, c := range s.lib.c[sec] {
			if c.mod != nil && s.seen[k] == 0 && len(above(sec, k)) > 0 {
				kids[k] = true
			}
		}
	}
	mem := a.cfg.Refused[filepath.Base(a.backupDir())]
	for n := range mem {
		if s.seen[n] > 0 && !s.unknown[n] {
			delete(mem, n) // il est sur la carte : il marche
			neu = true
		}
	}
	if len(kids) > 0 {
		neu = a.learn(kids, 1<<62) || neu
	}
	if neu {
		a.saveCfg()
	}
	s.refused = map[string]bool{}
	for n, t := range mem {
		if sec := s.lib.sec(n); sec != "" && s.lib.c[sec][n].mod != nil && s.lib.c[sec][n].mod.time() == t { // mod mis à jour depuis : on lui redonne sa chance
			s.refused[n] = true
		}
	}
}
