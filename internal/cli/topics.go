package cli

import (
	"fmt"
	"io"

	"github.com/rsdoiel/wil"
)

/** Topic is one subject of `wil help`: a manual page of its own, wil-NAME(1)
 * for a verb and wil-NAME(7) for anything else.
 *
 * Fields:
 *   Name (string)    — the topic, and the last part of the page's name
 *   Section (int)    — 1 for a verb, 7 for a concept
 *   Summary (string) — one line, shown by `wil help index` and as the page's NAME
 *   Body (string)    — the page after NAME, in Markdown, with # headings
 *
 * Example:
 *   for _, t := range cli.Topics { fmt.Println(t.Name, t.Section, t.Summary) }
 */
type Topic struct {
	Name    string
	Section int
	Summary string
	Body    string
}

// exitGeneral lists the exit codes of running a program, shared by wil(1) and
// wil-exit-status(7) so the two cannot differ.
const exitGeneral = `0
: the program ran, or a module's main called (Os.exit 0) under **run**

any code from 0 to 255
: a module's main called (Os.exit CODE) under **run**; a bare program
  (FILE.wil with no module form) cannot import Os, so it cannot choose its code

1
: the program trapped

2
: the command line is wrong

65
: the compiler refused the source, or a module could not be loaded: an import is
  missing, its files are out of step, or the module has no main

66
: FILE.wil, or a compiled file for **run**, is missing or unreadable

70
: the compiled program could not be loaded
`

/** Topics lists the help topics in the order `wil help index` shows them: the
 * verbs, then the concepts. The Makefile's TOPICS_1 and TOPICS_7 lines name the
 * same sets (a test checks it).
 *
 * Example:
 *   n := len(cli.Topics)
 */
var Topics = []Topic{
	{"compile", 1, "compile a module to Name.wasm and Name.symb", `# SYNOPSIS

{app_name} compile Name.wil

# DESCRIPTION

**compile** takes a source holding one module, (module Name ...), and writes
Name.wasm and Name.symb beside it. The file must be named for its module, in
the same case. The symbol file lists the module's imports and exports.

Each imported module must be compiled first. wil.imports, found in the source's
directory or the nearest one above it, says where its files are (see
{app_name}-imports(7)). The standard modules (Os, Io, Path, Strings, Fmt) are
built into {app_name} and need no entry.

# EXIT STATUS

0
: the module compiled

2
: the command line is wrong

65
: the compiler refused the source, an import is missing or out of step, or the
  file is not named for its module

66
: Name.wil is missing or unreadable

70
: Name.wasm or Name.symb could not be written

# SEE ALSO

{app_name}(1), {app_name}-build(1), {app_name}-imports(7)
`},
	{"build", 1, "write an application directory for a module that has a main", `# SYNOPSIS

{app_name} build [-o DIR] Name.wil

# DESCRIPTION

**build** takes a module that has a main and writes an application directory:
the module's Name.wasm and Name.symb, the files of every module it imports, and
a wil.imports that maps each module to the directory itself and names the entry
module in an (app ...) form, with the wil version and the time built.

Without -o the directory is named for the source, in the current directory. A
directory that **build** did not make, and that is not empty, is refused. A
bare program (no module form) is run with {app_name} FILE.wil and cannot be
built.

# OPTIONS

-o DIR
: write the application directory to DIR

-h, -help
: display this page

# EXIT STATUS

0
: the directory was written

2
: the command line is wrong

65
: the compiler refused the source, an import is missing or out of step, the
  module has no main, or the directory is refused

66
: Name.wil is missing or unreadable

70
: the directory could not be written

# SEE ALSO

{app_name}(1), {app_name}-run(1), {app_name}-imports(7)
`},
	{"run", 1, "run an application directory or a compiled module", `# SYNOPSIS

{app_name} run Name [ARG ...]

# DESCRIPTION

**run** takes the name of an application directory or of a compiled module and
runs its main without compiling anything. A module may be given with or without
.wil, .wasm or .symb; run loads Name.symb and Name.wasm, then each import first,
found through wil.imports as for **compile**, and calls main, which takes no
arguments. A module without main is an error. A changed module must be compiled
again first; a file that is out of step with its symbol file is refused.

The rest of the command line, ARG ..., is the program's own: it reads it with
(Os.args), a list of strings, which must be valid UTF-8 (exit 65 if not).

How a name is found is in {app_name}-imports(7).

# EXIT STATUS

0
: the program ran, or called (Os.exit 0)

any code from 0 to 255
: the program called (Os.exit CODE)

1
: the program trapped

2
: the command line is wrong

65
: a module could not be loaded: an import is missing, its files are out of
  step, the module has no main, or an argument is not UTF-8

66
: no compiled module or application directory of that name

70
: the compiled program could not be loaded

# SEE ALSO

{app_name}(1), {app_name}-build(1), {app_name}-imports(7)
`},
	{"test", 1, "run the tests in Name_test.wil files", `# SYNOPSIS

{app_name} test [-v] [-run PATTERN] [-timeout DURATION] [PATH ...]

# DESCRIPTION

**test** runs the tests of each module that has a Name_test.wil beside its
Name.wil. PATH is a file, a directory (its own .wil files) or DIR/... (the
directory and those below it); with none it is the current directory.

The test file is one (module Name (import Test) ...) form with no export
clause; each (define (test-NAME t) ...) in it is a test, and t is a Test.T
record for the procedures of the Test module: error, fatal, log, fail,
fail-now, failed? and skip. The test file is compiled together with its module,
so tests reach its private definitions, and is never part of **compile**,
**build** or **run**.

Output follows go test: "ok  <TAB>Name<TAB>0.003s", or "--- FAIL: test-NAME"
with the lines the test recorded, then FAIL. A module with no tests prints
"[no test files]".

# OPTIONS

-v, -verbose
: list every test

-run PATTERN
: run only the tests whose names match PATTERN, a Go regular expression,
  unanchored

-timeout DURATION
: bound the whole run (default 10m, 0 for none)

-h, -help
: display this page

# EXIT STATUS

0
: every test passed

1
: a test failed

2
: the command line is wrong, or the run timed out

65
: a module or its tests do not compile

With several modules, the highest code.

# SEE ALSO

{app_name}(1), {app_name}-vet(1), {app_name}-fmt(1)
`},
	{"vet", 1, "report mistakes in .wil files that are very likely wrong", `# SYNOPSIS

{app_name} vet [PATH ...]

# DESCRIPTION

**vet** reports the mistakes in .wil files that are very likely wrong, with no
word on layout: an import nothing uses, a module imported twice, a main that
takes arguments or is exported, a test- procedure that does not take one
argument, a test- name defined outside a _test.wil file, and a definition with
the name of a primitive. Each is a line "FILE:LINE: message" on standard error.

PATH is as for **test**, but every .wil file is vetted, a _test.wil file as
itself. A file that is not a (module ...) form is skipped. A module is read
together with its _test.wil file, so an import only the tests use counts as
used.

# OPTIONS

-h, -help
: display this page

# EXIT STATUS

0
: nothing to report

1
: a problem was reported

2
: the command line is wrong

65
: a file cannot be read as wil (unbalanced parentheses)

With several files, the highest code.

# SEE ALSO

{app_name}(1), {app_name}-test(1), {app_name}-fmt(1)
`},
	{"fmt", 1, "lay out .wil files in the one wil way", `# SYNOPSIS

{app_name} fmt [-list] [-d] [PATH ...]

# DESCRIPTION

**fmt** lays out .wil files in the one way there is, with no options for style:
two columns of indent, 80 wide. The output depends only on the forms, not on
how they were broken before.

A form that fits on a line is written on it, but a define, define-macro,
lambda, let or begin with more than one form in its body, a cond with more
than one clause and every module break. A special form (define, define-macro,
lambda, let, begin, module) keeps what comes before its body on its first line
and puts the body two columns in; any other call that breaks puts its
arguments under the first, one to a line, so an if has its then and else under
its test; a list in (quote ...) is filled to the width.

Comments are kept, one on a line of its own at the indent of the form after it
and one at the end of a line one space after the form; blank lines between
top-level forms are kept, at most one.

A file that differs is rewritten in place and its name printed. PATH is as for
**vet**.

# OPTIONS

-list
: list the files that would change and write nothing

-d, -diff
: show the difference and write nothing (wins over -list)

-h, -help
: display this page

# EXIT STATUS

0
: whether or not a file changed

2
: the command line is wrong

65
: a file cannot be read as wil (the file is left alone)

With several files, the highest code.

# SEE ALSO

{app_name}(1), {app_name}-vet(1)
`},
	{"imports", 7, "wil.imports, application directories and how a module is found", `# DESCRIPTION

A module's imports are named in its (import ...) clause. wil.imports maps each
imported module to the **directory** that holds its compiled files, Name.wasm
and Name.symb, not to the files themselves:

    (imports (Greet "../lib") (Calc "vendor/calc"))

Here Greet is read from ../lib/Greet.symb and ../lib/Greet.wasm, and Calc from
vendor/calc/Calc.symb and vendor/calc/Calc.wasm. The directory need not be
named for the module, and one directory can hold several modules.

**compile** finds wil.imports in the source's directory or the nearest one
above it. A relative path is relative to the directory holding wil.imports. The
standard modules (Os, Io, Path, Strings, Fmt) are built into {app_name} and
need no entry; {app_name}-modules(7) lists what they offer. examples/ in the source repository has a worked example.

# APPLICATION DIRECTORIES

An application directory is one **build** wrote, or a hand-written one holding
Name.wasm and Name.symb for its own name. Its wil.imports (in the directory
itself, never searched for above it) maps each module to the directory and
names the entry module in an (app ...) form. A directory built by a newer
{app_name} than this one is refused.

# HOW RUN FINDS A NAME

An argument with a path separator, or . or .., is used as given. A bare name is
tried as a compiled module in the current directory, then as a directory in
the current directory, then as a directory in each absolute directory of PATH;
none found exits 66 and names where it looked.

# SEE ALSO

{app_name}(1), {app_name}-compile(1), {app_name}-build(1), {app_name}-run(1),
{app_name}-modules(7)
`},
	{"modules", 7, "the built-in modules: Os, Io, Path, Strings, Fmt and Test", `# DESCRIPTION

Six modules are built into {app_name} and need no entry in wil.imports. A module
names one with (import Strings) and calls a procedure as in (Strings.index S T).
Test is registered only by **test**, for the tests in Name_test.wil files.

A procedure with no answer gives #f, not a magic number. A wrong type is error
11, a bad index or range error 12, and an input or output failure error 21
(see {app_name}-exit-status(7) for what an error does to a program). Strings
are UTF-8, and every offset and count is in bytes unless a name says rune.

# OS

Arguments, the environment and files.

(Os.args)
: the program's arguments, a list of strings

(Os.getenv NAME)
: the environment variable's value, or #f when it is not set

(Os.getwd)
: the current directory

(Os.app-dir)
: the application directory, or #f when the program is not in one

(Os.open PATH)
: open a file for reading and give an Io.File; when it cannot be opened give an
  Os.Error, and the program goes on

(Os.create PATH)
: create a file, or truncate one that exists, for writing; gives an Io.File or
  an Os.Error

(Os.error? V)
: #t for an Os.Error and #f for anything else

(Os.exit CODE)
: end the program with the exit code, 0 to 255

Os.Error is a record of the text of Go's error message, such as open x.md: no
such file or directory. Fmt.string gives the text, so Fmt.sprint and the %v
verb show it.

# IO

Readers and writers. Io.File is a record of one private field; the standard
streams and the files Os opens are Io.Files. A record of a program's own with a
read, write or close method is a reader, writer or closer too.

(Io.stdin), (Io.stdout), (Io.stderr)
: the standard streams; a program cannot close them

(Io.read R N)
: up to N bytes, 1 or more, as a bytevector, waiting until some arrive; an
  empty bytevector at the end of the input

(Io.write W X)
: write all of X, a string or a bytevector, and give the number of bytes

(Io.close C)
: close a file and give #t; closing it twice, or reading or writing it after,
  is error 21

(Io.read-all R)
: everything left in R, as a bytevector

(Io.read-text R)
: the same as a string; error 13 when it is not UTF-8

(Io.write-line W S)
: write the string S and a newline, and give the number of bytes

Interfaces: Io.Reader (read), Io.Writer (write), Io.Closer (close). Files are
not buffered, and **run** and **test** close those a program left open. A
written file therefore needs no close to keep its data, but a program that
opens many files should close each.

# PATH

Slash-separated names after Go's path package, whatever the machine.

(Path.base P), (Path.dir P), (Path.ext P), (Path.clean P)
: the last element, all but the last, the extension with its dot, and the
  shortest equivalent path

(Path.is-abs P)
: #t when the path starts with a slash

(Path.join P ...)
: join any number of elements, cleaned

# STRINGS

Byte offsets, with Go's strings package as the model. A cut inside a UTF-8
character is error 12, never a broken string.

(Strings.sub S START END)
: the bytes from START up to END; error 12 when START is after END, or when
  either is outside S or inside a character

(Strings.index S T), (Strings.last-index S T)
: the byte offset of the first or last T in S, or #f

(Strings.contains S T), (Strings.has-prefix S T), (Strings.has-suffix S T)
: #t or #f

(Strings.equal S T), (Strings.compare S T)
: #t or #f; -1, 0 or 1 by bytes

(Strings.split S SEP)
: a list of strings; an empty SEP splits into characters

(Strings.join LIST SEP)
: the strings of LIST with SEP between

(Strings.fields S)
: S split on white space

(Strings.trim-space S), (Strings.trim S CUTSET)
: S without leading and trailing white space, or characters of CUTSET

(Strings.replace S OLD NEW N)
: replace the first N places, or all of them when N is -1; N below -1 is error 12

(Strings.repeat S N)
: S N times; error 12 when N is negative or the result would be too long

(Strings.to-upper S), (Strings.to-lower S)
: change the case

(Strings.rune-count S)
: the number of characters

(Strings.runes S)
: the code points, a list of integers

(Strings.rune-at S I)
: the code point starting at byte offset I; error 12 unless I is inside S and
  the start of a character

(Strings.rune-width R)
: the UTF-8 bytes of the code point R, 1 to 4

(Strings.from-runes LIST), (Strings.from-rune R)
: a string from code points; error 12 for a surrogate or a value above 10FFFF

(Strings.from-symbol SYM)
: the symbol's name

(Strings.from-int N), (Strings.parse-int S)
: N in decimal; the integer in S, which may have a sign, or #f when S is not a
  decimal integer that fits

Nothing converts silently: a number is not a string until from-int says so.

# FMT

Formatting after Go's fmt package. The sprint family gives a string; the fprint
family writes to any writer, in one write, so a bad verb writes nothing.

(Fmt.sprint X ...), (Fmt.sprintln X ...), (Fmt.sprintf FORMAT X ...)
: a string; sprint puts a space between two operands that are not strings and
  sprintln always does and adds a newline

(Fmt.fprint W X ...), (Fmt.fprintln W X ...), (Fmt.fprintf W FORMAT X ...)
: write to W and give the number of bytes

The verbs are %v %s %d %x %q %c %t and %%. %v shows any value as print does,
strings quoted. %s takes a string, a bytevector holding UTF-8 (error 13 when it
does not) or a record with Fmt.string, and gives the plain text. %d and %x take
an integer, %q a string, %c an integer code point and %t a boolean, written
true or false. A verb given the wrong type is error 11; a missing or extra
argument, an unknown verb or a % at the end is error 12.

Between the % and the verb may come the flags - (pad on the right) and 0 (pad
with zeros, for %d and %x only), a width and a precision, as in %5d, %-8s,
%05d and %.3s. A width counts characters; a precision is the most characters
of %s, %v and %q, and the least digits of %d and %x.

(Fmt.string X)
: the Fmt.Stringer method; a record that defines it is shown by it in %v, %s
  and the sprint family

# TEST

Registered by **test** only. Each test procedure takes a Test.T, and what the
test records through it is reported when it ends. Messages are strings; build
one with Fmt.sprintf.

(Test.error T MSG)
: record a failure and go on

(Test.fatal T MSG)
: record a failure and stop this test

(Test.log T MSG)
: record a line shown with the test's result

(Test.fail T), (Test.fail-now T)
: mark the test failed and go on; mark it failed and stop it

(Test.failed? T)
: #t when the test has failed so far

(Test.skip T MSG)
: record the reason and stop; the report counts the test as skipped

# SEE ALSO

{app_name}(1), {app_name}-imports(7), {app_name}-test(1), {app_name}-exit-status(7)
`},
	{"exit-status", 7, "the exit codes of wil and each verb", `# DESCRIPTION

{app_name} follows the workspace's exit codes: 0 for success, 1 for a failure
the verb reports (a trap, a failed test, a vet problem), 2 for a wrong command
line, and the sysexits codes 65, 66 and 70.

# RUNNING A PROGRAM

For {app_name} FILE.wil and **run**:

` + exitGeneral + `
# VERBS

**compile** and **build**: 0, 2, 65 (refused, import missing or out of step,
no main for **build**), 66 (the source is missing), 70 (the files or the
directory could not be written).

**test**: 1 when a test failed, 2 when the run timed out and 65 when a module
or its tests do not compile; with several modules, the highest code.

**vet**: 1 when it reported a problem and 65 when a file cannot be read as wil
(unbalanced parentheses); with several files, the highest code.

**fmt**: 0 whether or not a file changed, and 65 when a file cannot be read as
wil (the file is left alone); with several files, the highest code.

# SEE ALSO

{app_name}(1)
`},
}

// topicPage is the manual page of a topic: the YAML front matter (title,
// section, version; pandoc reads it for the man page, a Markdown reader
// strips it), NAME, then the body, with {app_name}, the version and the
// date still to be filled by FmtHelp.
func topicPage(t Topic) string {
	return fmt.Sprintf("---\ntitle: {app_name}-%s\nsection: %d\nheader: user manual\nfooter: version {version} {release_hash}\ndate: {release_date}\nauthor: R. S. Doiel\n---\n\n# NAME\n\n{app_name}-%s - %s\n\n%s",
		t.Name, t.Section, t.Name, t.Summary, t.Body)
}

/** showHelp writes the wil(1) page, the index of topics, or one topic's page.
 *
 * Parameters:
 *   w (io.Writer) — where the page goes
 *   appName (string) — the program's name, for the pages
 *   name (string) — "" for wil(1), "index" for the list, else a topic
 *   fail (func) — reports a usage error and gives its exit code
 *
 * Returns:
 *   int — exitOK, or exitUsage for a topic that does not exist
 *
 * Example:
 *   code := showHelp(os.Stdout, "wil", "test", fail)
 */
func showHelp(w io.Writer, appName, name string, fail func(int, string, ...any) int) int {
	page := ""
	switch name {
	case "":
		page = helpText
	case "index":
		width := 0
		for _, t := range Topics {
			width = max(width, len(t.Name))
		}
		for _, t := range Topics {
			fmt.Fprintf(w, "%-*s  %s\n", width, t.Name, t.Summary)
		}
		return exitOK
	default:
		for _, t := range Topics {
			if t.Name == name {
				page = topicPage(t)
			}
		}
		if page == "" {
			return fail(exitUsage, "no help for %q (%s help index lists the topics)", name, appName)
		}
	}
	fmt.Fprint(w, wil.FmtHelp(page, appName, wil.Version, wil.ReleaseDate, wil.ReleaseHash))
	return exitOK
}

// isHelp says whether a verb's first argument asks for its page.
func isHelp(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "-h", "-help", "--help":
		return true
	}
	return false
}
