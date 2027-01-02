#!/usr/bin/env bash
# Checks squadrn against the claude and codex found on PATH, without signing in and without
# spending a token: sqd sync on a throwaway home with a sample profile, sqd doctor on it, and
# claude plugin validate on every rendered plugin. Then what ADR 0087 rests on: that the shim keeps
# another provider out, and that claude takes the last --settings. agent-compat.yml runs it on the newest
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

# Who a session runs as. claude auth status asks nobody and tells the provider it would use.
provider() { (cd "$home/work/acme" && run env "$@" claude auth status 2>/dev/null || true) | jq -r '.apiProvider // "none"'; }
own=$(provider A=b)
switches="BEDROCK VERTEX FOUNDRY ANTHROPIC_AWS MANTLE ANTHROPIC_GOOGLE_CLOUD"
for name in $switches; do
  got=$(provider "CLAUDE_CODE_USE_$name=1")
  [ "$got" = "$own" ] || { echo "compat-check: CLAUDE_CODE_USE_$name=1 moves a session from $own to $got" >&2; exit 1; }
done
# A switch squadrn has not heard of needs a look: unset it (credentialVars in
# internal/agent/claude), or add it here when it picks no provider. USE_GATEWAY does nothing without
# ANTHROPIC_AUTH_TOKEN, which the shim unsets.
harmless="GATEWAY POWERSHELL_TOOL COWORK_PLUGINS CCR_V2 NATIVE_FILE_SEARCH"
found=$(grep -aoE '(^|[^A-Z0-9_])CLAUDE_CODE_USE_[A-Z0-9_]+' "$(readlink -f "$claude")" | tr -cd 'A-Z0-9_\n' |
  grep -vE '.CLAUDE_' | sed 's/^CLAUDE_CODE_USE_//' | sort -u || true)
case $found in *BEDROCK*) ;; *) echo "compat-check: the switches of this claude cannot be read from $claude" >&2; exit 1 ;; esac
for name in $found; do
  case " $switches $harmless " in *" $name "*) ;; *) echo "compat-check: claude has a switch squadrn does not know: CLAUDE_CODE_USE_$name" >&2; exit 1 ;; esac
done
echo "providers: $own with every switch set, and no switch squadrn does not know"

# --settings: the last one counts alone, which is why the shim merges them.
echo '{"apiKeyHelper": "echo sk-fake"}' >"$work/key.json"
echo '{}' >"$work/none.json"
method() { run "$claude" "$@" auth status 2>/dev/null | jq -r .authMethod || true; }
last=$(method --settings "$work/none.json" --settings "$work/key.json")
first=$(method --settings "$work/key.json" --settings "$work/none.json")
if [ "$last" != api_key_helper ] || [ "$first" = api_key_helper ]; then
  echo "compat-check: claude no longer takes the last --settings alone (last: $last, first: $first); see ADR 0087" >&2
  exit 1
fi
echo "settings: the last --settings counts"
