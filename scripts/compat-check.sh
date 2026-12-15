#!/usr/bin/env bash
# Checks squadrn against the claude and codex found on PATH, without signing in and without
# spending a token: sqd sync on a throwaway home with a sample profile, sqd doctor on it, and
# claude plugin validate on every rendered plugin. agent-compat.yml runs it on the newest
# releases before raising max_version in internal/compat/agents.toml; it runs locally too.
# Usage: compat-check.sh <squadrn binary>
set -euo pipefail

squadrn=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
claude=$(command -v claude) || { echo "compat-check: claude is not on PATH" >&2; exit 2; }
codex=$(command -v codex) || { echo "compat-check: codex is not on PATH" >&2; exit 2; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
home="$work/home"
mkdir -p "$home/.config/squadrn/profile" "$home/work/acme" "$work/bin"
ln -s "$claude" "$work/bin/claude"
ln -s "$codex" "$work/bin/codex"
ln -s "$squadrn" "$work/bin/squadrn"
# The npm installs are node scripts, so node comes along when it is installed.
if node=$(command -v node); then ln -s "$node" "$work/bin/node"; fi
cat >"$home/.config/squadrn/profile/squadrn.toml" <<'TOML'
schema = 1
[account.check-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[account.check-codex]
agent = "codex"
auth  = "subscription"
[workspace.acme]
dir    = "~/work/acme"
claude = "check-claude"
codex  = "check-codex"
[tier.claude.max]
fast     = "haiku"
balanced = "sonnet"
deep     = "opus"
TOML

# A clean environment: nothing of the runner's own agent setup leaks in.
run() {
  env -i HOME="$home" PATH="$home/.local/share/squadrn/shims:$work/bin:/usr/bin:/bin" \
    TERM=dumb LANG=C.UTF-8 "$@"
}

echo "claude $("$claude" --version | head -1)"
echo "codex $("$codex" --version | head -1)"

run squadrn sync --yes >"$work/sync.txt" 2>&1 || { cat "$work/sync.txt"; echo "compat-check: sqd sync failed" >&2; exit 1; }
echo "sync: ok"

# doctor exits 3 for any warning, and a machine that is not signed in has some; only the
# checks about the agents themselves, the plugin and the launcher count here.
run squadrn doctor --json >"$work/doctor.json" 2>"$work/doctor.err" || true
bad=$(jq -r '.data.checks[] | select(.code | test("^(agent|plugin|launch)\\.")) | "\(.level) \(.code) \(.message)"' "$work/doctor.json")
if [ -n "$bad" ]; then
  echo "$bad"
  echo "compat-check: sqd doctor found problems with the agents" >&2
  exit 1
fi
echo "doctor: no agent, plugin or launcher problem"

run squadrn internal render-plugin --out "$work/plugins" >/dev/null
for dir in "$work"/plugins/*/; do
  run claude plugin validate "$dir" >"$work/validate.txt" 2>&1 || { cat "$work/validate.txt"; echo "compat-check: claude plugin validate failed for $(basename "$dir")" >&2; exit 1; }
done
echo "plugin validate: ok"
