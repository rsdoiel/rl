---
title: "wil developer notes"
date: 2026-12-17
license: BSD-3-Clause
---

# Developer notes

## Suggested development environment

| tool | why | tried with |
|---|---|---|
| Go | the `wil` command, the host and the tests; `go.mod` gives the minimum | 1.27.5 |
| wabt (`wat2wasm`) | assembles the seed and the hand-written test modules | 1.0.36, 1.0.41 |
| wasmtime | builds `compiler.wasm`, runs `make fixpoint` and the second-host check | 48.0.11 |
| GNU Make | the build and test targets | 4.4.1 |
| Python 3 | the tests of the scripts in `tools/`, run by `make test` | 3.13 |

These are needed to build and test `wil`. The built `wil` command needs none of
them.

### Installing wabt

    sudo apt install wabt      # Debian, Ubuntu, Raspberry Pi OS
    sudo port install wabt     # macOS with MacPorts

### Installing wasmtime

The project's installer puts it in `~/.wasmtime/bin`:

    curl https://wasmtime.dev/install.sh -sSf | bash

The scripts in `tools/` look on `PATH` first and then in that directory.

### Checking the environment

    go version
    wat2wasm --version
    wasmtime --version
    make && make test && make fixpoint

## Running the compiler directly

The compiler reads standard input. The first datum says what the source is and the
source follows:

| first datum | the source is | the output is |
|---|---|---|
| `build` | a program | the Wasm module |
| `compile` | a module | its symbol form, then the Wasm module |

Anything else, or empty input, fails with `bad-mode`. The `wil` command sends
`build` itself; the scripts in `tools/` write the datum before the source.
Programs by hand:

    (echo build; cat x.wil) | wasmtime run --preload wil=build/runtime.wasm build/compiler.wasm > x.wasm

A module's symbol form comes first and the module starts at the first
`00 61 73 6D`, so the output must be split before it is a `.wasm` file. A
module may define a private `main`; the compiler then exports `_main`.
`wil compile Name.wil` does that split and writes `Name.wasm` and `Name.symb`
(the file must be named for its module, same case); `wil build [-o DIR] Name.wil`
writes an application directory: the module, the closure of its
imports copied in flat, and a `wil.imports` with an `(app (entry Name) ...)` form
(`imports.ReadApp`). The module must have a `main` (`host.HasMain`). `wil run`
takes a directory or a name (`resolve.go`): a path as given; a bare name as a
module in the working directory, a directory there, then a directory in each
absolute `PATH` entry; the `wil-version` check is in `openApplication`. `wil compile` reads the module's `(import ...)`
clause, finds `wil.imports` by walking up from the source, and puts each
import's `Name.symb` ahead of the source on the compiler's input, so compile
imports first. The standard modules are built into `wil` (`internal/stdlib`, see
Virtual modules below). The loader (`host.Session`) loads imports first and
compares each module's `_key` with the key in its `.symb` file.

The tests expand the compiler's macros with the seed, which takes a few
minutes on a Raspberry Pi 5, and keep the result in
`build/expanded-<hash>.wil`, the hash of the seed, driver and source. Only the
first run after a change to those is slow; the independent test cases run in
parallel.

## The source tools: test, vet and fmt

The three verbs read source with `internal/syntax`, not with the compiler's
reader, which is written in wil and drops comments. `syntax` keeps comments,
blank lines and every node's line, and builds nothing to run.

- **test** (`internal/cli/test.go`, `internal/testmod`): `testmod.Combine`
  merges `Name.wil` and `Name_test.wil` into one module source. It joins the
  imports, adds `Test` and exports each `test-` procedure. The combined module
  is compiled in memory, so nothing is written beside the sources. The `Test`
  module is a virtual module: the results live in Go, and a `Test.T` record
  holds only an id into the table the runner reads after each test.
- **vet** (`internal/cli/vet.go`, `internal/vet`): checks the tree from
  `syntax` without compiling (decision 10). Add a check in `vet.go` with a case
  in `vet_test.go`. A check must be about something very likely wrong, never
  about layout or taste.
- **fmt** (`internal/cli/fmt.go`, `internal/format`): the layout rules are in
  the package comment of `format.go`. The output
  depends only on the tree. The tests check each rule, the 80/81 column
  boundary, and that every `.wil` in the repository formats to itself and keeps
  its forms and comments. The diff for `-d` is written in Go, so no `diff`
  program is needed.

The compiler sources are kept formatted with `wil fmt ./...`. Layout does not
change what the compiler builds: `make fixpoint` gave the same 107,565 bytes
before and after the reformat.

## What happens when a tool is missing

- Without `wat2wasm` or `wasmtime`, `make` cannot build `bin/wil`.
- `go test ./...` skips most tests that need `wat2wasm`, so a passing or nearly
  passing run can have tested little. `TestCompiledImports` fails instead of
  skipping.
- `tools/check-wasmtime` skips when `wasmtime` is missing.

## Race detector

`go test -race ./...` does not run on a Raspberry Pi 5 with Raspberry Pi OS
(ThreadSanitizer reports "unsupported VMA range"). Run it on another machine.
It checks the Go code only, not the WebAssembly.

## Strings

A string is heap type 4: a header `(length << 8) | 4` and the bytes, always well-formed UTF-8, immutable;
`length` is the byte count. Unit 042 holds `utf8_valid`, `make_string` and the rest; the reader (`read_string`)
decodes `"..."` with the escapes in the contract and ends a symbol at a quote; the printer writes `"..."` so the
reader reads it back; primitives 37 to 43 are `string?`, `string-length`, `string-byte-ref`, `string-append`,
`string->bytevector`, `bytevector->string` and `write-string`. In compiled code a string constant's bytes sit with
the symbol names (the 16 KiB names area) and `_init` calls `make_string` on them; each is also kept on the explicit
stack like a quoted list. The import list gains the eight functions in `c:imports` and in `compiled_wat_test.go`,
and the test's `readSexps` reads strings. After changing the seed or the compiler run `make`, then `go test .`.

## Records, methods and interfaces

A record is heap type 5: header `(n << 8) | 5`, the type descriptor at `address + 8` (a pair of the interned
qualified name and a fixnum layout key), fields from `address + 16`. Unit 046 holds the descriptor, the checked
`record_ref` and `record_set`, and the method table `$methods`, a list of `(generic . ((type . procedure) ...))`.
`(record Name field ...)` is expanded by pass 1 into `Name%type`, `make-Name`, `Name?`, `Name-f` and `set-Name-f!`
over the intrinsics `%type`, `%make-record`, `%record-ref`, `%record-set!` and `%record-is`; pass 2 turns `(%type
(quote Name))` into a call of `make_type` with `Module.Name` and the layout key (a hash of the field names), and the
symbol form gains a `(types ...)` clause that the interface key hashes. `(interface Name (m argc) ...)` defines each
`m` as a procedure of exactly `argc` arguments that calls `((%method-find (quote m) a1) a1 ...)`, and `Name?`.
`(method Type (G p arg ...) body ...)` is an install expression, `%method-define` of the qualified generic, run first
in the module's `init`. Names that start with `%` are reserved, and pass 1 builds names with `bytevector->symbol`
(primitive 44, `c:sym`). The loader (`host.Session`) removes a module's methods on unload with `method_remove_type`.
Names are staged in the output buffer, not the input buffer, when the loader interns them: Reload has a new module
instantiated, not started, whose names fill the input buffer.


## Virtual modules

A built-in module is Go code, not a `.wasm` file. `internal/modules` holds the data (`Module`, `Export`, `Registry`,
the key and the symbol form) and the Go side of a call (`Value`, `Call`, `Func`); `internal/stdlib` is the standard set
(`Path`, `Os`, `Io`, `Strings`, `Fmt`); `Session.Register` (`internal/host/register.go`) binds a module.

- A `Func` is `func(c *Call, args []Value) (Value, error)`. A `Value` is valid only during its call. Arguments stay on
  the wil stack while Go runs and everything Go builds is pushed there too; the host function cuts the stack back when
  the function returns, so a collector will find every word Go holds.
- An export has `Argc` and `Rest`; the symbol form says `(name n rest)`. The callee checks the count (error 7).
- A Go error becomes a wil error: an `*modules.WILError` keeps its code and value, `modules.Errno` is error 21, any
  other error is error 24, whose value is the error's text (`TrapError.Message`). The seed's `raise` export traps; it
  does not report error 25 (`Os.exit`), which is a request, not a failure.
- Registration makes one glue Wasm module (`glueModule`, written by hand in Go, no code and no start function): it
  imports the table and one host function per export and puts them in the slots `slots_reserve` gave. `Register`
  must come before any module is loaded.
- `wil compile` reads a standard module's form from `stdlib.Registry()` (`imports.Symbols`); an embedder with modules
  of its own uses `imports.SymbolsWith`. `wil build` does not copy a standard module.
- To add a standard module: write a `Module` in `internal/stdlib`, add it to `Modules()`, and test it through
  `Session.Register` as `internal/host/register_test.go` does.
- `Os` works on a `stdlib.Env` that `wil run` fills (`Args`, `Dir`); `Os.exit` sets `Env.Code` and raises error 25, and
  `wil run` returns that code. Use `stdlib.All(env)` to register; `stdlib.Modules()` has an empty `Env`.
