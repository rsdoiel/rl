"""The reference corpus (DR-0003): each commented seed function as a task.

usage: python3 tools/corpus.py [OUT]     (default build/corpus.jsonl)

One JSON line per function: name, unit, gate number, spec (the ';;' block above
it), header, the whole function and the seed functions it calls. The gate over
every unit must pass first, so the corpus holds only verified code. A function
with no comment of its own has no specification and is left out.
"""
import json
import re
import subprocess
import sys
from pathlib import Path

from calibrate import REPO, find_func, header_of


def entries(unit, text):
    """The corpus entries for one unit's text, in file order."""
    out = []
    for name in re.findall(r"^\(func \$(\w+)", text, re.M):
        comment, start, end = find_func(text, name)
        if comment == start:
            continue
        func = text[start:end]
        calls = [c for c in dict.fromkeys(re.findall(r"\(call \$(\w+)", func)) if c != name]
        out.append({"name": name, "unit": unit, "gate": int(unit.split("-")[0]),
                    "spec": text[comment:start].strip(), "header": header_of(func),
                    "func": func, "calls": calls})
    return out


def seed_entries():
    return [e for u in sorted((REPO / "seed/units").glob("*.wat"))
            for e in entries(u.name, u.read_text())]


def words(e):
    return set(re.findall(r"[a-z]+", (e["name"] + " " + e["spec"]).lower()))


def shape(e):
    return (e["header"].count("(param "), "(result " in e["header"])


def nearest(task, pool, limit=1200):
    """The entry most like task, or None. Likeness is the share of words the
    names and specs have in common, plus a little for the same parameter count
    and result. Only the spec and header of the task are read, never its body.
    limit is the longest spec plus function, in characters, that may be chosen:
    hailo-ollama fails on a long prompt."""
    want = words(task)
    best, best_score = None, -1.0
    for e in pool:
        if e["name"] == task["name"] or len(e["spec"]) + len(e["func"]) > limit:
            continue
        have = words(e)
        score = len(want & have) / max(1, len(want | have)) + (0.2 if shape(e) == shape(task) else 0.0)
        if score > best_score:
            best, best_score = e, score
    return best


def main():
    out = Path(sys.argv[1]) if len(sys.argv) > 1 else REPO / "build/corpus.jsonl"
    if subprocess.run(["tools/rlgate", "999"], cwd=REPO).returncode != 0:
        sys.exit("error: the gate fails, so no corpus was written")
    found = seed_entries()
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text("".join(json.dumps(e) + "\n" for e in found))
    total = sum(len(re.findall(r"^\(func \$", u.read_text(), re.M))
                for u in (REPO / "seed/units").glob("*.wat"))
    print(f"wrote {len(found)} of {total} functions to {out}")


if __name__ == "__main__":
    main()
