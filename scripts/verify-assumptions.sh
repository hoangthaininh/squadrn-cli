#!/usr/bin/env bash
# verify-assumptions.sh: kiểm các giả định của đặc tả squadrn-cli trên máy thật.
#
# Chạy được trên Fedora (bash 5) và macOS (bash 3.2 có sẵn). Mặc định KHÔNG tiêu token:
# chỉ chạy --help, --version, auth status, daemon status, doctor trong thư mục cấu hình tạm.
# Không đọc file credentials, không in token, che phần trước @ của email, thay $HOME bằng ~.
#
# Cách dùng:
#   bash verify-assumptions.sh                      # kiểm offline, ghi verification-<os>-<ngày>.md
#   bash verify-assumptions.sh --out docs/verification.md
#   bash verify-assumptions.sh --config-dir ~/.claude-work   # thêm account cần đọc auth status (lặp được)
#   bash verify-assumptions.sh --with-session       # thêm 2 phép thử mở phiên claude -p, tốn vài trăm token
#
# Kết quả: một file markdown, mỗi giả định một mục với kết luận PASS, FAIL, INFO hoặc MANUAL.

set -u

OUT=""
WITH_SESSION=0
CONFIG_DIRS=""
while [ $# -gt 0 ]; do
  case "$1" in
    --out) OUT="$2"; shift 2 ;;
    --with-session) WITH_SESSION=1; shift ;;
    --config-dir) CONFIG_DIRS="$CONFIG_DIRS
$2"; shift 2 ;;
    -h|--help) sed -n '2,15p' "$0"; exit 0 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

OS="$(uname -s)"; ARCH="$(uname -m)"; TODAY="$(date +%Y-%m-%d)"
[ -n "$OUT" ] || OUT="verification-$(echo "$OS" | tr 'A-Z' 'a-z')-$ARCH-$TODAY.md"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/srn-verify.XXXXXX")" || exit 1
trap 'rm -rf "$WORK"' EXIT

# ---------- tiện ích ----------
redact() {
  # thay $HOME bằng ~, che phần trước @ của email, che chuỗi giống token
  sed -e "s#$HOME#~#g" \
      -e 's/[A-Za-z0-9._%+-]\{1,\}@\([A-Za-z0-9.-]\{1,\}\.[A-Za-z]\{2,\}\)/***@\1/g' \
      -e 's/sk-ant-[A-Za-z0-9_-]*/sk-ant-***REDACTED***/g'
}

if command -v timeout >/dev/null 2>&1; then TO="timeout"
elif command -v gtimeout >/dev/null 2>&1; then TO="gtimeout"
else TO=""; fi
run() { # run <giây> cmd...  ; stdin luôn là /dev/null
  local secs="$1"; shift
  if [ -n "$TO" ]; then "$TO" "$secs" "$@" </dev/null
  elif command -v perl >/dev/null 2>&1; then perl -e 'alarm shift; exec @ARGV or die' "$secs" "$@" </dev/null
  else "$@" </dev/null; fi
}

# môi trường sạch cho mọi lệnh claude/codex trong script: không biến xác thực nào lọt vào
CLEAN_VARS="ANTHROPIC_AUTH_TOKEN ANTHROPIC_API_KEY CLAUDE_CODE_OAUTH_TOKEN ANTHROPIC_PROFILE
ANTHROPIC_FEDERATION_RULE_ID ANTHROPIC_ORGANIZATION_ID ANTHROPIC_SERVICE_ACCOUNT_ID
ANTHROPIC_WORKSPACE_ID ANTHROPIC_IDENTITY_TOKEN ANTHROPIC_IDENTITY_TOKEN_FILE
CLAUDE_CODE_USE_BEDROCK CLAUDE_CODE_USE_VERTEX CLAUDE_CODE_USE_FOUNDRY ANTHROPIC_CONFIG_DIR"
cenv() { # cenv [VAR=giá-trị ...] lệnh... : bỏ đặt các biến trên, đặt các biến cho trước, rồi chạy lệnh (gọi được cả hàm run)
  (
    for v in $CLEAN_VARS; do unset "$v"; done
    while [ $# -gt 0 ]; do case "$1" in *=*) export "$1"; shift ;; *) break ;; esac; done
    "$@"
  )
}
usage_kind() { # phân loại dòng đầu của --help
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
result() { # result <id> <PASS|FAIL|INFO|MANUAL|SKIP> <tóm tắt>
  md ""; md "**Kết luận:** $2 — $3"; md ""
  SUMMARY="$SUMMARY
| $1 | $2 | $3 |"
  printf '%-34s %-6s %s\n' "$1" "$2" "$3"
}
section() { md ""; md "## $1"; md ""; md "$2"; printf '\n== %s\n' "$1"; }
codeblock() { md '```text'; redact >> "$REPORT"; md '```'; }

HAVE_CLAUDE=0; command -v claude >/dev/null 2>&1 && HAVE_CLAUDE=1
HAVE_CODEX=0;  command -v codex  >/dev/null 2>&1 && HAVE_CODEX=1

# ---------- 0. môi trường ----------
section "env" "Thông tin máy (không có hostname)."
{
  echo "os:      $OS $ARCH ($(sw_vers -productVersion 2>/dev/null || sed -n 's/^PRETTY_NAME=//p' /etc/os-release 2>/dev/null | tr -d '"'))"
  echo "shell:   ${SHELL:-?} / bash $BASH_VERSION"
  echo "claude:  $( [ $HAVE_CLAUDE = 1 ] && { command -v claude; run 15 claude --version 2>&1 | head -1; } | tr '\n' ' ' || echo 'không có')"
  echo "codex:   $( [ $HAVE_CODEX = 1 ] && { command -v codex; run 15 codex --version 2>&1 | head -1; } | tr '\n' ' ' || echo 'không có')"
  echo "go:      $(command -v go >/dev/null 2>&1 && go version || echo 'không có')"
  echo "brew:    $(command -v brew >/dev/null 2>&1 && brew --prefix || echo 'không có')"
  echo "srn:     $(command -v srn 2>/dev/null || echo 'chưa cài')"
} | codeblock
result env INFO "đã ghi phiên bản công cụ"

# ---------- 1. biến xác thực trong shell hiện tại ----------
section "shell-credential-env" "Biến chọn nguồn xác thực đang có trong shell (chỉ in tên). Mỗi biến ở đây sẽ đè lên account của mọi workspace nếu shim không bỏ đặt nó."
found=""
for v in $CLEAN_VARS; do
  if env | grep -q "^$v="; then found="$found $v"; fi
done
echo "${found:-(không có)}" | codeblock
if [ -n "$found" ]; then result shell-credential-env INFO "có biến:$found — shim phải unset"; else result shell-credential-env PASS "shell sạch"; fi

if [ $HAVE_CLAUDE = 1 ]; then
  TMPCFG="$WORK/cfg-a"; mkdir -p "$TMPCFG"
  echo '{"model":"haiku"}' > "$WORK/ws.json"

  # ---------- 2. lệnh con và vị trí cờ ----------
  section "claude-subcommand-parsing" "Với mỗi lệnh con, so hai dạng: \`claude <sub> --help\` và cờ đặt trước (\`claude --settings f --setting-sources user <sub> --help\`). Lệnh con 'giữ được' khi dạng cờ-đặt-trước vẫn in Usage của chính nó. Chỉ dùng --help nên không mở phiên."
  SUBS="auth plugin plugins mcp doctor update upgrade install setup-token agents auto-mode import purge gateway ultrareview daemon attach logs stop kill rm respawn"
  lost=""
  {
    printf '%-12s %-10s %-10s\n' "sub" "plain" "prefixed"
    for s in $SUBS; do
      p="$(cenv CLAUDE_CONFIG_DIR="$TMPCFG" run 20 claude "$s" --help 2>&1 | head -1)"
      q="$(cenv CLAUDE_CONFIG_DIR="$TMPCFG" run 20 claude --settings "$WORK/ws.json" --setting-sources user "$s" --help 2>&1 | head -1)"
      pp="$(usage_kind "$p")"; qq="$(usage_kind "$q")"
      [ "$pp" = own ] && [ "$qq" = TOPLEVEL ] && lost="$lost $s"
      printf '%-12s %-10s %-10s\n' "$s" "$pp" "$qq"
    done
  } > "$WORK/subs.txt"
  codeblock < "$WORK/subs.txt"
  result claude-subcommand-parsing INFO "lệnh con mất nghĩa khi có cờ đặt trước:${lost:- (không)}"

  section "claude-suffix-flags" "Cờ đặt SAU lệnh con chỉ đọc (auth status, plugin list, mcp list)."
  {
    for c in "auth status" "plugin list" "mcp list"; do
      # shellcheck disable=SC2086
      r="$(cenv CLAUDE_CONFIG_DIR="$TMPCFG" run 20 claude $c --settings "$WORK/ws.json" 2>&1 | head -1)"
      echo "$c --settings f  =>  $r"
    done
  } | codeblock
  result claude-suffix-flags INFO "xem bảng; 'unknown option' nghĩa là phải chèn cờ trước lệnh con"

  section "claude-commands-list" "Mục Commands trong \`claude --help\`, để so với danh sách trong internal/compat/agents.toml."
  cenv CLAUDE_CONFIG_DIR="$TMPCFG" run 20 claude --help 2>&1 \
    | awk '/^Commands:/{f=1;next} f&&/^  [a-z]/{print $1}' > "$WORK/cmds.txt"
  codeblock < "$WORK/cmds.txt"
  new=""
  for c in $(cat "$WORK/cmds.txt"); do
    base="${c%%|*}"
    case " $SUBS help " in *" $base "*) ;; *) new="$new $base" ;; esac
  done
  if [ -n "$new" ]; then result claude-commands-list FAIL "lệnh con chưa có trong danh sách:$new"; else result claude-commands-list PASS "không có lệnh con lạ"; fi

  # ---------- 3. auth status ----------
  section "claude-auth-status-fields" "Tên các trường của \`claude auth status\` (JSON) và nhãn của \`--text\`, cho từng thư mục cấu hình. Giá trị bị che, trừ authMethod và tên miền email."
  dirs="$CONFIG_DIRS"
  [ -d "$HOME/.claude" ] && dirs="$dirs
$HOME/.claude"
  for d in "$HOME"/.local/share/squadrn/accounts/claude/*; do [ -d "$d" ] && dirs="$dirs
$d"; done
  # Thư mục mặc định ~/.claude chạy KHÔNG đặt CLAUDE_CONFIG_DIR: trên macOS mục Keychain gắn với
  # giá trị biến này, đặt nó thành ~/.claude sẽ đọc một mục Keychain khác.
  mask_fields() {
    awk -F'"' '/^ *"[A-Za-z]+": /{
      k=$2; v=$0; sub(/^[^:]*: */,"",v); sub(/,$/,"",v)
      if (k ~ /[Ee]mail/) { n=split(v,a,"@"); if (n>1) v="\"***@" a[2] }
      else if (k ~ /([Oo]rg|[Aa]ccount|[Uu]uid|Id$|Name$|subscription|Directory|Expires)/) v="(có giá trị)"
      print k " = " v }'
  }
  echo "$dirs" | while IFS= read -r d; do
    [ -n "$d" ] || continue
    echo "### $d"
    ccall() { if [ "$d" = "$HOME/.claude" ]; then ( unset CLAUDE_CONFIG_DIR; cenv "$@" ); else cenv CLAUDE_CONFIG_DIR="$d" "$@"; fi; }
    ccall run 20 claude auth status 2>/dev/null | mask_fields
    echo "-- --text (chỉ nhãn):"
    ccall run 20 claude auth status --text 2>/dev/null | sed 's/:.*/: (đã che)/'
  done > "$WORK/auth.txt" 2>&1
  codeblock < "$WORK/auth.txt"
  if grep -qi 'email' "$WORK/auth.txt"; then
    result claude-auth-status-fields PASS "có trường email, ghim identity bằng JSON được"
  else
    result claude-auth-status-fields MANUAL "không thấy email; chạy lại với --config-dir của account đăng nhập claude.ai"
  fi

  # ---------- 4. ANTHROPIC_CONFIG_DIR ----------
  section "anthropic-config-dir" "Thư mục cấu hình Anthropic dùng chung (chỉ liệt kê tên profile, không mở thư mục credentials/), và phép thử: Claude Code có đọc profile theo ANTHROPIC_CONFIG_DIR không."
  ACD="${XDG_CONFIG_HOME:-$HOME/.config}/anthropic"
  {
    if [ -d "$ACD" ]; then
      echo "$ACD tồn tại"
      echo "active_config: $( [ -f "$ACD/active_config" ] && cat "$ACD/active_config" || echo '(không có)')"
      echo "configs: $(ls "$ACD/configs" 2>/dev/null | tr '\n' ' ')"
    else
      echo "$ACD không tồn tại"
    fi
  } | codeblock
  FAKE="$WORK/anthropic"; mkdir -p "$FAKE/configs"
  cat > "$FAKE/configs/default.json" <<'JSON'
{"version":"1.0","authentication":{"type":"oidc_federation","federation_rule_id":"fdrl_srnverify","identity_token":{"source":"file","path":"/nonexistent/srn-verify-token"}},"organization_id":"00000000-0000-0000-0000-000000000000","workspace_id":"wrkspc_srnverify"}
JSON
  TMPCFG2="$WORK/cfg-b"; mkdir -p "$TMPCFG2"
  a="$(cenv CLAUDE_CONFIG_DIR="$TMPCFG2" ANTHROPIC_CONFIG_DIR="$WORK/empty-anthropic" run 30 claude auth status 2>&1 | grep -E '"(loggedIn|authMethod)"' | tr -d ' \n')"
  b="$(cenv CLAUDE_CONFIG_DIR="$TMPCFG2" ANTHROPIC_CONFIG_DIR="$FAKE" run 30 claude auth status 2>&1 | grep -E '"(loggedIn|authMethod)"' | tr -d ' \n')"
  { echo "không có profile: $a"; echo "có profile giả:   $b"; } | codeblock
  if [ "$a" != "$b" ]; then result anthropic-config-dir PASS "Claude Code đọc profile theo ANTHROPIC_CONFIG_DIR"
  else result anthropic-config-dir MANUAL "auth status không đổi; kiểm bằng /status trong phiên, hàng Profile"; fi

  # ---------- 5. supervisor theo thư mục cấu hình ----------
  section "daemon-per-config-dir" "\`claude daemon status\` với hai thư mục cấu hình tạm."
  {
    for d in "$TMPCFG" "$TMPCFG2"; do
      cenv CLAUDE_CONFIG_DIR="$d" run 20 claude daemon status 2>&1 | grep 'sock dir'
    done
    cenv CLAUDE_CONFIG_DIR="$TMPCFG" run 20 claude daemon --help 2>&1 | grep -E -- '--any|--keep-workers'
  } > "$WORK/daemon.txt"
  codeblock < "$WORK/daemon.txt"
  if [ "$(grep 'sock dir' "$WORK/daemon.txt" | sort -u | wc -l | tr -d ' ')" = 2 ]; then
    result daemon-per-config-dir PASS "mỗi thư mục cấu hình một supervisor"
  else result daemon-per-config-dir FAIL "socket trùng hoặc không đọc được"; fi

  # ---------- 6. doctor: glob trong sandbox, khóa lạ ----------
  section "doctor-sandbox-glob" "\`claude doctor\` với settings có luật Read(.env*), sandbox bật và một khóa không tồn tại."
  TMPCFG3="$WORK/cfg-c"; mkdir -p "$TMPCFG3"
  cat > "$TMPCFG3/settings.json" <<'JSON'
{"permissions":{"deny":["Read(.env*)"]},"sandbox":{"enabled":true},"srnVerifyUnknownKey":1}
JSON
  cenv CLAUDE_CONFIG_DIR="$TMPCFG3" run 60 claude doctor 2>&1 | grep -iE 'glob|srnVerifyUnknownKey|unknown|invalid|sandbox' > "$WORK/doctor.txt"
  codeblock < "$WORK/doctor.txt"
  if grep -qi 'glob' "$WORK/doctor.txt"; then result doctor-sandbox-glob INFO "doctor cảnh báo glob: guard-bash phải chặn lệnh đọc .env*"
  else result doctor-sandbox-glob INFO "không có cảnh báo glob trên $OS"; fi
  if grep -q 'srnVerifyUnknownKey' "$WORK/doctor.txt"; then result doctor-unknown-key INFO "doctor có báo khóa lạ"
  else result doctor-unknown-key INFO "doctor không báo khóa lạ; squadrn tự kiểm tên khóa"; fi

  # ---------- 7. VS Code ----------
  section "vscode-process-wrapper" "Extension Claude Code của VS Code có setting claudeCode.claudeProcessWrapper không (đọc package.json của extension); thư mục khóa IDE (chỉ đếm file, không đọc nội dung)."
  {
    for ext in "$HOME"/.vscode/extensions/anthropic.claude-code-* "$HOME"/.vscode-insiders/extensions/anthropic.claude-code-*; do
      [ -f "$ext/package.json" ] || continue
      echo "$ext"
      grep -o '"claudeCode\.[A-Za-z]*[Ww]rapper[A-Za-z]*"' "$ext/package.json" | sort -u
    done
    echo "~/.claude/ide: $(ls "$HOME/.claude/ide" 2>/dev/null | wc -l | tr -d ' ') file"
  } > "$WORK/vscode.txt" 2>&1
  codeblock < "$WORK/vscode.txt"
  if grep -q 'claudeProcessWrapper' "$WORK/vscode.txt"; then result vscode-process-wrapper PASS "setting tồn tại"
  elif grep -q 'extensions/anthropic' "$WORK/vscode.txt"; then result vscode-process-wrapper FAIL "extension không có setting này"
  else result vscode-process-wrapper SKIP "chưa cài extension"; fi
else
  result claude MANUAL "không tìm thấy claude trên PATH; cài rồi chạy lại"
fi

# ---------- 8. Codex ----------
if [ $HAVE_CODEX = 1 ]; then
  section "codex-config-flag" "\`codex -c key=value\` đặt trước và sau lệnh con (chỉ --help và lệnh chỉ đọc), và \`codex login status\` với CODEX_HOME trống."
  CH="$HOME/.srn-verify-codex-$$"; mkdir -p "$CH"
  {
    for s in login logout mcp plugin features completion update doctor exec review resume; do
      p="$(cenv CODEX_HOME="$CH" run 20 codex -c 'model="x"' "$s" --help 2>&1 | grep -v 'PATH aliases' | head -1)"
      q="$(cenv CODEX_HOME="$CH" run 20 codex "$s" --help -c 'model="x"' 2>&1 | grep -v 'PATH aliases' | head -1)"
      printf '%-11s prefix: %-40.40s | suffix: %.40s\n' "$s" "$p" "$q"
    done
    echo "--- login status (CODEX_HOME trống):"
    cenv CODEX_HOME="$CH" run 20 codex login status 2>&1 | grep -v 'PATH aliases'; echo "exit=${PIPESTATUS[0]}"
    echo "--- Commands:"
    run 20 codex --help 2>&1 | awk '/^Commands:/{f=1;next} /^$/{if(f)exit} f{print $1}'
  } > "$WORK/codex.txt"
  rm -rf "$CH"
  codeblock < "$WORK/codex.txt"
  if grep -qiE 'unexpected argument|error:' "$WORK/codex.txt"; then result codex-config-flag FAIL "có lệnh con từ chối -c, xem bảng"
  else result codex-config-flag PASS "-c được nhận ở cả hai vị trí"; fi
else
  result codex SKIP "không có codex trên PATH"
fi

# ---------- 9. đường dẫn binary ổn định ----------
section "binary-path" "So os.Executable và exec.LookPath của Go qua liên kết kiểu Homebrew (Cellar/<phiên-bản>), rồi mô phỏng nâng cấp. Cần Go; nếu không có, chỉ ghi bố cục liên kết của một formula Homebrew sẵn có."
if command -v go >/dev/null 2>&1; then
  G="$WORK/gobin"; mkdir -p "$G/src" "$G/p/Cellar/srnv/1/bin" "$G/p/bin"
  cat > "$G/src/main.go" <<'GO'
package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	e, _ := os.Executable()
	l, _ := exec.LookPath("srnv")
	fmt.Println("os.Executable=" + e)
	fmt.Println("exec.LookPath=" + l)
}
GO
  ( cd "$G/src" && go mod init srnv >/dev/null 2>&1 && go build -o "$G/p/Cellar/srnv/1/bin/srnv" . ) 2>&1 | head -5
  ln -s ../Cellar/srnv/1/bin/srnv "$G/p/bin/srnv"
  out="$(PATH="$G/p/bin:$PATH" srnv 2>&1)"
  mkdir -p "$G/p/Cellar/srnv/2/bin"; mv "$G/p/Cellar/srnv/1/bin/srnv" "$G/p/Cellar/srnv/2/bin/srnv"; rm -rf "$G/p/Cellar/srnv/1"
  ln -sfn ../Cellar/srnv/2/bin/srnv "$G/p/bin/srnv"
  exe="$(echo "$out" | sed -n 's/^os.Executable=//p')"; lp="$(echo "$out" | sed -n 's/^exec.LookPath=//p')"
  { echo "$out" | sed "s#$G#<tmp>#g"; echo "sau nâng cấp: os.Executable còn: $([ -x "$exe" ] && echo có || echo MẤT); LookPath còn: $([ -x "$lp" ] && echo có || echo MẤT)"; } | codeblock
  if [ -x "$lp" ] && [ ! -x "$exe" ]; then result binary-path PASS "phải dùng LookPath, os.Executable trỏ vào Cellar"
  elif [ -x "$lp" ] && [ -x "$exe" ]; then result binary-path INFO "os.Executable không giải liên kết trên $OS; LookPath vẫn đúng"
  else result binary-path FAIL "xem chi tiết"; fi
elif command -v brew >/dev/null 2>&1; then
  f="$(ls "$(brew --prefix)/bin" | head -1)"
  ls -l "$(brew --prefix)/bin/$f" | codeblock
  result binary-path MANUAL "không có Go; kiểm lại sau khi cài Go"
else
  result binary-path SKIP "không có Go và Homebrew"
fi

# ---------- 10. phụ thuộc sandbox Linux ----------
if [ "$OS" = Linux ]; then
  section "linux-sandbox-deps" "Gói cần cho sandbox của Claude Code trên Linux."
  { for b in bwrap socat; do printf '%s: %s\n' "$b" "$(command -v $b || echo 'thiếu')"; done; } | codeblock
  if command -v bwrap >/dev/null && command -v socat >/dev/null; then result linux-sandbox-deps PASS "đủ bubblewrap và socat"
  else result linux-sandbox-deps FAIL "thiếu gói, cài bằng dnf install bubblewrap socat"; fi
fi

# ---------- 11. phép thử mở phiên (tốn token) ----------
if [ $WITH_SESSION = 1 ] && [ $HAVE_CLAUDE = 1 ]; then
  section "session-settings-model" "Mở một phiên claude -p với account mặc định, nạp --settings đặt model haiku; đọc model thực dùng trong JSON. Tốn vài trăm token Haiku."
  P="$WORK/proj"; mkdir -p "$P"
  ( cd "$P" && run 120 claude --settings "$WORK/ws.json" -p --output-format json "Reply with exactly: ok" 2>&1 ) > "$WORK/s1.txt"
  grep -oE '"claude-[a-z0-9.-]+"' "$WORK/s1.txt" | sort -u | codeblock
  if grep -q 'haiku' "$WORK/s1.txt"; then result session-settings-model PASS "model trong --settings có hiệu lực"
  else result session-settings-model FAIL "không thấy haiku trong kết quả"; fi

  section "session-empty-auth-token" "ANTHROPIC_AUTH_TOKEN đặt chuỗi rỗng có chiếm chỗ ưu tiên không (mong đợi: lỗi xác thực, không có câu trả lời)."
  ( cd "$P" && ANTHROPIC_AUTH_TOKEN="" run 60 claude -p --output-format json "Reply with exactly: ok" 2>&1 ) | head -5 | codeblock
  result session-empty-auth-token MANUAL "đọc khối trên: lỗi xác thực nghĩa là biến rỗng chiếm chỗ"
fi

# ---------- việc cần làm tay ----------
section "manual" "Những giả định cần đăng nhập thật hoặc phiên tương tác; làm tay rồi ghi kết quả vào docs/verification.md."
cat <<'EOF' | codeblock
1. Pro plan: đăng nhập account Pro, mở /model, ghi danh sách model (bậc deep của gói Pro).
2. Hook trong terminal tích hợp VS Code: chạy claude qua shim, thử lệnh guard-bash phải chặn.
3. claudeMdExcludes: đặt dòng đánh dấu trong ~/.claude/CLAUDE.md, mở workspace, xem /context trước và sau srn sync.
4. Sandbox với pnpm install và Docker trên Fedora 44 và macOS Intel.
5. Codex keyring tách theo CODEX_HOME: đăng nhập hai CODEX_HOME, đăng xuất một, kiểm codex login status ở cả hai.
6. processWrapper bọc phiên agent view dispatch bằng @<repo>; launcher thoát 1 thì Claude Code hiện lý do.
7. crossSessionInbound accept trong --settings đè refuse ở tầng account.
8. advisorModel, effortLevel, CLAUDE_CODE_EXPERIMENTAL_CODE_MODE trong --settings: xem /status.
9. brew upgrade thật trên Mac mini: so đường dẫn hook sau nâng cấp.
10. WIF: claude -p trong job GitHub Actions có ANTHROPIC_FEDERATION_RULE_ID và ANTHROPIC_IDENTITY_TOKEN_FILE.
EOF
result manual MANUAL "10 mục cần làm tay"

# ---------- ghi file ----------
{
  echo "# Kết quả kiểm chứng giả định squadrn-cli"
  echo ""
  echo "Ngày $TODAY, $OS $ARCH, script verify-assumptions.sh$( [ $WITH_SESSION = 1 ] && echo ' --with-session')."
  echo ""
  echo "| Mục | Kết luận | Tóm tắt |"
  echo "|---|---|---|"
  echo "$SUMMARY" | sed '/^$/d'
  cat "$REPORT"
} > "$OUT"
echo ""
echo "Đã ghi $OUT"
