package testmod

import (
	"fmt"
	"strings"

	"github.com/rsdoiel/rl/internal/syntax"
)

/** CombineError says why a module and its test file cannot be put together.
 *
 * Fields:
 *   File — which source, "module" or "test", as the caller names them
 *   Line — where, from 1, or 0 when it is about the file as a whole
 *   Message — what is wrong, in words
 */
type CombineError struct {
	File    string
	Line    int
	Message string
}

func (e *CombineError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Message)
	}
	return e.File + ": " + e.Message
}

// part is one source read as a module form: its name, import and export
// clauses and the forms of its body.
type part struct {
	name    string
	imports []string
	exports []string
	hasExp  bool
	exp     *syntax.Node
	body    []*syntax.Node
	src     []byte
}

// read takes the one (module Name [(import A B)] [(export a b)] body...) form
// of a source (DR-0042; the compiler wants the clauses in that order).
func read(label string, src []byte) (*part, error) {
	f, err := syntax.Parse(src)
	if err != nil {
		return nil, &CombineError{File: label, Message: err.Error()}
	}
	forms := f.Forms()
	if len(forms) != 1 || forms[0].Kind != syntax.List || forms[0].Head() != "module" {
		return nil, &CombineError{File: label, Message: "a file holds one (module Name ...) form"}
	}
	items := forms[0].Forms()
	if len(items) < 2 || items[1].Kind != syntax.Atom {
		return nil, &CombineError{File: label, Line: forms[0].Line, Message: "the module has no name"}
	}
	p := &part{name: items[1].Text, src: src}
	rest := items[2:]
	atoms := func(n *syntax.Node) ([]string, error) {
		var out []string
		for _, a := range n.Forms()[1:] {
			if a.Kind != syntax.Atom {
				return nil, &CombineError{File: label, Line: a.Line, Message: "a " + n.Head() + " clause holds names"}
			}
			out = append(out, a.Text)
		}
		return out, nil
	}
	if len(rest) > 0 && rest[0].Head() == "import" {
		if p.imports, err = atoms(rest[0]); err != nil {
			return nil, err
		}
		rest = rest[1:]
	}
	if len(rest) > 0 && rest[0].Head() == "export" {
		if p.exports, err = atoms(rest[0]); err != nil {
			return nil, err
		}
		p.hasExp, p.exp, rest = true, rest[0], rest[1:]
	}
	p.body = rest
	return p, nil
}

// testName gives the name of a (define (test-NAME t) ...) form, "" for any
// other form, and an error for a test that does not take one argument.
func testName(label string, n *syntax.Node) (string, error) {
	if n.Head() != "define" {
		return "", nil
	}
	parts := n.Forms()
	if len(parts) < 2 || parts[1].Kind != syntax.List || !strings.HasPrefix(parts[1].Head(), "test-") {
		return "", nil
	}
	if got := len(parts[1].Forms()) - 1; got != 1 {
		return "", &CombineError{File: label, Line: n.Line,
			Message: fmt.Sprintf("%s takes %d arguments, a test takes one: the test record", parts[1].Head(), got)}
	}
	return parts[1].Head(), nil
}

/** Combine puts a module and its test file into one module (DR-0059, decision
 * 2): the imports of both, the exports of the module and then each test, and
 * the body of the module and then the body of the test file. Tests then reach
 * the module's private definitions. The result is for rl test to compile and
 * throw away; nothing here changes the module's own build.
 *
 * The test file is one (module Name ...) form with the module's name, an
 * optional (import ...) clause (it imports Test there) and a body, and no
 * export clause: its tests are the top-level (define (test-NAME t) ...) forms.
 *
 * Parameters:
 *   module ([]byte) — the source of Name.rl
 *   test ([]byte) — the source of Name_test.rl
 *
 * Returns:
 *   []byte — the combined source
 *   []string — the names of the tests, in the order written
 *   error — a *CombineError
 *
 * Example:
 *   src, tests, err := testmod.Combine(moduleSource, testSource)
 */
func Combine(module, test []byte) ([]byte, []string, error) {
	m, err := read("module", module)
	if err != nil {
		return nil, nil, err
	}
	t, err := read("test", test)
	if err != nil {
		return nil, nil, err
	}
	if t.name != m.name {
		return nil, nil, &CombineError{File: "test", Message: fmt.Sprintf("the test file is for module %s, not %s", t.name, m.name)}
	}
	if t.hasExp {
		return nil, nil, &CombineError{File: "test", Line: t.exp.Line, Message: "a test file has no export clause; its tests are found by name"}
	}
	var tests []string
	for _, n := range t.body {
		name, err := testName("test", n)
		if err != nil {
			return nil, nil, err
		}
		if name != "" {
			tests = append(tests, name)
		}
	}
	var out strings.Builder
	fmt.Fprintf(&out, "(module %s\n", m.name)
	seen := map[string]bool{}
	var imps []string
	for _, i := range append(append([]string{}, m.imports...), t.imports...) {
		if !seen[i] {
			seen[i] = true
			imps = append(imps, i)
		}
	}
	if len(imps) > 0 {
		fmt.Fprintf(&out, "(import %s)\n", strings.Join(imps, " "))
	}
	if exps := append(append([]string{}, m.exports...), tests...); len(exps) > 0 {
		fmt.Fprintf(&out, "(export %s)\n", strings.Join(exps, " "))
	}
	for _, p := range []*part{m, t} {
		for _, n := range p.body {
			out.Write(p.src[n.Start:n.End])
			out.WriteByte('\n')
		}
	}
	out.WriteString(")\n")
	return []byte(out.String()), tests, nil
}
