---
title: "rl developer notes"
date: 2026-12-17
license: AGPL-3.0
---

# Developer notes

## Suggested development environment

| tool | why | tried with |
|---|---|---|
| Go | the `rl` command, the host and the tests; `go.mod` gives the minimum | 1.27.5 |
| wabt (`wat2wasm`) | assembles the seed and the hand-written test modules | 1.0.36, 1.0.41 |
| wasmtime | builds `compiler.wasm`, runs `make fixpoint` and the second-host check | 48.0.11 |
| GNU Make | the build and test targets | 4.4.1 |
| Python 3 | the tests of the scripts in `tools/`, run by `make test` | 3.13 |

These are needed to build and test `rl`. The built `rl` command needs none of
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

## What happens when a tool is missing

- Without `wat2wasm` or `wasmtime`, `make` cannot build `bin/rl`.
- `go test ./...` skips most tests that need `wat2wasm`, so a passing or nearly
  passing run can have tested little. `TestCompiledImports` fails instead of
  skipping.
- `tools/check-wasmtime` skips when `wasmtime` is missing.

## Race detector

`go test -race ./...` does not run on a Raspberry Pi 5 with Raspberry Pi OS
(ThreadSanitizer reports "unsupported VMA range"). Run it on another machine.
It checks the Go code only, not the WebAssembly.
