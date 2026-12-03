package mddiff

import (
	"hash/fnv"
	"strconv"
	"strings"

	"github.com/homeend/gigagit/internal/markdown"
	"github.com/homeend/gigagit/internal/textdiff"
)

// view is what one unit SHOWS: its text, rune by rune, and how each rune is
// drawn (sty: a number per distinct nesting of strong / em / code / …). A
// table row's cells are joined by one cellSep rune.
type view struct {
	text []rune
	sty  []rune
}

const (
	cellSep  = '\t'
	styBase  = 0x100 // style numbers start past every separator a key uses
	keySep   = "\x1f"
	maxDepth = 64 // far past the parser's own cap; a guard
)

// imageText is what the painter writes for an image: a link, never a picture.
func imageText(alt string) string {
	if alt == "" {
		return "[image]"
	}
	return "[image: " + alt + "]"
}

// leafText is the text an inline node shows ITSELF, and whether its children
// are shown after it. A line break counts as one space.
func leafText(n markdown.Inline) (text string, kids bool) {
	switch n.Kind {
	case markdown.InText, markdown.InCode, markdown.InRef:
		return n.Text, false
	case markdown.InImage:
		return imageText(n.Text), false
	case markdown.InBreak:
		return " ", false
	case markdown.InStrong, markdown.InEm, markdown.InDel, markdown.InLink, markdown.InAnchor, InMark:
		return "", true
	}
	return n.Text, true // an unknown node paints as its text, then its children
}

// styler numbers the nestings; ONE is shared by both versions, so a number
// means the same drawing on either side.
type styler struct {
	ids map[string]rune
}

func (s *styler) id(path string) rune {
	if id, ok := s.ids[path]; ok {
		return id
	}
	if s.ids == nil {
		s.ids = map[string]rune{}
	}
	id := rune(styBase + len(s.ids))
	s.ids[path] = id
	return id
}

func (s *styler) inline(v *view, in []markdown.Inline, path string, depth int) {
	if depth > maxDepth {
		return
	}
	for _, n := range in {
		p := path
		if n.Kind != markdown.InText && n.Kind != InMark {
			p += "/" + n.Kind
		}
		t, kids := leafText(n)
		for _, r := range t {
			v.text, v.sty = append(v.text, r), append(v.sty, s.id(p))
		}
		if kids {
			s.inline(v, n.In, p, depth+1)
		}
	}
}

func (s *styler) views(units []Unit) []view {
	out := make([]view, len(units))
	for i, u := range units {
		var v view
		switch u.Kind {
		case UnitCode:
			if u.Code != nil {
				v.text = []rune(u.Code.Text)
			}
			v.sty = make([]rune, len(v.text))
			for k := range v.sty {
				v.sty[k] = s.id("")
			}
		case UnitDiagram:
			// One "word": the drawing itself. Two drawings are the same text
			// or wholly different — there is no part of one to mark.
			h := fnv.New64a()
			h.Write([]byte(u.Lang + "\x00" + u.SVG + "\x00" + strings.Join(u.Art, "\n")))
			v.text = []rune("diagram:" + strconv.FormatUint(h.Sum64(), 36))
			v.sty = make([]rune, len(v.text))
			for k := range v.sty {
				v.sty[k] = s.id("")
			}
		case UnitRow:
			for c, cell := range u.Cells {
				if c > 0 {
					v.text, v.sty = append(v.text, cellSep), append(v.sty, s.id(""))
				}
				s.inline(&v, cell, "", 0)
			}
		default:
			s.inline(&v, u.Inline, "", 0)
		}
		out[i] = v
	}
	return out
}

// keys is what the aligner pairs units by, one unit per line: what kind of
// thing it is, the containers around it and its text. How the text is DRAWN
// is left out on purpose: a paragraph that only lost its bold must still pair
// with itself (Compare then calls that pair changed), not with a neighbour.
func keys(units []Unit, views []view) []byte {
	var b strings.Builder
	for i, u := range units {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(u.Kind)
		if u.Level > 0 {
			b.WriteString(strconv.Itoa(u.Level))
		}
		if u.Head {
			b.WriteByte('H')
		}
		for _, a := range u.Align {
			b.WriteString("," + a)
		}
		b.WriteString(keySep)
		for _, l := range u.Lead { // WHICH marker is left out: an inserted item renumbers the rest, a ticked box is still its item
			m := l.Mark
			if m != "" {
				m = "*"
			}
			b.WriteString(l.Kind + ":" + m + ";")
		}
		b.WriteString(keySep)
		for _, r := range views[i].text {
			if r == '\n' || r == '\r' {
				r = ' '
			}
			b.WriteRune(r)
		}
	}
	return []byte(b.String())
}

// at is where one rune of a stretch's joined text sits: unit number (0 for a
// joining space) and rune index in that unit's view.
type at struct{ unit, k int }

// joined is a stretch's units as one text, a space between units.
func joined(views []view, nos []int) (text, sty []rune, where []at) {
	for i, no := range nos {
		if i > 0 {
			text, sty, where = append(text, ' '), append(sty, 0), append(where, at{})
		}
		v := views[no-1]
		for k := range v.text {
			text, sty, where = append(text, v.text[k]), append(sty, v.sty[k]), append(where, at{no, k})
		}
	}
	return text, sty, where
}

// mark finds, in every changed stretch that has both an old and a new part,
// the text that differs, and marks it in the units. A stretch whose text is
// the same and only drawn differently marks the runes drawn differently.
func mark(res Result, va, vb []view) {
	ma, mb := make([][]bool, len(res.Old)+1), make([][]bool, len(res.New)+1)
	set := func(m [][]bool, views []view, w at) {
		if w.unit == 0 {
			return
		}
		if m[w.unit] == nil {
			m[w.unit] = make([]bool, len(views[w.unit-1].text))
		}
		m[w.unit][w.k] = true
	}
	for i := 0; i < len(res.Rows); {
		if res.Rows[i].Kind == RowSame {
			i++
			continue
		}
		var on, nn []int
		for ; i < len(res.Rows) && res.Rows[i].Kind != RowSame; i++ {
			a, b := res.Rows[i].A, res.Rows[i].B
			if a > 0 && b > 0 && string(va[a-1].text) == string(vb[b-1].text) {
				// the same text, drawn differently: its own marks, and no part
				// of the stretch's word comparison
				for k := range va[a-1].text {
					if va[a-1].sty[k] != vb[b-1].sty[k] {
						set(ma, va, at{a, k})
						set(mb, vb, at{b, k})
					}
				}
				continue
			}
			if a > 0 {
				on = append(on, a)
			}
			if b > 0 {
				nn = append(nn, b)
			}
		}
		if len(on) == 0 || len(nn) == 0 {
			continue
		}
		ta, sa, wa := joined(va, on)
		tb, sb, wb := joined(vb, nn)
		if string(ta) == string(tb) {
			for k := range ta {
				if sa[k] != sb[k] {
					set(ma, va, wa[k])
					set(mb, vb, wb[k])
				}
			}
			continue
		}
		ls, rs := textdiff.WordSpans(string(ta), string(tb))
		for _, sp := range ls {
			for k := max(sp.Start, 0); k < sp.End && k < len(wa); k++ {
				set(ma, va, wa[k])
			}
		}
		for _, sp := range rs {
			for k := max(sp.Start, 0); k < sp.End && k < len(wb); k++ {
				set(mb, vb, wb[k])
			}
		}
	}
	for i := range res.Old {
		apply(&res.Old[i], ma[i+1])
	}
	for i := range res.New {
		apply(&res.New[i], mb[i+1])
	}
}

// apply writes one unit's marked runes into it: a code line as rune ranges,
// anything else as InMark nodes around the marked text.
func apply(u *Unit, on []bool) {
	if on == nil || u.Kind == UnitDiagram { // a drawing changes whole
		return
	}
	switch u.Kind {
	case UnitCode:
		for k := 0; k < len(on); {
			if !on[k] {
				k++
				continue
			}
			j := k
			for j < len(on) && on[j] {
				j++
			}
			u.Marks = append(u.Marks, Span{Start: k, End: j})
			k = j
		}
	case UnitRow:
		pos := 0
		cells := make([][]markdown.Inline, len(u.Cells))
		for c, cell := range u.Cells {
			if c > 0 {
				pos++ // the cell separator
			}
			cells[c] = markInline(cell, &pos, on, 0)
		}
		u.Cells = cells
	default:
		pos := 0
		u.Inline = markInline(u.Inline, &pos, on, 0)
	}
}

// markInline is in with its marked text wrapped in InMark nodes; pos walks the
// unit's view in step with styler.inline. The input tree is not changed.
func markInline(in []markdown.Inline, pos *int, on []bool, depth int) []markdown.Inline {
	if depth > maxDepth {
		return in
	}
	is := func(k int) bool { return k >= 0 && k < len(on) && on[k] }
	out := make([]markdown.Inline, 0, len(in))
	for _, n := range in {
		t, kids := leafText(n)
		rs := []rune(t)
		start := *pos
		*pos += len(rs)
		switch {
		case kids:
			any := false
			for k := range rs {
				any = any || is(start+k)
			}
			c := n
			c.In = markInline(n.In, pos, on, depth+1)
			if any { // an unknown node's own text cannot be split: mark the node
				c = markdown.Inline{Kind: InMark, In: []markdown.Inline{c}}
			}
			out = append(out, c)
		case n.Kind == markdown.InText || n.Kind == markdown.InCode || n.Kind == markdown.InRef:
			for k := 0; k < len(rs); {
				j := k + 1
				for j < len(rs) && is(start+j) == is(start+k) {
					j++
				}
				piece := n
				if k > 0 || j < len(rs) { // a whole node keeps its bytes as they are
					piece.Text = string(rs[k:j])
				}
				if is(start + k) {
					piece = markdown.Inline{Kind: InMark, In: []markdown.Inline{piece}}
				}
				out = append(out, piece)
				k = j
			}
			if len(rs) == 0 {
				out = append(out, n)
			}
		case n.Kind == markdown.InBreak:
			out = append(out, n) // a break is never marked
		default: // an image: marked whole
			any := false
			for k := range rs {
				any = any || is(start+k)
			}
			if any {
				n = markdown.Inline{Kind: InMark, In: []markdown.Inline{n}}
			}
			out = append(out, n)
		}
	}
	return out
}

// drawnSame reports whether a paired old and new unit look the same: the
// same containers with the same markers, every rune drawn the same way.
func drawnSame(a, b Unit, va, vb view) bool {
	if len(a.Lead) != len(b.Lead) || string(va.sty) != string(vb.sty) {
		return false
	}
	for i := range a.Lead {
		if a.Lead[i] != b.Lead[i] {
			return false
		}
	}
	return true
}
