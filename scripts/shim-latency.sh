#!/usr/bin/env bash
# Measures whole-process latency from spawn: a stand-in agent run directly, the same agent
# through the shim in a workspace, and the guard-workspace hook. Prints the median and p99 of
# each and what the shim adds. Usage: shim-latency.sh [runs] [budget-ms]
# With a budget, fails when the shim's added median or the hook's median is over it.
set -euo pipefail

runs=${1:-500}
budget=${2:-}
work=$(mktemp -d)
trap 'rm -rf -- "${work:?}"' EXIT

go build -o "$work/bin/squadrn" ./cmd/squadrn
root=$work/sq
mkdir -p "$root/config/profile" "$root/data/shims" "$root/data/accounts/claude/bench-claude" \
  "$root/data/workspaces/bench" "$work/ws" "$work/agent"
ln -s "$work/bin/squadrn" "$root/data/shims/claude"
cp /usr/bin/true "$work/agent/claude"
echo '{}' >"$root/data/workspaces/bench/settings.json"
cat >"$root/config/profile/squadrn.toml" <<EOF
schema = 1
[account.bench-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[tier.claude.max]
fast = "haiku"
balanced = "sonnet"
deep = "opus"
[workspace.bench]
dir = "$work/ws"
claude = "bench-claude"
EOF
printf '{"hook_event_name":"UserPromptSubmit","cwd":"%s"}' "$work/ws" >"$work/hook.json"

cd "$work/ws"
export SQUADRN_HOME=$root HOME=$work
export PATH="$root/data/shims:$work/agent:/usr/bin:/bin"
SQUADRN_WORKSPACE=bench "$work/bin/squadrn" internal hook guard-workspace <"$work/hook.json"
claude # unpacks the core plugin once, outside the measurement

python3 - "$runs" "$budget" "$work" <<'EOF'
import math, os, subprocess, sys, time

runs, budget, work = int(sys.argv[1]), sys.argv[2], sys.argv[3]
hook_in = open(os.path.join(work, "hook.json"), "rb").read()
hook_env = dict(os.environ, SQUADRN_WORKSPACE="bench")

def measure(argv, stdin=None, env=None):
    times = []
    for _ in range(runs):
        start = time.perf_counter_ns()
        subprocess.run(argv, input=stdin, env=env, check=True, stdout=subprocess.DEVNULL)
        times.append((time.perf_counter_ns() - start) / 1e6)
    times.sort()
    return times[len(times) // 2], times[math.ceil(len(times) * 0.99) - 1]

rows = {
    "agent direct": measure([os.path.join(work, "agent", "claude")]),
    "agent via shim": measure(["claude"]),
    "guard-workspace hook": measure([os.path.join(work, "bin", "squadrn"), "internal", "hook", "guard-workspace"], hook_in, hook_env),
}
print(f"{runs} runs each on {sys.platform} {os.uname().machine}")
for name, (median, p99) in rows.items():
    print(f"  {name:22} median {median:6.2f} ms  p99 {p99:6.2f} ms")
added = rows["agent via shim"][0] - rows["agent direct"][0]
hook = rows["guard-workspace hook"][0]
print(f"  shim adds              median {added:6.2f} ms")
if budget:
    over = [f"{n} {v:.2f} ms" for n, v in (("shim", added), ("hook", hook)) if v > float(budget)]
    if over:
        sys.exit(f"over the {budget} ms budget: {', '.join(over)}")
EOF
