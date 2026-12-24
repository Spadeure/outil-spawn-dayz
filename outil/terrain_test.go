package main

import (
	"fmt"
	"math"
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
	m, err := readTerrain(f, st.Size(), nil, sizesHere)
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
	m, _ := readTerrain(f, st.Size(), nil, sizesHere)
	b, _ := os.ReadFile(os.Getenv("SPAWNS"))
	used, _, danger := (&Scanner{}).spawnPoints(parseDoc(b), "x")
	for _, k := range []string{"helico", "voiture", "camion", "moto", "bateau"} {
		t0 := time.Now()
		l := m.find(rules[k], 40, used, nil, danger, k, nil)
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

// tailles lues dans les archives du dossier PBOS
func sizesHere(names []string) map[string]Box {
	s := &Scanner{fs: dirFS{}, dirs: map[string][]Info{"/": {}}, say: func(string) {}}
	b := s.boxes(names, os.Getenv("PBOS"))
	fmt.Println("modèles", len(names), "tailles lues", len(b))
	return b
}

type dirFS struct{ FS }

func (dirFS) List(d string) (l []Info, err error) {
	es, err := os.ReadDir(d)
	for _, e := range es {
		i, _ := os.Stat(d + "/" + e.Name())
		l = append(l, Info{Name: e.Name(), Size: i.Size()})
	}
	return
}
func (dirFS) Open(p string) (File2, error) { return os.Open(p) }

// Les murs d'une clôture se touchent bout à bout : cela prouve que l'orientation lue est la bonne.
func TestWalls(t *testing.T) {
	p := os.Getenv("TERRAIN")
	if p == "" {
		t.Skip()
	}
	f, _ := os.Open(p)
	st, _ := f.Stat()
	m, _ := readTerrain(f, st.Size(), nil, sizesHere)
	for _, sign := range []float64{1, -1} {
		var ends []Ob
		for _, o := range m.Obs {
			if o.K != obWall || o.W < 140 || o.L > 60 || o.W < 3*o.L {
				continue
			}
			s, c := math.Sincos(sign * float64(o.A) * 2 * math.Pi / 65536)
			for _, q := range []float64{-1, 1} {
				ends = append(ends, Ob{X: o.X + float32(q*c*float64(o.W)/100), Z: o.Z + float32(q*s*float64(o.W)/100)})
			}
		}
		l, st := index(m.Side, ends)
		touch := 0
		for _, e := range ends {
			n := 0
			i := min(max(int(e.Z)/cellM, 0), m.Side-1)*m.Side + min(max(int(e.X)/cellM, 0), m.Side-1)
			for _, o := range l[st[i]:st[i+1]] {
				if math.Hypot(float64(o.X-e.X), float64(o.Z-e.Z)) < .5 {
					n++
				}
			}
			if n > 1 {
				touch++
			}
		}
		fmt.Printf("sens %+.0f : %d bouts de mur, %d %% touchent le mur voisin\n", sign, len(ends), touch*100/len(ends))
	}
	// véhicules officiels : aucun ne doit être dans un mur ou un rocher
	b, _ := os.ReadFile(os.Getenv("SPAWNS"))
	for _, e := range parseDoc(b).all("event") {
		switch e.Attrs["name"] {
		case "VehicleCivilianSedan", "VehicleSedan02", "VehicleHatchback02", "VehicleOffroadHatchback", "VehicleTruck01", "VehicleOffroad02", "VehicleMotorbike":
			n, in, close := 0, 0, 0
			var only []Ob
			for _, o := range m.Obs {
				if o.W > 0 && (o.K == obWall || o.K == obRock) {
					only = append(only, o)
				}
			}
			l, st := index(m.Side, only)
			for _, k := range e.kids("pos") {
				q, _ := posOf(k)
				d, _ := near(m.Side, l, st, q.x, q.z, 20)
				n++
				if d <= 0 {
					in++
				}
				if d < 1.5 {
					close++
				}
			}
			fmt.Println(e.Attrs["name"], n, "points ; dans un mur ou rocher :", in, "; à moins de 1,5 m :", close)
		}
	}
}
