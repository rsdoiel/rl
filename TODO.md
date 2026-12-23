# Next Steps

## Bugs

## Action Items

No order is agreed.

- [x] Divide up the full system: decide the pieces beyond the compiler, which orders the items below (done)
- [ ] A program chooses its exit code: [x] a module's `main` calls `(Os.exit CODE)` and `wil run` exits with that code; [ ] a bare program (`wil FILE.wil`) cannot, since it has no `import` clause (`(Os.exit 4)` there is wil error 5, unbound, exit 1); a trap exits 1. [ ] Later: a verb and sub-verb DSL like the `go` command's, for a program's own command line
- [ ] `(read)` takes input as it arrives, so that it returns when one item is complete; today the first `(read)` reads all of standard input. To be decided with the TUI's commands
- [ ] Line numbers on every compile error: the reader records positions and the compiler carries them. Today `wil` gives a line only for unmatched parentheses. Type errors will need this
- [ ] Recover from an error: today any wil error ends the program (it traps, exit 1). A program needs a way to catch an error and go on; the form (for example `guard` or `with-exception-handler`) needs a DR
- [ ] The everyday basics: there is no `newline` (programs write `(write-string "\n")`), and printing a value longer than the 15,872-byte output buffer (`OUTBUF`, `contract/CONTRACT.md`) traps. Survey what a small program needs and fill the gaps
- [ ] Optional static types on variables (roadmap, after line numbers on compile errors; not in v0.0.1): declared in list form in the binding forms, e.g. `(let ((x int 1)) ...)`, checked at compile time, undeclared code running on the runtime tags as now; later exported procedures' types in `.symb`. Each step a DR. Direction: `agents/projects/wil/notes/language-direction-20261221.md` in the Laboratory workspace
- [ ] An interactive session: there is no REPL; the Oberon-like TUI comes after the loader and is not started
- [x] A garbage collector: mark and sweep with free lists, run at safe points only (`$gc_poll` before each evaluator step and at compiled-function entry, `gc_hold` raised around Go functions), module roots, the host rooting every type descriptor; on by default (2026-12-20). Module unload releases roots and slots
- [ ] Oberon-07-like modules: the compiler compiles them; the loader is built (`host.Session`), `wil run` uses it
- [x] `wil compile` and `wil build` verbs: `compile` writes `Name.wasm` and `Name.symb`, splitting the compiler's output at the first Wasm magic number (41f7183)
- [x] `wil.imports`, found by walking up from the source: reader, shadowing check, and `.symb` lookup for the compiler (c586001); the host loading each import's `.wasm` and comparing `_key` waits for the loader
- [x] An unused import is a compile error, as in Go ("imported and not used"), so the import list stays clean. Today pass 2 accepts every declared import (`used` in `c:analyze-parts` is the declared list, not the used one) and records it in the symbol form. The error should name the module and the import. Needs a DR: what counts as a use (a name inside a quoted form or `eval`), and the exit code (65)
- [ ] Build application directories: [x] the `(app ...)` reader with `entry` (`imports.ReadApp`); [x] `wil build [-o DIR] Name.wil` with the closure copy (bare `build FILE.wil` removed); [x] `wil run` takes a directory, the `PATH` search, the version check; [x] program arguments (`Os.args`); [ ] git hash and `codemeta.json` fields in `(app ...)`
- [x] Strings: contract; units 042 (strings), 050 (`read_string`, `"` delimiter), 060 (print), 093 (`write_string`), 095 (primitives 37 to 43); the compiler reads literals and makes constants with `make_string` at `_init` (aeb6711 to fa81861). Not done: `README.md` user text; string constants share the 16 KiB names area and its error is still named `too-many-symbol-names`
- [ ] Built-in modules (the registry, the glue and `Path` are built (2026-12-19: `internal/modules`, `internal/stdlib`, `Session.Register`, seed export `raise`, error 24); `Os` built too (args, getenv, getwd, app-dir, exit; `wil run Name ARG ...`; error 24 carries its text, error 25 is exit); virtual records, interfaces and Go methods built, `Call.CallGeneric` and `Strings` built; `Io` and `Fmt` built too; next the public embedding API DR): virtual modules registered with a session through a public Go API (own DR); the standard set `Os`, `Io`, `Path`, `Strings`, `Fmt`; variadic exports `-1`; `Os.args` is how `wil run MyApp one two` reaches a program
- [ ] Records, methods and interfaces: [x] contract and unit 046 (385c97c); [x] `method` syntax settled (f99b601); [x] pass 1 `record` and primitive 44 `bytevector->symbol` (3b679ef); [x] passes 2 and 3 for the record intrinsics (aea9736); [x] `interface` and `method` through passes 1 to 3 (a9fa051, 6f57438); [x] the loader: `types` and `interfaces` read, methods removed on unload (3d0b635). Not done: the collector's tracing of records, the first interfaces `Io.Reader`, `Io.Writer`, `Fmt.Stringer` and the virtual records, a stale-instance (error 23) message that names the module, a test that hand-written intrinsics (`%...`) are refused outside generated code
- [x] Run a module's `main` through `_main` from the command line (`wil run`)
- [x] A Go test that loads two modules, calls across them, unloads and reloads (`TestUnloadAndReload`)
- [x] The loader (`host.Session` and `wil run`): refuse two different modules of one name, load imports first from the symbol files, compare `_key` with the keys in the `.symb` files, unbind a module's exports on unload
- [x] The tests rebuild the expanded compiler each run (about 100 s); they keep the expansion in `build/expanded-<hash>.wil` now, the hash of the seed, driver and source (not `compiler-expanded.wil`, whose text differs)
- [x] Run the independent cases of the tests in parallel; timed 2026-12-18 with a warm expansion cache on the Pi (4 cores): `TestCompiledPrograms` (51 cases) 45.2 s with `-parallel 1`, 14.2 s with 4, so the parallel cases work; root package `go test -count=1 .` 48 s. The earlier "gained little" was the serial 100 s expansion
- [x] Ship the compiler so the user installs no other programs: `wil` embeds the compiler and runs it with wazero (building wil still needs `wat2wasm` and `wasmtime`)
- [ ] Have a small local model write wil, gated on the compiled result (replaces the "forgiving intermediate form" idea). No calls to commercially hosted models
- [x] Explore using the AI HAT+ 2 and hailo-ollama to generate WAT from a prompt (1 pass in 120, see agents/projects/wil/notes/hailo-sampling-20261215.md)
- [x] Look at using an Ollama Modfile to modify an existing model to be better producer of WAT (modfiles/; 1 pass in 48 attempts, see agents/projects/wil/notes/modfile-experiment-20261025.md)

## Calibration, next round (in order)

- [x] calibrate.py: splice the given header onto the model's body (6 of 37 replies dropped `(result i32)`)
- [x] calibrate-queue: match model names with or without `:latest`
- [x] Rerun the four tasks on qwen2.5-coder:3b, qwen-coder-3b-wat, granite4:latest, granite4-wat with the splice and compare with the round before
- [x] Sampling: 5 to 10 attempts on is_digit and is_delim, each in a fresh conversation and a different seed (seed = attempt number makes reruns identical; fed-back retries also overflow hailo's ~3,000-character prompt limit) Done 2026-12-15: 1 pass in 120 on the HAT (agents/projects/wil/notes/hailo-sampling-20261215.md).
- [x] (hailo/compact mode done in calibrate.py --prompt compact) Shorter prompt: header plus only the contract lines the function needs
- [x] Hailo: find out why llama3.2:3b runs to the 700-token cap in 8 of 9 attempts on the HAT and in 0 of 12 on Ollama. The HAT replies are repetition loops; `stop` and `repeat_penalty` are ignored there. 3B is gone in 5.4.0, and on llama3.2:1b the HAT (3 of 12) and Ollama (4 of 12) hit the cap about equally (2026-12-15; see the hailo-ollama API note).

Dropped 2026-12-16: a hosted model as a ceiling; a gate style check for folded WAT.

## Modernization (2026-11-16)

To match the workspace standard (knowledge and opml are the models; Go 1.27.3 across repositories). Do one repository at a time; run the tests and `make -n release` after each step.

- [x] Go 1.27.3: change `go 1.26.4` in go.mod, the `Go >=` lines in codemeta.json, README.md and INSTALL.md; run `go mod tidy`, `go vet ./...` and the tests.
- [x] Makefile: add `generate` (2026-12-21, for v0.0.1: version.go, CITATION.cff, about.md; no installers yet).
- [x] Makefile: add `check-release`, `check-committed`, `check-dist` and `release` (2026-12-21, ported from knowledge; `release` does not run `generate`).
- [x] Makefile: add `check-go-version` (2026-12-21, run by `check-release`).
- [x] Add publish.bash and publish.ps1. Not applicable yet: wil is a concept-status experiment with a hand-maintained Makefile (seed, test, gate) and no release; add this scaffolding when a release is wanted.
- [x] Add release.bash and release.ps1 (2026-12-21, ported from knowledge).
- [x] Add the macOS and Windows install notes. Not applicable yet: wil is a concept-status experiment with a hand-maintained Makefile (seed, test, gate) and no release; add this scaffolding when a release is wanted.
- [x] Host calls that load importers again after a reload: `Session.Reload`, `Session.ReloadStale`; a front end that calls them does not exist yet, and `wil run` loads once and never reloads

## GitHub

- [ ] issue #2 Literate programming for wil
      Write wil as Markdown, with the code in annotated code fences, so one `.md` file is both the documentation
      and the source. The wil tools would read the fences (the annotation saying which are wil code, and which
      module or file each belongs to) to compile, test, vet and format, as they do `.wil` files today. An idea,
      not designed: how fences are annotated, whether a module may span several fences or files, and how `wil fmt`
      rewrites code inside a Markdown file all need deciding
- [ ] issue #1 Resource support
      Programs commonly rely on resources, example help documents, images and other media assets.
      When we build a wil program, those resources should be copied into the built directory where the app lives.
      The resources should be identified by the app metadata such that they can be made available to the program
      regardless of where the built directory lives. 
