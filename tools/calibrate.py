# /// script
# requires-python = ">=3.10"
# ///
"""Calibration driver (throwaway): can a small local model write one seed function?

usage: uv run tools/calibrate.py MODEL [--attempts 3] [--tasks is_digit,is_delim,...] [--url URL] [--prompt full|compact] [--example none|nearest] [--fresh]

For each task the function is removed from a scratch copy of the repository,
the model is given the contract, reference functions and the function header,
and its answer is put back and run through tools/wilgate. A failure is sent back
for another attempt. With --fresh nothing is sent back: every attempt is a new
conversation with its own seed and all of them run, which gives a pass rate.
--example nearest adds the most similar other function from tools/corpus.py. One JSON line per attempt goes to testout/calibrate-*.jsonl.
Talks to Ollama at $OLLAMA_URL (default http://localhost:11434) with the standard library only.
"""
import argparse, json, os, re, shutil, signal, subprocess, sys, tempfile, time, urllib.request
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
URL = os.environ.get("OLLAMA_URL", "http://localhost:11434")

# task name -> (unit file, gate number)
TASKS = {
    "is_digit": ("050-reader.wat", 50),
    "is_delim": ("050-reader.wat", 50),
    "all_digits": ("050-reader.wat", 50),
    "print_uint": ("060-printer.wat", 60),
}
# reference functions shown in every prompt (never a task itself)
REFERENCES = [("010-tags.wat", "is_obj"), ("060-printer.wat", "print_symbol"), ("030-pairs.wat", "cons")]


def balanced_from(text, start):
    """Index just past the form that opens at text[start] == '('. Skips ';;' comments."""
    depth, i = 0, start
    while i < len(text):
        c = text[i]
        if c == ";" and text.startswith(";;", i):
            i = text.find("\n", i)
            if i < 0:
                break
        elif c == "(":
            depth += 1
        elif c == ")":
            depth -= 1
            if depth == 0:
                return i + 1
        i += 1
    raise ValueError("unbalanced parentheses")


def find_func(text, name):
    """(comment_start, func_start, func_end) for (func $name ..., comment_start covers the ';;' block above."""
    m = re.search(r"\(func \$%s[ \n]" % re.escape(name), text)
    if not m:
        raise KeyError(name)
    start, end = m.start(), balanced_from(text, m.start())
    c = start
    lines = text[:start].split("\n")[:-1]
    while lines and lines[-1].startswith(";;"):
        c -= len(lines.pop()) + 1
    return c, start, end


def header_of(func_text):
    return func_text.split("\n")[0]


def extract_func(reply):
    """First complete (func ...) form in the reply, preferring a fenced block."""
    blocks = re.findall(r"```[a-zA-Z]*\n(.*?)```", reply, re.S)
    for body in blocks + [reply]:
        m = re.search(r"\(func\b", body)
        if m:
            try:
                return body[m.start():balanced_from(body, m.start())]
            except ValueError:
                continue
    return None


def splice_header(func, header):
    """Replace the model's own header with the given one, keeping only its body.

    The header is everything up to the end of the last leading (export ...), (param ...),
    (result ...) or (type ...) child of the (func ...) form; the model sometimes drops
    (result i32), which is a type error unrelated to its logic. Returns func unchanged
    if it has no recognisable header.
    """
    i = func.find("(func") + len("(func")
    end, depth = None, 0
    while i < len(func):
        c = func[i]
        if c == ";" and func.startswith(";;", i):
            i = func.find("\n", i)
            if i < 0:
                break
        elif c == "(":
            m = re.match(r"\((export|param|result|type)\b", func[i:])
            if depth == 0 and not m:
                break
            if depth == 0:
                i = balanced_from(func, i)
                end = i
                continue
            depth += 1
        elif c == ")":
            break
        i += 1
    if end is None:
        return func
    return header + func[end:]


# Retries must differ from the first try: a fixed seed at low temperature gave
# near-identical answers on every attempt in the first run.
TEMPERATURES = [0.2, 0.5, 0.8, 0.8, 0.8]


def chat(model, messages, attempt, timeout):
    req = urllib.request.Request(
        URL + "/api/chat",
        data=json.dumps({"model": model, "messages": messages, "stream": False,
                         **({"keep_alive": "30m"} if ":11434" in URL else {}),  # hailo-ollama answers 500 to keep_alive
                         "options": {"temperature": TEMPERATURES[min(attempt, len(TEMPERATURES)) - 1],
                                     "seed": attempt, "num_ctx": 8192, "num_predict": 700}}).encode(),
        headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return json.load(r)


def build_prompt(task, unit_text, scratch):
    contract = (REPO / "contract/CONTRACT.md").read_text()
    refs = ""
    for unit, name in REFERENCES:
        t = (REPO / "seed/units" / unit).read_text()
        c, _, e = find_func(t, name)
        refs += t[c:e] + "\n\n"
    c, s, e = find_func(unit_text, task)
    spec = unit_text[c:s].strip()
    hdr = header_of(unit_text[s:e])
    return (
        "You write WebAssembly text format (WAT) for wat2wasm 1.0.36, in the same folded style as the examples.\n"
        "Reply with exactly one complete (func ...) form in a ```wat block and nothing else. Do not write a (module).\n"
        "Use only the globals, functions and layouts in the contract. Start from exactly the header line given.\n\n"
        "## Contract\n\n" + contract + "\n## Example functions from the same module\n\n```wat\n" + refs + "```\n\n"
        "## Your task\n\n" + spec + "\n\nHeader to start from:\n\n```wat\n" + hdr + "\n```\n"
    )


RULES = """Write WebAssembly text (WAT) for wat2wasm. Reply with one (func ...) in a ```wat block, nothing else, no (module).
Rules: comments start with ;; . Folded form: (i32.add (local.get $a) (local.get $b)). Every instruction has a fixed operand count (i32.or takes exactly two). Declare locals first: (local $x i32). Set with (local.set $x VALUE). The body must leave exactly the declared result. Legal i32 ops (each written with the i32. prefix): const add sub mul div_u rem_u and or xor shl shr_u eqz eq ne lt_u le_u gt_u ge_u load load8_u store store8; others: if/then/else, block, loop, br, br_if, return, call, drop, select, global.get/set.
Example:
```wat
;; is_upper(c) -> 1 for 'A'..'Z'
(func $is_upper (export "is_upper") (param $c i32) (result i32)
  (i32.lt_u (i32.sub (local.get $c) (i32.const 65)) (i32.const 26)))
```
"""


def build_compact_prompt(task, unit_text):
    """Short prompt for servers that fail on long input (hailo-ollama, about 3000 characters):
    the rules and one example, the task comment and header, and the comment and header (never
    the body) of each seed function the reference solution calls."""
    c, s, e = find_func(unit_text, task)
    spec = unit_text[c:s].strip()
    hdr = header_of(unit_text[s:e])
    helpers = ""
    for name in dict.fromkeys(re.findall(r"\(call \$(\w+)", unit_text[s:e])):
        for u in sorted((REPO / "seed/units").glob("*.wat")):
            ut = u.read_text()
            if re.search(r"\(func \$%s[ \n]" % re.escape(name), ut):
                hc, hs, he = find_func(ut, name)
                helpers += ut[hc:hs].strip() + "\n" + header_of(ut[hs:he]) + " ...)\n"
                break
    out = RULES + "\nFunctions you may call:\n" + (helpers or "(none)\n") + \
        "\nTask:\n" + spec + "\n\nStart from exactly this header:\n```wat\n" + hdr + "\n```\n"
    return out


# A passing gate takes about a second; a generated loop that never ends takes forever.
GATE_TIMEOUT = 60


def run_gate(gate_n, work):
    """(exit code, output) of tools/wilgate; exit None on timeout. The gate runs in its own
    process group so that a looping harness is killed with it and not left spinning."""
    p = subprocess.Popen(["tools/wilgate", str(gate_n)], cwd=work, text=True, start_new_session=True,
                         stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    try:
        out, _ = p.communicate(timeout=GATE_TIMEOUT)
        return p.returncode, out.strip()
    except subprocess.TimeoutExpired:
        os.killpg(p.pid, signal.SIGKILL)
        p.communicate()
        return None, f"error: the gate did not finish in {GATE_TIMEOUT}s (probably an endless loop)"


def example_block(task, unit_text):
    """(name, text) of the nearest corpus function, to append to a prompt."""
    import corpus
    e = next(x for x in corpus.entries(TASKS[task][0], unit_text) if x["name"] == task)
    ref = corpus.nearest(e, corpus.seed_entries())
    return ref["name"], "\nA tested function like the one wanted:\n```wat\n" + ref["spec"] + "\n" + ref["func"] + "\n```\n"


def run_task(model, task, attempts, timeout, log, prompt_kind="full", fresh=False, example="none"):
    unit, gate_n = TASKS[task]
    scratch = Path(tempfile.mkdtemp(prefix="wilcal-"))
    work = scratch / "repo"
    shutil.copytree(REPO, work, ignore=shutil.ignore_patterns(".git", "build", "bin", "testout", "__pycache__"))
    upath = work / "seed/units" / unit
    original = upath.read_text()
    c, s, e = find_func(original, task)
    upath.write_text(original[:c] + original[e:])  # function and its comment removed
    hdr = header_of(original[s:e])
    prompt = build_compact_prompt(task, original) if prompt_kind == "compact" else build_prompt(task, original, scratch)
    example_name = None
    if example == "nearest":
        example_name, block = example_block(task, original)
        prompt += block
    messages = [{"role": "user", "content": prompt}]
    passed = False
    for n in range(1, attempts + 1):
        t0 = time.time()
        try:
            resp = chat(model, messages, n, timeout)
        except Exception as ex:  # server down, timeout
            log({"task": task, "attempt": n, "error": f"chat: {ex}"})
            return False
        reply = resp["message"]["content"]
        func = extract_func(reply)
        ev = resp.get("eval_count", 0)
        evd = resp.get("eval_duration", 1) / 1e9
        rec = {"model": model, "backend": URL, "prompt_kind": prompt_kind, "prompt_chars": len(prompt), "example": example_name, "task": task, "attempt": n, "fresh": fresh, "seconds": round(time.time() - t0, 1),
               "load_seconds": round(resp.get("load_duration", 0) / 1e9, 1),
               "prompt_tokens": resp.get("prompt_eval_count"),
               "tokens": ev, "tok_per_s": round(ev / evd, 2) if evd else None, "reply": reply}
        if func is None:
            rec["result"] = "no_func"
            feedback = "I could not find a complete (func ...) form in your reply. Reply with one ```wat block holding one complete (func ...)."
        else:
            spliced = splice_header(func, hdr)
            rec["spliced"] = spliced != func
            upath.write_text(original[:c] + original[e:] + "\n" + spliced + "\n")
            code, out = run_gate(gate_n, work)
            rec["gate_exit"] = code
            rec["gate_tail"] = "\n".join(out.splitlines()[-12:])
            rec["result"] = "pass" if code == 0 else "timeout" if code is None else "fail"
            feedback = "The gate failed:\n\n" + rec["gate_tail"] + "\n\nFix the function. Reply with one complete (func ...) in a ```wat block."
        log(rec)
        passed = passed or rec["result"] == "pass"
        if fresh:
            continue
        if passed:
            break
        messages += [{"role": "assistant", "content": reply}, {"role": "user", "content": feedback}]
    shutil.rmtree(scratch, ignore_errors=True)
    return passed


def main():
    global URL
    ap = argparse.ArgumentParser()
    ap.add_argument("model")
    ap.add_argument("--attempts", type=int, default=3)
    ap.add_argument("--tasks", default=",".join(TASKS))
    ap.add_argument("--url", default=URL, help="Ollama-shaped server, e.g. http://localhost:8000 for hailo-ollama")
    ap.add_argument("--prompt", choices=["full", "compact"], default="full")
    ap.add_argument("--example", choices=["none", "nearest"], default="none")
    ap.add_argument("--timeout", type=int, default=900, help="seconds allowed per model call")
    ap.add_argument("--fresh", action="store_true", help="new conversation for every attempt, and run all of them")
    a = ap.parse_args()
    URL = a.url
    out = REPO / "testout"
    out.mkdir(exist_ok=True)
    path = out / f"calibrate-{a.prompt}{'-nearest' if a.example == 'nearest' else ''}-{URL.rsplit(':', 1)[-1]}-{a.model.replace(':', '_').replace('/', '_')}-{time.strftime('%Y%m%d-%H%M%S')}.jsonl"
    f = path.open("a")

    def log(rec):
        f.write(json.dumps(rec) + "\n")
        f.flush()
        print(f"{rec.get('task')} attempt {rec.get('attempt')}: {rec.get('result', rec.get('error'))}"
              f" ({rec.get('seconds')}s, load {rec.get('load_seconds')}s, {rec.get('tokens')} tok, {rec.get('tok_per_s')} tok/s)", flush=True)

    ok = {t: run_task(a.model, t, a.attempts, a.timeout, log, a.prompt, a.fresh, a.example) for t in a.tasks.split(",")}
    print(json.dumps({"model": a.model, "passed": ok, "log": str(path)}), flush=True)
    sys.exit(0 if all(ok.values()) else 1)



if __name__ == "__main__":
    main()
