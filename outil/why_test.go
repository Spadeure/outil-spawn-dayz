package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

// Rejoue l'enquête sur un vrai export : SRV=<faux serveur monté par real2.sh> MODS=<mods.json de l'export>
type rootFS struct{ FS }

func (rootFS) List(d string) (l []Info, err error) {
	es, err := os.ReadDir(os.Getenv("SRV") + d)
	for _, e := range es {
		if i, x := os.Stat(os.Getenv("SRV") + d + "/" + e.Name()); x == nil {
			l = append(l, Info{Name: e.Name(), Dir: i.IsDir(), Size: i.Size(), Mtime: i.ModTime().Unix()})
		}
	}
	return
}
func (rootFS) Read(p string, n int64) ([]byte, error) { return os.ReadFile(os.Getenv("SRV") + p) }
func (rootFS) Open(p string) (File2, error)           { return os.Open(os.Getenv("SRV") + p) }

func TestWhy(t *testing.T) {
	if os.Getenv("SRV") == "" {
		t.Skip()
	}
	s, err := Scan(rootFS{}, map[string]*File{}, "", func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	s.shared = &Shared{dir: t.TempDir()}
	if err := s.loadLib(t.TempDir() + "/x.gob"); err != nil {
		t.Fatal(err)
	}
	var mj struct {
		Mods []struct {
			Mod    struct{ ID, Name string }
			Objets []struct{ Name string }
		}
	}
	b, _ := os.ReadFile(os.Getenv("MODS"))
	json.Unmarshal(b, &mj)
	l := s.lib
	put := func(n string, m *Mod) {
		if k := strings.ToLower(n); l.sec(k) == "" {
			l.c["cfgvehicles"][k] = &cls{Class: &Class{Sec: "cfgvehicles", Name: n, Parent: "All", V: map[string][]string{"scope": {"2"}}}, mod: m}
		}
	}
	for _, x := range mj.Mods {
		var m *Mod
		for _, y := range l.Mods {
			if y.ID == x.Mod.ID {
				m = y
			}
		}
		if m == nil {
			m = &Mod{ID: x.Mod.ID, Name: x.Mod.Name}
			l.Mods = append(l.Mods, m)
		}
		for _, o := range x.Objets {
			put(o.Name, m)
		}
	}
	for k, it := range s.types {
		if !s.unknown[k] && strings.HasPrefix(it.File, "db/") {
			put(it.Name, nil)
		}
	}
	for _, i := range s.rep.Issues { // l'enquête a déjà tourné avec les mods incomplets
		_ = i
	}
	s2, _ := Scan(rootFS{}, s.cache, "", func(string) {})
	s2.lib, s2.shared = l, s.shared
	s2.explain()
	by := map[string][]string{}
	for k, c := range s2.why {
		by[c.Key] = append(by[c.Key], k+" => "+c.Short)
	}
	var ks []string
	for k := range by {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		sort.Strings(by[k])
		fmt.Println("##", k, len(by[k]))
		for _, x := range by[k] {
			if !strings.Contains(x, "_doors_") {
				fmt.Println("    ", x)
			}
		}
	}
	for _, i := range s2.rep.Issues {
		if len(i.Items) > 0 && (strings.Contains(i.Title, "(") && i.Sev == "conseil") {
			fmt.Printf("\n[%s] %s\n   %s\n   -> %s | %s | %s\n   ex: %s\n", i.Sev, i.Title, i.Why, i.How, i.FixText, i.Link, i.Items[0])
		}
	}
}
