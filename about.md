---
title: wil
abstract: |-
  WAT Implemented Lisp (wil) is an experiment in a Lisp that is bootstrapped from a small hand-written WebAssembly seed with a compiler, written in wil, that compiles itself. A Go program using wazero hosts the WebAssembly and tests it; the language itself does not depend on Go. The seed is written in small, test-gated pieces that small local language models can learn from.
authors:
  - family_name: Doiel
    given_name: R. S.
    id: https://orcid.org/0000-0003-0900-6903



repository_code: https://github.com/rsdoiel/wil
version: 0.0.1
license_url: https://opensource.org/licenses/BSD-3-Clause

programming_language:
  - Go >= 1.27.5
  - WebAssembly text format (WAT)

keywords:
  - lisp
  - webassembly
  - wazero
  - bootstrapping
  - self-hosting

date_released: 2026-12-21
---

About this software
===================

## wil 0.0.1

First release. The seed, written by hand in WebAssembly text, and the compiler, written in wil, which compiles itself to a byte-identical module. The wil command (Go and wazero; nothing else to install) compiles and runs programs, compiles modules, builds and runs application directories, and works on source with test, vet and fmt; wil help index lists a manual page for each verb and topic. The language has modules with a loader, strings, records, methods and interfaces, a standard set of built-in modules (Os, Io, Path, Strings, Fmt), and a garbage collector, on by default. Every program has cond, and, or, let* and the usual list procedures, and can open, create and close files. A Go program can embed wil. A tutorial, a user manual and a reference for the built-in modules (wil help modules) are included. Errors end the program.

## Authors

- [R. S. Doiel](https://orcid.org/0000-0003-0900-6903)






WAT Implemented Lisp (wil) is an experiment in a Lisp that is bootstrapped from a small hand-written WebAssembly seed with a compiler, written in wil, that compiles itself. A Go program using wazero hosts the WebAssembly and tests it; the language itself does not depend on Go. The seed is written in small, test-gated pieces that small local language models can learn from.

- [License](https://opensource.org/licenses/BSD-3-Clause)
- [Code Repository](https://github.com/rsdoiel/wil)
  - [Issue Tracker](https://github.com/rsdoiel/wil/issues)

## Programming languages

- Go >= 1.27.5
- WebAssembly text format (WAT)




## Software Requirements

- Go >= 1.27.5
- wabt >= 1.0.36 (wat2wasm, development time only)
- wasmtime >= 48.0.11 (development time only)
- Pandoc >= 3 (development time only)


## Software Suggestions

- CMTools >= 0.0.45b
- GNU Make >= 3


