# Robert's Lisp

I like lisps but I never got a chance to use them professionally. One concept from my exposure to list is that Lisp let's build a programming language to solve the problem at hand. `rl` is Robert's Lisp. It is an experiment to better understand and explore Lisps. Is is built on a portable runtime.  **rl** programs can can run on common CPU like common CPU like ARM, Intel. It runs on common operating systems like Raspberry Pi OS (Linux) and macOS. It can run in a web browser.

What got me thinking about Lisps again was WAT. It's syntax style looks like a Lisp. I remember seeing a Symbolic machine when my causin work for them and he showed me the Genera operating systems and how it was Lisp all the way down. The question that kept coming back to me was could you build a Lisp from WAT? If so could I build a Lisp with the features I wanted?

The aim is for `rl` to provide a runtime, an interpreter with incremental and full compilation to WASM. Eventually I hope to include an interactive development environment based on ideas I liked from Oberon. Not all of this is built yet. It's an experiment after all. Status lists are below.

## Status: the bootstrap is complete, not yet a usable Lisp

The seed, written by hand in WebAssembly text, reads and evaluates rl. The
compiler, written in rl, compiles itself to a byte-identical `.wasm`. There is
no garbage collector, no release, and errors end the program.

The seed (`seed/units/NNN-name.wat`) is assembled with `wat2wasm` from wabt. It
imports only WASI and does not depend on Go. `contract/CONTRACT.md` is the one
place that fixes value tags, memory layout, function signatures and the
conventions of compiled modules.

## Layout

    contract/CONTRACT.md   tags, layouts, globals, signatures
    seed/units/            the seed, one numbered unit per file
    seed/tests/            test cases as data, one file per unit
    harness/               Go package: runs a case file against a module with wazero
    cmd/rlharness/         command line for the harness
    cmd/rl/                compile and run a program
    internal/cli/          the command line of rl
    internal/host/         compile and run with wazero; embeds the two modules
    tools/build-wasm       build the modules rl embeds
    tools/build-seed       assemble build/seed.wasm and build/runtime.wasm (no _start)
    testdata/              a hand-written stand-in for a compiled module
    tools/rlgate N         build units <= N and run every case file up to N
    tools/build-compiler    expand the compiler's macros: build/compiler-expanded.rl
    tools/fixpoint          the compiler compiles itself; the two modules must match
    tools/calibrate.py     throwaway driver: can a small local model write one function?
    internal/wat/          Go helper around wat2wasm

## Try it

Building needs Go, `wat2wasm` (`apt install wabt`) and `wasmtime`. The `rl`
command that results needs nothing else installed. `go install` alone does not
work, since `make` first has to build the two modules the command embeds.
[DEVELOPER_NOTES.md](DEVELOPER_NOTES.md) suggests a development environment.

    make               # the seed and bin/rl
    bin/rl x.rl < input    # compile and run; the first (read) reads all of input

`(write ...)` and `(write-bytevector ...)` go to standard output,
`(write-error ...)` to standard error. `bin/rl -h` lists the exit codes.

    make test          # Go tests, the gate over every unit, and wasmtime if installed
    make gate N=30     # the gate for one unit (and the ones below it)
    make fixpoint      # the compiler compiles itself (needs wasmtime)

After `make fixpoint`, compile and run a program. The compiler takes its mode
as the first datum on standard input (`build` for a program, `compile` for a
module; see `DEVELOPER_NOTES.md`):

    (echo build; cat x.rl) | wasmtime run --preload rl=build/runtime.wasm build/compiler.wasm > x.wasm
    wasmtime run --preload rl=build/runtime.wasm x.wasm < input    # the first (read) reads all of it

A case file looks like this (the grammar is in `harness/harness.go`):

    == cons car cdr
    call cons fix(1) nil => $p
    call car $p => fix(1)
    text read_print "(1 (2 3))" => "(1 (2 3))"

## Documents

The design brief, decision records and the spike report live in the
Laboratory workspace under `agents/projects/rl/`, not in this repository.

## License

AGPL-3.0. See `LICENSE`.
