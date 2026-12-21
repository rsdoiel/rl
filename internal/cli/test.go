package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rsdoiel/rl"
	"github.com/rsdoiel/rl/internal/host"
	"github.com/rsdoiel/rl/internal/imports"
	"github.com/rsdoiel/rl/internal/modules"
	"github.com/rsdoiel/rl/internal/stdlib"
	"github.com/rsdoiel/rl/internal/testmod"
)

// exitTimeout is the code of a run that passed its -timeout (DR-0059, decision 7).
const exitTimeout = 2

// testOptions are what the flags of rl test say.
type testOptions struct {
	verbose bool
	run     *regexp.Regexp
	timeout time.Duration
}

// runTests is the rl test verb (DR-0059): for each module that has a
// Name_test.rl beside it, one run of its tests.
func runTests(appName string, args []string, stdout, stderr io.Writer, fail func(int, string, ...any) int) int {
	flags := flag.NewFlagSet(appName+" test", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var help, verbose bool
	var pattern string
	timeout := 10 * time.Minute
	flags.BoolVar(&help, "h", false, "")
	flags.BoolVar(&help, "help", false, "")
	flags.BoolVar(&verbose, "v", false, "")
	flags.BoolVar(&verbose, "verbose", false, "")
	flags.StringVar(&pattern, "run", "", "")
	flags.DurationVar(&timeout, "timeout", timeout, "")
	if err := flags.Parse(args); err != nil {
		return fail(exitUsage, "test: %v", err)
	}
	if help {
		fmt.Fprint(stdout, rl.FmtHelp(helpText, appName, rl.Version, rl.ReleaseDate, rl.ReleaseHash))
		return exitOK
	}
	opts := testOptions{verbose: verbose, timeout: timeout}
	if pattern != "" {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return fail(exitUsage, "test: -run: %v", err)
		}
		opts.run = re
	}
	if timeout < 0 {
		return fail(exitUsage, "test: -timeout cannot be negative")
	}
	files, err := moduleFiles(flags.Args())
	if err != nil {
		return fail(exitNoInput, "test: %v", err)
	}
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	worst := exitOK
	for _, f := range files {
		code := testModule(f, opts, deadline, stdout, stderr)
		if code == exitTimeout {
			return exitTimeout
		}
		if code > worst {
			worst = code
		}
	}
	return worst
}

// moduleFiles turns the arguments into the Name.rl files to test, as Go's
// commands take packages: nothing is the current directory, a directory is
// its own .rl files, DIR/... is the directory and those below it, and a
// Name_test.rl stands for Name.rl.
func moduleFiles(args []string) ([]string, error) { return findFiles(args, true) }

// findFiles is moduleFiles and, with modules false, the same walk that keeps
// every .rl file, a _test.rl file as itself (rl vet).
func findFiles(args []string, modules bool) ([]string, error) {
	if len(args) == 0 {
		args = []string{"."}
	}
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		p = filepath.Clean(p)
		if base := filepath.Base(p); modules && strings.HasSuffix(base, "_test.rl") {
			p = filepath.Join(filepath.Dir(p), strings.TrimSuffix(base, "_test.rl")+".rl")
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	dirFiles := func(dir string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".rl") {
				add(filepath.Join(dir, e.Name()))
			}
		}
		return nil
	}
	for _, a := range args {
		if a == "..." || strings.HasSuffix(a, "/...") {
			root := strings.TrimSuffix(strings.TrimSuffix(a, "..."), "/")
			if root == "" {
				root = "."
			}
			err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					if p != root && (strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_")) {
						return filepath.SkipDir
					}
					return dirFiles(p)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			continue
		}
		info, err := os.Stat(a)
		if err != nil {
			return nil, err
		}
		if info.IsDir() {
			if err := dirFiles(a); err != nil {
				return nil, err
			}
		} else {
			add(a)
		}
	}
	// a module's tests are not a module of their own
	sort.Strings(out)
	return out, nil
}

// testModule runs the tests of one module and writes its lines; the code is
// the exit code of that run.
func testModule(file string, opts testOptions, deadline time.Time, stdout, stderr io.Writer) int {
	name := strings.TrimSuffix(filepath.Base(file), ".rl")
	testFile := strings.TrimSuffix(file, ".rl") + "_test.rl"
	testSrc, err := os.ReadFile(testFile)
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(stdout, "?   \t%s\t[no test files]\n", name)
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "rl: %v\n", err)
		return exitNoInput
	}
	moduleSrc, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintf(stderr, "rl: %v\n", err)
		return exitNoInput
	}
	ctx := context.Background()
	if !deadline.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline)
		defer cancel()
	}
	start := time.Now()
	refused := func(format string, a ...any) int {
		if ctx.Err() != nil { // the time ran out while the module was being made ready
			fmt.Fprintf(stdout, "FAIL: test timed out after %s\nFAIL\t%s\t%.3fs\n", opts.timeout, name, time.Since(start).Seconds())
			return exitTimeout
		}
		fmt.Fprintf(stderr, "rl: "+format+"\n", a...)
		fmt.Fprintf(stdout, "FAIL\t%s [build failed]\n", name)
		return exitData
	}
	combined, tests, err := testmod.Combine(moduleSrc, testSrc)
	if err != nil {
		var ce *testmod.CombineError
		if errors.As(err, &ce) {
			path := file
			if ce.File == "test" {
				path = testFile
			}
			if ce.Line > 0 {
				return refused("%s:%d: %s", path, ce.Line, ce.Message)
			}
			return refused("%s: %s", path, ce.Message)
		}
		return refused("%s: %v", file, err)
	}
	if len(tests) == 0 {
		fmt.Fprintf(stdout, "?   \t%s\t[no test files]\n", name)
		return exitOK
	}

	var out, errs bytes.Buffer
	s, err := host.NewSession(ctx, nil, &out, &errs)
	if err != nil {
		if ctx.Err() != nil {
			return refused("%v", err)
		}
		fmt.Fprintf(stderr, "rl: %v\n", err)
		return exitInternal
	}
	defer s.Close()
	state := testmod.New()
	env := &stdlib.Env{Stdout: &out, Stderr: &errs}
	reg := modules.NewRegistry()
	for _, m := range append(stdlib.All(env), state.Module()) {
		if err := s.Register(m); err != nil {
			fmt.Fprintf(stderr, "rl: %v\n", err)
			return exitInternal
		}
		if err := reg.Add(m); err != nil {
			fmt.Fprintf(stderr, "rl: %v\n", err)
			return exitInternal
		}
	}
	dir := filepath.Dir(file)
	ahead, err := imports.SymbolsWith(combined, dir, reg)
	if err != nil {
		return refused("%s: %v", file, err)
	}
	_, symbols, wasm, err := host.CompileModule(ctx, ahead, combined)
	if err != nil {
		var ce *host.CompileError
		if errors.As(err, &ce) {
			return refused("%s: %s", testFile, compileMessage(combined, ce.Message))
		}
		return refused("%s: %v", testFile, err)
	}
	if err := loadImports(s, combined, dir); err != nil {
		return refused("%s: %v", file, err)
	}
	if _, err := s.Load(symbols, wasm); err != nil {
		var trap *host.TrapError
		if errors.As(err, &trap) {
			return refused("%s: %s", file, trapText(trap))
		}
		return refused("%s: %v", file, err)
	}

	var report strings.Builder
	failed, timedOut, ran := false, "", 0
	for _, test := range tests {
		if opts.run != nil && !opts.run.MatchString(test) {
			continue
		}
		ran++
		if opts.verbose {
			fmt.Fprintf(&report, "=== RUN   %s\n", test)
		}
		out.Reset()
		errs.Reset()
		id, result := state.Begin()
		began := time.Now()
		err := s.Apply(name+"."+test, func(c *modules.Call) ([]modules.Value, error) {
			n, err := c.Int(id)
			if err != nil {
				return nil, err
			}
			rec, err := c.MakeRecord("Test.T", n)
			return []modules.Value{rec}, err
		}, func(*modules.Call, modules.Value) error { return nil })
		took := time.Since(began).Seconds()
		if err != nil && ctx.Err() != nil {
			timedOut = test
			break
		}
		if err != nil {
			dropRuntimeLine(&errs)
		}
		lines := result.Lines
		if err != nil && !result.Stopped {
			// a real trap: the test failed, and the runtime's own line is
			// dropped, the line here is made from the trap
			result.Failed = true
			var trap *host.TrapError
			text := err.Error()
			if errors.As(err, &trap) {
				text = trapWords(trap)
			}
			lines = append(append([]string{}, lines...), text)
		}
		status := "PASS"
		switch {
		case result.Failed:
			status, failed = "FAIL", true
		case result.Skipped:
			status = "SKIP"
		}
		if status == "FAIL" || opts.verbose {
			fmt.Fprintf(&report, "--- %s: %s (%.2fs)\n", status, test, took)
			for _, text := range []string{out.String(), errs.String()} {
				indent(&report, strings.Split(strings.TrimSuffix(text, "\n"), "\n"), text != "")
			}
			indent(&report, flatten(lines), true)
		}
	}
	elapsed := time.Since(start).Seconds()
	io.WriteString(stdout, report.String())
	switch {
	case timedOut != "":
		fmt.Fprintf(stdout, "FAIL: test timed out after %s, running %s\n", opts.timeout, timedOut)
		fmt.Fprintf(stdout, "FAIL\t%s\t%.3fs\n", name, elapsed)
		return exitTimeout
	case failed:
		fmt.Fprintln(stdout, "FAIL")
		fmt.Fprintf(stdout, "FAIL\t%s\t%.3fs\n", name, elapsed)
		return exitTrapped
	case ran == 0:
		fmt.Fprintf(stdout, "ok  \t%s\t0.000s [no tests to run]\n", name)
	default:
		if opts.verbose {
			fmt.Fprintln(stdout, "PASS")
		}
		fmt.Fprintf(stdout, "ok  \t%s\t%.3fs\n", name, elapsed)
	}
	return exitOK
}

// trapWords is how a trap in a test reads: the code with its message, or with
// the value the error carried.
func trapWords(t *host.TrapError) string {
	switch {
	case t.Message != "":
		return fmt.Sprintf("rl error %d: %s", t.Code, t.Message)
	case t.Code != 0 && t.Value != nil:
		return fmt.Sprintf("rl error %d: %v", t.Code, t.Value)
	case t.Code != 0:
		return fmt.Sprintf("rl error %d: %s", t.Code, errorWords[t.Code])
	}
	return t.Error()
}

// dropRuntimeLine removes the "rl error CODE: VALUE" line the runtime wrote
// when a test trapped (a stop writes one too): the last such line, which may
// follow text a test wrote without a newline.
func dropRuntimeLine(b *bytes.Buffer) {
	text := b.String()
	at := strings.LastIndex(text, "rl error ")
	if at < 0 || strings.Contains(strings.TrimSuffix(text[at:], "\n"), "\n") {
		return
	}
	b.Reset()
	b.WriteString(text[:at])
}

// flatten splits recorded messages into lines, so a message of several lines
// is indented line by line.
func flatten(msgs []string) []string {
	var out []string
	for _, m := range msgs {
		out = append(out, strings.Split(strings.TrimSuffix(m, "\n"), "\n")...)
	}
	return out
}

// indent writes lines indented four spaces; shown false writes nothing.
func indent(w *strings.Builder, lines []string, shown bool) {
	if !shown {
		return
	}
	for _, l := range lines {
		w.WriteString("    " + l + "\n")
	}
}

// loadImports loads, in the session, every module the source imports that the
// host does not provide, each after its own imports, found through rl.imports
// as run finds them.
func loadImports(s *host.Session, source []byte, dir string) error {
	names, err := imports.Names(source)
	if err != nil {
		return err
	}
	var places map[string]string
	loading := map[string]bool{}
	var load func(name string) error
	load = func(name string) error {
		if s.Provides(name) {
			return nil
		}
		for _, l := range s.Loaded() {
			if l == name {
				return nil
			}
		}
		if loading[name] {
			return fmt.Errorf("%s imports itself through a cycle", name)
		}
		loading[name] = true
		defer delete(loading, name)
		if places == nil {
			path := imports.Find(dir)
			if path == "" {
				return fmt.Errorf("imports %s but there is no %s above %s", name, imports.MapFile, dir)
			}
			var err error
			if places, err = imports.ReadMap(path); err != nil {
				return err
			}
		}
		where, ok := places[name]
		if !ok {
			return fmt.Errorf("%s is not in %s", name, imports.MapFile)
		}
		stem := filepath.Join(where, name)
		symb, err := os.ReadFile(stem + ".symb")
		if err != nil {
			return fmt.Errorf("%v (compile it first)", err)
		}
		wasm, err := os.ReadFile(stem + ".wasm")
		if err != nil {
			return fmt.Errorf("%v (compile it first)", err)
		}
		form, err := imports.ParseForm(symb)
		if err != nil {
			return fmt.Errorf("%s.symb: %v", stem, err)
		}
		for _, im := range form.Imports {
			if err := load(im.Name); err != nil {
				return err
			}
		}
		if _, err := s.Load(symb, wasm); err != nil {
			return fmt.Errorf("%s: %v", stem, err)
		}
		return nil
	}
	for _, n := range names {
		if err := load(n); err != nil {
			return err
		}
	}
	return nil
}
