# Hand-maintained (scaffolded-once file). See README.md.

# tools/build-wasm writes runtime.wasm beside this one
WASM = internal/host/wasm/compiler.wasm

.PHONY: all seed rl compiler test check-wasmtime corpus gate measure self fixpoint clean

all: seed rl

# The two modules the rl command embeds; not committed (needs wat2wasm and
# wasmtime, takes over a minute).
$(WASM): seed/units/*.wat compiler/*.rl tools/build-wasm tools/build-compiler tools/build-seed tools/expand-driver.rl
	tools/build-wasm

# The standalone command: bin/rl
rl: $(WASM)
	go build -o bin/rl ./cmd/rl

# Assemble build/seed.wasm from seed/units/*.wat (needs wat2wasm: apt install wabt).
seed:
	tools/build-seed

# The compiler's source with its macros expanded: build/compiler-expanded.rl
compiler:
	tools/build-compiler

# Go tests (harness, assembler helper, wazero probes), then the gate over every seed unit.
test: $(WASM)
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
	RL_SELF=1 go test -count=1 -timeout 60m -run TestCompilerSelf -v .

# compiler.wasm and the module it builds from the same source are identical
# (DR-0022; slow, needs wasmtime).
fixpoint:
	tools/fixpoint

clean:
	rm -rf build bin testout internal/host/wasm
