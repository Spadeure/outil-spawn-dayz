package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"
)

// go test -run Terrain -v : TERRAIN=<.wrp> SPAWNS=<cfgeventspawns.xml>
func TestTerrain(t *testing.T) {
	p := os.Getenv("TERRAIN")
	if p == "" {
		t.Skip()
	}
	f, _ := os.Open(p)
	st, _ := f.Stat()
	t0 := time.Now()
	m, err := readTerrain(f, st.Size(), nil)
	if err != nil {
		t.Fatal(err)
	}
	k := map[uint8]int{}
	for _, o := range m.Obs {
		k[o.K]++
	}
	fmt.Println("lu en", time.Since(t0), "taille", m.Size, "points", m.N, "objets", len(m.Obs), k, "routes", len(m.Road))
	b, _ := os.ReadFile(os.Getenv("SPAWNS"))
	for _, e := range parseDoc(b).all("event") {
		n := e.Attrs["name"]
		if len(e.kids("pos")) < 5 {
			continue
		}
		var s, c, r, h []float64
		for _, q := range e.kids("pos") {
			x, _ := strconv.ParseFloat(q.Attrs["x"], 32)
			z, _ := strconv.ParseFloat(q.Attrs["z"], 32)
			d, _ := m.clear(float32(x), float32(z), 60)
			s, c = append(s, m.slope(float32(x), float32(z), 5)), append(c, float64(d))
			r, h = append(r, float64(m.road(float32(x), float32(z), 200))), append(h, float64(m.height(float32(x), float32(z))))
		}
		q := func(l []float64) string {
			sort.Float64s(l)
			return fmt.Sprintf("%6.1f %6.1f %6.1f", l[len(l)/10], l[len(l)/2], l[len(l)*9/10])
		}
		fmt.Printf("%-36s %4d pente %s | libre %s | route %s | alt %s\n", n, len(s), q(s), q(c), q(r), q(h))
	}
}

func TestSpots(t *testing.T) {
	p := os.Getenv("TERRAIN")
	if p == "" {
		t.Skip()
	}
	f, _ := os.Open(p)
	st, _ := f.Stat()
	m, _ := readTerrain(f, st.Size(), nil)
	b, _ := os.ReadFile(os.Getenv("SPAWNS"))
	used, _, danger := (&Scanner{}).spawnPoints(parseDoc(b), "x")
	for _, k := range []string{"helico", "voiture", "camion", "moto", "bateau"} {
		t0 := time.Now()
		l := m.find(rules[k], 40, used, nil, danger, k)
		fmt.Println(k, len(l), time.Since(t0).Round(time.Millisecond), l[:min(3, len(l))])
	}
	m.save("/tmp/t.bin")
	t0 := time.Now()
	n := loadTerrain("/tmp/t.bin")
	i, _ := os.Stat("/tmp/t.bin")
	fmt.Println("cache", time.Since(t0), i.Size()>>20, "Mo", len(n.Obs) == len(m.Obs) && n.H[99999] == m.H[99999])
	t0 = time.Now()
	s := n.draw(1536)
	fmt.Println("dessin", time.Since(t0), len(s)>>10, "Ko")
	os.WriteFile("/tmp/map.txt", []byte(s), 0o600)
}
