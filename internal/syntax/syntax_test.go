package syntax

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func parse(t *testing.T, src string) *File {
	t.Helper()
	f, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("%q: %v", src, err)
	}
	return f
}

func TestForms(t *testing.T) {
	f := parse(t, "(define (f x) (+ x 1)) \"a b\" #t . (a . b)")
	forms := f.Forms()
	if len(forms) != 5 {
		t.Fatalf("got %d forms, want 5", len(forms))
	}
	def := forms[0]
	if def.Kind != List || def.Head() != "define" || len(def.Forms()) != 3 {
		t.Errorf("define form: %+v", def)
	}
	if forms[1].Kind != String || forms[1].Text != `"a b"` {
		t.Errorf("string: %+v", forms[1])
	}
	if forms[2].Text != "#t" || forms[3].Text != "." {
		t.Errorf("atoms: %q %q", forms[2].Text, forms[3].Text)
	}
}

func TestStringKeepsEscapes(t *testing.T) {
	f := parse(t, `("a\"b)" c)`)
	items := f.Forms()[0].Forms()
	if len(items) != 2 || items[0].Text != `"a\"b)"` || items[1].Text != "c" {
		t.Errorf("items: %+v", items)
	}
}

func TestAtomEndsAtQuote(t *testing.T) {
	f := parse(t, `(f"x")`)
	items := f.Forms()[0].Forms()
	if len(items) != 2 || items[0].Text != "f" || items[1].Kind != String {
		t.Errorf("items: %+v", items)
	}
}

func TestAtomEndsAtSemicolon(t *testing.T) {
	f := parse(t, "(a;b\n c)")
	items := f.Forms()[0].Items
	if len(items) != 3 || items[0].Text != "a" || items[1].Kind != Comment || items[1].Text != ";b" || items[2].Text != "c" {
		t.Errorf("items: %+v", items)
	}
}

func TestComments(t *testing.T) {
	src := "; head\n\n\n(define x ; why\n  1) ; after\n; last\n"
	f := parse(t, src)
	if len(f.Nodes) != 4 {
		t.Fatalf("got %d nodes, want 4", len(f.Nodes))
	}
	head, def, after, last := f.Nodes[0], f.Nodes[1], f.Nodes[2], f.Nodes[3]
	if head.Kind != Comment || head.Text != "; head" || head.Trailing {
		t.Errorf("head: %+v", head)
	}
	if def.Blank != 2 || def.Line != 4 || def.EndLine != 5 {
		t.Errorf("define: blank %d line %d..%d", def.Blank, def.Line, def.EndLine)
	}
	why := def.Items[2]
	if why.Kind != Comment || !why.Trailing || why.Text != "; why" {
		t.Errorf("why: %+v", why)
	}
	if !after.Trailing || after.Text != "; after" {
		t.Errorf("after: %+v", after)
	}
	if last.Trailing || last.Blank != 0 {
		t.Errorf("last: %+v", last)
	}
}

func TestPositions(t *testing.T) {
	f := parse(t, "(a\n  (b))")
	outer := f.Nodes[0]
	inner := outer.Items[1]
	if outer.Line != 1 || outer.Col != 1 || outer.EndLine != 2 {
		t.Errorf("outer: %+v", outer)
	}
	if inner.Line != 2 || inner.Col != 3 || inner.Start != 5 || inner.End != 8 {
		t.Errorf("inner: %+v", inner)
	}
}

func TestErrors(t *testing.T) {
	for _, c := range []struct {
		src       string
		line, col int
		msg       string
	}{
		{"(a\n(b)", 1, 1, "the ( is never closed"},
		{"(a))", 1, 4, "the ) closes nothing"},
		{"; a ) here\n(write 1))", 2, 10, "the ) closes nothing"},
		{"(a \"b", 1, 4, "the string is never closed"},
		{"(a ; ) not a close", 1, 1, "the ( is never closed"},
	} {
		_, err := Parse([]byte(c.src))
		e, ok := err.(*Error)
		if !ok || e.Line != c.line || e.Col != c.col || e.Message != c.msg {
			t.Errorf("%q: got %v, want %d:%d %s", c.src, err, c.line, c.col, c.msg)
		}
	}
}

func TestEmpty(t *testing.T) {
	if f := parse(t, ""); len(f.Nodes) != 0 {
		t.Errorf("empty: %+v", f.Nodes)
	}
	if f := parse(t, "  \n\n"); len(f.Nodes) != 0 {
		t.Errorf("blank: %+v", f.Nodes)
	}
}

// check holds a tree to the source: a node's text is the source at its place,
// children lie inside it in order, and the leaves with the parentheses are the
// source with its white space taken out.
func check(t *testing.T, name string, src []byte, nodes []*Node, parent *Node, out *strings.Builder) {
	t.Helper()
	prev := 0
	if parent != nil {
		prev = parent.Start + 1
	}
	for _, n := range nodes {
		if n.Start < prev || n.End <= n.Start || n.End > len(src) {
			t.Fatalf("%s: node at %d..%d out of order or range", name, n.Start, n.End)
		}
		prev = n.End
		switch n.Kind {
		case List:
			if src[n.Start] != '(' || src[n.End-1] != ')' {
				t.Fatalf("%s: list at %d is not ( ... )", name, n.Start)
			}
			out.WriteByte('(')
			check(t, name, src, n.Items, n, out)
			out.WriteByte(')')
		default:
			if got := strings.TrimRight(string(src[n.Start:n.End]), "\r"); got != n.Text {
				t.Fatalf("%s: node text %q, source %q", name, n.Text, got)
			}
			out.WriteString(n.Text)
		}
	}
}

func squash(b []byte) string {
	return strings.Join(strings.Fields(string(b)), "")
}

// Every .wil file of the repository reads, and the tree holds all of the text.
func TestRepositoryFiles(t *testing.T) {
	var files []string
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "testout") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".wil") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Skip("no .wil files found")
	}
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f, err := Parse(src)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		var out strings.Builder
		check(t, path, src, f.Nodes, nil, &out)
		// comments hold spaces; compare without any white space on both sides
		if got, want := squash([]byte(out.String())), squash(src); got != want {
			t.Errorf("%s: the tree does not hold the whole source (%d bytes, want %d)", path, len(got), len(want))
		}
	}
}
