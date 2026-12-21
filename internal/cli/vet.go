package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/rsdoiel/rl"
	"github.com/rsdoiel/rl/internal/syntax"
	"github.com/rsdoiel/rl/internal/vet"
)

// runVet is the rl vet verb (DR-0059, decision 10): one line, FILE:LINE:
// message, for each thing very likely wrong in the .rl files found.
func runVet(appName string, args []string, stdout, stderr io.Writer, fail func(int, string, ...any) int) int {
	flags := flag.NewFlagSet(appName+" vet", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var help bool
	flags.BoolVar(&help, "h", false, "")
	flags.BoolVar(&help, "help", false, "")
	if err := flags.Parse(args); err != nil {
		return fail(exitUsage, "vet: %v", err)
	}
	if help {
		fmt.Fprint(stdout, rl.FmtHelp(helpText, appName, rl.Version, rl.ReleaseDate, rl.ReleaseHash))
		return exitOK
	}
	files, err := findFiles(flags.Args(), false)
	if err != nil {
		return fail(exitNoInput, "vet: %v", err)
	}
	worst := exitOK
	raise := func(code int) {
		if code > worst {
			worst = code
		}
	}
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", appName, err)
			raise(exitNoInput)
			continue
		}
		file, err := syntax.Parse(src)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %s:%v\n", appName, path, err)
			raise(exitData)
			continue
		}
		isTest := strings.HasSuffix(path, "_test.rl")
		var other *syntax.File
		if !isTest {
			// its tests, so an import only they use is used
			if tsrc, err := os.ReadFile(strings.TrimSuffix(path, ".rl") + "_test.rl"); err == nil {
				if f, err := syntax.Parse(tsrc); err == nil {
					other = f
				}
			}
		}
		problems, notModule := vet.Check(file, isTest, other)
		if notModule != nil {
			continue // a program of bare forms, as the compiler's own sources are: nothing to vet
		}
		for _, p := range problems {
			fmt.Fprintf(stderr, "%s:%d: %s\n", path, p.Line, p.Message)
			raise(exitTrapped)
		}
	}
	return worst
}
