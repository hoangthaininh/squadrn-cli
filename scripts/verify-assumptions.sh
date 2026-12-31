#!/usr/bin/env bash
# verify-assumptions.sh: check the squadrn-cli spec's assumptions on a real machine.
#
# Runs on Fedora (bash 5) and macOS (stock bash 3.2). By default it spends NO tokens:
# it only runs --help, --version, auth status, daemon status and doctor in temporary config dirs.
# It never reads credential files or prints tokens, masks the part of an email before @, and replaces $HOME with ~.
#
# Usage:
#   bash verify-assumptions.sh                      # offline checks, writes verification-<os>-<date>.md
#   bash verify-assumptions.sh --out docs/verification.md
#   bash verify-assumptions.sh --config-dir ~/.claude-work   # add an account to read auth status from (repeatable)
#   bash verify-assumptions.sh --with-session       # add 2 tests that open a claude -p session, costs a few hundred tokens
#   bash verify-assumptions.sh --with-background    # add tests of background sessions in a throwaway HOME: minutes, no tokens
#
# Output: a markdown file with one section per assumption and a verdict of PASS, FAIL, INFO or MANUAL.

set -u

OUT=""
WITH_SESSION=0
WITH_BACKGROUND=0
CONFIG_DIRS=""
while [ $# -gt 0 ]; do
  case "$1" in
    --out) OUT="$2"; shift 2 ;;
    --with-session) WITH_SESSION=1; shift ;;
    --with-background) WITH_BACKGROUND=1; shift ;;
    --config-dir) CONFIG_DIRS="$CONFIG_DIRS
$2"; shift 2 ;;
    -h|--help) sed -n '2,16p' "$0"; exit 0 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

OS="$(uname -s)"; ARCH="$(uname -m)"; TODAY="$(date +%Y-%m-%d)"
[ -n "$OUT" ] || OUT="verification-$(echo "$OS" | tr 'A-Z' 'a-z')-$ARCH-$TODAY.md"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/squadrn-verify.XXXXXX")" || exit 1
trap 'rm -rf "$WORK"' EXIT

# Helpers
redact() {
  # replace $HOME with ~, mask the part of an email before @, mask token-like strings
  sed -e "s#$HOME#~#g" \
      -e 's/[A-Za-z0-9._%+-]\{1,\}@\([A-Za-z0-9.-]\{1,\}\.[A-Za-z]\{2,\}\)/***@\1/g' \
      -e 's/sk-ant-[A-Za-z0-9_-]*/sk-ant-***REDACTED***/g'
}

if command -v timeout >/dev/null 2>&1; then TO="timeout"
elif command -v gtimeout >/dev/null 2>&1; then TO="gtimeout"
else TO=""; fi
run() { # run <seconds> cmd...  ; stdin is always /dev/null
  local secs="$1"; shift
  if [ -n "$TO" ]; then "$TO" "$secs" "$@" </dev/null
  elif command -v perl >/dev/null 2>&1; then perl -e 'alarm shift; exec @ARGV or die' "$secs" "$@" </dev/null
  else "$@" </dev/null; fi
}

# clean environment for every claude/codex command in this script: no auth variable leaks in
CLEAN_VARS="ANTHROPIC_AUTH_TOKEN ANTHROPIC_API_KEY CLAUDE_CODE_OAUTH_TOKEN ANTHROPIC_PROFILE
ANTHROPIC_FEDERATION_RULE_ID ANTHROPIC_ORGANIZATION_ID ANTHROPIC_SERVICE_ACCOUNT_ID
ANTHROPIC_WORKSPACE_ID ANTHROPIC_IDENTITY_TOKEN ANTHROPIC_IDENTITY_TOKEN_FILE
CLAUDE_CODE_USE_BEDROCK CLAUDE_CODE_USE_VERTEX CLAUDE_CODE_USE_FOUNDRY ANTHROPIC_CONFIG_DIR"
cenv() { # cenv [VAR=value ...] cmd... : unset the variables above, set the given ones, then run cmd (works with the run function too)
  (
    for v in $CLEAN_VARS; do unset "$v"; done
    # shellcheck disable=SC2163 # $1 is a NAME=value assignment, exported as given
    while [ $# -gt 0 ]; do case "$1" in *=*) export "$1"; shift ;; *) break ;; esac; done
    "$@"
  )
}
usage_kind() { # classify the first line of --help
  case "$1" in
    "Usage: claude [options] [command]"*) echo TOPLEVEL ;;
    "Usage: claude "*) echo own ;;
    *) echo "other: $(printf '%.50s' "$1")" ;;
  esac
}

REPORT="$WORK/report.md"
: > "$REPORT"
md() { printf '%s\n' "$*" >> "$REPORT"; }
SUMMARY=""
result() { # result <id> <PASS|FAIL|INFO|MANUAL|SKIP> <summary>
  md ""; md "**Verdict:** $2 - $3"; md ""
  SUMMARY="$SUMMARY
| $1 | $2 | $3 |"
  printf '%-34s %-6s %s\n' "$1" "$2" "$3"
}
section() { md ""; md "## $1"; md ""; md "$2"; printf '\n== %s\n' "$1"; }
codeblock() { md '```text'; redact >> "$REPORT"; md '```'; }

HAVE_CLAUDE=0; command -v claude >/dev/null 2>&1 && HAVE_CLAUDE=1
HAVE_CODEX=0;  command -v codex  >/dev/null 2>&1 && HAVE_CODEX=1

# 0. Environment
section "env" "Machine info (no hostname)."
{
  echo "os:      $OS $ARCH ($(sw_vers -productVersion 2>/dev/null || sed -n 's/^PRETTY_NAME=//p' /etc/os-release 2>/dev/null | tr -d '"'))"
  echo "shell:   ${SHELL:-?} / bash $BASH_VERSION"
  echo "claude:  $( [ $HAVE_CLAUDE = 1 ] && { command -v claude; run 15 claude --version 2>&1 | head -1; } | tr '\n' ' ' || echo 'none')"
  echo "codex:   $( [ $HAVE_CODEX = 1 ] && { command -v codex; run 15 codex --version 2>&1 | head -1; } | tr '\n' ' ' || echo 'none')"
  echo "go:      $(command -v go >/dev/null 2>&1 && go version || echo 'none')"
  echo "brew:    $(command -v brew >/dev/null 2>&1 && brew --prefix || echo 'none')"
  echo "squadrn: $(command -v squadrn 2>/dev/null || echo 'not installed')"
  echo "sqd:     $(command -v sqd 2>/dev/null || echo 'not installed')"
} | codeblock
result env INFO "tool versions recorded"

# 1. Auth variables in the current shell
section "shell-credential-env" "Auth-source variables set in the shell (names only). Each one here overrides the account of every workspace unless the shim unsets it."
found=""
for v in $CLEAN_VARS; do
  if env | grep -q "^$v="; then found="$found $v"; fi
done
echo "${found:-(none)}" | codeblock
if [ -n "$found" ]; then result shell-credential-env INFO "variables set:$found; the shim must unset them"; else result shell-credential-env PASS "shell is clean"; fi

if [ $HAVE_CLAUDE = 1 ]; then
  TMPCFG="$WORK/cfg-a"; mkdir -p "$TMPCFG"
  echo '{"model":"haiku"}' > "$WORK/ws.json"

  # 2. Subcommands and flag position
  section "claude-subcommand-parsing" "For each subcommand, compare two forms: \`claude <sub> --help\` and prefixed flags (\`claude --settings f --setting-sources user <sub> --help\`). A subcommand 'survives' when the prefixed form still prints its own Usage. Uses only --help, so no session is opened."
  SUBS="accept-program auth plugin plugins mcp doctor update upgrade install setup-token agents auto-mode import purge gateway ultrareview daemon attach logs stop kill rm respawn"
  lost=""
  {
    printf '%-15s %-10s %-10s\n' "sub" "plain" "prefixed"
    for s in $SUBS; do
      p="$(cenv CLAUDE_CONFIG_DIR="$TMPCFG" run 20 claude "$s" --help 2>&1 | head -1)"
      q="$(cenv CLAUDE_CONFIG_DIR="$TMPCFG" run 20 claude --settings "$WORK/ws.json" --setting-sources user "$s" --help 2>&1 | head -1)"
      pp="$(usage_kind "$p")"; qq="$(usage_kind "$q")"
      [ "$pp" = own ] && [ "$qq" = TOPLEVEL ] && lost="$lost $s"
      printf '%-15s %-10s %-10s\n' "$s" "$pp" "$qq"
    done
  } > "$WORK/subs.txt"
  codeblock < "$WORK/subs.txt"
  result claude-subcommand-parsing INFO "subcommands lost with prefixed flags:${lost:- (none)}"

  section "claude-suffix-flags" "Flags placed AFTER read-only subcommands (auth status, plugin list, mcp list)."
  {
    for c in "auth status" "plugin list" "mcp list"; do
      # shellcheck disable=SC2086
      r="$(cenv CLAUDE_CONFIG_DIR="$TMPCFG" run 20 claude $c --settings "$WORK/ws.json" 2>&1 | head -1)"
      echo "$c --settings f  =>  $r"
    done
  } | codeblock
  result claude-suffix-flags INFO "see table; 'unknown option' means flags must go before the subcommand"

  section "claude-commands-list" "The Commands section of \`claude --help\`, to compare with the list in internal/compat/agents.toml."
  cenv CLAUDE_CONFIG_DIR="$TMPCFG" run 20 claude --help 2>&1 \
    | awk '/^Commands:/{f=1;next} f&&/^  [a-z]/{print $1}' > "$WORK/cmds.txt"
  codeblock < "$WORK/cmds.txt"
  new=""
  for c in $(cat "$WORK/cmds.txt"); do
    base="${c%%|*}"
    case " $SUBS help " in *" $base "*) ;; *) new="$new $base" ;; esac
  done
  if [ -n "$new" ]; then result claude-commands-list FAIL "subcommands missing from the list:$new"; else result claude-commands-list PASS "no unknown subcommands"; fi

  # 3. auth status
  section "claude-auth-status-fields" "Field names of \`claude auth status\` (JSON) and labels of \`--text\`, per config dir. Values are masked except authMethod and the email domain."
  dirs="$CONFIG_DIRS"
  [ -d "$HOME/.claude" ] && dirs="$dirs
$HOME/.claude"
  for d in "$HOME"/.local/share/squadrn/accounts/claude/*; do [ -d "$d" ] && dirs="$dirs
$d"; done
  # The default ~/.claude dir runs WITHOUT CLAUDE_CONFIG_DIR: on macOS the Keychain entry is keyed
  # on this variable's value, so setting it to ~/.claude would read a different Keychain entry.
  mask_fields() {
    awk -F'"' '/^ *"[A-Za-z]+": /{
      k=$2; v=$0; sub(/^[^:]*: */,"",v); sub(/,$/,"",v)
      if (k ~ /[Ee]mail/) { n=split(v,a,"@"); if (n>1) v="\"***@" a[2] }
      else if (k ~ /([Oo]rg|[Aa]ccount|[Uu]uid|Id$|Name$|subscription|Directory|Expires)/) v="(set)"
      print k " = " v }'
  }
  echo "$dirs" | while IFS= read -r d; do
    [ -n "$d" ] || continue
    echo "### $d"
    ccall() { if [ "$d" = "$HOME/.claude" ]; then ( unset CLAUDE_CONFIG_DIR; cenv "$@" ); else cenv CLAUDE_CONFIG_DIR="$d" "$@"; fi; }
    ccall run 20 claude auth status 2>/dev/null | mask_fields
    echo "-- --text (labels only):"
    ccall run 20 claude auth status --text 2>/dev/null | sed 's/:.*/: (redacted)/'
  done > "$WORK/auth.txt" 2>&1
  codeblock < "$WORK/auth.txt"
  if grep -qi 'email' "$WORK/auth.txt"; then
    result claude-auth-status-fields PASS "email field present; identity can be pinned from JSON"
  else
    result claude-auth-status-fields MANUAL "no email found; rerun with --config-dir of an account signed in to claude.ai"
  fi

  # 4. ANTHROPIC_CONFIG_DIR
  section "anthropic-config-dir" "The shared Anthropic config dir (profile names only, credentials/ is not opened), and a test of whether Claude Code reads the profile from ANTHROPIC_CONFIG_DIR."
  ACD="${XDG_CONFIG_HOME:-$HOME/.config}/anthropic"
  {
    if [ -d "$ACD" ]; then
      echo "$ACD exists"
      echo "active_config: $( [ -f "$ACD/active_config" ] && cat "$ACD/active_config" || echo '(none)')"
      echo "configs: $(ls "$ACD/configs" 2>/dev/null | tr '\n' ' ')"
    else
      echo "$ACD does not exist"
    fi
  } | codeblock
  FAKE="$WORK/anthropic"; mkdir -p "$FAKE/configs"
  cat > "$FAKE/configs/default.json" <<'JSON'
{"version":"1.0","authentication":{"type":"oidc_federation","federation_rule_id":"fdrl_squadrnverify","identity_token":{"source":"file","path":"/nonexistent/squadrn-verify-token"}},"organization_id":"00000000-0000-0000-0000-000000000000","workspace_id":"wrkspc_squadrnverify"}
JSON
  TMPCFG2="$WORK/cfg-b"; mkdir -p "$TMPCFG2"
  a="$(cenv CLAUDE_CONFIG_DIR="$TMPCFG2" ANTHROPIC_CONFIG_DIR="$WORK/empty-anthropic" run 30 claude auth status 2>&1 | grep -E '"(loggedIn|authMethod)"' | tr -d ' \n')"
  b="$(cenv CLAUDE_CONFIG_DIR="$TMPCFG2" ANTHROPIC_CONFIG_DIR="$FAKE" run 30 claude auth status 2>&1 | grep -E '"(loggedIn|authMethod)"' | tr -d ' \n')"
  { echo "no profile:   $a"; echo "fake profile: $b"; } | codeblock
  if [ "$a" != "$b" ]; then result anthropic-config-dir PASS "Claude Code reads the profile from ANTHROPIC_CONFIG_DIR"
  else result anthropic-config-dir MANUAL "auth status unchanged; check the Profile row of /status in a session"; fi

  # 5. One supervisor per config dir
  section "daemon-per-config-dir" "\`claude daemon status\` with two temporary config dirs."
  {
    for d in "$TMPCFG" "$TMPCFG2"; do
      cenv CLAUDE_CONFIG_DIR="$d" run 20 claude daemon status 2>&1 | grep 'sock dir'
    done
    cenv CLAUDE_CONFIG_DIR="$TMPCFG" run 20 claude daemon --help 2>&1 | grep -E -- '--any|--keep-workers'
  } > "$WORK/daemon.txt"
  codeblock < "$WORK/daemon.txt"
  if [ "$(grep 'sock dir' "$WORK/daemon.txt" | sort -u | wc -l | tr -d ' ')" = 2 ]; then
    result daemon-per-config-dir PASS "one supervisor per config dir"
  else result daemon-per-config-dir FAIL "socket shared or unreadable"; fi

  # 6. doctor: sandbox glob, unknown key
  section "doctor-sandbox-glob" "\`claude doctor\` with settings that have a Read(.env*) rule, sandbox on and a nonexistent key."
  TMPCFG3="$WORK/cfg-c"; mkdir -p "$TMPCFG3"
  cat > "$TMPCFG3/settings.json" <<'JSON'
{"permissions":{"deny":["Read(.env*)"]},"sandbox":{"enabled":true},"squadrnVerifyUnknownKey":1}
JSON
  cenv CLAUDE_CONFIG_DIR="$TMPCFG3" run 60 claude doctor 2>&1 | grep -iE 'glob|squadrnVerifyUnknownKey|unknown|invalid|sandbox' > "$WORK/doctor.txt"
  codeblock < "$WORK/doctor.txt"
  if grep -qi 'glob' "$WORK/doctor.txt"; then result doctor-sandbox-glob INFO "doctor warns about the glob: guard-bash must block commands that read .env*"
  else result doctor-sandbox-glob INFO "no glob warning on $OS"; fi
  if grep -q 'squadrnVerifyUnknownKey' "$WORK/doctor.txt"; then result doctor-unknown-key INFO "doctor reports the unknown key"
  else result doctor-unknown-key INFO "doctor ignores the unknown key; squadrn checks key names itself"; fi

  # 7. VS Code
  section "vscode-process-wrapper" "Whether the VS Code Claude Code extension has the claudeCode.claudeProcessWrapper setting (reads the extension's package.json); the IDE lock dir (counts files only, does not read them)."
  {
    for ext in "$HOME"/.vscode/extensions/anthropic.claude-code-* "$HOME"/.vscode-insiders/extensions/anthropic.claude-code-*; do
      [ -f "$ext/package.json" ] || continue
      echo "$ext"
      grep -o '"claudeCode\.[A-Za-z]*[Ww]rapper[A-Za-z]*"' "$ext/package.json" | sort -u
    done
    # shellcheck disable=SC2088 # a label, not a path
    echo "~/.claude/ide: $(ls "$HOME/.claude/ide" 2>/dev/null | wc -l | tr -d ' ') files"
  } > "$WORK/vscode.txt" 2>&1
  codeblock < "$WORK/vscode.txt"
  if grep -q 'claudeProcessWrapper' "$WORK/vscode.txt"; then result vscode-process-wrapper PASS "setting exists"
  elif grep -q 'extensions/anthropic' "$WORK/vscode.txt"; then result vscode-process-wrapper FAIL "extension lacks this setting"
  else result vscode-process-wrapper SKIP "extension not installed"; fi
else
  result claude MANUAL "claude not found on PATH; install it and rerun"
fi

# 8. Codex
if [ $HAVE_CODEX = 1 ]; then
  section "codex-config-flag" "\`codex -c key=value\` before and after the subcommand (--help and read-only commands only), and \`codex login status\` with an empty CODEX_HOME."
  CH="$HOME/.squadrn-verify-codex-$$"; mkdir -p "$CH"
  {
    for s in login logout mcp plugin features completion update doctor exec review resume; do
      p="$(cenv CODEX_HOME="$CH" run 20 codex -c 'model="x"' "$s" --help 2>&1 | grep -v 'PATH aliases' | head -1)"
      q="$(cenv CODEX_HOME="$CH" run 20 codex "$s" --help -c 'model="x"' 2>&1 | grep -v 'PATH aliases' | head -1)"
      printf '%-11s prefix: %-40.40s | suffix: %.40s\n' "$s" "$p" "$q"
    done
    echo "--- login status (empty CODEX_HOME):"
    cenv CODEX_HOME="$CH" run 20 codex login status 2>&1 | grep -v 'PATH aliases'; echo "exit=${PIPESTATUS[0]}"
    echo "--- Commands:"
    run 20 codex --help 2>&1 | awk '/^Commands:/{f=1;next} /^$/{if(f)exit} f{print $1}'
  } > "$WORK/codex.txt"
  rm -rf "$CH"
  codeblock < "$WORK/codex.txt"
  if grep -qiE 'unexpected argument|error:' "$WORK/codex.txt"; then result codex-config-flag FAIL "some subcommands reject -c, see table"
  else result codex-config-flag PASS "-c is accepted in both positions"; fi
else
  result codex SKIP "codex not found on PATH"
fi

# 9. Stable binary path
section "binary-path" "Compare Go's os.Executable and exec.LookPath through a Homebrew-style symlink (Cellar/<version>), then simulate an upgrade. Needs Go; without it, only records the symlink layout of an installed Homebrew formula."
if command -v go >/dev/null 2>&1; then
  G="$WORK/gobin"; mkdir -p "$G/src" "$G/p/Cellar/squadrnv/1/bin" "$G/p/bin"
  cat > "$G/src/main.go" <<'GO'
package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	e, _ := os.Executable()
	l, _ := exec.LookPath("squadrnv")
	fmt.Println("os.Executable=" + e)
	fmt.Println("exec.LookPath=" + l)
}
GO
  ( cd "$G/src" && go mod init squadrnv >/dev/null 2>&1 && go build -o "$G/p/Cellar/squadrnv/1/bin/squadrnv" . ) 2>&1 | head -5
  ln -s ../Cellar/squadrnv/1/bin/squadrnv "$G/p/bin/squadrnv"
  out="$(PATH="$G/p/bin:$PATH" squadrnv 2>&1)"
  mkdir -p "$G/p/Cellar/squadrnv/2/bin"; mv "$G/p/Cellar/squadrnv/1/bin/squadrnv" "$G/p/Cellar/squadrnv/2/bin/squadrnv"; rm -rf "$G/p/Cellar/squadrnv/1"
  ln -sfn ../Cellar/squadrnv/2/bin/squadrnv "$G/p/bin/squadrnv"
  exe="$(echo "$out" | sed -n 's/^os.Executable=//p')"; lp="$(echo "$out" | sed -n 's/^exec.LookPath=//p')"
  { echo "$out" | sed "s#$G#<tmp>#g"; echo "after upgrade: os.Executable exists: $([ -x "$exe" ] && echo yes || echo GONE); LookPath exists: $([ -x "$lp" ] && echo yes || echo GONE)"; } | codeblock
  if [ -x "$lp" ] && [ ! -x "$exe" ]; then result binary-path PASS "must use LookPath; os.Executable points into Cellar"
  elif [ -x "$lp" ] && [ -x "$exe" ]; then result binary-path INFO "os.Executable does not resolve symlinks on $OS; LookPath still correct"
  else result binary-path FAIL "see details"; fi
elif command -v brew >/dev/null 2>&1; then
  f="$(ls "$(brew --prefix)/bin" | head -1)"
  ls -l "$(brew --prefix)/bin/$f" | codeblock
  result binary-path MANUAL "no Go; recheck after installing Go"
else
  result binary-path SKIP "no Go and no Homebrew"
fi

# 10. Linux sandbox dependencies
if [ "$OS" = Linux ]; then
  section "linux-sandbox-deps" "Packages the Claude Code sandbox needs on Linux."
  { for b in bwrap socat; do printf '%s: %s\n' "$b" "$(command -v $b || echo 'missing')"; done; } | codeblock
  if command -v bwrap >/dev/null && command -v socat >/dev/null; then result linux-sandbox-deps PASS "bubblewrap and socat present"
  else
    install="your package manager"
    for pm in "apt-get:sudo apt-get install" "dnf:sudo dnf install" "zypper:sudo zypper install" "pacman:sudo pacman -S" "apk:sudo apk add"; do
      command -v "${pm%%:*}" >/dev/null && { install="${pm#*:}"; break; }
    done
    result linux-sandbox-deps FAIL "missing packages; install with $install bubblewrap socat"
  fi
fi

# 11. Session tests (spend tokens)
if [ $WITH_SESSION = 1 ] && [ $HAVE_CLAUDE = 1 ]; then
  section "session-settings-model" "Open a claude -p session with the default account and --settings that set model haiku; read the model actually used from the JSON. Costs a few hundred Haiku tokens."
  P="$WORK/proj"; mkdir -p "$P"
  ( cd "$P" && run 120 claude --settings "$WORK/ws.json" -p --output-format json "Reply with exactly: ok" 2>&1 ) > "$WORK/s1.txt"
  grep -oE '"claude-[a-z0-9.-]+"' "$WORK/s1.txt" | sort -u | codeblock
  if grep -q 'haiku' "$WORK/s1.txt"; then result session-settings-model PASS "model from --settings takes effect"
  else result session-settings-model FAIL "haiku not found in the output"; fi

  section "session-empty-auth-token" "Whether ANTHROPIC_AUTH_TOKEN set to an empty string still takes precedence (expected: auth error, no reply)."
  ( cd "$P" && ANTHROPIC_AUTH_TOKEN="" run 60 claude -p --output-format json "Reply with exactly: ok" 2>&1 ) | head -5 | codeblock
  result session-empty-auth-token MANUAL "read the block above: an auth error means the empty variable takes precedence"
fi

# 12. An account that is the user's own ~/.claude (ADR 0079): settings given at launch only
if [ $WITH_BACKGROUND = 1 ] && [ $HAVE_CLAUDE = 1 ]; then
  BH="$WORK/home"; BL="$WORK/bg-log"; mkdir -p "$BH/.claude" "$BH/in" "$BH/out" "$WORK/plugins" "$BL"
  BH="$(cd "$BH" && pwd -P)" # macOS: /var is a link, and trust is kept by the real path
  # Claude Code calls the launcher with its own command line; hooks and the status line leave marks.
  # The service hosts sessions of every folder and hands them its environment, so the launcher
  # takes the workspace's out of it, and the layer's env gives each session its own back.
  cat > "$WORK/launcher" <<EOF
#!/bin/sh
echo "\$*" >> "$BL/launcher"
case "\$*" in *" daemon run "*) unset SQUADRN_WORKSPACE SQUADRN_SHIM_DEPTH CLAUDE_CODE_PLUGIN_DIRS ;; esac
exec "\$@"
EOF
  cat > "$WORK/mark" <<EOF
#!/bin/sh
cat > /dev/null
echo "\$1 config_dir=\${CLAUDE_CONFIG_DIR-unset} plugin_dirs=\${CLAUDE_CODE_PLUGIN_DIRS:+set} workspace=\${SQUADRN_WORKSPACE-unset}" >> "$BL/marks"
EOF
  chmod +x "$WORK/launcher" "$WORK/mark"
  hook() { printf '"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"%s %s"}]}]}' "$WORK/mark" "$1"; }
  echo "{$(hook own-hook)}" > "$BH/.claude/settings.json"
  layer() { echo "{\"env\":{\"SQUADRN_WORKSPACE\":\"$1\"},$(hook "$2-hook"),\"statusLine\":{\"type\":\"command\",\"command\":\"$WORK/mark $2-statusline\"}}"; }
  layer in layer > "$WORK/layer.json"; layer other second > "$WORK/second.json"
  echo "{\"hasCompletedOnboarding\":true,\"projects\":{\"$BH/in\":{\"hasTrustDialogAccepted\":true},\"$BH/out\":{\"hasTrustDialogAccepted\":true}}}" > "$BH/.claude.json"
  cp "$BH/.claude/settings.json" "$WORK/own-settings.json"
  # A HOME of its own, a token that is none and a proxy that is not there: nothing reaches a model.
  bg() ( # bg <folder> [VAR=value ...] claude args...
    cd "$1" || exit 1
    shift
    run 60 env -i HOME="$BH" PATH="$PATH" USER="${USER:-x}" SHELL=/bin/sh TERM=xterm-256color LANG=C TMPDIR="${TMPDIR:-/tmp}" \
      SQUADRN_DISABLE=1 CLAUDE_CODE_OAUTH_TOKEN=none HTTPS_PROXY=http://127.0.0.1:9 HTTP_PROXY=http://127.0.0.1:9 "$@" 2>&1
  )
  service_pid() { bg "$BH" claude daemon status | sed -n 's/^pid: *//p'; }
  marks() { # marks <text to wait for> : without a network a session takes up to a minute to start
    local n=0
    while [ $n -lt 80 ] && ! grep -q "$1" "$BL/marks" 2>/dev/null; do sleep 1; n=$((n + 1)); done
    sort -u "$BL/marks" 2>/dev/null
  }
  calls() { [ -f "$BL/launcher" ] && grep -c . "$BL/launcher" || echo 0; }
  as_layer="CLAUDE_CODE_PROCESS_WRAPPER=$WORK/launcher CLAUDE_CODE_PLUGIN_DIRS=$WORK/plugins SQUADRN_WORKSPACE=in"
  stop_service() { bg "$BH" claude daemon stop --any > /dev/null; }
  trap 'stop_service; rm -rf "$WORK"' EXIT

  section "launch-layer-background" "A background session with the user's own \`~/.claude\`, \`CLAUDE_CONFIG_DIR\` unset, \`--settings\` and \`CLAUDE_CODE_PROCESS_WRAPPER\` in the environment."
  # shellcheck disable=SC2086 # as_layer is a list of assignments
  bg "$BH/in" $as_layer claude --settings "$WORK/layer.json" --bg hello > "$WORK/bg1.txt"
  marks layer-statusline > "$WORK/marks1.txt"
  { cat "$WORK/marks1.txt"; echo "launcher calls: $(calls)"; } | codeblock
  if grep -q '^layer-hook config_dir=unset' "$WORK/marks1.txt" && grep -q '^layer-statusline' "$WORK/marks1.txt" &&
    grep -q '^own-hook' "$WORK/marks1.txt" && grep -q 'daemon run' "$BL/launcher" 2>/dev/null; then
    result launch-layer-background PASS "the layer applies, the user's own hook runs, the service goes through the launcher"
  else result launch-layer-background FAIL "see the marks"; fi
  if cmp -s "$WORK/own-settings.json" "$BH/.claude/settings.json"; then result launch-layer-writes-nothing PASS "the user's settings.json is as it was"
  else result launch-layer-writes-nothing FAIL "the user's settings.json changed"; fi

  section "background-plain-after-layer" "Then a plain \`claude --bg\` in another folder, as someone who types claude outside every workspace. Whose environment does its session have, and does the service stay?"
  before="$(service_pid)"; rm -f "$BL/marks" "$BL/launcher"
  bg "$BH/out" claude --bg hello > "$WORK/bg2.txt"
  marks own-hook > "$WORK/marks2.txt"; after="$(service_pid)"
  { cat "$WORK/marks2.txt"; echo "service: $([ "$before" = "$after" ] && echo 'the same' || echo 'replaced')"; echo "launcher calls: $(calls)"; } | codeblock
  if grep -q 'plugin_dirs=set\|workspace=in' "$WORK/marks2.txt"; then result background-plain-after-layer FAIL "a plain session has the environment of the workspace's"
  elif [ -s "$WORK/marks2.txt" ]; then result background-plain-after-layer PASS "a plain session has none of the workspace's environment"
  else result background-plain-after-layer FAIL "the session did not start"; fi

  section "background-second-workspace" "Then a session of another workspace that uses the same account."
  rm -f "$BL/marks"
  # shellcheck disable=SC2086 # as_layer is a list of assignments
  bg "$BH/out" $as_layer SQUADRN_WORKSPACE=other claude --settings "$WORK/second.json" --bg hello > "$WORK/bg4.txt"
  marks second-statusline > "$WORK/marks4.txt"
  grep '^second' "$WORK/marks4.txt" | codeblock
  if grep -q '^second-hook .*plugin_dirs=set workspace=other' "$WORK/marks4.txt"; then result background-second-workspace PASS "the session has its own workspace"
  else result background-second-workspace FAIL "the session has another workspace, or none"; fi

  section "background-layer-after-plain" "A service that a plain claude started, then a session with the layer."
  stop_service; rm -f "$BL/marks" "$BL/launcher"
  bg "$BH/out" claude --bg hello > "$WORK/bg3.txt"; before="$(service_pid)"
  # shellcheck disable=SC2086 # as_layer is a list of assignments
  bg "$BH/in" $as_layer claude --settings "$WORK/layer.json" --bg hello >> "$WORK/bg3.txt"
  marks layer-statusline > "$WORK/marks3.txt"; after="$(service_pid)"
  { cat "$WORK/marks3.txt"; echo "service: $([ "$before" = "$after" ] && echo 'the same' || echo 'replaced')"; echo "launcher calls: $(calls)"; } | codeblock
  if grep -q '^layer-statusline' "$WORK/marks3.txt" && grep -q 'daemon run' "$BL/launcher" 2>/dev/null; then
    result background-layer-after-plain PASS "Claude Code replaces the service with one that goes through the launcher"
  else result background-layer-after-plain FAIL "see the marks"; fi
  stop_service
fi

# Manual checks
section "manual" "Assumptions that need a real sign-in or an interactive session; check by hand and record results in docs/verification.md."
cat <<'EOF' | codeblock
1. Pro plan: sign in with a Pro account, open /model, record the model list (the deep tier on Pro).
2. Hooks in the VS Code integrated terminal: run claude through the shim, try a command guard-bash must block.
3. claudeMdExcludes: put a marker line in ~/.claude/CLAUDE.md, open a workspace, check /context before and after sqd sync.
4. Sandbox with pnpm install and Docker on Fedora 44 and macOS Intel.
5. Codex keyring split by CODEX_HOME: sign in to two CODEX_HOMEs, sign out of one, check codex login status in both.
6. processWrapper wraps agent view sessions dispatched with @<repo>; when the launcher exits 1, Claude Code shows the reason.
7. crossSessionInbound accept in --settings overrides refuse at the account level.
8. advisorModel, effortLevel, CLAUDE_CODE_EXPERIMENTAL_CODE_MODE in --settings: check /status.
9. Real brew upgrade on a Mac mini: compare hook paths after the upgrade.
10. WIF: claude -p in a GitHub Actions job with ANTHROPIC_FEDERATION_RULE_ID and ANTHROPIC_IDENTITY_TOKEN_FILE.
11. claude agents outside every workspace, dispatch with @<repo> into one: does anything of the workspace apply?
12. macOS, signed in to claude.ai in ~/.claude: claude --settings <layer> with CLAUDE_CONFIG_DIR unset keeps the Keychain sign-in.
EOF
result manual MANUAL "12 items to check by hand"

# Write the report
{
  echo "# squadrn-cli assumption verification results"
  echo ""
  echo "Date $TODAY, $OS $ARCH, script verify-assumptions.sh$( [ $WITH_SESSION = 1 ] && echo ' --with-session')$( [ $WITH_BACKGROUND = 1 ] && echo ' --with-background')."
  echo ""
  echo "| Item | Verdict | Summary |"
  echo "|---|---|---|"
  echo "$SUMMARY" | sed '/^$/d'
  cat "$REPORT"
} > "$OUT"
echo ""
echo "Wrote $OUT"
