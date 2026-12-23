# Changes

## v0.0.2 — unreleased

### Changed

- **Renamed from rl to wil**, WAT Implemented Lisp. The name `rl` belongs to
  another language. The repository is now github.com/rsdoiel/wil; GitHub
  redirects the old address. Entries below this one, for v0.0.1 and earlier,
  keep the old name. What changes for you:
  - The command is `wil`, and its manual pages are `wil(1)`, `wil-build(1)`
    and so on, with `wil help TOPIC` for each.
  - Source files end in `.wil`, test files are `Name_test.wil`, and an
    application directory names its entry module in `wil.imports`.
  - The Go module is `github.com/rsdoiel/wil` and the package is `wil`. The
    error type `RLError` is `WILError`.
  - A run-time error is reported on standard error as `wil error CODE: VALUE`,
    where it said `rl error`.
  - The environment variables `RL_SELF` and `RL_MEASURE` are `WIL_SELF` and
    `WIL_MEASURE`.

### Added

- `wil version` and `wil license`, verbs that work as `-v` and `-l` do, beside
  `wil help` and `-h`.

## v0.0.1 — 2026-12-21

The first release. rl is a concept-stage experiment: the bootstrap is complete,
but it is not yet a usable Lisp.

### Added

- **The seed**, written by hand in WebAssembly text (`seed/units/`), reads and
  evaluates rl. It imports only WASI. `contract/CONTRACT.md` fixes the value
  tags, memory layout, function signatures and the conventions of compiled
  modules.
- **The compiler**, written in rl (`compiler/`), compiles itself to a
  byte-identical module (`make fixpoint`, `make self`).
- **The `rl` command** embeds the seed and the compiler and runs them with
  wazero, so nothing else needs to be installed to use it.
  - `rl FILE.rl` compiles and runs a program.
  - `rl compile Name.rl` writes a module's `Name.wasm` and `Name.symb`.
    `rl.imports`, found by walking up from the source, says where imported
    modules are.
  - `rl build [-o DIR] Name.rl` writes an application directory, and
    `rl run Name [ARG ...]` runs one, or a compiled module, without compiling.
  - `rl help index` lists the help topics, and `rl help TOPIC` (or
    `rl VERB -h`) shows one: a section 1 page for each verb and section 7
    pages for imports and exit status. The pages are also shipped as Markdown
    and as man pages.
  - `rl test`, `rl vet` and `rl fmt` work on source, after `go test`, `go vet`
    and `gofmt`. Tests live in `Name_test.rl` and use the `Test`
    module.
- **The language** has modules with imports and exports, a loader that checks
  each module's key, strings (UTF-8), records, methods and interfaces, and a
  standard set of built-in modules: `Os`, `Io`, `Path`, `Strings` and `Fmt`.
  `rl help modules` (rl-modules(7)) lists every procedure of those modules
  and of `Test`; a test keeps the page in step with the code.
- **Built-in forms and list procedures**: every program and module has `cond`,
  `and`, `or` and `let*`, and `map`, `for-each`, `filter`, `reverse`,
  `member`, `assoc`, `equal?`, `<=` and `>=`, with Scheme's behaviour (`cond`
  without `=>`). The compiler supplies them, so a module carries only the
  procedures it uses; their names cannot be redefined.
- **Files**: `(Os.open path)` and `(Os.create path)` give an `Io.File` that
  `Io.read-text`, `Io.write-line`, `Fmt.fprint` and the rest work on, and
  `(Io.close f)` closes it. A file that cannot be opened gives an `Os.Error`
  instead of ending the program: `(Os.error? v)` tests for one, and printing
  it shows Go's message. Files left open are closed when the run ends.
- **Installers**: `installer.sh` (macOS, Linux) and `installer.ps1` (Windows)
  fetch a release, check its checksum and install `rl`; see `INSTALL.md`.
- **A documentation website** at https://rsdoiel.github.io/rl/: the README, a
  user manual, the manual pages for every verb and concept, and the install
  notes, published as HTML and as Markdown with a `/.well-known/toc.opml`, so
  BonBon browsers and cmarkbrowser can read it. The manual pages start with
  YAML front matter.
- **A worked example** in `examples/` (a library module, its tests and a
  program that imports it), walked through in the README and run by the tests.
- **A tutorial** (`tutorial.md`): a Markdown table of contents in two modules,
  `Toc` and `MdToc` in `examples/`; the tests run every command it shows.
- **A garbage collector** (mark and sweep, at safe points), on by default.
  Modules can be unloaded and reloaded.
- **An embedding API**: a Go program can load rl modules, call them, and add
  modules of its own written in Go.

### Known limits

- Errors end the program.
- An error message gives the error's number and value, not its kind:
  `rl error 1: 5` means "not a pair", and the numbers are listed only in
  `contract/CONTRACT.md`.
- Under `rl run`, an error is followed by a second line,
  `rl: Name: wasm error: unreachable`, from the WebAssembly engine.
- The first `(read)` reads all of standard input.
- Compile errors give a line number only for unmatched parentheses.
- Building `rl` from source needs `wat2wasm` (wabt) and `wasmtime` as well as
  Go; see `DEVELOPER_NOTES.md`.
