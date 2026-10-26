
# Next Steps

## Bugs

## Action Items

- [ ] Explore using the AI HAT+ 2 and hailo-ollama to generate WAT from a prompt
- [x] Look at using an Ollama Modfile to modify an existing model to be better producer of WAT (modfiles/; 1 pass in 48 attempts, see agents/projects/rl/notes/modfile-experiment-20261025.md)

## Calibration, next round (in order)

- [ ] calibrate.py: splice the given header onto the model's body (6 of 37 replies dropped `(result i32)`)
- [ ] calibrate-queue: match model names with or without `:latest`
- [ ] Rerun the four tasks on qwen2.5-coder:3b, qwen-coder-3b-wat, granite4:latest, granite4-wat with the splice and compare with the round before
- [ ] Sampling: 5 to 10 attempts on is_digit and is_delim, each in a fresh conversation (retries with fed-back errors repeat the same reply)
- [ ] Shorter prompt: header plus only the contract lines the function needs
- [ ] A hosted model on the same four tasks as a ceiling
- [ ] A forgiving intermediate form (Lisp-like pseudo-code translated to WAT by a script)
- [ ] Gate style check for folded form (optional)

