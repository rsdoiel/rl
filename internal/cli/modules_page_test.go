package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/modules"
	"github.com/rsdoiel/wil/internal/stdlib"
	"github.com/rsdoiel/wil/internal/testmod"
)

// modulesTopic gives the body of the modules page.
func modulesTopic(t *testing.T) string {
	t.Helper()
	for _, tp := range Topics {
		if tp.Name == "modules" {
			return tp.Body
		}
	}
	t.Fatal("no modules topic")
	return ""
}

// builtInModules gives the modules the page covers: the standard set and Test.
func builtInModules() []modules.Module {
	return append(stdlib.Modules(), testmod.New().Module())
}

// The page is the only user reference for the built-in modules, so it must
// give every procedure, type and interface a module has, and must not give
// one that is not there.
func TestModulesPageCoversEveryExport(t *testing.T) {
	body := modulesTopic(t)
	for _, m := range builtInModules() {
		for _, e := range m.AllExports() {
			if !strings.Contains(body, "("+m.Name+"."+e.Name) {
				t.Errorf("the modules page has no (%s.%s ...)", m.Name, e.Name)
			}
		}
		for _, ty := range m.Types {
			if !strings.Contains(body, m.Name+"."+ty.Name) {
				t.Errorf("the modules page does not name the type %s.%s", m.Name, ty.Name)
			}
		}
		for _, i := range m.Interfaces {
			if !strings.Contains(body, m.Name+"."+i.Name) {
				t.Errorf("the modules page does not name the interface %s.%s", m.Name, i.Name)
			}
		}
	}
}

var formRe = regexp.MustCompile(`\(([A-Z][A-Za-z]*)\.([a-z][a-z0-9?!-]*)([^()]*)\)`)

// Every form the page writes names a real procedure, with the right number
// of arguments (a variadic one ends in ...).
func TestModulesPageFormsAreReal(t *testing.T) {
	have := map[string]modules.Export{}
	for _, m := range builtInModules() {
		for _, e := range m.AllExports() {
			have[m.Name+"."+e.Name] = e
		}
	}
	forms := formRe.FindAllStringSubmatch(modulesTopic(t), -1)
	if len(forms) == 0 {
		t.Fatal("no forms found on the modules page")
	}
	for _, f := range forms {
		name := f[1] + "." + f[2]
		e, ok := have[name]
		if !ok {
			// Prose such as (Os.exit 0) in an example is still a real name;
			// anything else is a mistake.
			t.Errorf("the modules page writes (%s ...), which is not a procedure", name)
			continue
		}
		args := strings.Fields(f[3])
		rest := len(args) > 0 && args[len(args)-1] == "..."
		if rest {
			args = args[:len(args)-1]
		}
		switch {
		case e.Rest && !rest:
			t.Errorf("(%s%s) should end in ...", name, f[3])
		case !e.Rest && rest:
			t.Errorf("(%s%s) is not variadic", name, f[3])
		case e.Rest && len(args) < e.Argc, !e.Rest && len(args) != e.Argc:
			t.Errorf("(%s%s) gives %d arguments, the procedure takes %d", name, f[3], len(args), e.Argc)
		}
	}
}
