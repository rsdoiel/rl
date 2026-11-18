---
title: rl
abstract: |-
  Robert's Lisp (rl) is an experiment in a Lisp that is bootstrapped from a small hand-written WebAssembly seed and aims to become self-hosting. A Go program using wazero hosts the WebAssembly and tests it; the language itself does not depend on Go. The seed is meant to be written in small, test-gated pieces so that small local language models can generate much of it.
authors:
  - family_name: Doiel
    given_name: R. S.
    id: https://orcid.org/0000-0003-0900-6903



repository_code: https://github.com/rsdoiel/rl
version: 0.0.0
license_url: https://www.gnu.org/licenses/agpl-3.0.txt

programming_language:
  - Go >= 1.27.3
  - WebAssembly text format (WAT)

keywords:
  - lisp
  - webassembly
  - wazero
  - bootstrapping
  - self-hosting


---

About this software
===================

## rl 0.0.0

Not released. Feasibility spike in progress.

## Authors

- [R. S. Doiel](https://orcid.org/0000-0003-0900-6903)






Robert's Lisp (rl) is an experiment in a Lisp that is bootstrapped from a small hand-written WebAssembly seed and aims to become self-hosting. A Go program using wazero hosts the WebAssembly and tests it; the language itself does not depend on Go. The seed is meant to be written in small, test-gated pieces so that small local language models can generate much of it.

- [License](https://www.gnu.org/licenses/agpl-3.0.txt)
- [Code Repository](https://github.com/rsdoiel/rl)
  - [Issue Tracker](https://github.com/rsdoiel/rl/issues)

## Programming languages

- Go >= 1.27.3
- WebAssembly text format (WAT)




## Software Requirements

- Go >= 1.27.3
- wabt >= 1.0.36 (wat2wasm, development time only)


## Software Suggestions

- CMTools >= 0.0.45b
- GNU Make >= 3


