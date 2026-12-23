package host

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"

	"github.com/rsdoiel/wil/internal/modules"
)

// hostErrorCode is the wil error a plain Go error becomes; its value is the
// text of the error as a wil string.
const hostErrorCode = 24

// runtimeOf lets modules.Call reach the session's runtime.
type runtimeOf struct{ s *Session }

func (r runtimeOf) Call(name string, args ...uint64) (uint64, error) {
	w, err := r.s.call(name, args...)
	if err != nil {
		// a trap inside the runtime (out of memory, say) keeps its wil code
		// when a Go function returns it
		if code, _ := r.s.call("err_code"); code != 0 {
			return 0, r.s.trapped(err)
		}
	}
	return w, err
}
func (r runtimeOf) Memory() api.Memory { return r.s.runtime.Memory() }
func (r runtimeOf) CallGeneric(generic string, words ...uint64) (uint64, error) {
	return r.s.callGeneric(generic, words...)
}
func (r runtimeOf) HasMethod(generic string, receiver uint64) (bool, error) {
	g, err := r.s.internName(generic)
	if err != nil {
		return false, err
	}
	has, err := r.s.call("method_has", g, receiver)
	if err != nil {
		return false, r.s.trapped(err)
	}
	return has == 1, nil
}
func (r runtimeOf) Intern(name string) (uint64, error) { return r.s.internName(name) }
func (r runtimeOf) Print(w uint64) (string, error) {
	if _, err := r.s.call("out_reset"); err != nil {
		return "", err
	}
	if _, err := r.s.call("print", w); err != nil {
		return "", r.s.trapped(err)
	}
	n, err := r.s.call("out_len")
	if err != nil {
		return "", err
	}
	b, ok := r.s.runtime.Memory().Read(0x4100, uint32(n))
	if !ok {
		return "", fmt.Errorf("the output buffer is outside the runtime's memory")
	}
	return string(b), nil
}
func (r runtimeOf) Type(name string) (uint64, int, bool) {
	if t, ok := r.s.types[name]; ok {
		return t.desc, t.fields, true
	}
	return r.s.loadedType(name)
}

// loadedType gives the descriptor of a record type a loaded module declares
// (Sink.Box). make_type with the module's own name and layout key gives a
// descriptor the module's records are of, so a host can build one. A reload
// that changes the layout changes the key, so the descriptor is made again.
func (s *Session) loadedType(name string) (uint64, int, bool) {
	module, short, ok := strings.Cut(name, ".")
	m, loaded := s.loaded[module]
	if !ok || !loaded {
		return 0, 0, false
	}
	for _, t := range m.form.Types {
		if t.Name != short {
			continue
		}
		if c, ok := s.loadedTypes[name]; ok && c.key == t.Key {
			return c.desc, c.fields, true
		}
		sym, err := s.internName(name)
		if err != nil {
			return 0, 0, false
		}
		desc, err := s.makeType(sym, uint64(t.Key)<<1|1)
		if err != nil {
			return 0, 0, false
		}
		s.loadedTypes[name] = typeInfo{name: name, desc: desc, fields: len(t.Fields), key: t.Key}
		return desc, len(t.Fields), true
	}
	return 0, 0, false
}

/** Register adds a virtual module to the session. Its exports are
 * bound as Name.export, so a program sees ordinary procedures, and a module
 * that imports it finds it loaded. It must come before any module is loaded.
 *
 * The session makes one glue Wasm module for the registration: it imports the
 * function table and one host function for each export, and its element
 * segment puts them in consecutive slots, so a call goes from the compiled
 * call site straight to the Go function.
 *
 * Parameters:
 *   m (modules.Module) — a valid module whose every export has a function
 *
 * Returns:
 *   error — the module is not valid, an export has no function, a module is
 *     already loaded, or the name is registered or loaded
 *
 * Example:
 *   err := s.Register(stdlibPath)
 */
func (s *Session) Register(m modules.Module) error {
	if err := m.Validate(); err != nil {
		return err
	}
	for _, e := range m.Exports {
		if e.Fn == nil {
			return fmt.Errorf("%s.%s has no function", m.Name, e.Name)
		}
	}
	if _, ok := s.virtual[m.Name]; ok {
		return fmt.Errorf("the module %s is registered twice", m.Name)
	}
	if _, ok := s.loaded[m.Name]; ok {
		return fmt.Errorf("the module %s is loaded", m.Name)
	}
	if len(s.loaded) > 0 {
		return fmt.Errorf("the module %s is registered after %s was loaded; register before loading", m.Name, s.Loaded()[0])
	}
	// the entries behind the table slots: the exports (an interface method is
	// a dispatcher), then one for each method of each type
	entries := m.Exports
	for _, i := range m.Interfaces {
		for _, g := range i.Methods {
			entries = append(entries, modules.Export{Name: g.Name, Argc: g.Argc, Fn: s.dispatcher(m.Name + "." + g.Name)})
		}
	}
	type bound struct {
		typ     string // the qualified type
		generic string // the qualified generic
	}
	var binds []bound
	for _, t := range m.Types {
		for _, meth := range t.Methods {
			if meth.Fn == nil {
				return fmt.Errorf("%s.%s: the method for %s has no function", m.Name, t.Name, meth.Generic)
			}
			generic, argc, err := s.genericOf(m, meth.Generic)
			if err != nil {
				return fmt.Errorf("%s.%s: %w", m.Name, t.Name, err)
			}
			entries = append(entries, modules.Export{Argc: argc, Fn: meth.Fn})
			binds = append(binds, bound{m.Name + "." + t.Name, generic})
		}
	}
	var types []typeInfo
	for _, t := range m.Types {
		name, err := s.internName(m.Name + "." + t.Name)
		if err != nil {
			return err
		}
		desc, err := s.makeType(name, uint64(t.Key())<<1|1)
		if err != nil {
			return fmt.Errorf("registering %s: %w", m.Name, err)
		}
		types = append(types, typeInfo{name: m.Name + "." + t.Name, desc: desc, fields: len(t.Fields)})
	}
	for _, t := range types {
		s.types[t.name] = t
	}
	if n := len(entries); n > 0 {
		first, err := s.call("slots_reserve", uint64(n))
		if err != nil {
			return fmt.Errorf("registering %s: %w", m.Name, err)
		}
		b := s.rt.NewHostModuleBuilder("wilhost." + m.Name)
		for i, e := range entries {
			b.NewFunctionBuilder().
				WithGoModuleFunction(s.hostFunction(m.Name, e),
					[]api.ValueType{api.ValueTypeI64, api.ValueTypeI32}, []api.ValueType{api.ValueTypeI64}).
				Export("f" + strconv.Itoa(i))
		}
		if _, err := b.Instantiate(s.ctx); err != nil {
			return fmt.Errorf("registering %s: %w", m.Name, err)
		}
		glue := glueModule("wilhost."+m.Name, n, uint32(first))
		if _, err := s.rt.InstantiateWithConfig(s.ctx, glue, wazero.NewModuleConfig().WithName("glue."+m.Name).WithStartFunctions()); err != nil {
			return fmt.Errorf("registering %s: %w", m.Name, err)
		}
		exports := len(entries) - len(binds)
		for i := 0; i < exports; i++ {
			proc, err := s.call("make_compiled", first+uint64(i), 0)
			if err != nil {
				return err
			}
			sym, err := s.internName(m.Name + "." + entries[i].Name)
			if err != nil {
				return err
			}
			if _, err := s.call("global_define", sym, proc); err != nil {
				return err
			}
		}
		for i, b := range binds {
			proc, err := s.call("make_compiled", first+uint64(exports+i), 0)
			if err != nil {
				return err
			}
			g, err := s.internName(b.generic)
			if err != nil {
				return err
			}
			if _, err := s.call("method_define", g, s.types[b.typ].desc, proc); err != nil {
				return err
			}
		}
	}
	s.virtual[m.Name] = m
	return nil
}

// typeInfo is a registered record type: its descriptor and field count.
type typeInfo struct {
	name   string
	desc   uint64
	fields int
	key    int32 // the layout key, for a type of a loaded module
}

// genericOf resolves the Generic of a method of module m: a bare name is a
// method of one of m's interfaces, Module.name one of a registered module's.
// It gives the qualified name and the argument count.
func (s *Session) genericOf(m modules.Module, generic string) (string, int, error) {
	find := func(mod modules.Module, name string) (int, bool) {
		for _, i := range mod.Interfaces {
			for _, g := range i.Methods {
				if g.Name == name {
					return g.Argc, true
				}
			}
		}
		return 0, false
	}
	if !strings.Contains(generic, ".") {
		argc, ok := find(m, generic)
		if !ok {
			return "", 0, fmt.Errorf("%s is not a method of an interface of %s", generic, m.Name)
		}
		return m.Name + "." + generic, argc, nil
	}
	modName, name, _ := strings.Cut(generic, ".")
	other, ok := s.virtual[modName]
	if !ok {
		return "", 0, fmt.Errorf("%s: the module %s is not registered", generic, modName)
	}
	argc, ok := find(other, name)
	if !ok {
		return "", 0, fmt.Errorf("%s is not a method of an interface of %s", name, modName)
	}
	return generic, argc, nil
}

// callGeneric finds the method of the qualified generic for the type of
// words[0] and calls it with all the words. A trap in wil code, or no method
// (error 22), comes back as an *modules.WILError that carries the trap.
func (s *Session) callGeneric(generic string, words ...uint64) (uint64, error) {
	if len(words) == 0 {
		return 0, &modules.WILError{Code: 7}
	}
	g, err := s.internName(generic)
	if err != nil {
		return 0, err
	}
	proc, err := s.call("method_find", g, words[0])
	if err != nil {
		return 0, s.trapped(err)
	}
	return s.invoke(proc, words...)
}

// dispatcher is the Go function of an interface method: it calls the
// receiver's method of the generic, as the generic the compiler writes for an
// interface does.
func (s *Session) dispatcher(generic string) modules.Func {
	return func(c *modules.Call, args []modules.Value) (modules.Value, error) {
		words := make([]uint64, len(args))
		for i, a := range args {
			words[i] = a.Word()
		}
		w, err := s.callGeneric(generic, words...)
		if err != nil {
			return modules.Value{}, err
		}
		return c.Root(w)
	}
}

// trapped makes the *modules.WILError of a trap in wil code: the code and value
// the runtime holds, and the trap itself, which the host raises again.
func (s *Session) trapped(err error) error {
	code, _ := s.call("err_code")
	val, _ := s.call("err_value")
	return &modules.WILError{Code: int(code), Value: modules.NewCall(runtimeOf{s}).Arg(val), Cause: err}
}

/** Provides says whether a virtual module of that name is registered.
 *
 * Example:
 *   if s.Provides("Path") { ... }
 */
func (s *Session) Provides(name string) bool {
	_, ok := s.virtual[name]
	return ok
}

// hostFunction is what a table slot of a virtual export runs: (self argc) ->
// value. The arguments are on the wil stack, first one deepest. They stay there,
// rooted, while the Go function runs, and every value it builds is pushed too;
// the stack is cut back to what it was below the arguments when it returns.
func (s *Session) hostFunction(module string, e modules.Export) api.GoModuleFunc {
	return func(ctx context.Context, _ api.Module, stack []uint64) {
		argc := int(api.DecodeI32(stack[1]))
		if argc < e.Argc || (!e.Rest && argc != e.Argc) {
			_, err := s.call("arity_error", uint64(argc)) // the arguments are still on the stack
			panic(err)
		}
		// Go holds values the collector cannot see: no collection until it returns
		hold := s.runtime.ExportedGlobal("gc_hold").(api.MutableGlobal)
		was := hold.Get()
		hold.Set(was + 1)
		defer hold.Set(was)
		depth, err := s.call("stack_depth")
		if err != nil {
			panic(err)
		}
		words := make([]uint64, argc)
		for i := argc - 1; i >= 0; i-- {
			if words[i], err = s.call("pop"); err != nil {
				panic(err)
			}
		}
		for _, w := range words {
			if _, err := s.call("push", w); err != nil {
				panic(err)
			}
		}
		c := modules.NewCall(runtimeOf{s})
		args := make([]modules.Value, argc)
		for i, w := range words {
			args[i] = c.Arg(w)
		}
		result, err := e.Fn(c, args)
		if err != nil {
			s.raise(err)
		}
		if _, err := s.call("stack_reset", depth-uint64(argc)); err != nil {
			panic(err)
		}
		stack[0] = result.Word()
	}
}

// raise turns the error of a Go function into a wil error and traps. It does
// not return.
func (s *Session) raise(err error) {
	code, value := uint64(hostErrorCode), uint64(34)
	var wil *modules.WILError
	if errors.As(err, &wil) && wil.Cause != nil {
		panic(wil.Cause) // a trap from wil code called by Go: already raised and reported
	}
	if errors.As(err, &wil) {
		code, value = uint64(wil.Code), wil.Value.Word()
	} else if msg, merr := modules.NewCall(runtimeOf{s}).String(err.Error()); merr == nil {
		value = msg.Word() // the text of a plain error, as a wil string
	}
	_, trap := s.call("raise", code, value)
	panic(trap)
}

// glueModule encodes the Wasm module of a registration: it imports the table
// of the runtime ("wil", "table") and n host functions (host, f0 .. fn-1) of
// type (i64 i32) -> i64, and its element segment puts the functions in slots
// first, first+1, and so on. It has no code and no start function.
func glueModule(host string, n int, first uint32) []byte {
	out := []byte{0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00}
	section := func(id byte, body []byte) {
		out = append(out, id)
		out = append(out, uleb(uint32(len(body)))...)
		out = append(out, body...)
	}
	name := func(b []byte, s string) []byte {
		b = append(b, uleb(uint32(len(s)))...)
		return append(b, s...)
	}
	// types: one, (i64 i32) -> i64
	section(1, []byte{1, 0x60, 2, 0x7E, 0x7F, 1, 0x7E})
	// imports: the table, then the functions
	imp := uleb(uint32(n + 1))
	imp = name(imp, "wil")
	imp = name(imp, "table")
	imp = append(imp, 0x01, 0x70, 0x00)
	imp = append(imp, uleb(8192)...)
	for i := 0; i < n; i++ {
		imp = name(imp, host)
		imp = name(imp, "f"+strconv.Itoa(i))
		imp = append(imp, 0x00, 0x00)
	}
	section(2, imp)
	// elements: one active segment at table 0
	el := []byte{1, 0x00, 0x41}
	el = append(el, sleb(int32(first))...)
	el = append(el, 0x0B)
	el = append(el, uleb(uint32(n))...)
	for i := 0; i < n; i++ {
		el = append(el, uleb(uint32(i))...)
	}
	section(9, el)
	return out
}

// invokeModule encodes the small Wasm module that lets Go call a wil
// procedure: it imports the table and code_of from the runtime and exports
// invoke(f, argc) -> value, which is what a compiled call site does, a
// call_indirect through slot code_of(f) with (f, argc). The caller has pushed
// the arguments, and the callee removes them (CONTRACT.md, "Calling
// procedures"). It is how Call.CallGeneric re-enters wil from a Go function.
func invokeModule() []byte {
	out := []byte{0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00}
	section := func(id byte, body []byte) {
		out = append(out, id)
		out = append(out, uleb(uint32(len(body)))...)
		out = append(out, body...)
	}
	name := func(b []byte, s string) []byte {
		b = append(b, uleb(uint32(len(s)))...)
		return append(b, s...)
	}
	// types: 0 is (i64 i32) -> i64, 1 is (i64) -> i32
	section(1, []byte{2, 0x60, 2, 0x7E, 0x7F, 1, 0x7E, 0x60, 1, 0x7E, 1, 0x7F})
	imp := uleb(2)
	imp = name(imp, "wil")
	imp = name(imp, "table")
	imp = append(imp, 0x01, 0x70, 0x00)
	imp = append(imp, uleb(8192)...)
	imp = name(imp, "wil")
	imp = name(imp, "code_of")
	imp = append(imp, 0x00, 0x01)
	section(2, imp)
	section(3, []byte{1, 0x00}) // one function, of type 0
	exp := uleb(1)
	exp = name(exp, "invoke")
	exp = append(exp, 0x00, 0x01) // function 1 (0 is the import)
	section(7, exp)
	body := []byte{0x00, // no locals
		0x20, 0x00, 0x20, 0x01, // f, argc
		0x20, 0x00, 0x10, 0x00, // code_of(f)
		0x11, 0x00, 0x00, // call_indirect type 0, table 0
		0x0B}
	section(10, append(uleb(1), append(uleb(uint32(len(body))), body...)...))
	return out
}

func uleb(v uint32) []byte {
	var b []byte
	for {
		c := byte(v & 0x7F)
		v >>= 7
		if v != 0 {
			b = append(b, c|0x80)
			continue
		}
		return append(b, c)
	}
}

func sleb(v int32) []byte {
	var b []byte
	for {
		c := byte(v & 0x7F)
		v >>= 7
		if (v == 0 && c&0x40 == 0) || (v == -1 && c&0x40 != 0) {
			return append(b, c)
		}
		b = append(b, c|0x80)
	}
}
