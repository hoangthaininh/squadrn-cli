#!/usr/bin/env python3
"""Builds the same package with Claude Code in several ways and compares result, cost and time.

Every run is real model usage of the account. See README.md.
"""
import argparse
import concurrent.futures
import json
import os
import shutil
import statistics
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))

PART = ("Do only the part you are given, following SPEC.md in the repository. Report in a few lines: "
        "what you did, files, anything the others must know.")
ROLES = {
    "architect": {"description": "Explores and designs: module boundaries, interfaces, edge cases",
                  "prompt": "You are the architect. Design, do not implement. " + PART},
    "backend-engineer": {"description": "Implements core logic, data import and APIs",
                         "prompt": "You are the backend engineer. " + PART},
    "frontend-engineer": {"description": "Implements the user interface",
                          "prompt": "You are the frontend engineer. " + PART},
    "qa-engineer": {"description": "Writes and runs tests, reviews",
                    "prompt": "You are the QA engineer. Write tests, run them, report defects. " + PART},
}
REVIEWER = {
    "reviewer": {
        "description": "Independent reviewer: checks finished code against its spec",
        "prompt": "You check finished code against its specification. You did not write it. Read the spec sentence by "
                  "sentence; for each rule run a small script that tries the rule and its edge cases, also invalid "
                  "input. Report only violations of the spec you reproduced: the rule, the input, what happened. No "
                  "style, no suggestions, no praise. If there are none, say so. Do not change files.",
        "disallowedTools": ["Edit", "Write"],
    },
}
TASK = "Build what SPEC.md in this repository describes. Nobody can answer questions. Finish completely."
# A way is the prompt and the subagents it may use. Add one here to compare it.
WAYS = {
    "solo": (TASK, None),
    "review": (TASK + " Build it yourself. When it is done, have the reviewer agent check it once; give it only the "
               "paths of the spec and the code. Then fix what it reproduced.", REVIEWER),
    "roles": (TASK + " You are the tech lead of a team: you split the work and combine the results, and write no code "
              "yourself. Have the architect design it, the backend-engineer and the frontend-engineer build their "
              "parts, and the qa-engineer test it; send defects back to the engineer whose part it is.", ROLES),
}


def run(job, account, model, out, limit):
    way, i = job
    folder = os.path.join(out, f"{way}-{model}-{i}")
    shutil.copytree(os.path.join(HERE, "task"), folder)
    subprocess.run("git init -q && git add . && git -c commit.gpgsign=false -c user.name=t -c user.email=t@example.invalid "
                   "commit -qm task", shell=True, cwd=folder, check=True)
    prompt, agents = WAYS[way]
    command = ["sqd", "run", "claude", "--account", account, "--", "-p", prompt, "--model", model, "--permission-mode",
               "acceptEdits", "--allowedTools", "Bash", "Agent", "--output-format", "json"]
    if agents:
        command += ["--agents", json.dumps(agents)]
    # From inside a Claude Code session, its variables would tie the runs to it.
    env = {k: v for k, v in os.environ.items() if not k.startswith(("CLAUDE", "SQUADRN"))}
    row, start = {"way": way, "model": model, "run": i}, time.time()
    try:
        done = subprocess.run(command, cwd=folder, env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True,
                              timeout=limit)
        result = json.loads(done.stdout)
    except subprocess.TimeoutExpired:
        return row | {"error": f"took more than {limit} s"}
    except ValueError:
        return row | {"error": (done.stdout + done.stderr).strip()[-300:]}
    if result.get("is_error"):
        return row | {"error": str(result.get("result"))[:300]}
    checks = subprocess.run([sys.executable, "-I", os.path.join(HERE, "checks.py"), folder], capture_output=True,
                            text=True, timeout=120)
    return row | json.loads(checks.stdout) | {
        "cost": result["total_cost_usd"], "seconds": round(time.time() - start),
        "output_tokens": sum(m["outputTokens"] for m in result["modelUsage"].values())}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("account", help="account of the squadrn profile whose usage this spends")
    p.add_argument("--model", default="sonnet")
    p.add_argument("--runs", type=int, default=3, help="of each way (default 3)")
    p.add_argument("--ways", default=",".join(WAYS), help="comma-separated (default all)")
    p.add_argument("--parallel", type=int, default=3)
    p.add_argument("--limit", type=int, default=1800, help="seconds a run may take (default 1800)")
    p.add_argument("--out", required=True, help="a new folder outside every workspace, for the code and results.jsonl")
    o = p.parse_args()
    ways = o.ways.split(",")
    if unknown := [w for w in ways if w not in WAYS]:
        p.error(f"no such way: {', '.join(unknown)}; there are {', '.join(WAYS)}")
    os.makedirs(o.out)
    jobs, rows = [(w, i) for i in range(o.runs) for w in ways], []
    with concurrent.futures.ThreadPoolExecutor(o.parallel) as pool, open(os.path.join(o.out, "results.jsonl"), "w") as log:
        for f in concurrent.futures.as_completed(pool.submit(run, j, o.account, o.model, o.out, o.limit) for j in jobs):
            rows.append(f.result())
            log.write(json.dumps(rows[-1]) + "\n")
            log.flush()
            print(json.dumps(rows[-1]), file=sys.stderr, flush=True)
    print(f"{'WAY':8} {'RUNS':>4}  {'PASSED':20} {'COST':>7} {'SECONDS':>8} {'OUTPUT':>8}")
    for w in ways:
        good = [r for r in rows if r["way"] == w and "error" not in r]
        if good:
            mean = {k: statistics.mean(r[k] for r in good) for k in ("cost", "seconds", "output_tokens")}
            passed = ",".join(str(r["passed"]) for r in good) + f" of {good[0]['total']}"
            print(f"{w:8} {len(good):4}  {passed:20} {mean['cost']:7.3f} {mean['seconds']:8.0f} {mean['output_tokens']:8.0f}")
        else:
            print(f"{w:8}    0  no run finished")


if __name__ == "__main__":
    main()
