package cli

// helpText is the manual page of rl.
const helpText = `%{app_name}(1) user manual | version {version} {release_hash}

# NAME

{app_name} - compile and run a Robert's Lisp program

# SYNOPSIS

{app_name} FILE.rl

{app_name} compile Name.rl

{app_name} build [-o DIR] Name.rl

{app_name} run Name [ARG ...]

{app_name} test [-v] [-run PATTERN] [-timeout DURATION] [PATH ...]

{app_name} fmt [-list] [-d] [PATH ...]

{app_name} vet [PATH ...]

{app_name} -h | -v | -l

# DESCRIPTION

Compiles FILE.rl to WebAssembly and runs it with wazero. Nothing else needs to
be installed.

The program's standard input, output and error are those of {app_name}. Its
first (read) reads **all of standard input**, so at a terminal it waits for end
of file (Ctrl-D) before it gives the first item. A program that never reads does
not wait.

(write VALUE) and (write-bytevector BYTES) go to standard output;
(write-error VALUE) goes to standard error.

**compile** takes a source holding one module, (module Name ...), and writes
Name.wasm and Name.symb beside it. The file must be named for its module, in
the same case. The symbol file lists the module's imports and exports. Each
imported module must be compiled first, and rl.imports, found in the source's
directory or the nearest one above it, says where its files are:

    (imports (Text "lib/Text") (Calc "vendor/Calc"))

A relative path is relative to the directory holding rl.imports.

**build** takes a module that has a main and writes an application directory:
the module's Name.wasm and Name.symb, the files of every module it imports, and
an rl.imports that maps each module to the directory itself and names the entry
module in an (app ...) form, with the rl version and the time built. -o gives
the directory; without it the directory is named for the source, in the current
directory. A directory that **build** did not make, and that is not empty, is
refused. A bare program is run with {app_name} FILE.rl and cannot be built.

**run** takes the name of an application directory or of a compiled module and
runs its main without compiling anything. A module may be given with or without
.rl, .wasm or .symb; run loads Name.symb and Name.wasm, then each import first,
found through rl.imports as for **compile**, and calls main, which takes no
arguments. The rest of the command line, ARG ..., is the program's own: it
reads it with (Os.args), a list of strings, which must be valid UTF-8 (exit 65
if not). A module without main is an error. A changed module must be compiled
again first; a file that is out of step with its symbol file is refused.

**test** runs the tests of each module that has a Name_test.rl beside its
Name.rl. PATH is a file, a directory (its own .rl files) or DIR/... (the
directory and those below it); with none it is the current directory. The test
file is one (module Name (import Test) ...) form with no export clause; each
(define (test-NAME t) ...) in it is a test, and t is a Test.T record for the
procedures of the Test module: error, fatal, log, fail, fail-now, failed? and
skip. The test file is compiled together with its module, so tests reach its
private definitions, and is never part of **compile**, **build** or **run**.
Output follows go test: "ok  <TAB>Name<TAB>0.003s", or "--- FAIL: test-NAME" with
the lines the test recorded, then FAIL. -v lists every test; -run takes a Go
regular expression, unanchored, for the test names; -timeout (default 10m, 0 for
none) bounds the whole run. A module with no tests prints "[no test files]".

**fmt** lays out .rl files in the one way there is, with no options for style: two
columns of indent, 80 wide. A form that fits on a line is written on it, but a
define, define-macro, lambda, let or begin with more than one form in its body,
a cond with more than one clause and every module break. A special form (define,
define-macro, lambda, let, begin, module) keeps what comes before its body on
its first line and puts the body two columns in; any other call that breaks puts
its arguments under the first, one to a line, so an if has its then and else
under its test; a list in (quote ...) is filled to the width. Comments are kept,
one on a line of its own at the indent of the form after it and one at the end
of a line one space after the form; blank lines between top-level forms are
kept, at most one. A file that differs is rewritten in place and its name
printed. -list lists those files and writes nothing; -d (or -diff) shows the
difference and writes nothing. PATH is as for **vet**.

**vet** reports the mistakes in .rl files that are very likely wrong, with no word
on layout: an import nothing uses, a module imported twice, a main that takes
arguments or is exported, a test- procedure that does not take one argument, a
test- name defined outside a _test.rl file, and a definition with the name of a
primitive. Each is a line "FILE:LINE: message" on standard error. A file that is not
a (module ...) form is skipped. PATH is as for **test**, but
every .rl file is vetted, a _test.rl file as itself; a module is read together
with its _test.rl file, so an import only the tests use counts as used.

An application directory is one **build** wrote, or a hand-written one holding
Name.wasm and Name.symb for its own name. Its rl.imports (in the directory
itself, never searched for above it) names the entry module. An argument with a
path separator, or . or .., is used as given. A bare name is tried as a compiled
module in the current directory, then as a directory in the current directory,
then as a directory in each absolute directory of PATH; none found exits 66 and
names where it looked. A directory built by a newer {app_name} than this one is
refused.

# OPTIONS

-h, -help
: display this help

-v, -version
: display the version and the release hash

-l, -license
: display the license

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
: the compiler refused the source, or a module could not be loaded: an import is
  missing, its files are out of step, or the module has no main

**test** exits 1 when a test failed, 2 when the run timed out and 65 when a
module or its tests do not compile; with several modules, the highest code.
**fmt** exits 0 whether or not a file changed, and 65 when a file cannot be read
as rl (the file is left alone); with several files, the highest code.
**vet** exits 1 when it reported a problem and 65 when a file cannot be read as
rl (unbalanced parentheses); with several files, the highest code.

66
: FILE.rl, or a compiled file for **run**, is missing or unreadable

70
: the compiled program could not be loaded
`
