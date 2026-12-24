package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestReal(t *testing.T) {
	var ps []string
	for _, g := range []string{"/mnt/user-data/uploads/221100/*/*/*.pbo", "/mnt/user-data/uploads/Addons/*.pbo"} {
		l, _ := filepath.Glob(g)
		ps = append(ps, l...)
	}
	for _, p := range ps {
		f, _ := os.Open(p)
		st, _ := f.Stat()
		b, err := readPBO(f, st.Size())
		ok, ko, tk, tb := 0, 0, 0, 0
		errs := map[string]int{}
		for i := range b.Entries {
			e := &b.Entries[i]
			if strings.HasSuffix(e.Name, ".p3d") {
				_, er := readModel(e.Size, func(o, n int64) ([]byte, error) { d := make([]byte, n); _, x := f.ReadAt(d, e.Off+o); return d, x })
				if er != nil {
					ko++
					errs[er.Error()+" ex:"+e.Name]++
				} else {
					ok++
				}
			}
			if strings.HasSuffix(e.Name, "_co.paa") || strings.HasSuffix(e.Name, "_ca.paa") {
				d, _ := e.read(f)
				if _, er := readTexture(d, 256); er != nil {
					tb++
					errs[er.Error()]++
				} else {
					tk++
				}
			}
		}
		var k []string
		for x := range errs {
			k = append(k, x)
		}
		sort.Strings(k)
		if len(k) > 4 {
			k = k[:4]
		}
		fmt.Println(filepath.Base(p), err, b.Err, "classes", len(b.Classes), "3D", ok, "/", ok+ko, "textures", tk, "/", tk+tb, k)
		f.Close()
	}
}
