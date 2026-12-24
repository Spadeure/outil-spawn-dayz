package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

type ScenePart struct {
	Model string            `json:"model"`
	Name  string            `json:"name"`
	M     []float32         `json:"m"`
	Skin  map[string]string `json:"skin"` // sélection -> texture propre à cette couleur
}

func (l *Lib) skin(name string) map[string]string {
	sec := l.sec(name)
	sel, tex := l.val(sec, name, "hiddenselections"), l.val(sec, name, "hiddenselectionstextures")
	o := map[string]string{}
	for i, x := range sel {
		if i < len(tex) && tex[i] != "" {
			o[strings.ToLower(x)] = tex[i]
		}
	}
	return o
}

// readMesh garde les modèles déjà lus.
func (s *Scanner) mesh(model string) (*Mesh, error) {
	model = modelPath(model)
	if m := s.meshes[model]; m != nil {
		return m, nil
	}
	ref, ok := s.lib.files[model+".p3d"]
	if !ok {
		return nil, errors.New("Le modèle 3D est introuvable dans les mods du serveur.")
	}
	m, err := readModel(ref.e.Size, func(o, n int64) ([]byte, error) { return s.modFile(ref, o, n) })
	if err != nil {
		return nil, err
	}
	if s.meshes == nil || len(s.meshes) > 40 {
		s.meshes = map[string]*Mesh{}
	}
	s.meshes[model] = m
	return m, nil
}

// scene place l'objet et les pièces choisies sur leurs repères.
func (s *Scanner) scene(name string, parts map[string]string) ([]ScenePart, error) {
	l := s.lib
	root := modelPath(l.one(l.sec(name), name, "model"))
	m, err := s.mesh(root)
	if err != nil {
		return nil, err
	}
	out := []ScenePart{{Model: root, Name: l.proper(name), Skin: l.skin(name)}}
	low := map[string]string{}
	for k, v := range parts {
		low[strings.ToLower(k)] = v
	}
	done := map[string]bool{}
	for _, p := range m.Proxies {
		pm := modelPath(p.Model)
		cand := append([]string{}, l.proxy[pm]...)
		for sl, it := range low { // repère sans emplacement déclaré : même modèle que la pièce choisie
			if it != "" && !done[sl] && modelPath(l.one(l.sec(it), it, "model")) == pm {
				cand = append(cand, sl)
			}
		}
		sort.Strings(cand[len(l.proxy[pm]):])
		for _, sl := range cand {
			it := low[sl]
			if sl != "magazine" && (it == "" || done[sl]) {
				continue
			}
			if it == "" {
				continue
			}
			im := modelPath(l.one(l.sec(it), it, "model"))
			if _, e := s.mesh(im); e != nil {
				continue
			}
			done[sl] = true
			out = append(out, ScenePart{Model: im, Name: l.proper(it), M: p.M[:], Skin: l.skin(it)})
			break
		}
		// les chargeurs sont repérés par leur propre modèle
		if it := low["magazine"]; it != "" && !done["magazine"] && strings.Contains(pm, "magazine") {
			im := modelPath(l.one("cfgmagazines", it, "model"))
			if im == pm || strings.HasSuffix(pm, im[strings.LastIndexByte(im, '\\')+1:]) {
				if _, e := s.mesh(im); e == nil {
					done["magazine"] = true
					out = append(out, ScenePart{Model: im, Name: l.proper(it), M: p.M[:], Skin: l.skin(it)})
				}
			}
		}
	}
	return out, nil
}

func (s *Scanner) meshJSON(model string) (map[string]any, error) {
	m, err := s.mesh(model)
	if err != nil {
		return nil, err
	}
	lo, hi := [3]float32{1e9, 1e9, 1e9}, [3]float32{-1e9, -1e9, -1e9}
	for _, p := range m.Parts {
		for _, i := range m.Idx[p.First : p.First+p.Count] {
			for k := 0; k < 3; k++ {
				v := m.Pos[int(i)*3+k]
				lo[k], hi[k] = min(lo[k], v), max(hi[k], v)
			}
		}
	}
	return map[string]any{"pos": b64f(m.Pos), "nor": b64f(m.Nor), "uv": b64f(m.UV), "idx": b64u(m.Idx), "parts": m.Parts, "sel": m.Sel, "lo": lo, "hi": hi, "proxies": len(m.Proxies)}, nil
}

// texture renvoie une image ou une couleur.
func (s *Scanner) texture(p string) (map[string]any, error) {
	p = strings.ToLower(strings.Trim(strings.ReplaceAll(p, "/", "\\"), "\\ "))
	if i := strings.Index(p, "color("); strings.HasPrefix(p, "#") && i > 0 {
		v := strings.Split(strings.TrimSuffix(p[i+6:], ")"), ",")
		c := []float64{.6, .6, .6, 1}
		for k := 0; k < 4 && k < len(v); k++ {
			if f, e := strconv.ParseFloat(strings.TrimSpace(v[k]), 64); e == nil && !math.IsNaN(f) {
				c[k] = f
			}
		}
		return map[string]any{"color": c}, nil
	}
	for _, x := range []string{".tga", ".png"} {
		if strings.HasSuffix(p, x) {
			p = strings.TrimSuffix(p, x) + ".paa"
		}
	}
	ref, ok := s.lib.files[p]
	if !ok {
		return nil, fmt.Errorf("texture introuvable : %s", p)
	}
	b, err := s.modFile(ref, 0, ref.e.Size)
	if err != nil {
		return nil, err
	}
	o, err := readTexture(b, 512)
	if err != nil {
		return nil, err
	}
	return map[string]any{"png": "data:image/png;base64," + base64.StdEncoding.EncodeToString(o)}, nil
}
