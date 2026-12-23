# WAT Implemented Lisp

I like lisps but I never got a chance to use them professionally. A concept I first encountered writing Lisp was your program defines a Lisp such that you can solve the problem at hand. `wil`, WAT Implemented Lisp, is my experiment to better understand and explore Lisps. It is built on a portable runtime. The module system in `wil` uses WASM files alongside a symbol file made of s-expressions. A built program is a directory holding its modules' WASM and symbol files and a `wil.imports` naming its entry.

The `wil` command is a toolbox including a compiler, builder and runner among other abilities. `wil` is written in Go and includes a small set of virtual modules for writing software (Os, Io, Path, Strings and Fmt). These are inspired by Go's standard packages, and the module system by Oberon's.

The **wil** command supports Raspberry Pi OS as its native environment, but because Go easily cross-compiles, releases are built for macOS, Windows and Linux on common CPUs like aarch64 and amd64. It has been tested on Raspberry Pi OS and only minimally tested on macOS; Windows is not yet tested.

What got me thinking about Lisps again was WAT. Its syntax style looks a lot like a Lisp. When I was young I remember seeing a Symbolics machine. My cousin showed me how it worked, how the operating system was Lisp all the way down to LAP. LAP stood for the Lisp Assembly Program, an assembly language written as s-expressions. I never had a chance to use a Symbolics machine but that demo stuck with me. When I eventually learned about Oberon Systems that Wirth designed I recognized a lot of commonality. At a hardware level, these were single user systems, systems that assumed a graphics monitor, mouse, and network resources. At a software level these were system programmed and bootstrapped from their own languages. When I was looking at WAT and learning about WASM, I remembered what I had read about and seen demonstrated on those two systems. What if something like that was available on a Raspberry Pi single board computer? Could you do something interesting from an SBC as limited as a Raspberry Pi 4 or 400? When Lisp Machines or Oberon Systems were invented there was a lot of prior art to draw on but few standards set. Computers are commodity items now. We have many standardized protocols and file formats. Much less needs to be invented today to explore the possibilities of a path less traveled.

The aim is for `wil` to provide a runtime and a compiler for a Lisp-like language that emphasizes modularity and structure. It should take advantage of metadata expressed through s-expressions. Rather than focus on compiling to native code like a.out or ELF, why not focus on something portable like WASM? With that I think I can build an interactive environment, written in `wil`, that provides a REPL, TUI or other environment similar to Oberon's. Not all of this is built yet. It's an experiment after all. Status lists are below.

## Status: the bootstrap is complete, I have a compilable Lisp

The seed, written by hand in WebAssembly text, reads and evaluates wil. The
compiler, written in wil, compiles itself to a byte-identical `.wasm`. A garbage
collector is on by default. Errors end the program. `CHANGES.md`
lists what each release brought.

The seed (`seed/units/NNN-name.wat`) is assembled with `wat2wasm` from wabt. It
imports only WASI and does not depend on Go. `contract/CONTRACT.md` is the one
place that fixes value tags, memory layout, function signatures and the
conventions of compiled modules.

## Layout

~~~text
contract/CONTRACT.md   tags, layouts, globals, signatures
seed/units/            the seed, one numbered unit per file
seed/tests/            test cases as data, one file per unit
harness/               Go package: runs a case file against a module with wazero
cmd/rlharness/         command line for the harness
cmd/wil/                compile and run a program
internal/cli/          the command line of wil
internal/host/         compile and run with wazero; embeds the two modules
compiler/              the compiler, written in wil, and its test cases
internal/imports/      reads wil.imports and symbol files
internal/modules/      the data behind a built-in (virtual) module
internal/stdlib/       the built-in modules Os, Io, Path, Strings and Fmt
tools/build-wasm       build the modules wil embeds
tools/build-seed       assemble build/seed.wasm and build/runtime.wasm (no _start)
testdata/              a hand-written stand-in for a compiled module
tools/rlgate N         build units <= N and run every case file up to N
tools/build-compiler    expand the compiler's macros: build/compiler-expanded.wil
tools/fixpoint          the compiler compiles itself; the two modules must match
tools/calibrate.py     throwaway driver: can a small local model write one function?
internal/wat/          Go helper around wat2wasm
internal/syntax/       reads wil source with its comments, for the tools below
internal/testmod/      the Test module and the runner of wil test
internal/vet/          the checks of wil vet
internal/format/       the layout of wil fmt
examples/              a library module, its tests and a program that imports it
~~~

## Try it

Building needs Go, `wat2wasm` (`apt install wabt`) and `wasmtime`. The `wil`
command that results needs nothing else installed. `go install` alone does not
work, since `make` first has to build the two modules the command embeds.
[DEVELOPER_NOTES.md](DEVELOPER_NOTES.md) suggests a development environment.

~~~shell
make               # the seed and bin/wil
bin/wil x.wil < input    # compile and run; the first (read) reads all of input
~~~

Running a single `.wil` file with no module form is a bootstrap feature: it is
how the seed and the compiler were tested before modules existed, and it stays
handy for small experiments. Programs are meant to be modules, compiled and
built as the next section shows.

`(write ...)` and `(write-bytevector ...)` go to standard output,
`(write-error ...)` to standard error. `bin/wil -h` is the manual page, and
`bin/wil help index` lists the topics, one page each (`bin/wil help exit-status`
for the exit codes, `bin/wil help modules` for the built-in modules).

## A program in modules

wil is used much as Go is: write modules, compile them ahead of time, import
one from another, and build a program. There is no REPL yet. The files below
are in `examples/`, and a Go test (`internal/cli/examples_test.go`) runs every
step of this walkthrough.

~~~text
examples/
  lib/Greet.wil         a library module
  lib/Greet_test.wil    its tests
  hello/Hello.wil       a program module: it has a main
  hello/wil.imports     says where Greet's compiled files are
~~~

`Greet` imports the built-in `Strings` module and exports two procedures:

~~~lisp
(module Greet
  (import Strings)
  (export greeting shout)
  ; greeting is "Hello, NAME!".
  (define (greeting name) (string-append "Hello, " name "!"))
  ; shout is the greeting in capitals.
  (define (shout name) (Strings.to-upper (greeting name))))
~~~

`Hello` imports `Greet` and the built-in `Os`. Its `main` greets each name on
the command line, or the world:

~~~lisp
(module Hello
  (import Greet Os)
  ; greet-all writes a greeting for each name, one to a line.
  (define (greet-all names)
    (if (null? names)
        #t
        (begin (write-string (Greet.greeting (car names)))
          (write-string "\n")
          (greet-all (cdr names)))))
  (define (main)
    (let ((names (Os.args)))
      (greet-all (if (null? names) (list "world") names)))))
~~~

`hello/wil.imports` maps `Greet` to the **directory** that holds `Greet.wasm`
and `Greet.symb`, relative to the `wil.imports` file. The built-in modules need
no entry.

~~~lisp
(imports (Greet "../lib"))
~~~

Test and compile the library, then compile and run the program. `wil run` loads
the compiled modules; it compiles nothing.

~~~shell
cd examples
wil test ./...                # ok  Greet
wil compile lib/Greet.wil      # writes lib/Greet.wasm and lib/Greet.symb
wil compile hello/Hello.wil    # imports must be compiled first
wil run hello/Hello Ada       # Hello, Ada!
~~~

`wil build` makes an application directory holding the program and every module
it imports, with a `wil.imports` that names its entry. It runs from anywhere:

~~~shell
wil build -o hello-app hello/Hello.wil
wil run hello-app             # Hello, world!
~~~

A built program is a directory run with `wil run`, not a single executable.
The [tutorial](tutorial.md) goes further with the other two directories in
`examples/`: a Markdown table of contents in two modules.
`wil help imports` says how `wil.imports` is found and how `run` finds a name.

## S-expressions knit modules and programs together

Everything that ties modules into a program is written as s-expressions, the
same notation as the source, so a person or a wil program can read and write
it. There are three kinds of file.

A **symbol file**, `Name.symb`, is written by `wil compile` beside `Name.wasm`.
It names the module, gives its key (a hash of its name and its exports), and lists what
it imports, with the key it was compiled against, and what it exports, with
each procedure's number of arguments:

~~~lisp
(symbols Greet (key 2023608570) (imports (Strings 1486323199)) (exports (greeting 1) (shout 1)))
(symbols Hello (key 2039411102) (imports (Greet 2023608570) (Os 1906670426)) (exports))
~~~

`Hello.symb` records the key of the `Greet` it was compiled against. When a
module is loaded, each import's key must match. A change inside `Greet`'s
procedures keeps its key, so `Hello` runs with the new `Greet` as it is. A
change to what `Greet` exports changes the key, and `Hello` is refused until it
is compiled again (`Hello was compiled against another Greet ...: compile
Hello again`, exit 65), rather than run out of step.
Records and interfaces add `(types ...)` and `(interfaces ...)` clauses.

An **import map**, `wil.imports`, says where each imported module's files are.
In the source tree it points at directories:

~~~lisp
(imports (Greet "../lib"))
~~~

An **application directory**, written by `wil build`, holds a program's modules
side by side, the `.wasm` and `.symb` of each, and a `wil.imports` whose
`(app ...)` form names the entry module and records how it was built:

~~~lisp
(imports
  (Greet "."))

(app
  (entry Hello)
  (wil-version "0.0.1")
  (date-built "2026-12-22T00:54:41Z"))
~~~

`wil run` reads that file and nothing else to start the program: no launcher
script, no search for libraries.

The application directory is the start of something larger. A program today is
its modules and their metadata. When Lisp machines and Oberon were designed
there was no Web, and multimedia was new and exotic. Today a program draws on
standard resources: image, audio and video formats, documents, data, things
found on the Web. A directory described by s-expressions can hold those beside
the modules, and the `(app ...)` form can grow to name them, as the compiler and
the language mature. None of that is built yet: `wil build` copies only modules.

## Working on a module: test, vet and fmt

Beside compiling and running, `wil` has three verbs for working on source, after
`go test`, `go vet` and `gofmt`. Each takes files, directories or
`DIR/...` (the directory and those below it); with none, the current directory.

~~~shell
bin/wil test ./...      # run the tests of every module that has them
bin/wil vet ./...       # report mistakes that are very likely wrong
bin/wil fmt ./...       # lay out the source in the one wil way
~~~

**test** runs the tests in `Name_test.wil`, beside `Name.wil`. The test file is
one module form with the module's name, importing `Test`, with no export
clause; each `(define (test-NAME t) ...)` is a test. It is compiled together
with its module, so a test can reach private definitions, and it is never part
of `compile`, `build` or `run`.

The tests of `Greet`, `examples/lib/Greet_test.wil`:

~~~lisp
(module Greet
  (import Test)
  (define (test-greeting t)
    (if (Strings.equal (greeting "wil") "Hello, wil!")
        #t
        (Test.error t "greeting is wrong")))
  (define (test-shout t)
    (if (Strings.equal (shout "wil") "HELLO, WIL!")
        #t
        (Test.error t "shout is wrong"))))
~~~

The test file can use what its module imports (`Strings` here) without
importing it again.

`t` takes `Test.error`, `Test.fatal`, `Test.log`, `Test.fail`, `Test.fail-now`,
`Test.failed?` and `Test.skip`. The output reads like `go test`; `-v` lists
every test, `-run` picks tests by a Go regular expression and `-timeout`
(default 10m) bounds the run.

**vet** reports an import nothing uses, a module imported twice, a `main` that
takes arguments or is exported, a `test-` procedure that does not take one
argument or sits outside a `_test.wil` file, and a definition with a
primitive's name. It says nothing about layout. Problems go to standard error
as `FILE:LINE: message`, and the exit code is 1.

**fmt** has no style options: two columns of indent, 80 wide. A form that fits
on a line goes on it, but a `define`, `lambda`, `let` or `begin` with a longer
body, a `cond` with more than one clause and a `module` always break. Comments
and blank lines between top-level forms are kept. Changed files are rewritten
in place and named; `-list` only names them and `-d` shows the difference.
The output depends only on the forms, not on how they were broken before, so
formatting twice changes nothing.

`bin/wil help test`, `bin/wil help vet` and `bin/wil help fmt` (or `bin/wil VERB -h`)
give the full rules and the exit codes.

## Building and testing wil

~~~shell
make test          # Go tests, the gate over every unit, and wasmtime if installed
make gate N=30     # the gate for one unit (and the ones below it)
make fixpoint      # the compiler compiles itself (needs wasmtime)
~~~

After `make fixpoint`, compile and run a program. The compiler takes its mode
as the first datum on standard input (`build` for a program, `compile` for a
module; see `DEVELOPER_NOTES.md`):

~~~shell
(echo build; cat x.wil) | wasmtime run --preload wil=build/runtime.wasm build/compiler.wasm > x.wasm
wasmtime run --preload wil=build/runtime.wasm x.wasm < input    # the first (read) reads all of it
~~~

A case file looks like this (the grammar is in `harness/harness.go`):

~~~text
== cons car cdr
call cons fix(1) nil => $p
call car $p => fix(1)
text read_print "(1 (2 3))" => "(1 (2 3))"
~~~

## Documents

The [user manual](user_manual.md) gathers the manual pages for every verb
and concept. [INSTALL.md](INSTALL.md) says how to install wil.

## License

BSD-3-Clause, copyright R. S. Doiel. See [LICENSE](LICENSE).
