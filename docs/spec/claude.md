# Claude Code

Một phần của [đặc tả squadrn-cli](../spec.md).

## Adapter Claude Code

Mỗi tài khoản Claude là một thư mục `CLAUDE_CONFIG_DIR` riêng; adapter chỉ chạy lệnh `claude` chính thức với biến này đã đặt, và trong thư mục đó chỉ tự ghi `settings.json`, `agents/` và liên kết `ide`. File tầng workspace nằm ngoài thư mục account, trong `~/.local/share/squadrn/workspaces/`.

### Cơ chế từ docs chính thức

- **Đa tài khoản:** mỗi thư mục cấu hình có settings, lịch sử phiên và đăng nhập riêng; trên macOS, mục Keychain được gắn theo thư mục. Ngoại lệ: hai đăng nhập Claude Console không dùng API key không tách được theo thư mục ([Authentication](https://code.claude.com/docs/en/authentication)).
- **Thứ tự xác thực:** ở chế độ `-p`, nếu có `ANTHROPIC_API_KEY` thì key luôn được dùng (cùng trang).
- **Nạp plugin từ biến môi trường:** `CLAUDE_CODE_PLUGIN_DIRS` liệt kê đường dẫn plugin cần nạp cho phiên, giống cờ `--plugin-dir`, từ v2.1.280; settings của dự án không đặt được biến này; một thư mục chứa nhiều plugin được nạp từng thư mục con có `.claude-plugin/plugin.json`, từ v2.1.265 ([Create plugins](https://code.claude.com/docs/en/plugins/create.md)).
- **Subagent:** trường `model` và `effort` trong frontmatter; Explore ở user scope ghi đè bản dựng sẵn; `/tasks` hiện model thật của subagent ([Subagents](https://code.claude.com/docs/en/sub-agents.md)).
- **Chỉ dẫn:** Claude Code đọc AGENTS.md khi không có CLAUDE.md; CLAUDE.md chứa dòng `@AGENTS.md` hoạt động ở mọi phiên ([Memory](https://code.claude.com/docs/en/memory.md)).

### Việc `sqd sync` làm với một tài khoản Claude

1. Ghi plugin lõi nhúng trong binary vào `~/.local/share/squadrn/core/<phiên-bản>/plugins/squadrn-core`, sinh `hooks.json` với đường dẫn tuyệt đối tới binary; đường dẫn này, cũng như trong processWrapper và apiKeyHelper, là đường dẫn ổn định tìm thấy trên PATH (exec.LookPath), không giải liên kết tượng trưng, vì Homebrew đặt binary thật trong thư mục Cellar theo phiên bản và xóa nó khi nâng cấp: ghi đường dẫn đã giải liên kết làm mọi hook và launcher hỏng sau brew upgrade, và Claude Code từ chối khởi động phiên nền khi launcher không chạy được; giữ thư mục của phiên bản liền trước để quay về được, dọn các bản cũ hơn.
2. Sinh subagent theo gói vào `agents/` của account: `Explore` dùng bậc `fast` và effort thấp. Subagent nằm ở đây thay vì trong plugin vì model phụ thuộc gói của từng account.
3. Gộp các khóa an toàn do công cụ quản lý vào `settings.json` của account: quy tắc chặn, khóa chế độ bỏ qua quyền, bật sandbox, `claudeMdExcludes`, `apiKeyHelper` cho account `api-key`. Mỗi khóa được ghi vào manifest; khóa người dùng tự đặt không bao giờ bị chạm. Với mỗi workspace dùng account này, sinh file tầng workspace theo mục Cấu hình agent theo workspace. Tạo liên kết ide trong thư mục account trỏ tới \~/.claude/ide, vì Claude Code ghi file khóa IDE vào $CLAUDE\_CONFIG\_DIR/ide còn plugin IDE luôn tìm ở \~/.claude/ide; thiếu liên kết này, kết nối giữa Claude Code và IDE (xem diff, /ide) hỏng với mọi account. Account có `own_setup` không có `claudeMdExcludes`; `sync` liên kết `skills`, `commands`, `output-styles`, `rules`, `CLAUDE.md` và từng mục của `agents` trong `~/.claude` vào thư mục account (ADR-0076).

`CLAUDE_CONFIG_DIR` và `CLAUDE_CODE_PLUGIN_DIRS` không được ghi vào file nào: shim đặt chúng lúc agent khởi chạy.

Subagent `Explore` sinh cho account gói Team, bậc `fast` là `haiku`. Danh tính của subagent lấy từ trường `name`, không từ tên file; `disallowedTools` giữ nó chỉ đọc như bản dựng sẵn, vốn không có Edit, Write và NotebookEdit ([Subagents](https://code.claude.com/docs/en/sub-agents.md), ADR-0020):

```markdown
---
name: Explore
description: Read-only codebase explorer. Use to find files, trace code paths and gather evidence before changes are proposed.
model: haiku
effort: low
disallowedTools: Edit, Write, NotebookEdit
---

Do not edit files. Trace the real execution path and cite files and symbols.
```

Plugin không được cài vào thư mục account, nên thiết kế không phụ thuộc việc user scope có tôn trọng `CLAUDE_CONFIG_DIR` hay không, và phiên bản plugin luôn khớp phiên bản của binary đang chạy shim.

### Cấu hình nền

Mặc định của Claude Code an toàn nhưng viết cho người dùng bất kỳ; cấu hình nền dưới đây viết riêng cho dev TypeScript full-stack. Nguyên tắc phân loại theo docs: CLAUDE.md, prompt và skill là chỉ dẫn *không tất định*, model đọc rồi tự quyết; hook, quy tắc chặn và thiết lập quản lý là *tất định*, Claude Code luôn thực thi ([Best practices](https://code.claude.com/docs/en/best-practices.md)). Điều gì không được phép có ngoại lệ thì phải nằm ở loại thứ hai.

| Mảng | Mặc định | squadrn áp | Lý do |
| --- | --- | --- | --- |
| Chế độ quyền, tương tác | Auto mode từ v2.1.283 | Giữ auto mode | Bộ phân loại riêng xét từng hành động, chỉ chặn thứ có rủi ro |
| Chế độ quyền, không người | Hỏi khi cần duyệt | `--permission-mode dontAsk` kèm `--allowedTools` | `dontAsk` tự từ chối mọi lệnh lẽ ra phải hỏi; chỉ công cụ được cho phép trước mới chạy ([Permissions](https://code.claude.com/docs/en/permissions)) |
| Chế độ bỏ qua quyền | Dùng được | Tầng account: `permissions.disableBypassPermissionsMode = "disable"` | Docs khuyên chỉ dùng `bypassPermissions` trong container hoặc VM |
| Danh sách cho phép | Trống | Tầng workspace: preset của các toolchain, cộng `agent.allow` | Lệnh vô hại chạy hằng phút không cần hỏi, đúng với công cụ thật của từng dự án; `git status`, `git diff`, `git log` đã thuộc bộ lệnh chỉ đọc có sẵn |
| Danh sách chặn | Trống | Tầng account: `Read(.env*)`, `Read(*.pem)`, `Read(*.key)`, `Bash(git push --force *)`, `Bash(git push -f *)`, `Bash(* internal secret-resolve *)` (ADR-0029), và file đăng nhập của mọi account của squadrn: `Read(<data>/accounts/**/.credentials.json)`, `Read(<data>/accounts/codex/**/auth.json)` (ADR-0088) | Chặn `Read` cũng chặn `Edit`, `Write` trên cùng đường dẫn, và giấu file khỏi lệnh trong sandbox; quy tắc Bash chỉ khớp đúng dạng lệnh nên là lớp chống nhầm |
| Sandbox | Tắt | Tầng account bật `sandbox.enabled`; tầng workspace đặt `sandbox.network.allowedDomains` theo preset và `agent.domains` | Cô lập hệ thống tệp và mạng ở mức hệ điều hành. Tên miền đúng với dự án để người dùng không phải tắt sandbox. Trên Linux cần `bubblewrap` và `socat` ([Sandboxing](https://code.claude.com/docs/en/sandboxing)). Từ Claude Code 2.1.341, lệnh trong sandbox không đọc được login đã lưu (`~/.ssh`, `~/.aws`, `~/.config/gcloud`…); squadrn giữ mặc định này, người dùng tự mở từng đường dẫn bằng `sandbox.filesystem.allowRead` trong `settings.json` của account ([Bash sandboxing reference](https://code.claude.com/docs/en/sandbox-reference.md), "Credentials hidden by default") |
| File chỉ dẫn cá nhân | Nạp | Tầng account: `claudeMdExcludes` với đường dẫn tuyệt đối của `~/.claude/CLAUDE.md` và `~/.claude/rules/**` | Chặn file chỉ dẫn cá nhân lọt vào workspace của khách hàng |
| Model phiên chính | Mặc định của gói | Tầng workspace: `agent.model`, hoặc model của `agent.tier`; cùng `agent.effort` và `agent.advisor` nếu đặt | Người dùng vẫn đổi được trong phiên bằng `/model` |
| MCP | Không có | Chỉ khai báo trong subagent cần nó | Không đưa mô tả công cụ vào context chính |
| Code intelligence, statusline | Không có | Code intelligence khuyến nghị trong README; `sync` đề nghị khóa `statusLine` chạy `sqd statusline` (workspace, account, hạn mức 5h và 7d), không ghi đè statusLine của người dùng (ADR-0039) | Số đo hạn mức chỉ có từ statusline |

**Hook trong plugin lõi.** Năm hook, đều là lệnh `squadrn internal hook <tên>` viết bằng Go, đọc JSON từ stdin. Tên theo mẫu `<vai-trò>-<đối-tượng>`: `guard` chặn một hành động, `gate` chặn việc kết thúc, `notify` báo cho người dùng mà không đổi gì của phiên, `track` ghi lại phiên đang làm gì. Định dạng mã và quy tắc riêng của từng framework, như bảo vệ thư mục migration, thuộc settings của từng dự án, không thuộc plugin lõi.

| Sự kiện | Hook | Việc làm |
| --- | --- | --- |
| `PreToolUse` trên `Bash` | `guard-bash` | Chặn lệnh phá hủy (xóa đệ quy `/` hoặc `~`, force push, tải về rồi đưa thẳng vào shell) bằng mã thoát 2, kèm lý do. Ở mức `full`, lệnh có `dangerouslyDisableSandbox` mà một preset trong `toolchains` cho phép thì trả `permissionDecision: "ask"` với `hook.bash.leaves_sandbox`: quy tắc cho phép trả lời luôn câu hỏi ra ngoài sandbox, trong khi Claude sửa được thứ lệnh đó chạy. Không chắc là workspace nào thì xét preset của mọi toolchain (ADR-0088). Lệnh của chính squadrn mà duyệt thay đổi của hồ sơ (`sync --yes` khi hồ sơ khác bản đã duyệt, `profile pull --yes`, `init --profile --yes`, mọi lệnh có `--commit`) cũng trả `ask`, kèm thay đổi đó (`hook.approves`); Codex chưa hỗ trợ `ask` và sẽ chạy lệnh, nên ở đó hook chặn. Lệnh người dùng gõ sau `!` không qua hook (ADR-0089) |
| `Stop` | `gate-typecheck` | Trả Claude về làm tiếp khi lệnh gate của workspace còn lỗi, tối đa ba lần cho một prompt và không hai lần cho cùng một lỗi (so output đã bỏ chữ số); sau đó, hay khi lệnh không chạy được hoặc quá giờ, cho dừng và báo người dùng bằng `systemMessage`. Số lần và kết quả nằm trong bản ghi của phiên; không có bản ghi thì chỉ trả về một lần. Đợi khi subagent hay workflow còn chạy nền. Lệnh chạy trong hộp `bwrap` trên Linux (ADR-0090) |
| `StopFailure` với matcher `rate_limit` và các lỗi của account | `notify-limit` | Với `oauth_org_not_allowed`, `account_on_hold`, `billing_error`, `authentication_failed`: ghi account là bị từ chối, không in gì. Với `rate_limit` khi số đo không quá 30 phút còn dưới 90% ở mọi cửa sổ: máy chủ bận, chỉ thông báo (ADR-0086). Còn lại: đánh dấu account của phiên `limited` trong kho số đo tới giờ reset của cửa sổ đầy (không rõ thì tối đa 5 giờ), trả `terminalSequence` là thông báo desktop theo terminal (OSC 99 Kitty, OSC 777 Ghostty và Warp, OSC 9 iTerm2, WezTerm và Windows Terminal, BEL nơi khác) nêu account tiếp theo của pool theo quy tắc xếp hạng; không chạy `async` vì `terminalSequence` cần thế; luôn thoát 0, không đổi account hay mở lại phiên (ADR-0046) |
| `SessionStart`, `UserPromptSubmit`, `PostToolUse`, `Notification` (`permission_prompt`, `idle_prompt`, `elicitation_dialog`, `elicitation_url_dialog`), `Stop`, `StopFailure`, `Interrupt`, `SessionEnd` | `track-session` | Ghi trạng thái phiên (`working`, `waiting`, `idle`, `limited`, `failed`, `ended`) vào `~/.local/state/squadrn/sessions/<session_id>.json`, chỉ khi `session_id` là UUID và phiên chạy trên account của squadrn; không lưu prompt, tin nhắn hay đầu vào công cụ; lưu tên phiên (`session_title`) và địa chỉ hộp thư từ `CLAUDE_CODE_MESSAGING_SOCKET` ở `SessionStart` và `UserPromptSubmit`, không bao giờ lưu `CLAUDE_CODE_MESSAGING_TOKEN` (ADR-0082); chạy `async`, trừ `SessionEnd` chạy thường với timeout 5 giây; không in gì, luôn thoát 0; thiếu binary thì thoát 0 im lặng (ADR-0047); `SessionStart` do compact không đổi trạng thái, `PostToolUse` ngoài subagent đưa `idle` về `working` (ADR-0057); `Interrupt` (người dùng nhấn Esc) đưa về `idle`, có từ Claude Code 2.1.335, bản cũ hơn bỏ qua tên sự kiện này ([Hooks](https://code.claude.com/docs/en/hooks.md), mục Interrupt) |
| `UserPromptSubmit` | `guard-workspace` | Chặn mọi prompt của phiên chạy trong thư mục thuộc workspace khác workspace của phiên, bằng mã thoát 2 với lý do `launch.wrong_workspace` (INV-10, ADR-0016) |
| `SessionStart` | `note-peers` | Không thuộc plugin lõi: `sync` chỉ ghi vào file tầng workspace có `cross_session`. In cho Claude ba câu `hook.peers.scope`, `hook.peers.how` và `hook.peers.address`: phiên của workspace trên account khác thì tìm bằng `sqd ps --peers`; không đọc gì, luôn thoát 0 (ADR-0082) |

Ba dòng "Chế độ bỏ qua quyền", "Danh sách chặn", "Sandbox" và hook `guard-bash` là của mức `safety = "full"`; workspace đặt `basic` hoặc `off` thì bớt đi (ADR-0080, mục Cấu hình agent theo workspace).

Hook là lưới an toàn chống thao tác nhầm, không phải ranh giới bảo mật: một lệnh cố tình né mẫu (qua biến, `bash -c`, script trung gian) vẫn có thể lọt. Sandbox và quy tắc chặn của Claude Code giảm thiệt hại nhưng docs của họ nói rõ sandbox cũng không phải ranh giới bảo mật; ranh giới thật nằm ngoài máy, như bảo vệ nhánh phía server, hay ở một user hoặc máy riêng (ADR-0088). `gate-typecheck` chỉ chạy `[workspace.<tên>.gate].command`, không có thì không chạy gì (ADR-0029); với monorepo lớn, nên chỉ định lệnh typecheck theo package thay vì toàn repo, vì cổng chạy ở mọi lượt. Toàn bộ test để CI lo.

**CLAUDE.md và rules.** CLAUDE.md chỉ chứa thứ Claude không tự suy ra được từ code: lệnh test, typecheck, lint, cách chạy một file test, quy ước nhánh và PR, các bẫy riêng của dự án, và một dòng dặn giữ danh sách file đã sửa cùng lệnh test khi nén context. Quy ước riêng backend và frontend đặt trong `.claude/rules/` với `paths` (ví dụ `apps/api/**` cho NestJS, `apps/web/**` cho Next.js), chỉ nạp khi Claude chạm tới file khớp.

**Subagent và skill.**

| Thành phần | Cấu hình | Lý do |
| --- | --- | --- |
| Review | Lệnh `/code-review` có sẵn của Claude Code: chạy như subagent nền với context riêng, tuân `CLAUDE.md`, `--fix` để áp phát hiện, effort `low` khi chỉ muốn phát hiện chắc chắn nhất; trên Opus từ 5.5 và Fable dưới effort `max`, nó ẩn nit và lỗi có sẵn trừ khi thêm `--include-nits --include-pre-existing` (cả trong `claude -p` từ v2.1.347) | Có trên mọi gói và chạy được trong `claude -p` ([Review locally](https://code.claude.com/docs/en/code-review-local)); squadrn không viết reviewer riêng để khỏi phải bảo trì |
| `Explore` (ghi đè) | Bậc `fast`, effort thấp, sinh theo gói của account | Đọc mã rẻ, đúng với gói |
| Skill `handoff`, `commit-message` | Trong plugin lõi | Hai quy trình Claude Code chưa có sẵn |

Khi review, vài phát hiện chắc chắn có giá trị hơn nhiều phát hiện: reviewer được giao tìm lỗi gần như luôn tìm ra "lỗi", kể cả khi code ổn, và đuổi theo mọi phát hiện dẫn tới phức tạp hóa ([Best practices](https://code.claude.com/docs/en/best-practices.md)). Playbook vì vậy dùng `/code-review low` khi chỉ cần lỗi chắc chắn, và chỉ sửa phát hiện ảnh hưởng tính đúng. `/code-review ultra` gửi mã lên cloud, kể cả thay đổi chưa commit, nên không dùng cho workspace mà thỏa thuận dữ liệu không cho phép.

### Ma trận khai thác Claude Code

Mục tiêu không phải bật mọi tính năng, mà là mọi tính năng đều được xét có chủ đích. Bảng dưới đi qua toàn bộ các nhóm trong chỉ mục docs chính thức (`code.claude.com/docs/llms.txt`) và ghi quyết định cho từng nhóm. Khi Claude Code ra tính năng mới, `tools/docscheck` báo trang mới và bảng này được cập nhật.

| Nhóm | Tính năng | Quyết định | Trong squadrn |
| --- | --- | --- | --- |
| Danh tính | Nhiều account qua `CLAUDE_CONFIG_DIR`; `claude auth login`, `logout`, `status` | Lõi | Shim, launcher, ghim `identity` |
| Danh tính | Phiên nền, agent view, Remote Control, agent team | Dùng, có rào | Launcher qua `processWrapper` giữ đúng account; hook `guard-workspace` chặn phiên vào workspace khác (INV-10, ADR-0016) |
| Danh tính | Nhắn tin giữa các phiên | Tắt mặc định | Tầng account từ chối nhận; mở theo workspace |
| Danh tính | Deep link `claude-cli://` | Hạn chế | `disableDeepLinkRegistration` |
| Cấu hình | Settings tầng user và `--settings`; quyền, sandbox, auto mode | Lõi | Tầng account và tầng workspace |
| Cấu hình | Managed settings, server-managed settings | Tôn trọng, không ghi | `doctor` báo khi managed settings tắt plugin dir hoặc launcher |
| Cấu hình | CLAUDE.md, AGENTS.md, rules, auto memory | Dùng | Chặn chỉ dẫn cá nhân; auto memory nằm trong thư mục account nên tự tách theo account |
| Model | Bí danh, `best`, `opusplan`, effort | Theo workspace | `agent.model`, `agent.tier`, `agent.effort` |
| Model | Advisor tool | Theo workspace, tùy chọn; Claude Code tắt từ 2027-01-05 | `agent.advisor`, có cảnh báo (ADR-0060) |
| Model | Code Mode | Theo workspace, tắt mặc định | `agent.code_mode` |
| Model | Fast mode | Người dùng tự bật | Không quản lý, vì tốn hạn mức hơn |
| Model | Prompt caching | Hướng dẫn | Đổi model giữa phiên làm mất cache; ưu tiên `opusplan` thay vì `/model` liên tục |
| Mở rộng | Plugin nạp từ biến môi trường | Lõi | `squadrn-core` qua `CLAUDE_CODE_PLUGIN_DIRS` |
| Mở rộng | Hook, skill, subagent | Dùng tối thiểu | Ba hook, hai skill, ghi đè `Explore` |
| Mở rộng | Lệnh có sẵn `/code-review`, `/simplify`, `/verify` | Dùng thay cho bản tự viết | Playbook và quy trình review |
| Mở rộng | `claude plugin eval`, đo chi phí plugin | Dùng | Bộ eval bốn ca; đo token plugin lõi mỗi bản phát hành |
| Mở rộng | Mod | Không dùng ở 1.0 | Ứng viên sau 1.0 cho dòng hiển thị account |
| Mở rộng | MCP, channels | Theo dự án | CLI trước; MCP khai báo trong subagent cần nó |
| Mở rộng | Code intelligence, statusline, output style, phím tắt | Khuyến nghị; statusline do `sync` đề nghị | `sqd statusline` hiện account và hạn mức, `sync` thêm khóa `statusLine` khi account chưa có (ADR-0039) |
| Song song | Subagent, worktree, dynamic workflow, `/goal`, `/loop` | Dùng nguyên bản | Launcher và quy tắc worktree giữ đúng account |
| Tự động | `claude -p`, Agent SDK, GitHub Actions, GitLab CI | Làn tự động | `sqd run`, `--setting-sources user`, WIF |
| Đám mây | Phiên cloud, Projects, scheduled task trên cloud, Code Review service, PR Steward, Approvals, ultrareview | Ngoài phạm vi | Chạy trên hạ tầng Anthropic và đưa mã lên cloud; người dùng tự quyết theo thỏa thuận khách hàng |
| Ứng dụng | Desktop app, web, mobile, extension IDE | Ngoài phạm vi shim | Không đi qua PATH; `sqd ide` cho VS Code; README hướng dẫn chọn account trong app |
| Quan sát | `/usage`, `/context`, `/doctor`, `/status` | Dùng | `doctor` hướng dẫn kiểm tra trong phiên |
| Quan sát | OpenTelemetry | Sau 1.0 | Gắn thuộc tính workspace để tách mức dùng theo khách hàng |
| Bảo mật | Plugin security-guidance, Claude Security | Khuyến nghị theo dự án | Cài trong repo dự án khách hàng khi phù hợp |

### Điểm mở rộng và hợp đồng ổn định

| Điểm mở rộng | Cách mở rộng | Phạm vi thay đổi |
| --- | --- | --- |
| Agent mới | Package mới cài giao diện `Adapter`, thêm liên kết shim cùng tên, mục trong `internal/compat/agents.toml` và `tools/docscheck/docs.toml`, test hợp đồng | Không sửa shim, sync hay doctor |
| Toolchain mới | Thêm một bảng trong `internal/compat/toolchains.toml` và một test | Chỉ dữ liệu |
| Khóa cấu hình workspace mới | Thêm trường vào `AgentConfig`, ánh xạ sang khóa settings, cập nhật JSON Schema | Schema hồ sơ tăng phiên bản phụ |
| Hook mới | Thêm vào plugin lõi kèm một ca eval | Plugin lõi đi theo phiên bản binary |
| Backend bí mật mới | Cài giao diện `Resolver` | Không sửa nơi gọi |

Hợp đồng công khai theo SemVer từ bản 1.0: tên lệnh và cờ, output `--json`, mã lỗi, schema hồ sơ, đường dẫn trên đĩa. Không cam kết ổn định: lệnh `internal`, package Go, nội dung plugin lõi.

### Kiểm chứng

`doctor` không bao giờ tiêu token. Trong môi trường của từng workspace, nó chạy `claude --version`; `claude auth status`, lệnh trả JSON và thoát mã 0 khi đã đăng nhập, 1 khi chưa, để so phương thức với `auth` trong hồ sơ: `authMethod` là `claude.ai` thì ứng với `subscription`, `api_key` hay `api_key_helper` thì `api-key`, còn `oauth_token` đến từ cả token của `setup-token` lẫn WIF (kiểm trên 2.1.337), nên ứng với `wif` hay `oauth-token` khi account khai báo kiểu đó và `subscription` trong các trường hợp còn lại; `third_party` và giá trị lạ không ứng với `auth` nào ([CLI reference](https://code.claude.com/docs/en/cli-reference.md), dòng `claude auth status`; ADR-0020); và `claude plugin list --json`, nơi plugin nạp từ `CLAUDE_CODE_PLUGIN_DIRS` hiện với hậu tố `@inline` ([Plugin loading](https://code.claude.com/docs/en/plugins/loading)). Trên Linux, nó kiểm `bubblewrap` và `socat`. Nó kiểm thêm: processWrapper trong settings của account trỏ đúng tới squadrn và launcher chạy thử được; email trong claude auth status khớp identity của account; liên kết ide tồn tại; phiên bản Claude Code đủ cho các khóa workspace đang bật (Code Mode cần v2.1.323). Khi tên tổ chức trong claude auth status khác client của workspace, nó in một dòng mức info, không phải cảnh báo hay lỗi (mục Account và workspace). Nó cảnh báo khi shell có một biến chọn nguồn xác thực mà shim bỏ đặt (mục Shim), khi `~/.config/anthropic` có profile đang active, và nhắc lại cảnh báo về mẫu glob trong sandbox mà `claude doctor` in trên Linux. Nó cũng cảnh báo nếu `~/.claude/CLAUDE.md` hoặc `~/.claude/rules/` tồn tại mà chưa nằm trong `claudeMdExcludes`. Hai kiểm tra cần phiên tương tác được in ra để người dùng tự chạy: `/context` (file chỉ dẫn đã nạp) và `/tasks` (model của subagent đang chạy).

Từ `claude auth status`, doctor còn đọc hai trường ([CLI reference](https://code.claude.com/docs/en/cli-reference.md), dòng `claude auth status`; ADR-0023): `configDirectory` (v2.1.268 trở lên) phải là thư mục của account, khác thì `auth.wrong_config_dir`; `loginExpiresAt` (v2.1.318 trở lên, ngày hoặc null) còn dưới 7 ngày thì cảnh báo `auth.expiring`. Với account `oauth-token`, lệnh nhận mọi giá trị mà không kiểm (2.1.352), nên doctor gọi nó với một chuỗi giữ chỗ thay cho token, chỉ để biết nguồn nào thắng, và in `doctor.account_token`; thiếu token là `auth.token_missing`; ngày hết hạn lấy từ `secret_expires`, trước đó 30 ngày là `auth.token_expiring`, sau đó là `auth.token_ended`; gọi lần nữa không có token mà vẫn thấy `claude.ai` thì `auth.stored_login` (ADR-0078). Bản cũ không có hai trường này thì bỏ qua hai kiểm tra. Bí mật chỉ được kiểm có tồn tại, không bao giờ được giải: `pass:` kiểm file `.gpg`, `keychain:` chạy `security find-generic-password` không có `-w`, `env:` kiểm biến khác rỗng, `op:` in dòng info trỏ tới `sqd secret check`. Managed settings tắt thư mục plugin được phát hiện qua hệ quả: `squadrn-core@inline` không có hoặc không bật trong `claude plugin list --json` thì `plugin.not_loaded`. Mỗi lệnh doctor chạy có hạn 2 giây trong nhóm tiến trình riêng, các lệnh chạy song song, cả lần chạy bị cắt ở 2,7 giây.

Một rủi ro cách ly đã được tính đến: Claude Code tìm CLAUDE.md ở mọi thư mục tổ tiên của thư mục làm việc, nên với workspace nằm dưới thư mục home, `~/.claude/CLAUDE.md` có thể được nạp như file của thư mục tổ tiên dù `CLAUDE_CONFIG_DIR` trỏ chỗ khác. `sync` vì vậy ghi `claudeMdExcludes` với đường dẫn tuyệt đối, không dùng `~` vì giá trị này không được mở rộng. Hành vi này đến từ báo cáo cộng đồng và nằm trong danh sách xác minh.

## Nội dung plugin lõi

Plugin `squadrn-core` nhỏ có chủ đích: ba hook và hai skill. Thứ gì Claude Code đã có sẵn, như review với `/code-review`, thì dùng bản có sẵn. Mọi thứ gắn với dự án hay khách hàng thuộc repo dự án hoặc marketplace plugin của team, không thuộc plugin này.

```text
internal/assets/plugins/squadrn-core/
  .claude-plugin/plugin.json
  hooks/hooks.json.tmpl        # shim (khi giải nén) và sync thay {{.Binary}} bằng đường dẫn tuyệt đối, ghi ra hooks.json
  skills/handoff/SKILL.md
  skills/commit-message/SKILL.md
  evals/                       # bộ eval, không nhúng vào binary
```

### Mẫu `hooks.json`

```json
{
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash", "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || { echo {{.Missing}} >&2; exit 2; }; exec {{.Binary}} internal hook guard-bash" }] }
    ],
    "PostToolUse": [
      { "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || exit 0; exec {{.Binary}} internal hook track-session", "async": true, "timeout": 10 }] }
    ],
    "Notification": [
      { "matcher": "permission_prompt|idle_prompt|elicitation_dialog|elicitation_url_dialog", "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || exit 0; exec {{.Binary}} internal hook track-session", "async": true, "timeout": 10 }] }
    ],
    "SessionStart": [
      { "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || exit 0; exec {{.Binary}} internal hook track-session", "async": true, "timeout": 10 }] }
    ],
    "SessionEnd": [
      { "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || exit 0; exec {{.Binary}} internal hook track-session", "timeout": 5 }] }
    ],
    "StopFailure": [
      { "matcher": "rate_limit|oauth_org_not_allowed|account_on_hold|billing_error|authentication_failed", "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || { echo {{.Missing}} >&2; exit 0; }; exec {{.Binary}} internal hook notify-limit", "timeout": 10 }] },
      { "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || exit 0; exec {{.Binary}} internal hook track-session", "async": true, "timeout": 10 }] }
    ],
    "Stop": [
      { "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || { echo {{.Missing}} >&2; exit 0; }; exec {{.Binary}} internal hook gate-typecheck", "timeout": 180 }] },
      { "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || exit 0; exec {{.Binary}} internal hook track-session", "async": true, "timeout": 10 }] }
    ],
    "Interrupt": [
      { "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || exit 0; exec {{.Binary}} internal hook track-session", "async": true, "timeout": 10 }] }
    ],
    "UserPromptSubmit": [
      { "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || { echo {{.Missing}} >&2; exit 2; }; exec {{.Binary}} internal hook guard-workspace" }] },
      { "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || exit 0; exec {{.Binary}} internal hook track-session", "async": true, "timeout": 10 }] }
    ]
  }
}
```

`{{.Binary}}` được thay bằng đường dẫn tuyệt đối đã được quote cho shell và thoát cho chuỗi JSON, nên đường dẫn có dấu cách hay dấu nháy vẫn chạy đúng. Mỗi lệnh hook kiểm binary chạy được trước (`[ -x <binary> ] || { echo <lý do> >&2; exit 2; }; exec <binary> ...`): Claude Code 2.1.337 cho prompt đi qua khi hook thoát 2 với câu `No such file or directory` của shell, nên lệnh in câu `hook.binary_missing` của squadrn thay vào (ADR-0017). Riêng hook Stop thoát 0 sau câu đó: với Stop, mã 2 nghĩa là bắt Claude làm tiếp, nên binary mất sẽ giữ phiên chạy mãi (ADR-0029). `timeout` của hook Stop cố định 180 giây vì file này dùng chung cho mọi workspace; thời hạn riêng của từng workspace là thời hạn của lệnh gate (ADR-0022). File mẫu mang đuôi `.tmpl` để Claude Code không bao giờ đọc nhầm bản chưa thay.

### Quy tắc của `guard-bash`

`guard-bash` không dùng biểu thức chính quy trên cả chuỗi lệnh. Nó phân tích lệnh thành cây cú pháp shell bằng `mvdan.cc/sh/v3/syntax`, duyệt mọi lệnh đơn kể cả trong đường ống, subshell, hàm và thay thế lệnh, bóc các lệnh bọc (`sudo`, `doas`, `env`, `command`, `builtin`, `timeout`, `nohup`, `nice`, `exec`, `xargs`, `stdbuf`, `setsid`, `caffeinate`, `busybox`), và phân tích tiếp chuỗi đối số của `-c` của mọi shell (`sh`, `bash`, `zsh`, `dash`, `ksh`, `mksh`, `ash`), `env -S`, đối số literal của `eval`, cùng here-document và here-string đưa vào shell, kể cả `source /dev/stdin`. Tên lệnh so theo tên gốc sau khi bỏ quote và dấu `\` (`/bin/rm`, `\rm`, `$'\x72m'` đều là `rm`); brace được mở như bash, tối đa 64 từ. Lệnh xét là `tool_input.command` bất kể tên công cụ, vì matcher `Bash` cũng khớp lệnh của Monitor ([Hooks](https://code.claude.com/docs/en/hooks.md), mục Matcher patterns) (ADR-0022).

| Lệnh | Điều kiện chặn | Lý do in ra cho Claude |
| --- | --- | --- |
| `rm` | Có cờ đệ quy (`-r`, `-R`, `--recursive` hay dạng viết tắt như `--rec`, kể cả gộp như `-rf`) và một mục tiêu, sau khi bỏ `/*` hay `/.*` (ADR-0056) và `/` ở cuối, là `/`, `~`, `$HOME`, `${HOME}` hay một dạng luôn ra `$HOME` khi biến này có (`${HOME:?}`, `${HOME?…}`, `${HOME:-…}`, `${HOME-…}`, `${HOME:=…}`, `${HOME=…}`, ADR-0029), hoặc là `*` trần; vậy `/*`, `~/`, `~/*`, `~/*/`, `~/.*`, `$HOME/*` và `//` đều khớp, còn `'*'` hay `"~"` có quote thì không | recursive delete of a root, home or wildcard target |
| `rm` | Có cờ đệ quy và một mục tiêu là thư mục `.git` hay thư mục cha (`..`, `../*`) (ADR-0075) | recursive delete of a .git folder or a parent folder |
| `terraform`, `tofu`, `terragrunt`, `pulumi`, `cdk` | Lệnh con `destroy` ở bất kỳ vị trí nào (`pulumi --stack prod destroy`, `terragrunt run-all destroy`), `destroy-all` của terragrunt, `down` của pulumi, hay `apply -destroy`, cả khi chạy qua `npx`, `npm`, `pnpm`, `yarn`, `bun`; `plan -destroy` và `-help` được qua (ADR-0075) | destroying infrastructure |
| `git push` | Có `--force` hay `-f` (kể cả gộp như `-fu`), dù có `--force-with-lease`, vì lease chỉ giữ các ref nó nêu còn `--force` áp cho mọi ref; hoặc một refspec bắt đầu bằng `+` mà không có `--force-with-lease`; hoặc `-c remote.<tên>.push=+…` (ADR-0036) | force push; use --force-with-lease |
| `git push` | Có `--mirror`, `--prune`; hoặc `--delete`, `-d` hay refspec `:<nhánh>` sau remote, kể cả khi có `--force-with-lease` (ADR-0029), trừ khi mọi tên đều là nhánh của riêng mình: tên biết trước, không có glob, không phải tag, nhánh phát hành hay nhánh dùng chung như `main`, `develop`, `staging` (ADR-0075); hoặc `-c remote.<tên>.mirror=true`, `-c remote.<tên>.push=:<nhánh>` (ADR-0036) | deleting a shared branch or a tag, or mirroring, with git push |
| `mkfs`, `mkfs.*` | Luôn chặn | formatting a filesystem |
| `dd` | Có đối số `of=/dev/...`, trừ `/dev/null`, `/dev/stdout`, `/dev/stderr`, `/dev/tty`, `/dev/fd/N` | writing directly to a device |
| `sh`, `bash`, `zsh`, `dash`, `ksh`, `mksh`, `ash`, `source`, `.`, `eval` | Shell nhận script từ đường ống có `curl` hoặc `wget`, hay đọc nó từ `/dev/stdin`; hoặc nhận process substitution tải về (`bash <(curl …)`, `source <(curl …)`), here-string tải về (`source /dev/stdin <<< "$(curl …)"`), hoặc chuỗi `-c` dựng từ lệnh tải về (`bash -c "$(curl …)"`); hoặc `eval` một đối số dựng từ lệnh tải về (`eval "$(curl …)"`, ADR-0036) | piping a download into a shell |
| `chmod`, `chown` | Có `-R` và mục tiêu là `/` | changing ownership or mode of the whole filesystem |
| `printenv`, `env`, `export -p`, `export`, `set`, `declare`, `typeset`, `ps` | Không có đối số; `env` chỉ có tuỳ chọn và phép gán mà không có lệnh cũng tính, trừ khi có `-i`; `declare` và `typeset` không nêu tên biến nào, trần hay với `-p` hoặc `-x`; `ps` với `e` của cú pháp BSD (`ps eww`, `ps auxe`) hay `-E` của macOS (ADR-0036) | printing the whole environment, which may contain secrets; use printenv NAME |
| `cat`, `less`, `more`, `head`, `tail`, `source`, `.`, `cp`, `base64`, `xxd`, `od`, `strings`, `hexdump`, `tac`, `nl`, `rev`, `sort`, `uniq`, `cut`, `fold`, `fmt`, `column`, `pr`, `paste`, `comm`, `join`, `diff`, `sdiff`, `cmp`, `bat`, `batcat`, `view`, `zcat`, `dd if=`, và mọi lệnh có chuyển hướng đọc `<` | Một đối số, hay file của chuyển hướng đọc, có tên khớp `.env*`, `*.pem` hoặc `*.key`, cùng mẫu với quy tắc chặn `Read`, trừ mẫu dùng chung như `.env.example`; hoặc là khóa SSH riêng hay file đăng nhập của một công cụ quen thuộc; với `cp` thì không tính đích (ADR-0075); một glob cũng tính khi nó khớp được tên như vậy mà không khớp tên file thường: `.en?`, `.e*`, `*.pem` bị chặn, `*` hay `*.go` thì không (ADR-0036) | reading a secret file such as .env, a key or a saved sign-in |
| `grep`, `egrep`, `fgrep`, `rg`, `sed`, `gsed`, `awk`, `gawk`, `mawk`, `nawk` | Như dòng trên, xét các file mà lệnh đọc: mọi toán hạng khi mẫu hay chương trình đến từ tùy chọn (`-e`, `-f`, `--regexp`, `--expression`, `--file`), nếu không thì mọi toán hạng trừ toán hạng đầu, vốn là mẫu; nhờ vậy `grep -rn .env src/` vẫn chạy (ADR-0029) | reading a secret file such as .env, a key or a saved sign-in |
| `squadrn`, `sqd` (theo tên gốc, mọi đường dẫn), hay lệnh bất kỳ có cả `internal` lẫn `secret-resolve` trong đối số | Có đối số `secret-resolve`: lệnh này in API key khi stdout là pipe, nên `… \| cat` đưa key vào transcript (ADR-0029). Cũng chặn khi sau `internal`, hay sau một lệnh con không biết trước, có một từ không biết trước (biến, thay thế lệnh), và khi `xargs` chạy `squadrn` hay `sqd` mà không có lệnh con nào khác `internal`, vì những từ đó có thể là `secret-resolve` (ADR-0036) | printing an account's API key with secret-resolve |

Trong workspace có `safety = "off"`, chỉ còn quy tắc `secret-resolve` và việc chặn lệnh không kiểm được. Hook chỉ đọc hồ sơ khi sắp chặn. Repo đặt được biến môi trường cho hook qua `.claude/settings.json`, nên mức chỉ được hạ khi `SQUADRN_WORKSPACE` trùng workspace của `CLAUDE_PROJECT_DIR` (Codex: `cwd`), với hồ sơ đã duyệt tìm qua `CLAUDE_CONFIG_DIR` (Codex: `CODEX_HOME`); mọi trường hợp khác là `full` (ADR-0080). Account nhận `~/.claude` không có `CLAUDE_CONFIG_DIR`, nên hồ sơ được tìm qua `HOME`, và chỉ khi `SQUADRN_HOME` trống (ADR-0079).

Mọi lần chặn in dòng `blocked by squadrn guard-bash: <lý do>` rồi câu `If this is intended, run it yourself in a terminal.` Lệnh dài quá 64 KiB, shell lồng quá 8 cấp hay kiểm quá thời hạn cứng thì chặn với lý do không kiểm được. Lệnh được phân tích như bash; bash không đọc được thì phân tích lại như zsh, shell Claude Code thường dùng trên macOS. Khi cả hai đều lỗi, mọi thứ đứng trước chỗ lỗi vẫn được kiểm, kể cả phần đầu của câu lệnh chứa lỗi (cắt tại chỗ lỗi rồi phân tích lại với các token đóng còn thiếu, ADR-0056), vì shell chạy chúng, và việc kiểm tiếp tục từ dấu `;`, `&`, `|` hay xuống dòng kế sau chỗ lỗi, vì một lỗi chỉ lộ khi mở rộng, như `$(( 1 + ))`, không ngăn shell chạy câu lệnh sau nó; quá 64 lần như vậy thì chặn với lý do không kiểm được (ADR-0036). Phần không phân tích được thì cho qua và ghi một dòng `info:` ra stderr, vì hook là lưới an toàn: chặn nhầm một lệnh hợp lệ gây hại cho công việc hằng ngày nhiều hơn lợi ích nó mang lại.

### Review

Plugin lõi không có subagent review riêng: review dùng lệnh `/code-review` có sẵn của Claude Code (mục Adapter Claude Code). Bộ eval vì vậy không đo review.

### Skill

Hai skill theo [hướng dẫn viết skill chính thức](https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices): mô tả ở ngôi thứ ba, nói rõ skill làm gì và khi nào dùng, vì Claude chọn skill dựa vào mô tả; thân `SKILL.md` ngắn; skill cần ví dụ thì đưa cặp đầu vào và đầu ra.

```yaml
# skills/handoff/SKILL.md (frontmatter)
name: handoff
description: Writes HANDOFF.md at the repository root with the goal, allowed files, decisions, progress, verification evidence and open risks. Use when ending or pausing a session, or when handing a task to another session or agent.
disable-model-invocation: true
```

`disable-model-invocation: true` giữ cho Claude không tự ghi `HANDOFF.md` vào repo của khách hàng; người dùng gọi `/handoff` khi cần ([Skills](https://code.claude.com/docs/en/skills.md), mục Frontmatter reference; ADR-0029). Thân skill `handoff` là một mẫu cố định đúng sáu mục: mục tiêu, file được phép sửa, quyết định và lý do, đã làm và chưa làm, kiểm chứng (lệnh đã chạy và dòng kết quả), rủi ro cần người xem. Tối đa 60 dòng; điều chưa kiểm chứng phải ghi rõ là chưa kiểm chứng.

```yaml
# skills/commit-message/SKILL.md (frontmatter)
name: commit-message
description: Writes a commit message for the staged changes in the repository's own commit convention, or Conventional Commits when it has none, and commits after confirmation.
disable-model-invocation: true
```

Thân skill `commit-message`: chỉ đọc `git diff --staged`; theo quy ước commit của chính repo (quy tắc trong `CLAUDE.md`, `AGENTS.md`, `CONTRIBUTING.md`, cấu hình commitlint, `.gitmessage`, hoặc mẫu chung của 20 tiêu đề gần nhất trong `git log`); chỉ khi repo không có quy ước mới dùng `type(scope): mô tả`, tối đa 72 ký tự, mệnh lệnh, không chấm cuối (ADR-0035); hỏi trước khi chạy `git commit -F -`. Kèm ba ví dụ cho repo không có quy ước riêng đầu vào và đầu ra, chẳng hạn diff thêm kiểm tra hạn token cho `fix(auth): reject expired refresh tokens`, diff chỉ đổi tài liệu cho `docs(readme): document shim installation on macOS`, và diff đổi nhiều package cho một dòng tiêu đề kèm thân liệt kê từng thay đổi.

### Khóa `settings.json` do `sync` quản lý

```json
{
  "permissions": {
    "deny": ["Read(.env*)", "Read(*.pem)", "Read(*.key)", "Bash(git push --force *)", "Bash(git push -f *)", "Bash(* internal secret-resolve *)",
      "Read(//home/you/.local/share/squadrn/accounts/**/.credentials.json)", "Read(//home/you/.local/share/squadrn/accounts/codex/**/auth.json)"],
    "disableBypassPermissionsMode": "disable"
  },
  "sandbox": { "enabled": true },
  "claudeMdExcludes": ["/home/you/.claude/CLAUDE.md", "/home/you/.claude/rules/**"],
  "processWrapper": "/home/you/.local/bin/squadrn internal launch",
  "crossSessionInbound": "refuse",
  "isolatePeerMachines": true,
  "disableDeepLinkRegistration": "disable",
  "statusLine": { "type": "command", "command": "/home/you/.local/bin/squadrn statusline" }
}
```

Account `api-key` có thêm khóa `apiKeyHelper` trỏ tới `squadrn internal secret-resolve <account>` bằng đường dẫn tuyệt đối. `statusLine` chỉ được đề nghị: `sync` ghi nó khi `settings.json` của account chưa có khóa này, và để yên, không cảnh báo, khi người dùng đã đặt hay đã sửa statusLine của riêng mình; khi đó account đó không có số đo hạn mức (ADR-0039). Mỗi phần tử trong `allow` và `deny` được ghi vào manifest riêng, nên phần tử người dùng tự thêm không bị đụng tới khi `sync` hay khi gỡ.
