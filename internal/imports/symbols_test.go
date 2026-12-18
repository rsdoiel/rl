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
