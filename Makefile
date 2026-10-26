# Hand-maintained (scaffolded-once file). See README.md.

.PHONY: all seed test gate clean

all: seed

# Assemble build/seed.wasm from seed/units/*.wat (needs wat2wasm: apt install wabt).
seed:
	tools/build-seed

# Go tests (harness, assembler helper, wazero probes), then the gate over every seed unit.
test:
	go test ./...
	tools/rlgate 999

# One unit's gate: make gate N=30
gate:
	tools/rlgate $(N)

clean:
	rm -rf build bin testout
