package rl_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"regexp"
	"strings"
	"testing"
)

// importNames returns the names CONTRACT.md lets a compiled module import from
// "rl" (DR-0019): those in the second column of the table under "What a module
// may import".
func importNames(t *testing.T) map[string]bool {
	t.Helper()
	src, err := os.ReadFile("contract/CONTRACT.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(src), "### What a module may import\n")
	if !found {
		t.Fatal("CONTRACT.md has no import list")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	name := regexp.MustCompile("`([a-z_]+)`")
	names := map[string]bool{}
	for _, line := range strings.Split(section, "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 4 {
			continue
		}
		for _, m := range name.FindAllStringSubmatch(cells[2], -1) {
			names[m[1]] = true
		}
	}
	if len(names) == 0 {
		t.Fatal("the import list is empty")
	}
	return names
}

// moduleImports returns every import of a binary module as "module.name". It
// reads the import section itself, since wazero does not list table or global
// imports.
func moduleImports(t *testing.T, bin []byte) []string {
	t.Helper()
	r := bytes.NewReader(bin[8:]) // past the magic number and version
	number := func() uint64 {
		n, err := binary.ReadUvarint(r)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	name := func() string {
		b := make([]byte, number())
		r.Read(b)
		return string(b)
	}
	limits := func() {
		flags := number()
		number()
		if flags&1 != 0 {
			number()
		}
	}
	for r.Len() > 0 {
		id := number()
		size := number()
		if id != 2 {
			r.Seek(int64(size), 1)
			continue
		}
		var imports []string
		for n := number(); n > 0; n-- {
			imports = append(imports, name()+"."+name())
			switch kind := number(); kind {
			case 0: // function: type index
				number()
			case 1: // table: element type, limits
				number()
				limits()
			case 2: // memory
				limits()
			case 3: // global: value type, mutability
				number()
				number()
			default:
				t.Fatalf("unknown import kind %d", kind)
			}
		}
		return imports
	}
	return nil
}

// checkImports fails for every import of a compiled module that CONTRACT.md
// does not allow. The compiler's output is to be checked with this too.
func checkImports(t *testing.T, bin []byte) {
	t.Helper()
	allowed := importNames(t)
	imports := moduleImports(t, bin)
	if len(imports) == 0 {
		t.Fatal("the module imports nothing")
	}
	for _, imp := range imports {
		module, name, _ := strings.Cut(imp, ".")
		if module != "rl" || !allowed[name] {
			t.Errorf("%s is not on the import list in CONTRACT.md", imp)
		}
	}
}

func TestCompiledImports(t *testing.T) {
	checkImports(t, callsModule(t))
}

func TestImportListIsExported(t *testing.T) {
	src := seedSource(t)
	for name := range importNames(t) {
		if !strings.Contains(src, `(export "`+name+`")`) {
			t.Errorf("CONTRACT.md lists %q, which the seed does not export", name)
		}
	}
}
