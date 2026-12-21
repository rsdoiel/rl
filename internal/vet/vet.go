// Package vet finds the mistakes in rl source that are very likely wrong, as
// go vet does, and no matter of layout or taste (DR-0059, decision 10). It
// reads with internal/syntax, so it does not compile the module.
package vet

import (
	"fmt"
	"sort"
	"strings"

	"github.com/rsdoiel/rl/internal/syntax"
)

/** Problem is one thing found.
 *
 * Fields:
 *   Line — the line of the form it is about, from 1
 *   Message — what is wrong, in words, with no place in it
 */
type Problem struct {
	Line    int
	Message string
}

// Primitives are the names of the primitives the compiler knows (the names of
// c:arity in compiler/200-analyze.rl, and apply and eval). A definition of one
// of these shadows it and is accepted by the compiler; a test keeps this list
// in step with the compiler.
var Primitives = map[string]bool{}

func init() {
	for _, n := range strings.Fields(`+ - * quotient remainder = < > cons eq? car cdr
		null? pair? number? symbol? not make-bytevector bytevector-length
		bytevector-u8-ref bytevector-u8-set! bitwise-and bitwise-or bitwise-xor
		arithmetic-shift list length append bytevector? symbol->bytevector read
		eof-object? write-bytevector write write-error %make-record %record-ref
		%record-set! %record-is %method-define %method-find %method-has string?
		string-length string-byte-ref string-append string->bytevector
		bytevector->string write-string bytevector->symbol apply eval`) {
		Primitives[n] = true
	}
}

// module is a source read as one (module Name ...) form.
type module struct {
	form    *syntax.Node
	name    string
	imports []*syntax.Node // the atoms of the import clause
	exports []*syntax.Node
	body    []*syntax.Node
}

// read takes the module form of a parsed file; ok is false, with a message,
// when the file is not one.
func read(f *syntax.File) (*module, *Problem) {
	forms := f.Forms()
	if len(forms) != 1 || forms[0].Kind != syntax.List || forms[0].Head() != "module" {
		line := 1
		if len(forms) > 0 {
			line = forms[0].Line
		}
		return nil, &Problem{line, "a file holds one (module Name ...) form"}
	}
	items := forms[0].Forms()
	if len(items) < 2 || items[1].Kind != syntax.Atom {
		return nil, &Problem{forms[0].Line, "the module has no name"}
	}
	m := &module{form: forms[0], name: items[1].Text}
	rest := items[2:]
	if len(rest) > 0 && rest[0].Head() == "import" {
		m.imports = rest[0].Forms()[1:]
		rest = rest[1:]
	}
	if len(rest) > 0 && rest[0].Head() == "export" {
		m.exports = rest[0].Forms()[1:]
		rest = rest[1:]
	}
	m.body = rest
	return m, nil
}

// uses adds to set every module a form refers to: a name Module.export that
// is not in quoted data.
func uses(n *syntax.Node, set map[string]bool) {
	switch n.Kind {
	case syntax.Atom:
		if strings.HasPrefix(n.Text, "'") {
			return
		}
		if i := strings.Index(n.Text, "."); i > 0 {
			set[n.Text[:i]] = true
		}
	case syntax.List:
		if n.Head() == "quote" {
			return
		}
		for _, it := range n.Items {
			uses(it, set)
		}
	}
}

// defined gives the name a top-level define form defines and its parameters:
// (define (name p ...) ...) or (define name value). params is nil, with
// proc false, for the second shape unless the value is a lambda.
func defined(n *syntax.Node) (name *syntax.Node, params []*syntax.Node, proc bool) {
	if n.Head() != "define" {
		return nil, nil, false
	}
	parts := n.Forms()
	if len(parts) < 2 {
		return nil, nil, false
	}
	switch target := parts[1]; target.Kind {
	case syntax.List:
		head := target.Forms()
		if len(head) == 0 || head[0].Kind != syntax.Atom {
			return nil, nil, false
		}
		return head[0], head[1:], true
	case syntax.Atom:
		if len(parts) >= 3 && parts[2].Head() == "lambda" {
			if l := parts[2].Forms(); len(l) >= 2 && l[1].Kind == syntax.List {
				return target, l[1].Forms(), true
			}
		}
		return target, nil, false
	}
	return nil, nil, false
}

/** Check vets one file.
 *
 * Parameters:
 *   file — the file to vet, parsed
 *   isTest — it is a Name_test.rl file
 *   other — the file beside it that goes with it: for a module, its test file
 *     (so an import the tests alone use counts as used); nil if there is none
 *
 * Returns:
 *   []Problem — in the order of the file, none when it is clean
 *   *Problem — set when the file is not one (module Name ...) form, and then
 *     nothing else is checked; the caller skips such a file
 *
 * Example:
 *   problems, unreadable := vet.Check(mod, false, tests)
 */
func Check(file *syntax.File, isTest bool, other *syntax.File) ([]Problem, *Problem) {
	m, bad := read(file)
	if bad != nil {
		return nil, bad
	}
	var out []Problem
	add := func(line int, format string, a ...any) {
		out = append(out, Problem{line, fmt.Sprintf(format, a...)})
	}

	// imports: twice, and never used
	used := map[string]bool{}
	for _, f := range m.body {
		uses(f, used)
	}
	if !isTest && other != nil {
		if t, bad := read(other); bad == nil {
			for _, f := range t.body {
				uses(f, used)
			}
		}
	}
	seen := map[string]bool{}
	for _, im := range m.imports {
		if im.Kind != syntax.Atom {
			continue
		}
		switch {
		case seen[im.Text]:
			add(im.Line, "%s is imported twice", im.Text)
		case !used[im.Text]:
			add(im.Line, "%s is imported and not used", im.Text)
		}
		seen[im.Text] = true
	}

	exported := map[string]bool{}
	for _, e := range m.exports {
		if e.Kind == syntax.Atom {
			exported[e.Text] = true
		}
	}
	for _, f := range m.body {
		name, params, proc := defined(f)
		if name == nil {
			continue
		}
		switch {
		case name.Text == "main":
			if !proc {
				add(f.Line, "main is not a procedure; it is (define (main) ...)")
			} else if len(params) > 0 {
				add(f.Line, "main takes %d arguments; it takes none (the arguments are (Os.args))", len(params))
			}
			if exported["main"] {
				add(f.Line, "main is exported; it is private")
			}
		case strings.HasPrefix(name.Text, "test-"):
			switch {
			case !isTest:
				add(f.Line, "%s is a test name outside a _test.rl file", name.Text)
			case !proc:
				// not a test (decision 5)
			case len(params) != 1:
				add(f.Line, "%s takes %d arguments, a test takes one: the test record", name.Text, len(params))
			}
		}
		if Primitives[name.Text] {
			add(f.Line, "%s shadows the primitive of that name", name.Text)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out, nil
}
