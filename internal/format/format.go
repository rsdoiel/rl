// Package format lays out wil source in the one way wil fmt writes it. It reads with internal/syntax, which keeps the comments,
// and it writes text; it changes no form, no atom and no string.
//
// The layout, as the author settled it on 2026-12-21:
//
//   - two columns of indent, 80 columns wide;
//   - a form that fits on the line is written on it, except a define,
//     define-macro, lambda, let, let* or begin with more than one form in its
//     body, a cond with more than one clause, a module, and anything that
//     holds a comment on a line of its own or a string that spans lines: these
//     break;
//   - define, define-macro, lambda, let, let*, begin and module are special
//     forms: what comes before the body stays on the first line, the body goes
//     two columns in under the form, one form to a line;
//   - any other call that breaks puts its arguments under the first argument,
//     one to a line (so an if has its then and else under its test, and a cond
//     its clauses under its first clause); a list that does not start with a
//     name (a let's bindings, a cond clause, data) puts its items under its
//     first item;
//   - a comment on a line of its own is kept at the indent of the form after
//     it; a comment at the end of a line is kept one space after what it
//     follows; blank lines between top-level forms are kept, at most one.
package format

import (
	"strings"
	"unicode/utf8"

	"github.com/rsdoiel/wil/internal/syntax"
)

// Width is the number of columns a line may fill.
const Width = 80

// special gives, for each special form, how many forms stay on its first line
// after its name before the body begins.
var special = map[string]int{
	"define":       1,
	"define-macro": 1,
	"lambda":       1,
	"let":          1,
	"let*":         1,
	"begin":        0,
	"module":       1,
}

/** Format gives the source of a parsed file in the layout of wil fmt. It ends in
 * one newline unless the file holds nothing.
 *
 * Example:
 *   f, err := syntax.Parse(src)
 *   out := format.Format(f)
 */
func Format(f *syntax.File) []byte {
	w := &writer{cache: map[*syntax.Node]flatText{}}
	for i, n := range f.Nodes {
		switch {
		case n.Kind == syntax.Comment && n.Trailing && i > 0:
			w.write(" " + clean(n.Text))
			continue
		case i > 0:
			w.nl(0)
			if n.Blank > 0 {
				w.nl(0)
			}
		}
		if n.Kind == syntax.Comment {
			w.write(clean(n.Text))
		} else {
			w.emit(n, 0)
		}
	}
	if len(w.buf) > 0 {
		w.buf = append(w.buf, '\n')
	}
	return w.buf
}

type flatText struct {
	text string
	ok   bool
}

type writer struct {
	buf   []byte
	col   int // the column the next character goes in, from 0
	cache map[*syntax.Node]flatText
}

func clean(s string) string { return strings.TrimRight(s, " \t\r") }

func (w *writer) write(s string) {
	w.buf = append(w.buf, s...)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		w.col = utf8.RuneCountInString(s[i+1:])
	} else {
		w.col += utf8.RuneCountInString(s)
	}
}

// nl ends the line and indents the next one.
func (w *writer) nl(indent int) {
	w.buf = append(w.buf, '\n')
	for i := 0; i < indent; i++ {
		w.buf = append(w.buf, ' ')
	}
	w.col = indent
}

// head is the name a list starts with, when its first item is an atom.
func head(n *syntax.Node) string {
	if n.Kind == syntax.List && len(n.Items) > 0 && n.Items[0].Kind == syntax.Atom {
		return n.Items[0].Text
	}
	return ""
}

func isCond(name string) bool { return name == "cond" || strings.HasSuffix(name, ":cond") }

// forced says that a list breaks even when it would fit.
func forced(n *syntax.Node) bool {
	name := head(n)
	if name == "" {
		return false
	}
	forms := len(n.Forms())
	if name == "module" {
		return true
	}
	if h, ok := special[name]; ok {
		return forms-1-h >= 2
	}
	return isCond(name) && forms-1 >= 2
}

// flat gives a node on one line, and false when it cannot be on one.
func (w *writer) flat(n *syntax.Node) (string, bool) {
	switch n.Kind {
	case syntax.Atom:
		return n.Text, true
	case syntax.String:
		return n.Text, !strings.Contains(n.Text, "\n")
	case syntax.Comment:
		return "", false
	}
	if c, ok := w.cache[n]; ok {
		return c.text, c.ok
	}
	text, ok := "", true
	if forced(n) {
		ok = false
	} else {
		parts := make([]string, 0, len(n.Items))
		for _, it := range n.Items {
			s, fits := w.flat(it)
			if !fits {
				ok = false
				break
			}
			parts = append(parts, s)
		}
		if ok {
			text = "(" + strings.Join(parts, " ") + ")"
		}
	}
	w.cache[n] = flatText{text, ok}
	return text, ok
}

// emit writes a node that starts at the current column. tail is the number of
// columns that must stay free after it, for the parentheses that close the
// forms around it on its last line.
func (w *writer) emit(n *syntax.Node, tail int) {
	if n.Kind != syntax.List {
		w.write(n.Text)
		return
	}
	if text, ok := w.flat(n); ok && w.col+utf8.RuneCountInString(text)+tail <= Width {
		w.write(text)
		return
	}
	w.broken(n, tail)
}

// broken writes a list one item to a line, by the rules in the package comment.
func (w *writer) broken(n *syntax.Node, tail int) {
	start := w.col
	name := head(n)
	header, isSpecial := special[name]
	isSpecial = isSpecial && name != ""
	anchor := start + 1 // where items go under the first item
	if name != "" {
		anchor = start + 1 + utf8.RuneCountInString(name) + 1
	}
	// indentFor is where the f-th form (from 0) starts when it is on a line of its own
	indentFor := func(f int) int {
		switch {
		case f == 0:
			return start + 1
		case isSpecial && f > header:
			return start + 2
		case name != "":
			return anchor
		}
		return start + 1
	}
	forms := len(n.Forms())
	w.write("(")
	f := 0            // the forms written so far
	onNewLine := true // the last thing written was a comment, so the next item starts a line
	first := true
	for i, it := range n.Items {
		if it.Kind == syntax.Comment {
			if it.Trailing && !first {
				w.write(" " + clean(it.Text))
			} else {
				w.nl(indentFor(f))
				w.write(clean(it.Text))
			}
			onNewLine = true
			first = false
			continue
		}
		switch {
		case f == 0 && first:
			// straight after the (
		case onNewLine:
			w.nl(indentFor(f))
		case isSpecial && f <= header, name != "" && f == 1:
			w.write(" ")
		default:
			w.nl(indentFor(f))
		}
		onNewLine = false
		first = false
		f++
		t := 0
		if f == forms && !commentAfter(n.Items[i+1:]) {
			t = tail + 1
		}
		if name == "quote" && f == 2 && forms == 2 && it.Kind == syntax.List {
			w.fill(it, t)
		} else {
			w.emit(it, t)
		}
	}
	if onNewLine && !first && len(n.Items) > 0 && n.Items[len(n.Items)-1].Kind == syntax.Comment {
		w.nl(start) // a comment ends its line, so the ) cannot follow it
	}
	w.write(")")
}

// fill writes a quoted list as data: if it does not fit on the line, its items
// are packed onto lines up to the width, each line under the first item. A
// list that holds a comment is laid out as any other list.
func (w *writer) fill(n *syntax.Node, tail int) {
	if text, ok := w.flat(n); ok && w.col+utf8.RuneCountInString(text)+tail <= Width {
		w.write(text)
		return
	}
	if commentAfter(n.Items) {
		w.broken(n, tail)
		return
	}
	start := w.col
	w.write("(")
	lineStart, mustBreak := true, false
	for i, it := range n.Items {
		extra := 0
		if i == len(n.Items)-1 {
			extra = tail + 1
		}
		s, ok := w.flat(it)
		if !ok {
			if !lineStart {
				w.nl(start + 1)
			}
			w.emit(it, extra)
			lineStart, mustBreak = false, true
			continue
		}
		switch {
		case lineStart:
			w.write(s)
		case !mustBreak && w.col+1+utf8.RuneCountInString(s)+extra <= Width:
			w.write(" " + s)
		default:
			w.nl(start + 1)
			w.write(s)
		}
		lineStart, mustBreak = false, false
	}
	w.write(")")
}

func commentAfter(items []*syntax.Node) bool {
	for _, it := range items {
		if it.Kind == syntax.Comment {
			return true
		}
	}
	return false
}
