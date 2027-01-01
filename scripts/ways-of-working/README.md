# Ways of working

Does a team of agents build better software than one session? This runs the same task several ways with real Claude Code and
compares the result, the cost and the time. ADR 0083 rests on it. Use it before squadrn gets a feature that adds agents.

```sh
python3 scripts/ways-of-working/run.py <account> --out /tmp/ways
```

**Every run spends usage of that account.** Nine runs with Sonnet 5.5 came to about $4.40 at API prices. `--ways`, `--runs` and
`--model` make it smaller.

- `task/SPEC.md` is all a session gets: a small Python package with exact rules.
- `checks.py` has 58 checks it never sees. `python3 -I checks.py reference` passes all of them; run it after a change here.
- `WAYS` in `run.py` has the ways: `solo`, one session; `review`, one session and then an independent reviewer; `roles`, a
  lead with an architect, two engineers and QA. A new idea is one more entry.

What it can tell is limited. The task is small and its rules are complete, so current models nearly reach the maximum
alone: a way that costs more cannot show that it is better, only that it is not needed here. A question about long work
or independent pieces needs a task of that kind first.
