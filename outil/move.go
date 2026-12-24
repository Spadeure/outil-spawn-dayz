package main

// Reprise des réglages de l'ancien nom (dossier « StryxDoctor », jusqu'à la version 0.6.1).

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// takeOver copie l'ancien dossier dans le nouveau, une seule fois. L'ancien reste en place.
// La copie se fait à côté puis prend son nom d'un coup : une copie coupée est recommencée au prochain lancement.
func takeOver(old, neu string) string {
	if _, err := os.Stat(neu); err == nil {
		return ""
	}
	if st, err := os.Stat(old); err != nil || !st.IsDir() {
		return ""
	}
	tmp := neu + ".copie"
	os.RemoveAll(tmp)
	err := filepath.WalkDir(old, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		r, err := filepath.Rel(old, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if r == "fenetre" { // données du navigateur, recréées toutes seules
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(tmp, r), 0o700)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, r), b, 0o600); err != nil {
			return err
		}
		if i, e := d.Info(); e == nil {
			os.Chtimes(filepath.Join(tmp, r), i.ModTime(), i.ModTime())
		}
		return nil
	})
	if err == nil {
		err = os.Rename(tmp, neu)
	}
	if err != nil {
		os.RemoveAll(tmp)
		return "Reprise des anciens réglages impossible : " + err.Error()
	}
	return "Réglages et sauvegardes repris de l'ancien dossier"
}

// fixMade : la liste des fichiers créés par l'outil est rangée sous le chemin complet des sauvegardes.
func (a *App) fixMade(old string) {
	ch := false
	for k, v := range a.cfg.Made {
		if r := strings.TrimPrefix(k, old+string(filepath.Separator)); r != k {
			n := filepath.Join(a.dir, r)
			for _, p := range v {
				if !contains(a.cfg.Made[n], p) {
					a.cfg.Made[n] = append(a.cfg.Made[n], p)
				}
			}
			delete(a.cfg.Made, k)
			ch = true
		}
	}
	if ch {
		a.saveCfg()
	}
}
