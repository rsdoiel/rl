package stdlib

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rsdoiel/rl/internal/modules"
)

// maxShowDepth stops a record that holds itself.
const maxShowDepth = 10000

// quote writes a string as print does (CONTRACT.md, unit 060): the escapes
// for the quote, the backslash, newline, tab and return, \xHH for any other
// control byte, and every other byte as it is.
func quote(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch ch := s[i]; {
		case ch == '"':
			b.WriteString(`\"`)
		case ch == '\\':
			b.WriteString(`\\`)
		case ch == '\n':
			b.WriteString(`\n`)
		case ch == '\t':
			b.WriteString(`\t`)
		case ch == '\r':
			b.WriteString(`\r`)
		case ch < 0x20 || ch == 0x7F:
			b.WriteString(`\x`)
			b.WriteString(strconv.FormatInt(int64(ch)|0x100, 16)[1:]) // lower case, as print writes it
		default:
			b.WriteByte(ch)
		}
	}
	b.WriteByte('"')
}

// show writes a value as print does. A value with parts (a list, a record) is
// written here, so its size is not limited to the output buffer; a value with
// none that is not a number, boolean, symbol or string comes from the runtime.
func show(b *strings.Builder, v modules.Value, depth int) error {
	if depth > maxShowDepth {
		return &modules.RLError{Code: 12, Value: v}
	}
	switch v.Kind() {
	case modules.Int:
		n, _ := v.Int()
		b.WriteString(strconv.FormatInt(n, 10))
	case modules.Bool:
		if ok, _ := v.Bool(); ok {
			b.WriteString("#t")
		} else {
			b.WriteString("#f")
		}
	case modules.Nil:
		b.WriteString("()")
	case modules.Unspecified:
		b.WriteString("#<unspecified>")
	case modules.Symbol:
		name, err := v.SymbolName()
		if err != nil {
			return err
		}
		b.WriteString(name)
	case modules.String:
		s, err := v.String()
		if err != nil {
			return err
		}
		quote(b, s)
	case modules.Bytes:
		bs, err := v.Bytes()
		if err != nil {
			return err
		}
		b.WriteString("#u8(")
		for i, x := range bs {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(strconv.Itoa(int(x)))
		}
		b.WriteByte(')')
	case modules.Pair:
		b.WriteByte('(')
		first := true
		for v.Kind() == modules.Pair {
			car, cdr, err := v.Pair()
			if err != nil {
				return err
			}
			if !first {
				b.WriteByte(' ')
			}
			first = false
			if err := show(b, car, depth+1); err != nil {
				return err
			}
			v = cdr
		}
		if v.Kind() != modules.Nil {
			b.WriteString(" . ")
			if err := show(b, v, depth+1); err != nil {
				return err
			}
		}
		b.WriteByte(')')
	case modules.Record:
		name, err := v.TypeName()
		if err != nil {
			return err
		}
		n, _ := v.NumFields()
		b.WriteString("#<" + name)
		for i := 0; i < n; i++ {
			f, err := v.Field(i)
			if err != nil {
				return err
			}
			b.WriteByte(' ')
			if err := show(b, f, depth+1); err != nil {
				return err
			}
		}
		b.WriteByte('>')
	default:
		text, err := v.Print()
		if err != nil {
			return err
		}
		b.WriteString(text)
	}
	return nil
}

// stringer gives the text of a record's Fmt.string when it has one.
func stringer(c *modules.Call, v modules.Value) (string, bool, error) {
	if v.Kind() != modules.Record {
		return "", false, nil
	}
	ok, err := c.HasMethod("Fmt.string", v)
	if err != nil || !ok {
		return "", false, err
	}
	r, err := c.CallGeneric("Fmt.string", v)
	if err != nil {
		return "", false, err
	}
	s, err := r.String() // error 11 unless the method gave a string
	return s, true, err
}

// plain is the text of an operand of sprint: a string as it is, a record with
// Fmt.string by that method, anything else as %v shows it.
func plain(c *modules.Call, v modules.Value) (string, error) {
	if v.Kind() == modules.String {
		return v.String()
	}
	return value(c, v)
}

// value is %v: the Fmt.string of a record that has one, else what print shows.
func value(c *modules.Call, v modules.Value) (string, error) {
	if s, ok, err := stringer(c, v); err != nil || ok {
		return s, err
	}
	var b strings.Builder
	err := show(&b, v, 0)
	return b.String(), err
}

// pad puts s in a field of width runes.
func pad(s string, width int, left, zero bool) string {
	n := utf8.RuneCountInString(s)
	if width <= n {
		return s
	}
	fill := width - n
	switch {
	case left:
		return s + strings.Repeat(" ", fill)
	case zero:
		sign := ""
		if strings.HasPrefix(s, "-") {
			sign, s = "-", s[1:]
		}
		return sign + strings.Repeat("0", fill) + s
	}
	return strings.Repeat(" ", fill) + s
}

// truncate keeps the first n runes of s.
func truncate(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// number reads a decimal width or precision at the start of f.
func number(f string, v modules.Value) (int, string, error) {
	i := 0
	for i < len(f) && f[i] >= '0' && f[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, f, nil
	}
	n, err := strconv.Atoi(f[:i])
	if err != nil || n > maxString {
		return 0, f, badRange(v)
	}
	return n, f[i:], nil
}

// sprintf formats args by the format string (DR-0055 item 3).
func sprintf(c *modules.Call, format modules.Value, args []modules.Value) (string, error) {
	f, err := format.String()
	if err != nil {
		return "", err
	}
	var out strings.Builder
	next := 0
	for len(f) > 0 {
		i := strings.IndexByte(f, '%')
		if i < 0 {
			out.WriteString(f)
			break
		}
		out.WriteString(f[:i])
		f = f[i+1:]
		var left, zero bool
	flags:
		for len(f) > 0 {
			switch f[0] {
			case '-':
				left = true
			case '0':
				zero = true
			default:
				break flags
			}
			f = f[1:]
		}
		width, hasPrec, prec := 0, false, 0
		if width, f, err = number(f, format); err != nil {
			return "", err
		}
		if len(f) > 0 && f[0] == '.' {
			hasPrec = true
			if prec, f, err = number(f[1:], format); err != nil {
				return "", err
			}
		}
		if len(f) == 0 {
			return "", badRange(format) // a % at the end
		}
		verb := f[0]
		f = f[1:]
		if verb == '%' {
			out.WriteByte('%')
			continue
		}
		if next >= len(args) {
			return "", badRange(format) // no argument for the verb
		}
		arg := args[next]
		next++
		var text string
		numeric := false
		switch verb {
		case 'v':
			if text, err = value(c, arg); err != nil {
				return "", err
			}
		case 's':
			if s, ok, err := stringer(c, arg); err != nil {
				return "", err
			} else if ok {
				text = s
			} else if arg.Kind() == modules.Bytes {
				bs, err := arg.Bytes()
				if err != nil {
					return "", err
				}
				if !utf8.Valid(bs) {
					return "", &modules.RLError{Code: 13, Value: arg}
				}
				text = string(bs)
			} else if text, err = arg.String(); err != nil {
				return "", err
			}
		case 'q':
			s, err := arg.String()
			if err != nil {
				return "", err
			}
			var b strings.Builder
			if hasPrec {
				s = truncate(s, prec)
			}
			quote(&b, s)
			text = b.String()
			hasPrec = false
		case 'd', 'x':
			n, err := arg.Int()
			if err != nil {
				return "", err
			}
			base := 10
			if verb == 'x' {
				base = 16
			}
			text = strconv.FormatInt(n, base)
			if hasPrec { // the least number of digits
				sign := ""
				if n < 0 {
					sign, text = "-", text[1:]
				}
				for len(text) < prec {
					text = "0" + text
				}
				text = sign + text
			}
			hasPrec, numeric = false, !hasPrec
		case 'c':
			n, err := arg.Int()
			if err != nil {
				return "", err
			}
			if n < 0 || n > utf8.MaxRune || (n >= 0xD800 && n <= 0xDFFF) {
				return "", badRange(arg)
			}
			text = string(rune(n))
		case 't':
			b, err := arg.Bool()
			if err != nil {
				return "", err
			}
			text = strconv.FormatBool(b)
		default:
			return "", badRange(format) // an unknown verb
		}
		if hasPrec && (verb == 's' || verb == 'v') {
			text = truncate(text, prec)
		}
		out.WriteString(pad(text, width, left, zero && !left && numeric))
		if out.Len() > maxString {
			return "", badRange(format)
		}
	}
	if next < len(args) {
		return "", badRange(args[next]) // an argument no verb used
	}
	return out.String(), nil
}

// sprint joins operands as Go's Sprint does: a space between two operands when
// neither is a string.
func sprint(c *modules.Call, args []modules.Value, ln bool) (string, error) {
	var out strings.Builder
	for i, a := range args {
		if i > 0 && (ln || (args[i-1].Kind() != modules.String && a.Kind() != modules.String)) {
			out.WriteByte(' ')
		}
		s, err := plain(c, a)
		if err != nil {
			return "", err
		}
		out.WriteString(s)
		if out.Len() > maxString {
			return "", badRange(a)
		}
	}
	if ln {
		out.WriteByte('\n')
	}
	return out.String(), nil
}

// fmtModule is Fmt (DR-0055): sprint and fprint, each in three forms, and the
// Stringer interface.
func fmtModule() modules.Module {
	str := func(c *modules.Call, f func() (string, error)) (modules.Value, error) {
		s, err := f()
		if err != nil {
			return modules.Value{}, err
		}
		return c.String(s)
	}
	// toWriter makes the text, then one Io.write on the writer.
	toWriter := func(c *modules.Call, w modules.Value, f func() (string, error)) (modules.Value, error) {
		s, err := f()
		if err != nil {
			return modules.Value{}, err
		}
		text, err := c.String(s)
		if err != nil {
			return modules.Value{}, err
		}
		return c.CallGeneric("Io.write", w, text)
	}
	return modules.Module{
		Name:       "Fmt",
		Interfaces: []modules.Interface{{Name: "Stringer", Methods: []modules.Sig{{Name: "string", Argc: 1}}}},
		Exports: []modules.Export{
			{Name: "sprint", Argc: 0, Rest: true, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return str(c, func() (string, error) { return sprint(c, args, false) })
			}},
			{Name: "sprintln", Argc: 0, Rest: true, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return str(c, func() (string, error) { return sprint(c, args, true) })
			}},
			{Name: "sprintf", Argc: 1, Rest: true, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return str(c, func() (string, error) { return sprintf(c, args[0], args[1:]) })
			}},
			{Name: "fprint", Argc: 1, Rest: true, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return toWriter(c, args[0], func() (string, error) { return sprint(c, args[1:], false) })
			}},
			{Name: "fprintln", Argc: 1, Rest: true, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return toWriter(c, args[0], func() (string, error) { return sprint(c, args[1:], true) })
			}},
			{Name: "fprintf", Argc: 2, Rest: true, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return toWriter(c, args[0], func() (string, error) { return sprintf(c, args[1], args[2:]) })
			}},
		},
	}
}
