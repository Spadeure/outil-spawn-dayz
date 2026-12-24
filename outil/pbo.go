package main

// Lecture des mods : archives PBO et fichiers de configuration (binaires ou texte).

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type Entry struct {
	Name string // chemin complet en minuscules, préfixe compris
	Off  int64
	Size int64
	Orig int64
	Pack bool
}

type PBO struct {
	Path    string
	Size    int64
	Mtime   int64
	Prefix  string
	Entries []Entry
	Classes []*Class
	Err     string
}

type Class struct {
	Sec, Name, Parent string
	V                 map[string][]string // valeurs utiles seulement
	Add               map[string][]string // valeurs ajoutées avec +=
}

// clés gardées ; le reste (sons, animations...) ne sert pas ici
var keep = map[string]bool{"scope": true, "model": true, "displayname": true, "attachments": true, "inventoryslot": true, "magazines": true, "chamberablefrom": true,
	"hiddenselections": true, "hiddenselectionstextures": true, "itemsize": true, "weight": true, "varquantitymax": true, "count": true, "simulation": true}
var sections = map[string]bool{"cfgvehicles": true, "cfgweapons": true, "cfgmagazines": true, "cfgnonaivehicles": true}

// toc lit seulement la liste des fichiers de l'archive.
func (p *PBO) toc(f io.ReaderAt, size int64) error {
	for n := int64(64 << 10); ; n *= 4 { // l'en-tête est petit : on évite de tout télécharger
		n = min(n, size)
		h := make([]byte, n)
		if k, e := f.ReadAt(h, 0); e != nil && !(e == io.EOF && int64(k) == n) {
			return e
		}
		if p.header(h) {
			return nil
		}
		if n == size || n > 64<<20 {
			return errors.New("en-tête incomplet")
		}
	}
}

func readPBO(f io.ReaderAt, size int64) (p *PBO, err error) {
	p = &PBO{}
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("archive illisible (%v)", e)
		}
	}()
	if err := p.toc(f, size); err != nil {
		return p, err
	}
	for _, e := range p.Entries {
		b := e.Name[strings.LastIndexByte(e.Name, '\\')+1:]
		if b != "config.bin" && b != "config.cpp" || e.Size > 32<<20 {
			continue
		}
		d, er := e.read(f)
		if er != nil {
			p.Err = er.Error()
			continue
		}
		var cl []*Class
		if bytes.HasPrefix(d, []byte("\x00raP")) {
			cl, er = rapClasses(d)
		} else {
			cl = textClasses(d)
		}
		if er != nil {
			p.Err = er.Error()
		}
		p.Classes = append(p.Classes, cl...)
	}
	return p, nil
}

func (e *Entry) read(f io.ReaderAt) ([]byte, error) {
	d := make([]byte, e.Size)
	if k, er := f.ReadAt(d, e.Off); er != nil && !(er == io.EOF && int64(k) == e.Size) {
		return nil, er
	}
	if e.Pack {
		return lzss(d, int(e.Orig))
	}
	return d, nil
}

func (p *PBO) header(h []byte) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	r := &rd{b: h}
	p.Entries, p.Prefix = nil, ""
	for {
		n := r.str()
		m, o := r.u32(), r.u32()
		r.skip(8)
		sz := r.u32()
		if m == 0x56657273 {
			for {
				k := r.str()
				if k == "" {
					break
				}
				if v := r.str(); strings.EqualFold(k, "prefix") {
					p.Prefix = strings.ToLower(strings.Trim(strings.ReplaceAll(v, "/", "\\"), "\\"))
				}
			}
			continue
		}
		if n == "" {
			break
		}
		n = strings.ToLower(strings.Trim(strings.ReplaceAll(n, "/", "\\"), "\\"))
		if p.Prefix != "" {
			n = p.Prefix + "\\" + n
		}
		p.Entries = append(p.Entries, Entry{Name: n, Size: int64(sz), Orig: int64(o), Pack: m == 0x43707273 && o != 0 && o != sz})
	}
	off := int64(r.o)
	for i := range p.Entries {
		p.Entries[i].Off = off
		off += p.Entries[i].Size
	}
	return true
}

func lzss(d []byte, n int) (o []byte, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("fichier compressé abîmé")
		}
	}()
	if n > 64<<20 {
		return nil, errors.New("fichier trop gros")
	}
	for i := 0; len(o) < n; {
		f := d[i]
		i++
		for k := 0; k < 8 && len(o) < n; k++ {
			if f>>k&1 == 1 {
				o = append(o, d[i])
				i++
				continue
			}
			p := len(o) - (int(d[i]) | int(d[i+1]&0xf0)<<4)
			l := int(d[i+1]&15) + 3
			i += 2
			for ; l > 0 && len(o) < n; l-- {
				c := byte(' ')
				if p >= 0 {
					c = o[p]
				}
				o = append(o, c)
				p++
			}
		}
	}
	return o, nil
}

func (r *rd) ci() int {
	v := 0
	for s := 0; s < 35; s += 7 {
		c := r.u8()
		v |= (c & 127) << s
		if c&128 == 0 {
			return v
		}
	}
	panic(errors.New("nombre invalide"))
}

func (r *rd) rapVal(t int) []string {
	switch t {
	case 0, 4:
		return []string{r.str()}
	case 1:
		return []string{strconv.FormatFloat(float64(math.Float32frombits(uint32(r.u32()))), 'g', 6, 32)}
	case 2:
		return []string{strconv.Itoa(int(int32(r.u32())))}
	case 3:
		return r.rapArr()
	case 6:
		r.skip(8)
		return []string{strconv.FormatInt(int64(binary.LittleEndian.Uint64(r.b[r.o-8:])), 10)}
	}
	panic(fmt.Errorf("valeur de type %d", t))
}
func (r *rd) rapArr() []string {
	var o []string
	for n := r.ci(); n > 0; n-- {
		o = append(o, r.rapVal(r.u8())...)
	}
	return o
}

func rapClasses(b []byte) (out []*Class, err error) {
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("configuration illisible (%v)", e)
		}
	}()
	var body func(off, depth int, sec, name string)
	body = func(off, depth int, sec, name string) {
		r := &rd{b: b, o: off}
		c := &Class{Sec: sec, Name: name, Parent: r.str(), V: map[string][]string{}, Add: map[string][]string{}}
		if depth == 2 {
			out = append(out, c)
		}
		for n := r.ci(); n > 0; n-- {
			switch t := r.u8(); t {
			case 0:
				k := r.str()
				o := r.u32()
				if depth == 0 && sections[strings.ToLower(k)] {
					body(o, 1, strings.ToLower(k), "")
				} else if depth == 1 {
					body(o, 2, sec, k)
				}
			case 1:
				s := r.u8()
				k := strings.ToLower(r.str())
				if v := r.rapVal(s); depth == 2 && keep[k] {
					c.V[k] = v
				}
			case 2:
				k := strings.ToLower(r.str())
				if v := r.rapArr(); depth == 2 && keep[k] {
					c.V[k] = v
				}
			case 3, 4:
				r.str()
			case 5:
				r.u32()
				k := strings.ToLower(r.str())
				if v := r.rapArr(); depth == 2 && keep[k] {
					c.Add[k] = v
				}
			default:
				panic(fmt.Errorf("élément de type %d", t))
			}
		}
	}
	body(16, 0, "", "")
	return
}

var reCom = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
var reTok = regexp.MustCompile(`"(?:[^"]|"")*"|[A-Za-z_][\w]*|[-+]?[\d.][\w.+-]*|\+=|[{}\[\]=;:,]|\S`)

// textClasses lit un config.cpp en texte, en tolérant ce qu'il ne comprend pas.
func textClasses(b []byte) (out []*Class) {
	defer func() { recover() }()
	src := reCom.ReplaceAllString(string(b), " ")
	var ls []string
	for _, l := range strings.Split(src, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "#") {
			ls = append(ls, l)
		}
	}
	t := reTok.FindAllString(strings.Join(ls, "\n"), -1)
	i := 0
	at := func(k int) string {
		if i+k < len(t) {
			return t[i+k]
		}
		return ""
	}
	unq := func(s string) string { return strings.ReplaceAll(strings.Trim(s, `"`), `""`, `"`) }
	var body func(depth int, sec string, c *Class)
	body = func(depth int, sec string, c *Class) {
		for i < len(t) {
			switch {
			case at(0) == "}":
				i++
				if at(0) == ";" {
					i++
				}
				return
			case strings.EqualFold(at(0), "class"):
				n := at(1)
				i += 2
				par := ""
				if at(0) == ":" {
					par = at(1)
					i += 2
				}
				if at(0) != "{" {
					if at(0) == ";" {
						i++
					}
					continue
				}
				i++
				ns := sec
				if depth == 0 {
					ns = strings.ToLower(n)
				}
				k := &Class{Sec: ns, Name: n, Parent: par, V: map[string][]string{}, Add: map[string][]string{}}
				if depth == 1 && sections[ns] {
					out = append(out, k)
				}
				body(depth+1, ns, k)
			case at(1) == "[" && at(2) == "]" || at(1) == "=":
				k := strings.ToLower(at(0))
				plus := false
				if at(1) == "[" {
					i += 3
				} else {
					i++
				}
				plus = at(0) == "+="
				i++
				var v []string
				d := 0
				for i < len(t) && !(d == 0 && at(0) == ";") {
					switch x := at(0); x {
					case "{":
						d++
					case "}":
						d--
					case ",":
					default:
						v = append(v, unq(x))
					}
					i++
				}
				i++
				if depth == 2 && keep[k] {
					if plus {
						c.Add[k] = v
					} else {
						c.V[k] = v
					}
				}
			default:
				i++
			}
		}
	}
	body(0, "", nil)
	return
}
