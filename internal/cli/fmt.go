package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/rsdoiel/rl"
	"github.com/rsdoiel/rl/internal/format"
	"github.com/rsdoiel/rl/internal/syntax"
)

// runFmt is the rl fmt verb (DR-0059, decisions 9 and 11): a file that differs
// from its formatted text is rewritten and its name printed; -list only lists,
// -d shows the difference, and both write nothing.
func runFmt(appName string, args []string, stdout, stderr io.Writer, fail func(int, string, ...any) int) int {
	flags := flag.NewFlagSet(appName+" fmt", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var help, list, diff bool
	flags.BoolVar(&help, "h", false, "")
	flags.BoolVar(&help, "help", false, "")
	flags.BoolVar(&list, "list", false, "")
	flags.BoolVar(&diff, "d", false, "")
	flags.BoolVar(&diff, "diff", false, "")
	if err := flags.Parse(args); err != nil {
		return fail(exitUsage, "fmt: %v", err)
	}
	if help {
		fmt.Fprint(stdout, rl.FmtHelp(helpText, appName, rl.Version, rl.ReleaseDate, rl.ReleaseHash))
		return exitOK
	}
	files, err := findFiles(flags.Args(), false)
	if err != nil {
		return fail(exitNoInput, "fmt: %v", err)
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
		out := format.Format(file)
		if string(out) == string(src) {
			continue
		}
		switch {
		case diff:
			fmt.Fprint(stdout, unifiedDiff(path, string(src), string(out)))
		case list:
			fmt.Fprintln(stdout, path)
		default:
			info, err := os.Stat(path)
			if err == nil {
				err = os.WriteFile(path, out, info.Mode().Perm())
			}
			if err != nil {
				fmt.Fprintf(stderr, "%s: %v\n", appName, err)
				raise(exitNoInput)
				continue
			}
			fmt.Fprintln(stdout, path)
		}
	}
	return worst
}

// unifiedDiff gives the difference of two texts as hunks with three lines of
// context, in the form diff -u writes.
func unifiedDiff(path, a, b string) string {
	x, y := splitLines(a), splitLines(b)
	pre := 0
	for pre < len(x) && pre < len(y) && x[pre] == y[pre] {
		pre++
	}
	suf := 0
	for suf < len(x)-pre && suf < len(y)-pre && x[len(x)-1-suf] == y[len(y)-1-suf] {
		suf++
	}
	mx, my := x[pre:len(x)-suf], y[pre:len(y)-suf]
	// longest common subsequence of the middles
	lcs := make([][]int, len(mx)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(my)+1)
	}
	for i := len(mx) - 1; i >= 0; i-- {
		for j := len(my) - 1; j >= 0; j-- {
			if mx[i] == my[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	type edit struct {
		op   byte // ' ', '-', '+'
		text string
	}
	var script []edit
	for i := 0; i < pre; i++ {
		script = append(script, edit{' ', x[i]})
	}
	i, j := 0, 0
	for i < len(mx) || j < len(my) {
		switch {
		case i < len(mx) && j < len(my) && mx[i] == my[j]:
			script = append(script, edit{' ', mx[i]})
			i++
			j++
		case i < len(mx) && (j == len(my) || lcs[i+1][j] >= lcs[i][j+1]):
			script = append(script, edit{'-', mx[i]})
			i++
		default:
			script = append(script, edit{'+', my[j]})
			j++
		}
	}
	for k := len(x) - suf; k < len(x); k++ {
		script = append(script, edit{' ', x[k]})
	}
	const context = 3
	var sb strings.Builder
	fmt.Fprintf(&sb, "--- %s\n+++ %s\n", path, path)
	oldLine, newLine := 1, 1 // the line of script[k] in each text
	k := 0
	for k < len(script) {
		if script[k].op == ' ' {
			k++
			oldLine++
			newLine++
			continue
		}
		// a hunk: back up for context, run on to where three unchanged lines follow
		from := k
		for back := 0; back < context && from > 0 && script[from-1].op == ' '; back++ {
			from--
		}
		to, quiet := k, 0
		for to < len(script) && quiet <= 2*context {
			if script[to].op == ' ' {
				quiet++
			} else {
				quiet = 0
			}
			to++
		}
		to -= max(quiet-context, 0)
		if to > len(script) {
			to = len(script)
		}
		oStart, nStart := oldLine-(k-from), newLine-(k-from)
		var oCount, nCount int
		var body strings.Builder
		for _, e := range script[from:to] {
			body.WriteByte(e.op)
			body.WriteString(e.text)
			body.WriteByte('\n')
			if e.op != '+' {
				oCount++
			}
			if e.op != '-' {
				nCount++
			}
		}
		fmt.Fprintf(&sb, "@@ -%d,%d +%d,%d @@\n%s", oStart, oCount, nStart, nCount, body.String())
		for ; k < to; k++ {
			if script[k].op != '+' {
				oldLine++
			}
			if script[k].op != '-' {
				newLine++
			}
		}
	}
	return sb.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
