package stdlib

import (
	"errors"
	"io"
	"syscall"

	"github.com/rsdoiel/wil/internal/modules"
)

// ioChunk is the most one Io.read gives, whatever count a program asks for.
const ioChunk = 1 << 20

// ioFile is what an Io.File record stands for: a reader or a writer, and for
// an opened file the closer. A standard stream (std) is never closed.
type ioFile struct {
	r      io.Reader
	w      io.Writer
	c      io.Closer
	std    bool
	closed bool
}

// ioModule is Io: the standard handles and opened files as records of one
// type, the Reader, Writer and Closer interfaces, and procedures over any
// reader or writer. The records index env's file table.
func ioModule(env *Env) modules.Module {
	// fileOf gives the entry of an Io.File; a closed file is error 21 (EBADF).
	fileOf := func(v modules.Value) (*ioFile, error) {
		id, err := v.Field(0)
		if err != nil {
			return nil, err
		}
		n, err := id.Int()
		if err != nil {
			return nil, err
		}
		files := env.table()
		if n < 0 || n >= int64(len(files)) {
			return nil, badRange(id) // a record the program made up
		}
		if files[n].closed {
			return nil, modules.Errno(syscall.EBADF)
		}
		return &files[n], nil
	}
	handle := func(id int64) modules.Func {
		return func(c *modules.Call, _ []modules.Value) (modules.Value, error) {
			n, err := c.Int(id)
			if err != nil {
				return modules.Value{}, err
			}
			return c.MakeRecord("Io.File", n)
		}
	}
	// readAll reads r to its end: in Go for an Io.File, through Io.read for a
	// reader of the program's own.
	readAll := func(c *modules.Call, r modules.Value) ([]byte, error) {
		if name, err := r.TypeName(); err == nil && name == "Io.File" {
			f, err := fileOf(r)
			if err != nil {
				return nil, err
			}
			if f.r == nil {
				return nil, modules.Errno(syscall.EBADF)
			}
			b, err := io.ReadAll(io.LimitReader(f.r, maxString+1))
			if err != nil {
				return nil, modules.Errno(err)
			}
			if len(b) > maxString {
				return nil, badRange(r)
			}
			return b, nil
		}
		n, err := c.Int(ioChunk)
		if err != nil {
			return nil, err
		}
		var all []byte
		for {
			chunk, err := c.CallGeneric("Io.read", r, n)
			if err != nil {
				return nil, err
			}
			b, err := chunk.Bytes()
			if err != nil {
				return nil, err
			}
			if len(b) == 0 {
				return all, nil
			}
			if all = append(all, b...); len(all) > maxString {
				return nil, badRange(r)
			}
		}
	}

	return modules.Module{
		Name: "Io",
		Types: []modules.Type{{Name: "File", Fields: []string{"id"}, Methods: []modules.Method{
			{Generic: "read", Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				f, err := fileOf(args[0])
				if err != nil {
					return modules.Value{}, err
				}
				n, err := args[1].Int()
				if err != nil {
					return modules.Value{}, err
				}
				if n < 1 {
					return modules.Value{}, badRange(args[1])
				}
				if f.r == nil {
					return modules.Value{}, modules.Errno(syscall.EBADF)
				}
				buf := make([]byte, min(n, ioChunk))
				for {
					got, err := f.r.Read(buf)
					if got > 0 { // data first; the error shows on the next read
						return c.Bytes(buf[:got])
					}
					if errors.Is(err, io.EOF) {
						return c.Bytes(nil)
					}
					if err != nil {
						return modules.Value{}, modules.Errno(err)
					}
				}
			}},
			{Generic: "write", Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				f, err := fileOf(args[0])
				if err != nil {
					return modules.Value{}, err
				}
				var b []byte
				switch args[1].Kind() {
				case modules.String:
					s, err := args[1].String()
					if err != nil {
						return modules.Value{}, err
					}
					b = []byte(s)
				case modules.Bytes:
					if b, err = args[1].Bytes(); err != nil {
						return modules.Value{}, err
					}
				default:
					_, err := args[1].String() // error 11 with the value
					return modules.Value{}, err
				}
				if f.w == nil {
					return modules.Value{}, modules.Errno(syscall.EBADF)
				}
				if len(b) > 0 {
					if _, err := f.w.Write(b); err != nil {
						return modules.Value{}, modules.Errno(err)
					}
				}
				return c.Int(int64(len(b)))
			}},
			{Generic: "close", Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				f, err := fileOf(args[0])
				if err != nil {
					return modules.Value{}, err // closed already: EBADF
				}
				if f.std || f.c == nil {
					return modules.Value{}, modules.Errno(syscall.EBADF) // a standard stream stays open
				}
				f.closed = true
				if err := f.c.Close(); err != nil {
					return modules.Value{}, modules.Errno(err)
				}
				return c.Bool(true), nil
			}},
		}}},
		Interfaces: []modules.Interface{
			{Name: "Reader", Methods: []modules.Sig{{Name: "read", Argc: 2}}},
			{Name: "Writer", Methods: []modules.Sig{{Name: "write", Argc: 2}}},
			{Name: "Closer", Methods: []modules.Sig{{Name: "close", Argc: 1}}},
		},
		Exports: []modules.Export{
			{Name: "stdin", Argc: 0, Fn: handle(0)},
			{Name: "stdout", Argc: 0, Fn: handle(1)},
			{Name: "stderr", Argc: 0, Fn: handle(2)},
			{Name: "read-all", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				b, err := readAll(c, args[0])
				if err != nil {
					return modules.Value{}, err
				}
				return c.Bytes(b)
			}},
			{Name: "read-text", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				b, err := readAll(c, args[0])
				if err != nil {
					return modules.Value{}, err
				}
				return c.String(string(b)) // error 13 unless UTF-8
			}},
			{Name: "write-line", Argc: 2, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				s, err := args[1].String()
				if err != nil {
					return modules.Value{}, err
				}
				if len(s) >= maxString {
					return modules.Value{}, badRange(args[1])
				}
				line, err := c.String(s + "\n")
				if err != nil {
					return modules.Value{}, err
				}
				return c.CallGeneric("Io.write", args[0], line)
			}},
		},
	}
}
