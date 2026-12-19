package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rsdoiel/rl"
	"github.com/rsdoiel/rl/internal/host"
	"github.com/rsdoiel/rl/internal/imports"
)

// buildApplication is rl build [-o DIR] SOURCE.rl (DR-0047, DR-0048): it
// compiles a module that has a main and writes an application directory, the
// module's files, the files of every import it needs, and an rl.imports that
// maps each to the directory itself and names the entry in its (app ...) form.
func buildApplication(appName string, args []string, fail func(int, string, ...any) int) int {
	flags := flag.NewFlagSet(appName+" build", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var out string
	flags.StringVar(&out, "o", "", "")
	if err := flags.Parse(args); err != nil {
		return fail(exitUsage, "%v", err)
	}
	if flags.NArg() != 1 {
		return fail(exitUsage, "usage: %s build [-o DIR] MODULE.rl", appName)
	}
	name := flags.Arg(0)
	source, err := os.ReadFile(name)
	if err != nil {
		return fail(exitNoInput, "%v", err)
	}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if out == "" {
		out = filepath.Base(base)
	}
	ctx := context.Background()
	var refused *host.CompileError
	refuse := func(err error) int {
		if errors.As(err, &refused) {
			return fail(exitData, "%s: %s", name, compileMessage(source, refused.Message))
		}
		return fail(exitData, "%s: %v", name, err)
	}
	module, symbols, wasm, code := compileNamed(ctx, name, base, source, fail, refuse)
	if code != exitOK {
		return code
	}
	form, err := imports.ParseForm(symbols)
	if err != nil {
		return fail(exitInternal, "%s: %v", name, err)
	}
	if hasMain, err := host.HasMain(ctx, wasm); err != nil {
		return fail(exitInternal, "%s: %v", name, err)
	} else if !hasMain {
		return fail(exitData, "%s: module %s has no main, so it cannot be an application", name, module)
	}
	// the files of every import, found through the map
	files := map[string][2][]byte{module: {symbols, wasm}}
	needsMap := false
	for _, im := range form.Imports {
		needsMap = needsMap || !imports.Standard[im.Name]
	}
	if needsMap {
		path := imports.Find(filepath.Dir(name))
		places, err := imports.ReadMap(path)
		if err != nil {
			return fail(exitData, "%v", err)
		}
		var gather func(f imports.Form) error
		gather = func(f imports.Form) error {
			for _, im := range f.Imports {
				if _, done := files[im.Name]; done || imports.Standard[im.Name] {
					continue // a standard module is built into rl and is not copied (DR-0050)
				}
				where, ok := places[im.Name]
				if !ok {
					return fmt.Errorf("%s imports %s, which is not in %s", f.Name, im.Name, imports.MapFile)
				}
				stem := filepath.Join(where, im.Name)
				symb, err := os.ReadFile(stem + ".symb")
				if err != nil {
					return fmt.Errorf("%v (compile it first)", err)
				}
				wasm, err := os.ReadFile(stem + ".wasm")
				if err != nil {
					return fmt.Errorf("%v (compile it first)", err)
				}
				files[im.Name] = [2][]byte{bytes.TrimSpace(symb), wasm}
				sub, err := imports.ParseForm(symb)
				if err != nil {
					return fmt.Errorf("%s.symb: %v", stem, err)
				}
				if err := gather(sub); err != nil {
					return err
				}
			}
			return nil
		}
		if err := gather(form); err != nil {
			return fail(exitData, "%s: %v", name, err)
		}
	}
	if err := checkOutputDir(out); err != nil {
		return fail(exitData, "%v", err)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return fail(exitInternal, "%v", err)
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var m strings.Builder
	m.WriteString("(imports")
	for _, n := range names {
		if n != module {
			m.WriteString("\n  (" + n + " \".\")")
		}
	}
	m.WriteString(")\n\n(app\n  (entry " + module + ")")
	for _, f := range [][2]string{
		{"rl-version", rl.Version},
		{"date-built", time.Now().UTC().Format(time.RFC3339)},
	} {
		m.WriteString("\n  (" + f[0] + " " + strconv.Quote(f[1]) + ")")
	}
	m.WriteString(")\n")
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(out, n+".wasm"), files[n][1], 0o644); err != nil {
			return fail(exitInternal, "%v", err)
		}
		if err := os.WriteFile(filepath.Join(out, n+".symb"), append(bytes.TrimSpace(files[n][0]), '\n'), 0o644); err != nil {
			return fail(exitInternal, "%v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(out, imports.MapFile), []byte(m.String()), 0o644); err != nil {
		return fail(exitInternal, "%v", err)
	}
	return exitOK
}

// checkOutputDir refuses an existing directory that build did not make: one
// that is not empty and whose rl.imports has no (app ...) form.
func checkOutputDir(dir string) error {
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s exists and is not a directory", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	if app, err := imports.ReadApp(filepath.Join(dir, imports.MapFile)); err == nil && app != nil {
		return nil
	}
	return fmt.Errorf("%s exists and rl build did not make it (no (app ...) in its %s); give another -o", dir, imports.MapFile)
}
