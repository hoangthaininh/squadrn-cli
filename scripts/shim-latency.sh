#!/usr/bin/env bash
# Measures whole-process latency from spawn: a stand-in agent run directly, the same agent
# through the shim in a workspace, and the guard-workspace and guard-bash hooks. Prints the
# median and p99 of each and what the shim adds. Usage: shim-latency.sh [runs] [budget-ms]
# With a budget, fails when the shim's added median or a hook's median is over it.
set -euo pipefail

runs=${1:-500}
budget=${2:-}
work=$(mktemp -d)
trap 'rm -rf -- "${work:?}"' EXIT

go build -o "$work/bin/squadrn" ./cmd/squadrn
root=$work/sq
mkdir -p "$root/config/profile" "$root/data/shims" "$root/data/accounts/claude/bench-claude" \
  "$root/data/workspaces/bench" "$work/ws" "$work/agent"
# As sync writes it (ADR-0091); shim.Script is the original.
cat >"$root/data/shims/claude" <<EOF
#!/bin/sh
# squadrn shim
[ -x '$work/bin/squadrn' ] && exec '$work/bin/squadrn' internal shim claude "\$@"
exit 127
EOF
chmod 0700 "$root/data/shims/claude"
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
# The shim and the hooks read only the approved snapshot that sync writes (ADR-0037). sync
# would need real agents, so the snapshot is written here as state.WriteSnapshot does: the
# profile under approved/<first 8 bytes of sha256 of the profile folder, in hex>/, and an
# empty commit. If that layout changes, the shim refuses to run and this script fails.
snap=$root/state/approved/$(python3 -c 'import hashlib, sys; print(hashlib.sha256(sys.argv[1].encode()).hexdigest()[:16])' "$root/config/profile")
mkdir -p "$snap"
cp "$root/config/profile/squadrn.toml" "$snap/squadrn.toml"
echo >"$snap/commit"
printf '{"hook_event_name":"UserPromptSubmit","cwd":"%s"}' "$work/ws" >"$work/hook.json"
printf '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"%s"}}' \
  "find . -name '*.go' | xargs grep -n TODO | head -50 && go test ./..." >"$work/bash.json"

cd "$work/ws"
# Nothing from the session this runs in: an agent or squadrn session around it would set the
# account and the workspace the shim and the hooks check against.
unset ANTHROPIC_CONFIG_DIR CLAUDE_CONFIG_DIR CODEX_HOME SQUADRN_DISABLE SQUADRN_PROFILE_DIR \
  SQUADRN_SHIM_DEPTH SQUADRN_WORKSPACE
export SQUADRN_HOME=$root HOME=$work
export PATH="$root/data/shims:$work/agent:/usr/bin:/bin"
# The hooks run inside the session the shim started, with its workspace and account; since
# ADR-0036 guard-workspace compares the account too.
session_account=$root/data/accounts/claude/bench-claude
SQUADRN_WORKSPACE=bench CLAUDE_CONFIG_DIR=$session_account \
  "$work/bin/squadrn" internal hook guard-workspace <"$work/hook.json"
claude # unpacks the core plugin once, outside the measurement

python3 - "$runs" "$budget" "$work" "$session_account" <<'EOF'
import math, os, subprocess, sys, time

runs, budget, work, account = int(sys.argv[1]), sys.argv[2], sys.argv[3], sys.argv[4]
hook_in = open(os.path.join(work, "hook.json"), "rb").read()
bash_in = open(os.path.join(work, "bash.json"), "rb").read()
hook_env = dict(os.environ, SQUADRN_WORKSPACE="bench", CLAUDE_CONFIG_DIR=account)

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
    "guard-bash hook": measure([os.path.join(work, "bin", "squadrn"), "internal", "hook", "guard-bash"], bash_in, hook_env),
}
print(f"{runs} runs each on {sys.platform} {os.uname().machine}")
for name, (median, p99) in rows.items():
    print(f"  {name:22} median {median:6.2f} ms  p99 {p99:6.2f} ms")
added = rows["agent via shim"][0] - rows["agent direct"][0]
print(f"  shim adds              median {added:6.2f} ms")
if budget:
    checked = (("shim", added), ("guard-workspace", rows["guard-workspace hook"][0]), ("guard-bash", rows["guard-bash hook"][0]))
    over = [f"{n} {v:.2f} ms" for n, v in checked if v > float(budget)]
    if over:
        sys.exit(f"over the {budget} ms budget: {', '.join(over)}")
EOF
