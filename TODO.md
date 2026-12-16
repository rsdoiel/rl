
# Next Steps

## Bugs

## Action Items

- [ ] Explore using the AI HAT+ 2 and hailo-ollama to generate WAT from a prompt
- [x] Look at using an Ollama Modfile to modify an existing model to be better producer of WAT (modfiles/; 1 pass in 48 attempts, see agents/projects/rl/notes/modfile-experiment-20261025.md)

## Calibration, next round (in order)

- [x] calibrate.py: splice the given header onto the model's body (6 of 37 replies dropped `(result i32)`)
- [x] calibrate-queue: match model names with or without `:latest`
- [x] Rerun the four tasks on qwen2.5-coder:3b, qwen-coder-3b-wat, granite4:latest, granite4-wat with the splice and compare with the round before
- [x] Sampling: 5 to 10 attempts on is_digit and is_delim, each in a fresh conversation and a different seed (seed = attempt number makes reruns identical; fed-back retries also overflow hailo's ~3,000-character prompt limit) Done 2026-12-15: 1 pass in 120 on the HAT (agents/projects/rl/notes/hailo-sampling-20261215.md).
- [x] (hailo/compact mode done in calibrate.py --prompt compact) Shorter prompt: header plus only the contract lines the function needs
- [ ] A hosted model on the same four tasks as a ceiling
- [ ] A forgiving intermediate form (Lisp-like pseudo-code translated to WAT by a script)
- [ ] Gate style check for folded form (optional)

- [x] Hailo: find out why llama3.2:3b runs to the 700-token cap in 8 of 9 attempts on the HAT and in 0 of 12 on Ollama. The HAT replies are repetition loops; `stop` and `repeat_penalty` are ignored there. 3B is gone in 5.4.0, and on llama3.2:1b the HAT (3 of 12) and Ollama (4 of 12) hit the cap about equally (2026-12-15; see the hailo-ollama API note).

## Modernization (2026-11-16)

To match the workspace standard (knowledge and opml are the models; Go 1.27.3 across repositories). Do one repository at a time; run the tests and `make -n release` after each step.

- [x] Go 1.27.3: change `go 1.26.4` in go.mod, the `Go >=` lines in codemeta.json, README.md and INSTALL.md; run `go mod tidy`, `go vet ./...` and the tests.
- [x] Makefile: add `generate`. Not applicable yet: rl is a concept-status experiment with a hand-maintained Makefile (seed, test, gate) and no release; add this scaffolding when a release is wanted.
- [x] Makefile: add `check-release` and make `release` run `generate` then `check-release`. Not applicable yet: rl is a concept-status experiment with a hand-maintained Makefile (seed, test, gate) and no release; add this scaffolding when a release is wanted.
- [x] Makefile: add `check-go-version`. Not applicable yet: rl is a concept-status experiment with a hand-maintained Makefile (seed, test, gate) and no release; add this scaffolding when a release is wanted.
- [x] Add publish.bash and publish.ps1. Not applicable yet: rl is a concept-status experiment with a hand-maintained Makefile (seed, test, gate) and no release; add this scaffolding when a release is wanted.
- [x] Add release.bash and release.ps1. Not applicable yet: rl is a concept-status experiment with a hand-maintained Makefile (seed, test, gate) and no release; add this scaffolding when a release is wanted.
- [x] Add the macOS and Windows install notes. Not applicable yet: rl is a concept-status experiment with a hand-maintained Makefile (seed, test, gate) and no release; add this scaffolding when a release is wanted.
