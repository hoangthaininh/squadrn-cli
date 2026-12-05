# Kiểm chứng giả định của shim và launcher trên máy thật

- Ngày: 2026-12-05
- Hệ điều hành: macOS 15.8.3, x86_64
- Claude Code: 2.1.337, cài bằng installer gốc (`~/.local/bin/claude` → `~/.local/share/claude/versions/2.1.337`)
- Codex: codex-cli 0.171.0, cài bằng `npm install -g` dưới nvm (`~/.nvm/versions/node/v26.13.1/bin/codex`)
- squadrn: binary build từ `main` tại `1f79b3d`

Cách dựng: một máy squadrn tạm, đặt bằng `SQUADRN_HOME` trong thư mục scratch. Hồ sơ có workspace `acme` (claude `acme-claude`, codex `acme-codex`, `tier = "fast"`) và `globex` (claude `globex-claude`). Thư mục shim đứng đầu PATH và trỏ tới binary vừa build. Các thư mục account đều mới và chưa đăng nhập, nên không phép thử nào tiêu token. Không đọc file credentials nào. `HOME` và `~/.claude` thật không đổi.

Script `scripts/verify-assumptions.sh` chạy bằng `bash`, vì đặc tả ghi script cần bash. Báo cáo đầy đủ của script nằm ở phụ lục cuối file.

## 1. Shim tìm đúng binary thật với installer gốc, Homebrew, và sau khi tự cập nhật

**Cách kiểm**

- Chạy `sqd which claude` và `claude --version` qua shim.
- So `claude doctor` khi chạy thẳng và khi chạy qua shim.
- Mô phỏng tự cập nhật kiểu installer gốc: liên kết `bin/claude` trỏ sang `versions/<bản mới>` giữa hai lần chạy.

**Kết quả thực tế**

- Installer gốc:
  - shim chọn `~/.local/bin/claude` và chạy đúng `2.1.337`;
  - `claude doctor` cho kết quả giống hệt khi chạy thẳng (`Path: ~/.local/share/claude/versions/2.1.337`, `Auto-updates: enabled`).
- Sau khi đổi liên kết, lần chạy kế tiếp qua shim chạy ngay bản mới. Shim tra PATH ở mọi lần chạy và không lưu đường dẫn nào.
- Homebrew: máy chưa cài cask `claude-code`; chủ dự án chọn bỏ qua phép thử này.
- Chưa có bản cập nhật thật để thử `claude update` qua shim.
- Phát hiện thêm: `claude doctor` trong một thư mục account mới báo `Config install method: unknown`, kèm cảnh báo "Running native installation but config install method is 'unknown'". Thư mục `~/.claude` mặc định báo `native`. Phương thức cài được ghi theo từng `CLAUDE_CONFIG_DIR`.

**Đạt hay không:** Đạt với installer gốc và cơ chế đổi liên kết. Homebrew bỏ qua theo lựa chọn của chủ dự án. Cập nhật thật chưa thử vì chưa có bản mới.

## 2. Claude Code và Codex chạy bình thường khi gọi qua liên kết tên `claude`, `codex`

**Cách kiểm:** trong `ws/acme/api`, chạy qua shim các lệnh `claude --version`, `codex --version`, `claude auth status`, `claude daemon status`, `claude mcp list`, `claude plugin list` và `codex login status`. Mở thêm một phiên nền bằng `claude --bg` (mục 7).

**Kết quả thực tế**

- Mọi lệnh chạy và in đúng output của chính nó:
  - `claude --version`: `2.1.337 (Claude Code)`;
  - `codex --version`: `codex-cli 0.171.0`;
  - `auth status`: `"loggedIn": false`, `"authMethod": "none"`;
  - `codex login status`: `Not logged in`.
- `claude plugin list` liệt kê `squadrn-core@inline` từ `core/<phiên-bản>/plugins`, nghĩa là plugin lõi nạp được qua `CLAUDE_CODE_PLUGIN_DIRS`.
- Phiên nền qua shim khởi động, chạy trong đúng thư mục và dừng ở "Not logged in".

**Đạt hay không:** Đạt.

## 3. Đối số: giữ nguyên với lệnh con không mở phiên, chèn `--settings` và `--setting-sources` ngay sau tên lệnh với lệnh mở phiên; so `agents.toml` với `--help`

**Cách kiểm**

- Script so hai dạng `claude <sub> --help` và `claude --settings f --setting-sources user <sub> --help` cho từng lệnh con, rồi thử cờ đặt sau lệnh con.
- Qua shim, chạy các lệnh không mở phiên ở trên và `claude accept-program`.
- Lệnh mở phiên qua shim: `claude --bg "reply ok"`.
- Với `daemon`, `attach`, `logs`, `stop`, `rm`, `respawn`: chỉ chạy dạng không có cờ đứng trước, hoặc kèm `--help`.
- So mục Commands của `claude --help` và `codex --help` với `internal/compat/agents.toml`.

**Kết quả thực tế**

- Vị trí cờ của Claude 2.1.337 đúng như đặc tả mô tả:
  - `daemon`, `attach`, `logs`, `stop`, `kill`, `rm`, `respawn` mất nghĩa khi có cờ đứng trước: dạng đó in Usage của lệnh gốc, nghĩa là Claude coi chúng là prompt;
  - các lệnh con khác giữ được nghĩa;
  - cờ đặt sau `auth status`, `plugin list`, `mcp list` bị từ chối (`error: unknown option '--settings'`).
- Qua shim, `claude daemon status` in trạng thái daemon thật (`not running`, `sock dir: …`). Shim đã giữ nguyên đối số; nếu chèn cờ trước lệnh con, Claude đã coi `daemon status` là prompt.
- Lệnh mở phiên: phiên nền qua shim khởi động bình thường với `--settings <file> --setting-sources user` đứng trước `--bg`.
- `claude --help` có một lệnh con chưa có trong compat: `accept-program` ("Let Claude Code run a moved or newly installed program, such as git or bwrap"). Nó không mở phiên. Qua shim, nó bị chèn cờ đứng trước, nhưng vẫn chạy đúng ("Nothing to accept."), vì dạng có cờ đứng trước vẫn giữ nghĩa. Dạng có cờ đặt sau bị từ chối. Danh sách non-session trong compat vì vậy thiếu một mục, nhưng hiện chưa gây lỗi.
- `codex --help` 0.171.0 liệt kê nhiều lệnh con chưa có trong compat:
  - `agents`, `app-server`, `remote-control`, `app`, `sandbox`, `debug`, `apply`, `queue`, `archive`, `delete`, `migrate-rollouts`, `migrate-nfs-db`, `unarchive`, `cloud`, `exec-server`, `help`;
  - thêm `exec`, `review`, `resume`, `fork`, là những lệnh mở phiên.

  Codex nhận `-c` ở cả hai vị trí với mọi lệnh con đã thử, nên việc chèn `-c model=…` không làm hỏng lệnh nào.
- Nếu shim coi mọi lệnh con có trong mục Commands là lệnh không mở phiên, như đặc tả mô tả cho cache `--help`, thì `exec`, `review`, `resume`, `fork` sẽ mất `-c model=…` của workspace.
- Mục Commands của `codex --help` có dòng mô tả bị xuống dòng: script đọc nhầm ra các từ `the`, `most`, `working`. Bộ đọc của `sync` phải xử lý được dòng xuống dòng này.
- Codex đã kiểm là 0.171.0, cũ hơn bản 0.173.0 mà đặc tả ghi.

**Đạt hay không:** Đạt một phần.

- Đạt: vị trí cờ, giữ đối số, chèn cờ cho lệnh mở phiên.
- Không đạt: danh sách lệnh con đã lỗi thời so với bản đang cài (Claude thiếu `accept-program`, Codex thiếu nhiều lệnh); và quy tắc cache "mọi lệnh con trong Commands là không mở phiên" sai với Codex.

## 4. Bỏ đặt nhóm biến xác thực, đặt `ANTHROPIC_CONFIG_DIR` theo account, Claude Code tôn trọng `ANTHROPIC_CONFIG_DIR`

**Cách kiểm:** với từng biến, đặt một giá trị giả rồi so `claude auth status` (không gọi mạng, không tiêu token) ở ngoài mọi workspace và trong `acme` qua shim. Biến `ANTHROPIC_CONFIG_DIR` trỏ tới một thư mục có profile `oidc_federation` giả đang active. Script kiểm riêng `ANTHROPIC_CONFIG_DIR` khi không có shim.

**Kết quả thực tế**

| Biến đặt giả | Ngoài workspace | Trong `acme` qua shim |
| --- | --- | --- |
| `ANTHROPIC_API_KEY` | `loggedIn: true`, `api_key` | `loggedIn: false`, `none` |
| `ANTHROPIC_AUTH_TOKEN` | `loggedIn: true`, `oauth_token` | `loggedIn: false`, `none` |
| `CLAUDE_CODE_OAUTH_TOKEN` | `loggedIn: true`, `oauth_token` | `loggedIn: false`, `none` |
| `CLAUDE_CODE_USE_BEDROCK=1` | `third_party`, `bedrock` | `none`, `firstParty` |
| `ANTHROPIC_CONFIG_DIR` (profile OIDC) | `loggedIn: true`, `oauth_token` | `loggedIn: false`, `none` |

- `sqd which claude` liệt kê đủ 13 biến bị bỏ đặt và `ANTHROPIC_CONFIG_DIR=<account>/anthropic`.
- Script: không có profile cho `none`, có profile giả cho `oauth_token`. Claude Code đọc profile theo `ANTHROPIC_CONFIG_DIR`.

**Đạt hay không:** Đạt.

## 5. File `--settings` gộp hay thay thế `permissions.allow` và `sandbox.network.allowedDomains`

**Cách kiểm**

- Tầng account (`acme-claude/settings.json`): `permissions.allow = ["Bash(echo srn-account-layer:*)"]`, `sandbox.enabled = true`, `sandbox.network.allowedDomains = ["srn-account-layer.example.com"]`.
- Tầng workspace (`workspaces/acme/settings.json`, nạp bằng `--settings` qua shim): `permissions.allow = ["Bash(echo srn-workspace-layer:*)"]`, `sandbox.network.allowedDomains = ["srn-workspace-layer.example.com"]`.
- `/permissions` và `/sandbox` là lệnh chạy tại máy, không gọi model, nên chạy được trong account chưa đăng nhập.
- `/permissions`: trong `ws/acme/api`, mở phiên nền qua shim bằng `claude --bg "/permissions"`, rồi đọc màn hình bằng `claude logs <id>`.
- `/sandbox`: mở phiên nền bằng `claude --bg "/sandbox"`, gắn vào phiên bằng `claude attach <id>` trong một pty (cửa sổ 250×200), chuyển sang tab Config bằng phím mũi tên, rồi đọc màn hình.

**Kết quả thực tế**

- Tab Allow của `/permissions` liệt kê cả `Bash(echo srn-account-layer:*)` và `Bash(echo srn-workspace-layer:*)`.
- Tab Config của `/sandbox`: `Hosts allowed: srn-account-layer.example.com, srn-workspace-layer.example.com`.
- Tab Config còn cho thấy file `--settings` của workspace nằm trong "Writes denied" cùng `settings.json` của account. Claude Code coi nó là một nguồn settings và cấm sandbox ghi đè lên nó.
- Ghi chú: một lần thử phiên tương tác (không phải phiên nền) trong account mới đi vào màn hình chọn giao diện và đăng nhập, và mở trình duyệt tới trang đăng nhập. Không có thông tin đăng nhập nào được nhập. Phiên nền bỏ qua bước này.

**Đạt hay không:** Đạt. `--settings` gộp cả `permissions.allow` lẫn `sandbox.network.allowedDomains` với settings của account, không thay thế.

## 6. Shim không gọi lại chính nó khi agent cài qua trình quản lý phiên bản

**Cách kiểm**

- Trên máy chỉ có cách cài npm toàn cục dưới nvm; không có mise, asdf, volta.
- Chạy `codex --version` và `codex login status` qua shim.
- Đọc launcher `@openai/codex/bin/codex.js` để xem nó tìm binary thật thế nào.
- Vòng gọi kiểu mise hay asdf, tức shim của trình quản lý phiên bản đưa lại thư mục shim lên PATH, đã có test `shim_no_recursion_with_version_manager.txtar`.

**Kết quả thực tế**

- Codex qua shim chạy bình thường.
- `codex.js` dựng đường dẫn tuyệt đối tới binary gốc trong `vendor/<triple>/bin/codex`, rồi thay tiến trình bằng `process.execve`. Nó không tra `codex` trên PATH lần nữa, nên không thể quay lại shim.
- nvm chỉ thêm thư mục `bin` của bản node vào PATH và không có shim riêng.
- Claude Code cài bằng installer gốc, không qua trình quản lý phiên bản.

**Đạt hay không:** Đạt với npm toàn cục và nvm. Chưa kiểm với mise, asdf, volta, vì không có trên máy.

## 7. Launcher qua `processWrapper`: phiên nền chạy đúng account của workspace, và bị từ chối khi thư mục thuộc workspace khác

**Cách kiểm**

- Hai account tạm `acme-claude` và `globex-claude`, mỗi account có `settings.json` với `"processWrapper": "<script ghi log>"`. Script ghi log ghi lại thư mục làm việc, đối số, `SQUADRN_WORKSPACE` và `CLAUDE_CONFIG_DIR`, rồi `exec squadrn internal launch "$@"`.
- Đánh dấu tin cậy các thư mục thử trong `.claude.json` của account tạm, vì `claude --bg` từ chối thư mục chưa tin cậy.
- Lần 1: trong `ws/acme/api`, chạy `claude --bg "reply ok"` qua shim.
- Lần 2: mô phỏng dispatch sang workspace khác như `@<repo>` của agent view. Trong `ws/globex`, chạy thẳng binary thật với `SQUADRN_WORKSPACE=acme` và `CLAUDE_CONFIG_DIR` của `acme-claude`: `claude --bg "reply ok"`.
- Account chưa đăng nhập nên phiên dừng ở "Not logged in" và không tiêu token. Sau đó dừng hai phiên và daemon.

**Kết quả thực tế**

- Claude Code gọi launcher cho:
  - background service: `claude daemon run --origin transient --spawned-by {…}`, thư mục làm việc là `$HOME`;
  - từng tiến trình phiên "spare" chờ sẵn: `… --bg-pty-host … -- <launcher> … --bg-spare <claim.sock>` và `… --bg-spare <claim.sock>`, thư mục làm việc là `/tmp/cc-daemon-501/<id>/spare`.

  Mọi lần gọi đều mang `SQUADRN_WORKSPACE=acme` và `CLAUDE_CONFIG_DIR` của `acme-claude`.
- Lần 1: phiên nền nhận một tiến trình spare và chạy trong `ws/acme/api` với account `acme-claude`. Đúng account.
- Lần 2: phiên nền nhận một spare khác và chạy trong `ws/globex` với account `acme-claude`. Launcher chỉ thấy thư mục spare, không thấy `ws/globex`, nên không từ chối. Log không có lần gọi nào với thư mục của phiên, và không có `launch.wrong_workspace`.
- Thư mục của phiên chỉ được gán khi spare được nhận (claim), tức là sau khi launcher đã chạy xong.
- Docs (Corporate launcher): giá trị `processWrapper` là một chuỗi; danh sách đối số nằm trong chuỗi, dạng từ cách nhau bằng dấu cách hoặc mảng JSON viết thành chuỗi. Docs không nói thư mục làm việc của tiến trình được bọc.

**Đạt hay không:** Không đạt.

- Đạt: phiên nền mở trong một workspace chạy với account của workspace đó.
- Không đạt: launcher không thể từ chối phiên vào workspace khác, vì nó không bao giờ thấy thư mục của phiên. INV-10 không thực thi được bằng cách so thư mục làm việc trong launcher.

## Phụ lục: báo cáo của `scripts/verify-assumptions.sh`

Chạy bằng `bash scripts/verify-assumptions.sh`, không tiêu token. Đường dẫn scratch thay bằng `$SCRATCH`.


Ngày 2026-12-05, Darwin x86_64, script verify-assumptions.sh.

| Mục | Kết luận | Tóm tắt |
|---|---|---|
| env | INFO | đã ghi phiên bản công cụ |
| shell-credential-env | PASS | shell sạch |
| claude-subcommand-parsing | INFO | lệnh con mất nghĩa khi có cờ đặt trước: daemon attach logs stop kill rm respawn |
| claude-suffix-flags | INFO | xem bảng; 'unknown option' nghĩa là phải chèn cờ trước lệnh con |
| claude-commands-list | FAIL | lệnh con chưa có trong danh sách: accept-program |
| claude-auth-status-fields | PASS | có trường email, ghim identity bằng JSON được |
| anthropic-config-dir | PASS | Claude Code đọc profile theo ANTHROPIC_CONFIG_DIR |
| daemon-per-config-dir | PASS | mỗi thư mục cấu hình một supervisor |
| doctor-sandbox-glob | INFO | không có cảnh báo glob trên Darwin |
| doctor-unknown-key | INFO | doctor không báo khóa lạ; squadrn tự kiểm tên khóa |
| vscode-process-wrapper | PASS | setting tồn tại |
| codex-config-flag | PASS | -c được nhận ở cả hai vị trí |
| binary-path | INFO | os.Executable không giải liên kết trên Darwin; LookPath vẫn đúng |
| manual | MANUAL | 10 mục cần làm tay |

### env

Thông tin máy (không có hostname).
```text
os:      Darwin x86_64 (15.8.3)
shell:   /bin/zsh / bash 3.2.57(1)-release
claude:  ~/.local/bin/claude 2.1.337 (Claude Code) 
codex:   ~/.nvm/versions/node/v26.13.1/bin/codex codex-cli 0.171.0 
go:      go version go1.27.4 darwin/amd64
brew:    /usr/local
srn:     ~/.local/bin/srn
```

**Kết luận:** INFO — đã ghi phiên bản công cụ


### shell-credential-env

Biến chọn nguồn xác thực đang có trong shell (chỉ in tên). Mỗi biến ở đây sẽ đè lên account của mọi workspace nếu shim không bỏ đặt nó.
```text
(không có)
```

**Kết luận:** PASS — shell sạch


### claude-subcommand-parsing

Với mỗi lệnh con, so hai dạng: `claude <sub> --help` và cờ đặt trước (`claude --settings f --setting-sources user <sub> --help`). Lệnh con 'giữ được' khi dạng cờ-đặt-trước vẫn in Usage của chính nó. Chỉ dùng --help nên không mở phiên.
```text
sub          plain      prefixed  
auth         own        own       
plugin       own        own       
plugins      own        own       
mcp          own        own       
doctor       own        own       
update       own        own       
upgrade      own        own       
install      own        own       
setup-token  own        own       
agents       own        own       
auto-mode    own        own       
import       own        own       
purge        own        own       
gateway      own        own       
ultrareview  own        own       
daemon       own        TOPLEVEL  
attach       own        TOPLEVEL  
logs         own        TOPLEVEL  
stop         own        TOPLEVEL  
kill         own        TOPLEVEL  
rm           own        TOPLEVEL  
respawn      own        TOPLEVEL  
```

**Kết luận:** INFO — lệnh con mất nghĩa khi có cờ đặt trước: daemon attach logs stop kill rm respawn


### claude-suffix-flags

Cờ đặt SAU lệnh con chỉ đọc (auth status, plugin list, mcp list).
```text
auth status --settings f  =>  error: unknown option '--settings'
plugin list --settings f  =>  error: unknown option '--settings'
mcp list --settings f  =>  error: unknown option '--settings'
```

**Kết luận:** INFO — xem bảng; 'unknown option' nghĩa là phải chèn cờ trước lệnh con


### claude-commands-list

Mục Commands trong `claude --help`, để so với danh sách trong internal/compat/agents.toml.
```text
accept-program
agents
attach
auth
auto-mode
doctor
gateway
import
install
logs
mcp
plugin|plugins
purge
respawn
rm
setup-token
stop|kill
ultrareview
update|upgrade
```

**Kết luận:** FAIL — lệnh con chưa có trong danh sách: accept-program


### claude-auth-status-fields

Tên các trường của `claude auth status` (JSON) và nhãn của `--text`, cho từng thư mục cấu hình. Giá trị bị che, trừ authMethod và tên miền email.
```text
### ~/.claude
loggedIn = false
authMethod = "none"
apiProvider = "firstParty"
analyticsDisabled = false
projectsDirectory = (có giá trị)
configDirectory = (có giá trị)
loginExpiresAt = (có giá trị)
consoleProfileSignInOffered = true
-- --text (chỉ nhãn):
Login: (đã che)
Organization: (đã che)
Email: (đã che)
Not logged in. Run claude auth login to authenticate.
```

**Kết luận:** PASS — có trường email, ghim identity bằng JSON được


### anthropic-config-dir

Thư mục cấu hình Anthropic dùng chung (chỉ liệt kê tên profile, không mở thư mục credentials/), và phép thử: Claude Code có đọc profile theo ANTHROPIC_CONFIG_DIR không.
```text
~/.config/anthropic không tồn tại
```
```text
không có profile: "loggedIn":false,"authMethod":"none",
có profile giả:   "loggedIn":true,"authMethod":"oauth_token",
```

**Kết luận:** PASS — Claude Code đọc profile theo ANTHROPIC_CONFIG_DIR


### daemon-per-config-dir

`claude daemon status` với hai thư mục cấu hình tạm.
```text
  sock dir:     /tmp/cc-daemon-501/05ef1269
  sock dir:     /tmp/cc-daemon-501/e9f132bc
                      --any           also stop a transient (non-service) daemon
                      --keep-workers  leave detached sessions running
```

**Kết luận:** PASS — mỗi thư mục cấu hình một supervisor


### doctor-sandbox-glob

`claude doctor` với settings có luật Read(.env*), sandbox bật và một khóa không tồn tại.
```text
```

**Kết luận:** INFO — không có cảnh báo glob trên Darwin


**Kết luận:** INFO — doctor không báo khóa lạ; squadrn tự kiểm tên khóa


### vscode-process-wrapper

Extension Claude Code của VS Code có setting claudeCode.claudeProcessWrapper không (đọc package.json của extension); thư mục khóa IDE (chỉ đếm file, không đọc nội dung).
```text
~/.vscode/extensions/anthropic.claude-code-2.1.326-darwin-x64
"claudeCode.claudeProcessWrapper"
~/.claude/ide: 0 file
```

**Kết luận:** PASS — setting tồn tại


### codex-config-flag

`codex -c key=value` đặt trước và sau lệnh con (chỉ --help và lệnh chỉ đọc), và `codex login status` với CODEX_HOME trống.
```text
login       prefix: Manage login                             | suffix: Manage login
logout      prefix: Remove stored authentication credentials | suffix: Remove stored authentication credentials
mcp         prefix: Manage external MCP servers for Codex    | suffix: Manage external MCP servers for Codex
plugin      prefix: Manage Codex plugins                     | suffix: Manage Codex plugins
features    prefix: Inspect feature flags                    | suffix: Inspect feature flags
completion  prefix: Generate shell completion scripts        | suffix: Generate shell completion scripts
update      prefix: Update Codex to the latest version       | suffix: Update Codex to the latest version
doctor      prefix: Diagnose local Codex installation, confi | suffix: Diagnose local Codex installation, confi
exec        prefix: Run Codex non-interactively              | suffix: Run Codex non-interactively
review      prefix: Run a code review non-interactively      | suffix: Run a code review non-interactively
resume      prefix: Resume a previous interactive session (p | suffix: Resume a previous interactive session (p
--- login status (CODEX_HOME trống):
Not logged in
exit=1
--- Commands:
agents
exec
review
login
logout
mcp
plugin
app-server
remote-control
app
completion
update
doctor
sandbox
debug
apply
working
resume
the
queue
archive
delete
migrate-rollouts
migrate-nfs-db
unarchive
fork
most
cloud
exec-server
features
help
```

**Kết luận:** PASS — -c được nhận ở cả hai vị trí


### binary-path

So os.Executable và exec.LookPath của Go qua liên kết kiểu Homebrew (Cellar/<phiên-bản>), rồi mô phỏng nâng cấp. Cần Go; nếu không có, chỉ ghi bố cục liên kết của một formula Homebrew sẵn có.
```text
os.Executable=<tmp>/p/bin/srnv
exec.LookPath=/var/folders/gb/7y9gmk6958gf2mhp5yx5r6xr0000gn/T/srn-verify.PaiXUw/gobin/p/bin/srnv
sau nâng cấp: os.Executable còn: có; LookPath còn: có
```

**Kết luận:** INFO — os.Executable không giải liên kết trên Darwin; LookPath vẫn đúng


### manual

Những giả định cần đăng nhập thật hoặc phiên tương tác; làm tay rồi ghi kết quả vào docs/verification.md.
```text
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
```

**Kết luận:** MANUAL — 10 mục cần làm tay

