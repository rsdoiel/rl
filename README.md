# Robert's Lisp

I like lisps but I never got a chance to use them professionally. `rl` is a Robert's Lisp. An experiment to better understand and explore Lisps with a portable runtime that can target common CPU like ARM, Intel and the browsers.

`rl` provides a runtime, a repl and a compiler that can compile Robert's Lisp to WASM. 

## Status: feasibility spike

Nothing here is a usable Lisp yet. The spike asks whether a Lisp can be built up from
a small hand-written WebAssembly seed, with Go only as a test host. The seed today
reads an s-expression (integers, symbols, lists, comments) and prints it back:

    (define (f x) (+ x 1))  ->  (define (f x) (+ x 1))

The seed is WebAssembly text (`seed/units/NNN-name.wat`), assembled with `wat2wasm`
from wabt. It imports only WASI's `fd_read` and `fd_write` and does not depend on Go: the same `build/seed.wasm`
passes its checks under wazero and under wabt's own interpreter. `contract/CONTRACT.md`
is the one place that fixes value tags, memory layout and every function signature.

## Layout

    contract/CONTRACT.md   tags, layouts, globals, signatures
    seed/units/            the seed, one numbered unit per file
    seed/tests/            test cases as data, one file per unit
    harness/               Go package: runs a case file against a module with wazero
    cmd/rlharness/         command line for the harness
    tools/build-seed       assemble build/seed.wasm and build/runtime.wasm (no _start)
    testdata/              a hand-written stand-in for a compiled module
    tools/rlgate N         build units <= N and run every case file up to N
    tools/calibrate.py     throwaway driver: can a small local model write one function?
    internal/wat/          Go helper around wat2wasm

## Try it

Needs Go, and `wat2wasm` (`apt install wabt`).

    make test          # Go tests, the gate over every unit, and wasmtime if installed
    make gate N=30     # the gate for one unit (and the ones below it)

A case file looks like this (the grammar is in `harness/harness.go`):

    == cons car cdr
    call cons fix(1) nil => $p
    call car $p => fix(1)
    text read_print "(1 (2 3))" => "(1 (2 3))"

## Documents

The design brief, plans, decision records and the spike report live in the
Laboratory workspace under `agents/projects/rl/`, not in this repository.

## License

AGPL-3.0. See `LICENSE`.
