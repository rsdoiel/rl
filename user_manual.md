# wil User Manual

WAT Implemented Lisp (wil) is a Lisp-like language compiled ahead of time to
WebAssembly. The `wil` command is its toolbox: it compiles modules, builds and
runs programs, and tests, vets and formats wil source. It carries the seed and
the compiler itself, so it needs nothing else installed.

---

## Quick Start

1. **[Installation](INSTALL.md)**: the installer scripts, or building from the source
2. **[A program in modules](README.md#a-program-in-modules)**: write a module, compile it, and use it from a program
3. **[Tutorial](tutorial.md)**: a table of contents for Markdown, a useful program in two modules
4. **[Command reference](wil.1.md)**: the `wil(1)` manual page, every verb and the exit status

At the terminal, `wil help index` lists the topics below and `wil help TOPIC`
(or `wil VERB -h`) shows one of them; each is the same text as its page here.

---

## Command Reference

`wil` follows the `TOOL VERB PARAMETERS` model. Each verb has its own manual
page in section 1.

| Verb | Manual page | Purpose |
|---|---|---|
| `compile` | [wil-compile(1)](wil-compile.1.md) | compile a module to `Name.wasm` and `Name.symb` |
| `build` | [wil-build(1)](wil-build.1.md) | write an application directory for a module that has a `main` |
| `run` | [wil-run(1)](wil-run.1.md) | run an application directory or a compiled module |
| `test` | [wil-test(1)](wil-test.1.md) | run the tests in `Name_test.wil` files |
| `vet` | [wil-vet(1)](wil-vet.1.md) | report mistakes in `.wil` files that are very likely wrong |
| `fmt` | [wil-fmt(1)](wil-fmt.1.md) | lay out `.wil` files in the one wil way |

## Concepts

The concepts behind the verbs are manual pages in section 7.

| Topic | Manual page | What it covers |
|---|---|---|
| `imports` | [wil-imports(7)](wil-imports.7.md) | `wil.imports`, application directories and how a module is found |
| `modules` | [wil-modules(7)](wil-modules.7.md) | the procedures of the built-in modules Os, Io, Path, Strings, Fmt and Test |
| `exit-status` | [wil-exit-status(7)](wil-exit-status.7.md) | the exit codes of `wil` and each verb |

---

## More documentation

- [README](README.md): what wil is, its status, and a tested walkthrough of modules and programs
- [Changes](CHANGES.md): what each release added
- [Developer notes](DEVELOPER_NOTES.md): a development environment for working on wil itself
- [WAT Implemented Lisp Machine concept](Roberts-Lisp-Machine-Concept.md): the long-range direction
- [About](about.md): authors, citation and license
