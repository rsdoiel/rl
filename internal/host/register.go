package host

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"

	"github.com/rsdoiel/rl/internal/modules"
)

// hostErrorCode is the rl error a plain Go error becomes; its value is the
// text of the error as an rl string.
const hostErrorCode = 24

// runtimeOf lets modules.Call reach the session's runtime.
type runtimeOf struct{ s *Session }

func (r runtimeOf) Call(name string, args ...uint64) (uint64, error) { return r.s.call(name, args...) }
func (r runtimeOf) Memory() api.Memory                               { return r.s.runtime.Memory() }

/** Register adds a virtual module to the session (DR-0050). Its exports are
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
	if n := len(m.Exports); n > 0 {
		first, err := s.call("slots_reserve", uint64(n))
		if err != nil {
			return fmt.Errorf("registering %s: %w", m.Name, err)
		}
		b := s.rt.NewHostModuleBuilder("rlhost." + m.Name)
		for i, e := range m.Exports {
			b.NewFunctionBuilder().
				WithGoModuleFunction(s.hostFunction(m.Name, e),
					[]api.ValueType{api.ValueTypeI64, api.ValueTypeI32}, []api.ValueType{api.ValueTypeI64}).
				Export("f" + strconv.Itoa(i))
		}
		if _, err := b.Instantiate(s.ctx); err != nil {
			return fmt.Errorf("registering %s: %w", m.Name, err)
		}
		glue := glueModule("rlhost."+m.Name, len(m.Exports), uint32(first))
		if _, err := s.rt.InstantiateWithConfig(s.ctx, glue, wazero.NewModuleConfig().WithName("glue."+m.Name).WithStartFunctions()); err != nil {
			return fmt.Errorf("registering %s: %w", m.Name, err)
		}
		for i, e := range m.Exports {
			proc, err := s.call("make_compiled", first+uint64(i), 0)
			if err != nil {
				return err
			}
			sym, err := s.internName(m.Name + "." + e.Name)
			if err != nil {
				return err
			}
			if _, err := s.call("global_define", sym, proc); err != nil {
				return err
			}
		}
	}
	s.virtual[m.Name] = m
	return nil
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
// value. The arguments are on the rl stack, first one deepest. They stay there,
// rooted, while the Go function runs, and every value it builds is pushed too;
// the stack is cut back to what it was below the arguments when it returns.
func (s *Session) hostFunction(module string, e modules.Export) api.GoModuleFunc {
	return func(ctx context.Context, _ api.Module, stack []uint64) {
		argc := int(api.DecodeI32(stack[1]))
		if argc < e.Argc || (!e.Rest && argc != e.Argc) {
			_, err := s.call("arity_error", uint64(argc)) // the arguments are still on the stack
			panic(err)
		}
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

// raise turns the error of a Go function into an rl error and traps. It does
// not return.
func (s *Session) raise(err error) {
	code, value := uint64(hostErrorCode), uint64(34)
	var rl *modules.RLError
	if errors.As(err, &rl) {
		code, value = uint64(rl.Code), rl.Value.Word()
	} else if msg, merr := modules.NewCall(runtimeOf{s}).String(err.Error()); merr == nil {
		value = msg.Word() // the text of a plain error, as an rl string
	}
	_, trap := s.call("raise", code, value)
	panic(trap)
}

// glueModule encodes the Wasm module of a registration: it imports the table
// of the runtime ("rl", "table") and n host functions (host, f0 .. fn-1) of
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
	imp = name(imp, "rl")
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
