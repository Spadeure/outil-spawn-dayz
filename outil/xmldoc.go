package main

// Lecture XML qui garde la position exacte de chaque balise,
// pour corriger une valeur sans toucher au reste du fichier (commentaires, mise en forme).

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Node struct {
	Name            string
	Attrs           map[string]string
	Text            string
	Start, OpenEnd  int // balise ouvrante
	CloseStart, End int // balise fermante
	Kids            []*Node
}

type Doc struct {
	Data    []byte
	Roots   []*Node
	Err     string
	ErrLine int
	Stray   int // position d'un texte perdu hors de la racine, -1 sinon
	Dashes  bool
}

var reComment = regexp.MustCompile(`(?s)<!--(.*?)-->`)

func parseDoc(data []byte) *Doc {
	d := &Doc{Data: data, Stray: -1}
	clean := append([]byte(nil), data...)
	if bytes.HasPrefix(clean, []byte("\xef\xbb\xbf")) {
		copy(clean, "   ")
	}
	// « -- » dans un commentaire : interdit en XML strict, on le tolère à la lecture.
	for _, m := range reComment.FindAllSubmatchIndex(clean, -1) {
		in := clean[m[2]:m[3]]
		if bytes.Contains(in, []byte("--")) || bytes.HasSuffix(in, []byte("-")) {
			d.Dashes = true
		}
		for i := range in {
			if in[i] == '-' {
				in[i] = ' '
			}
		}
	}
	if !utf8.Valid(clean) {
		for i, b := range clean {
			if b >= 0x80 {
				clean[i] = '?'
			}
		}
	}
	dec := xml.NewDecoder(bytes.NewReader(clean))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	var stack []*Node
	for {
		start := int(dec.InputOffset())
		tok, err := dec.RawToken()
		if err == io.EOF {
			if len(stack) > 0 {
				n := stack[len(stack)-1]
				d.Err = fmt.Sprintf("la balise <%s> ouverte à la ligne %d n'est jamais refermée", n.Name, lineAt(data, n.Start))
				d.ErrLine = lineAt(data, n.Start)
			} else if len(d.Roots) == 0 {
				d.Err, d.ErrLine = "le fichier est vide", 1
			}
			return d
		}
		end := int(dec.InputOffset())
		if err != nil {
			d.ErrLine = lineAt(data, min(end, len(data)))
			if se, ok := err.(*xml.SyntaxError); ok {
				d.ErrLine = se.Line
			}
			d.Err = frXMLErr(err.Error())
			return d
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &Node{Name: t.Name.Local, Attrs: map[string]string{}, Start: start, OpenEnd: end}
			for _, a := range t.Attr {
				n.Attrs[a.Name.Local] = a.Value
			}
			if n.Name == "event" || n.Name == "type" || n.Name == "ce" { // jamais l'un dans l'autre
				for _, p := range stack {
					if p.Name == n.Name {
						d.ErrLine = lineAt(data, p.Start)
						d.Err = fmt.Sprintf("la balise <%s> n'est pas refermée : il manque </%s> avant la ligne %d", n.Name, n.Name, lineAt(data, start))
						return d
					}
				}
			}
			if len(stack) == 0 {
				d.Roots = append(d.Roots, n)
			} else {
				p := stack[len(stack)-1]
				p.Kids = append(p.Kids, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				d.Err = fmt.Sprintf("la balise </%s> est en trop", t.Name.Local)
				d.ErrLine = lineAt(data, start)
				return d
			}
			n := stack[len(stack)-1]
			if n.Name != t.Name.Local {
				d.Err = fmt.Sprintf("la balise <%s> ouverte à la ligne %d est refermée par </%s>", n.Name, lineAt(data, n.Start), t.Name.Local)
				d.ErrLine = lineAt(data, start)
				return d
			}
			n.CloseStart, n.End = start, end
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(t)
			} else if s := strings.TrimSpace(string(t)); s != "" && d.Stray < 0 {
				d.Stray = start
			}
		}
	}
}

func frXMLErr(s string) string {
	if i := strings.Index(s, ": "); i > 0 && strings.HasPrefix(s, "XML syntax error") {
		s = s[i+2:]
	}
	switch {
	case strings.Contains(s, "invalid character entity"), strings.Contains(s, "expected entity"):
		return "un caractère « & » est écrit seul (il doit s'écrire &amp;)"
	case strings.Contains(s, "unquoted"), strings.Contains(s, "attribute value"), strings.Contains(s, "attribute name without"):
		return "il manque un guillemet ou un « = » autour d'une valeur"
	case strings.Contains(s, "unescaped <"):
		return "un guillemet n'est pas refermé avant le « < » suivant"
	case strings.Contains(s, "unexpected EOF"):
		return "le fichier s'arrête au milieu d'une balise (fichier coupé)"
	case strings.Contains(s, "expected element name"):
		return "un « < » n'est pas suivi d'un nom de balise"
	case strings.Contains(s, "expected attribute name"), strings.Contains(s, "expected />"), strings.Contains(s, "invalid characters between"):
		return "la balise est mal écrite (caractère en trop ou « > » manquant)"
	}
	return "écriture incorrecte (" + s + ")"
}

func lineAt(b []byte, off int) int {
	off = max(0, min(off, len(b)))
	return bytes.Count(b[:off], []byte("\n")) + 1
}

func (d *Doc) ok() bool         { return d != nil && d.Err == "" && len(d.Roots) > 0 }
func (d *Doc) line(n *Node) int { return lineAt(d.Data, n.Start) }

// all renvoie les enfants directs de toutes les racines.
func (d *Doc) all(name string) []*Node {
	var out []*Node
	if d == nil {
		return nil
	}
	for _, r := range d.Roots {
		out = append(out, r.kids(name)...)
	}
	return out
}
func (n *Node) kids(name string) []*Node {
	var out []*Node
	for _, k := range n.Kids {
		if k.Name == name {
			out = append(out, k)
		}
	}
	return out
}
func (n *Node) kid(name string) *Node {
	for _, k := range n.Kids {
		if k.Name == name {
			return k
		}
	}
	return nil
}
func (n *Node) txt() string { return strings.TrimSpace(n.Text) }

type edit struct {
	a, b int
	s    string
}

// splice applique des modifications ; elles ne doivent pas se chevaucher.
func splice(data []byte, eds []edit) []byte {
	for i := 1; i < len(eds); i++ {
		for j := i; j > 0 && eds[j].a > eds[j-1].a; j-- {
			eds[j], eds[j-1] = eds[j-1], eds[j]
		}
	}
	out := append([]byte(nil), data...)
	for _, e := range eds {
		out = append(out[:e.a:e.a], append([]byte(e.s), out[e.b:]...)...)
	}
	return out
}

func (d *Doc) setAttr(n *Node, attr, val string) (edit, bool) {
	tag := d.Data[n.Start:n.OpenEnd]
	re := regexp.MustCompile(`(\s` + regexp.QuoteMeta(attr) + `\s*=\s*)("[^"]*"|'[^']*')`)
	m := re.FindSubmatchIndex(tag)
	if m == nil {
		p := n.Start + 1 + len(n.Name)
		return edit{p, p, ` ` + attr + `="` + esc(val) + `"`}, true
	}
	return edit{n.Start + m[4], n.Start + m[5], `"` + esc(val) + `"`}, true
}

// setChild change <name>valeur</name> dans n, ou l'ajoute en premier enfant.
func (d *Doc) setChild(n *Node, name, val string) edit {
	if k := n.kid(name); k != nil {
		if k.OpenEnd == k.End || k.CloseStart < k.OpenEnd || k.CloseStart == k.End { // <x/>
			return edit{k.Start, k.End, "<" + name + ">" + esc(val) + "</" + name + ">"}
		}
		return edit{k.OpenEnd, k.CloseStart, esc(val)}
	}
	return edit{n.OpenEnd, n.OpenEnd, d.nl() + "        <" + name + ">" + esc(val) + "</" + name + ">"}
}

// wholeLine supprime l'élément et sa ligne s'il y est seul.
func (d *Doc) wholeLine(n *Node) edit {
	a, b := n.Start, n.End
	for a > 0 && (d.Data[a-1] == ' ' || d.Data[a-1] == '\t') {
		a--
	}
	if a == 0 || d.Data[a-1] == '\n' {
		c := b
		for c < len(d.Data) && (d.Data[c] == ' ' || d.Data[c] == '\t' || d.Data[c] == '\r') {
			c++
		}
		if c < len(d.Data) && d.Data[c] == '\n' {
			return edit{a, c + 1, ""}
		}
	}
	return edit{n.Start, n.End, ""}
}

func (d *Doc) nl() string {
	if bytes.Contains(d.Data, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}

func (d *Doc) fixNL(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if d.nl() == "\r\n" {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	return s
}

// append insère du texte juste avant la fermeture de n.
func (d *Doc) appendTo(n *Node, s string) edit {
	s = d.fixNL(s)
	if n.OpenEnd == n.End || n.CloseStart == n.End { // <x/>
		raw := strings.TrimRight(strings.TrimSuffix(strings.TrimSpace(string(d.Data[n.Start:n.OpenEnd])), "/>"), " ")
		return edit{n.Start, n.End, raw + ">" + s + "</" + n.Name + ">"}
	}
	return edit{n.CloseStart, n.CloseStart, s}
}

func esc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
