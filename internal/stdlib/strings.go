package stdlib

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rsdoiel/rl/internal/modules"
)

// maxString is the longest string rl holds (CONTRACT.md, the 24-bit length).
const maxString = 0xFFFFFF

// The largest and smallest fixnum.
const (
	maxFix = 1<<62 - 1
	minFix = -1 << 62
)

// badRange is error 12, a bad index or range, carrying the value at fault.
func badRange(v modules.Value) error { return &modules.RLError{Code: 12, Value: v} }

// onBoundary says whether i is a place a string may be cut: its end, or the
// first byte of a rune.
func onBoundary(s string, i int64) bool {
	return i == int64(len(s)) || (i >= 0 && i < int64(len(s)) && utf8.RuneStart(s[i]))
}

// ss makes a function of two strings.
func ss(f func(c *modules.Call, a, b string) (modules.Value, error)) modules.Func {
	return func(c *modules.Call, args []modules.Value) (modules.Value, error) {
		a, err := args[0].String()
		if err != nil {
			return modules.Value{}, err
		}
		b, err := args[1].String()
		if err != nil {
			return modules.Value{}, err
		}
		return f(c, a, b)
	}
}

// s1 makes a function of one string.
func s1(f func(c *modules.Call, s string) (modules.Value, error)) modules.Func {
	return func(c *modules.Call, args []modules.Value) (modules.Value, error) {
		s, err := args[0].String()
		if err != nil {
			return modules.Value{}, err
		}
		return f(c, s)
	}
}

// offset reads a byte offset or count: a fixnum that fits an int.
func offset(v modules.Value) (int64, error) { return v.Int() }

// indexOf gives a byte offset, or #f for -1.
func indexOf(c *modules.Call, i int) (modules.Value, error) {
	if i < 0 {
		return c.Bool(false), nil
	}
	return c.Int(int64(i))
}

// strList makes a list of strings.
func strList(c *modules.Call, parts []string) (modules.Value, error) {
	vals := make([]modules.Value, len(parts))
	for i, p := range parts {
		v, err := c.String(p)
		if err != nil {
			return modules.Value{}, err
		}
		vals[i] = v
	}
	return c.List(vals...)
}

// rune checks that a value is a code point rl may hold in a string.
func runeOf(v modules.Value) (rune, error) {
	n, err := v.Int()
	if err != nil {
		return 0, err
	}
	if n < 0 || n > utf8.MaxRune || (n >= 0xD800 && n <= 0xDFFF) {
		return 0, badRange(v)
	}
	return rune(n), nil
}

// stringsModule is Strings (DR-0052), after Go's strings package. Every offset
// and count is in bytes, as string-length is; only the rune functions decode.
func stringsModule() modules.Module {
	return modules.Module{Name: "Strings", Exports: []modules.Export{
		{Name: "sub", Argc: 3, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			s, err := args[0].String()
			if err != nil {
				return modules.Value{}, err
			}
			start, err := offset(args[1])
			if err != nil {
				return modules.Value{}, err
			}
			end, err := offset(args[2])
			if err != nil {
				return modules.Value{}, err
			}
			if start > end {
				return modules.Value{}, badRange(args[1])
			}
			if !onBoundary(s, start) {
				return modules.Value{}, badRange(args[1])
			}
			if !onBoundary(s, end) {
				return modules.Value{}, badRange(args[2])
			}
			return c.String(s[start:end])
		}},
		{Name: "index", Argc: 2, Fn: ss(func(c *modules.Call, s, t string) (modules.Value, error) {
			return indexOf(c, strings.Index(s, t))
		})},
		{Name: "last-index", Argc: 2, Fn: ss(func(c *modules.Call, s, t string) (modules.Value, error) {
			return indexOf(c, strings.LastIndex(s, t))
		})},
		{Name: "contains", Argc: 2, Fn: ss(func(c *modules.Call, s, t string) (modules.Value, error) {
			return c.Bool(strings.Contains(s, t)), nil
		})},
		{Name: "has-prefix", Argc: 2, Fn: ss(func(c *modules.Call, s, t string) (modules.Value, error) {
			return c.Bool(strings.HasPrefix(s, t)), nil
		})},
		{Name: "has-suffix", Argc: 2, Fn: ss(func(c *modules.Call, s, t string) (modules.Value, error) {
			return c.Bool(strings.HasSuffix(s, t)), nil
		})},
		{Name: "equal", Argc: 2, Fn: ss(func(c *modules.Call, s, t string) (modules.Value, error) {
			return c.Bool(s == t), nil
		})},
		{Name: "compare", Argc: 2, Fn: ss(func(c *modules.Call, s, t string) (modules.Value, error) {
			return c.Int(int64(strings.Compare(s, t)))
		})},
		{Name: "split", Argc: 2, Fn: ss(func(c *modules.Call, s, sep string) (modules.Value, error) {
			return strList(c, strings.Split(s, sep))
		})},
		{Name: "join", Argc: 2, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			items, err := args[0].List()
			if err != nil {
				return modules.Value{}, err
			}
			sep, err := args[1].String()
			if err != nil {
				return modules.Value{}, err
			}
			parts := make([]string, len(items))
			size := 0
			for i, it := range items {
				if parts[i], err = it.String(); err != nil {
					return modules.Value{}, err
				}
				size += len(parts[i])
			}
			if size+len(sep)*len(items) > maxString {
				return modules.Value{}, badRange(args[0])
			}
			return c.String(strings.Join(parts, sep))
		}},
		{Name: "fields", Argc: 1, Fn: s1(func(c *modules.Call, s string) (modules.Value, error) {
			return strList(c, strings.Fields(s))
		})},
		{Name: "trim-space", Argc: 1, Fn: s1(func(c *modules.Call, s string) (modules.Value, error) {
			return c.String(strings.TrimSpace(s))
		})},
		{Name: "trim", Argc: 2, Fn: ss(func(c *modules.Call, s, cutset string) (modules.Value, error) {
			return c.String(strings.Trim(s, cutset))
		})},
		{Name: "replace", Argc: 4, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			var parts [3]string
			for i := range parts {
				var err error
				if parts[i], err = args[i].String(); err != nil {
					return modules.Value{}, err
				}
			}
			n, err := args[3].Int()
			if err != nil {
				return modules.Value{}, err
			}
			if n < -1 {
				return modules.Value{}, badRange(args[3])
			}
			if parts[1] != "" && len(parts[2]) > len(parts[1]) {
				// the result can be longer than the input; stop before it is built
				count := int64(strings.Count(parts[0], parts[1]))
				if n >= 0 && n < count {
					count = n
				}
				if int64(len(parts[0]))+count*int64(len(parts[2])-len(parts[1])) > maxString {
					return modules.Value{}, badRange(args[0])
				}
			}
			return c.String(strings.Replace(parts[0], parts[1], parts[2], int(n)))
		}},
		{Name: "repeat", Argc: 2, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			s, err := args[0].String()
			if err != nil {
				return modules.Value{}, err
			}
			n, err := args[1].Int()
			if err != nil {
				return modules.Value{}, err
			}
			if n < 0 || (len(s) > 0 && n > int64(maxString/len(s))) {
				return modules.Value{}, badRange(args[1])
			}
			return c.String(strings.Repeat(s, int(n)))
		}},
		{Name: "to-upper", Argc: 1, Fn: s1(func(c *modules.Call, s string) (modules.Value, error) {
			return c.String(strings.ToUpper(s))
		})},
		{Name: "to-lower", Argc: 1, Fn: s1(func(c *modules.Call, s string) (modules.Value, error) {
			return c.String(strings.ToLower(s))
		})},

		{Name: "rune-count", Argc: 1, Fn: s1(func(c *modules.Call, s string) (modules.Value, error) {
			return c.Int(int64(utf8.RuneCountInString(s)))
		})},
		{Name: "runes", Argc: 1, Fn: s1(func(c *modules.Call, s string) (modules.Value, error) {
			var vals []modules.Value
			for _, r := range s {
				v, err := c.Int(int64(r))
				if err != nil {
					return modules.Value{}, err
				}
				vals = append(vals, v)
			}
			return c.List(vals...)
		})},
		{Name: "rune-at", Argc: 2, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			s, err := args[0].String()
			if err != nil {
				return modules.Value{}, err
			}
			i, err := args[1].Int()
			if err != nil {
				return modules.Value{}, err
			}
			if i >= int64(len(s)) || !onBoundary(s, i) {
				return modules.Value{}, badRange(args[1])
			}
			r, _ := utf8.DecodeRuneInString(s[i:])
			return c.Int(int64(r))
		}},
		{Name: "rune-width", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			r, err := runeOf(args[0])
			if err != nil {
				return modules.Value{}, err
			}
			return c.Int(int64(utf8.RuneLen(r)))
		}},
		{Name: "from-runes", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			items, err := args[0].List()
			if err != nil {
				return modules.Value{}, err
			}
			var b strings.Builder
			for _, it := range items {
				r, err := runeOf(it)
				if err != nil {
					return modules.Value{}, err
				}
				b.WriteRune(r)
				if b.Len() > maxString {
					return modules.Value{}, badRange(args[0])
				}
			}
			return c.String(b.String())
		}},
		{Name: "from-rune", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			r, err := runeOf(args[0])
			if err != nil {
				return modules.Value{}, err
			}
			return c.String(string(r))
		}},

		{Name: "from-symbol", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			name, err := args[0].SymbolName()
			if err != nil {
				return modules.Value{}, err
			}
			return c.String(name)
		}},
		{Name: "from-int", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			n, err := args[0].Int()
			if err != nil {
				return modules.Value{}, err
			}
			return c.String(strconv.FormatInt(n, 10))
		}},
		{Name: "parse-int", Argc: 1, Fn: s1(func(c *modules.Call, s string) (modules.Value, error) {
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil || n < minFix || n > maxFix {
				return c.Bool(false), nil
			}
			return c.Int(n)
		})},
	}}
}
