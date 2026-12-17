# Hand-maintained (scaffolded-once file). See README.md.

.PHONY: all seed compiler test check-wasmtime corpus gate measure self fixpoint clean

all: seed

# Assemble build/seed.wasm from seed/units/*.wat (needs wat2wasm: apt install wabt).
seed:
	tools/build-seed

# The compiler's source with its macros expanded: build/compiler-expanded.rl
compiler:
	tools/build-compiler

# Go tests (harness, assembler helper, wazero probes), then the gate over every seed unit.
test:
	go test ./...
	python3 -m unittest discover -s tools
	tools/rlgate 999
	tools/check-wasmtime

# The seed under a second WASI host, if wasmtime is installed.
check-wasmtime:
	tools/check-wasmtime

# The reference corpus, from the units once the gate passes: build/corpus.jsonl
corpus:
	python3 tools/corpus.py

# One unit's gate: make gate N=30
gate:
	tools/rlgate $(N)

# Heap bytes and time of each compiler pass over the compiler's own source.
measure:
	RL_MEASURE=1 go test -count=1 -run TestCompilerCost -v .

# The compiler, encoded and compiled by itself, gives what it gives on the seed (slow).
self:
	RL_SELF=1 go test -count=1 -run TestCompilerSelf -v .

# compiler.wasm and the module it builds from the same source are identical
# (DR-0022; slow, needs wasmtime).
fixpoint:
	tools/fixpoint

clean:
	rm -rf build bin testout
