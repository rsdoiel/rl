package imports

import "testing"

func TestParseForm(t *testing.T) {
	f, err := ParseForm([]byte("(symbols Text (key 12) (imports (Files 7) (Io 9)) (exports (count 1) (total) (adder 1)))\n"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Text" || f.Key != 12 || len(f.Imports) != 2 || f.Imports[1] != (Import{"Io", 9}) ||
		len(f.Exports) != 3 || f.Exports[1] != "total" {
		t.Errorf("got %+v", f)
	}
	for _, bad := range []string{"", "(module A)", "(symbols A (imports) (exports))",
		"(symbols A (key x))", "(symbols A (key 1) (imports B))", "(symbols A (key 1)) (symbols B (key 2))"} {
		if _, err := ParseForm([]byte(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestParseFormTypesAndInterfaces(t *testing.T) {
	f, err := ParseForm([]byte("(symbols Geo (key 5) (imports) (exports (make-Point 2)) " +
		"(types (Point (key 444252852) (fields x y)) (Unit (key 10321) (fields))) " +
		"(interfaces (Shape (area 1) (scale 2))))\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Types) != 2 || f.Types[0].Name != "Point" || f.Types[0].Key != 444252852 ||
		len(f.Types[0].Fields) != 2 || f.Types[0].Fields[1] != "y" || len(f.Types[1].Fields) != 0 {
		t.Errorf("types: %+v", f.Types)
	}
	if len(f.Interfaces) != 1 || f.Interfaces[0].Name != "Shape" ||
		f.Interfaces[0].Methods[1] != (Method{"scale", 2}) {
		t.Errorf("interfaces: %+v", f.Interfaces)
	}
	g, err := ParseForm([]byte("(symbols A (key 1) (imports) (exports))\n"))
	if err != nil || len(g.Types) != 0 || len(g.Interfaces) != 0 {
		t.Errorf("a module with neither: %+v, %v", g, err)
	}
	for _, bad := range []string{
		"(symbols A (key 1) (types (P (fields x))))",
		"(symbols A (key 1) (types (P (key x) (fields x))))",
		"(symbols A (key 1) (types (P (key 1) (fields (x)))))",
		"(symbols A (key 1) (types P))",
		"(symbols A (key 1) (interfaces (I)))",
		"(symbols A (key 1) (interfaces (I (m))))",
		"(symbols A (key 1) (interfaces (I (m x))))",
	} {
		if _, err := ParseForm([]byte(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
