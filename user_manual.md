# rl User Manual

Robert's Lisp (rl) is a Lisp-like language compiled ahead of time to
WebAssembly. The `rl` command is its toolbox: it compiles modules, builds and
runs programs, and tests, vets and formats rl source. It carries the seed and
the compiler itself, so it needs nothing else installed.

---

## Quick Start

1. **[Installation](INSTALL.md)**: the installer scripts, or building from the source
2. **[A program in modules](README.md#a-program-in-modules)**: write a module, compile it, and use it from a program
3. **[Tutorial](tutorial.md)**: a table of contents for Markdown, a useful program in two modules
4. **[Command reference](rl.1.md)**: the `rl(1)` manual page, every verb and the exit status

At the terminal, `rl help index` lists the topics below and `rl help TOPIC`
(or `rl VERB -h`) shows one of them; each is the same text as its page here.

---

## Command Reference

`rl` follows the `TOOL VERB PARAMETERS` model. Each verb has its own manual
page in section 1.

| Verb | Manual page | Purpose |
|---|---|---|
| `compile` | [rl-compile(1)](rl-compile.1.md) | compile a module to `Name.wasm` and `Name.symb` |
| `build` | [rl-build(1)](rl-build.1.md) | write an application directory for a module that has a `main` |
| `run` | [rl-run(1)](rl-run.1.md) | run an application directory or a compiled module |
| `test` | [rl-test(1)](rl-test.1.md) | run the tests in `Name_test.rl` files |
| `vet` | [rl-vet(1)](rl-vet.1.md) | report mistakes in `.rl` files that are very likely wrong |
| `fmt` | [rl-fmt(1)](rl-fmt.1.md) | lay out `.rl` files in the one rl way |

## Concepts

The concepts behind the verbs are manual pages in section 7.

| Topic | Manual page | What it covers |
|---|---|---|
| `imports` | [rl-imports(7)](rl-imports.7.md) | `rl.imports`, application directories and how a module is found |
| `modules` | [rl-modules(7)](rl-modules.7.md) | the procedures of the built-in modules Os, Io, Path, Strings, Fmt and Test |
| `exit-status` | [rl-exit-status(7)](rl-exit-status.7.md) | the exit codes of `rl` and each verb |

---

## More documentation

- [README](README.md): what rl is, its status, and a tested walkthrough of modules and programs
- [Changes](CHANGES.md): what each release added
- [Developer notes](DEVELOPER_NOTES.md): a development environment for working on rl itself
- [Robert's Lisp Machine concept](Roberts-Lisp-Machine-Concept.md): the long-range direction
- [About](about.md): authors, citation and license
