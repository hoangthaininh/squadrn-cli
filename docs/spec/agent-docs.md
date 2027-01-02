# Docs của agent

Một phần của [đặc tả squadrn-cli](../spec.md).

## Theo dõi docs chính thức

Mọi hành vi của Claude Code và Codex mà công cụ dựa vào là một mục trong `tools/docscheck/docs.toml`. Công cụ `tools/docscheck` thuộc về người duy trì, không nằm trong binary phát hành: nó so từng mục với docs hiện tại và báo mục nào đã đổi, không tự sửa gì. Người dùng cuối không cần chạy nó.

```toml
[[dep]]
id       = "claude.plugin-dirs-env"
behavior = "CLAUDE_CODE_PLUGIN_DIRS nạp plugin cho phiên từ shell; settings dự án không đặt được"
url      = "https://code.claude.com/docs/en/plugins/create.md"
section  = "Load plugins from an environment variable"
verified = "2026-11-28"
hash     = "sha256:<hash của nội dung mục khi kiểm chứng>"
used_by  = ["sync", "env", "doctor"]
```

| id | Hành vi | Trang |
| --- | --- | --- |
| `claude.multi-account` | Thư mục cấu hình riêng cho mỗi tài khoản | [Authentication](https://code.claude.com/docs/en/authentication) |
| `claude.auth-precedence` | Thứ tự nguồn xác thực, biến rỗng vẫn chiếm chỗ, giới hạn của token `setup-token` | [Authentication](https://code.claude.com/docs/en/authentication) |
| `claude.plugin-dirs-env` | Nạp plugin từ biến môi trường, thư mục chứa nhiều plugin | [Create plugins](https://code.claude.com/docs/en/plugins/create.md) |
| `claude.subagent-model` | Thứ tự chọn model, trường `effort`, ghi đè Explore | [Subagents](https://code.claude.com/docs/en/sub-agents.md) |
| `claude.agents-md` | Khi nào đọc AGENTS.md, import `@AGENTS.md` | [Memory](https://code.claude.com/docs/en/memory.md) |
| `claude.defaults` | Chế độ quyền, `dontAsk`, cổng `Stop`, review đối kháng | [Best practices](https://code.claude.com/docs/en/best-practices.md) |
| `codex.auth-store` | `auth.json` dưới `CODEX_HOME`, `codex login status` | [Codex auth](https://learn.chatgpt.com/docs/auth.md) |
| `codex.subagents` | `[agents]`, schema custom agent, giới hạn ghi đè | [Subagents](https://learn.chatgpt.com/docs/agent-configuration/subagents.md) |
| `codex.agents-md` | Thứ tự tìm file chỉ dẫn, giới hạn 32 KiB | [AGENTS.md guide](https://learn.chatgpt.com/docs/agent-configuration/agents-md.md) |
| `codex.hooks.locations` | `hooks.json` trong `CODEX_HOME`, chạy cùng các nguồn khác (ADR-0072) | [Hooks](https://learn.chatgpt.com/docs/hooks.md) |
| `codex.hooks.trust` | Hook bị bỏ qua tới khi người dùng duyệt đúng định nghĩa của nó (ADR-0072) | [Hooks](https://learn.chatgpt.com/docs/hooks.md) |
| `codex.hooks.common-input` | Các trường chung mọi hook nhận | [Hooks](https://learn.chatgpt.com/docs/hooks.md) |
| `codex.hooks.pre-tool-use` | `tool_input.command`; mã thoát 2 chặn lệnh, lý do ở stderr (ADR-0072) | [Hooks](https://learn.chatgpt.com/docs/hooks.md) |
| `codex.hooks.background` | `async`: hook chạy nền, không chặn được gì; bị hủy khi phiên kết thúc (ADR-0073) | [Hooks](https://learn.chatgpt.com/docs/hooks.md) |
| `codex.hooks.permission-request` | Chạy khi Codex sắp hỏi người dùng (ADR-0073) | [Hooks](https://learn.chatgpt.com/docs/hooks.md) |
| `codex.hooks.session-end` | Luôn chạy đồng bộ, tối đa ba giây (ADR-0073) | [Hooks](https://learn.chatgpt.com/docs/hooks.md) |
| `codex.hooks.interrupt` | Khi người dùng ngắt lượt, tối đa ba giây (ADR-0073) | [Hooks](https://learn.chatgpt.com/docs/hooks.md) |
| `legal.oauth-use` | Phạm vi OAuth, cấm làm trung gian đăng nhập | [Legal and compliance](https://code.claude.com/docs/en/legal-and-compliance.md) |
| `claude.permissions.untrusted` | Những gì của repo được dùng khi chưa tin thư mục: với `-p` hook, `env`, lệnh trợ giúp và MCP server chạy mà không hỏi, `--setting-sources user` thì không (ADR-0087) | Configure permissions |
| `claude.cli-commands` | Danh sách lệnh con, vị trí cờ --settings và --setting-sources | CLI reference |
| `claude.settings` | Gộp file --settings; các khóa squadrn ghi: processWrapper, crossSessionInbound, isolatePeerMachines, claudeMdExcludes, disableDeepLinkRegistration, apiKeyHelper, statusLine | Settings |
| `claude.statusline.rate-limits` | `rate_limits.five_hour` và `seven_day` trên stdin của statusline: `used_percentage` từ 0 đến 100, `resets_at` theo giây epoch, chỉ có với gói claude.ai và sau phản hồi đầu tiên (ADR-0039) | Customize your status line |
| `claude.hooks.stop` | Hook `Stop` chặn thì Claude làm tiếp với lý do; `stop_hook_active`, `background_tasks`, và giới hạn tám lần tính lại sau mỗi lần gọi công cụ (ADR-0090) | Hooks reference |
| `claude.sandbox.credentials` | Các nơi chứa đăng nhập mà sandbox che, hộp của gate cũng che (ADR-0090) | Sandbox reference |
| `claude.hooks.stop-failure` | `StopFailure` chạy thay `Stop` khi lượt kết thúc vì lỗi API; trường `error` là `rate_limit` khi hết hạn mức và là thứ matcher lọc (ADR-0046) | Hooks reference |
| `claude.hooks.interrupt` | `Interrupt` chạy khi người dùng nhấn Esc hay lượt bị ngắt cách khác, từ 2.1.335; không chạy khi Claude Code đang thoát (ADR-0047) | Hooks reference |
| `claude.hooks.ask-in-auto-mode` | Hook `PreToolUse` trả `ask` thì lệnh được đưa ra hỏi người dùng, cả trong chế độ auto (ADR-0088) | Hooks reference |
| `claude.hooks.terminal-sequence` | Hook không `async` trả `terminalSequence`; Claude Code tự ghi chuỗi OSC 9, 99, 777 hay BEL trong danh sách cho phép, cả với `StopFailure` (ADR-0046) | Hooks reference |
| `claude.hooks.async` | Hook command có `async: true` chạy nền, không chặn lượt; khi đó không chặn được và không trả `terminalSequence` (ADR-0047) | Hooks reference |
| `claude.hooks.notification` | `Notification` có `notification_type`; `permission_prompt` và `elicitation_dialog` đến sau khoảng sáu giây không gõ, `idle_prompt` khoảng 60 giây sau phản hồi (ADR-0047) | Hooks reference |
| `claude.hooks.session-start` | `SessionStart` có `source`: `startup`, `resume`, `clear`, `compact` (compact tự động hay thủ công, kể cả giữa lượt) hoặc `fork`, và `session_title` khi phiên được đặt tên (ADR-0057, ADR-0082) | Hooks reference |
| `claude.hooks.session-start.context` | Chữ thường hook `SessionStart` in ra stdout được thêm vào context của Claude (ADR-0082) | Hooks reference |
| `claude.hooks.user-prompt-submit` | `UserPromptSubmit` có `session_title` khi phiên được đặt tên (ADR-0082) | Hooks reference |
| `claude.hooks.common-input` | Đầu vào hook có `session_id`, `transcript_path`, `cwd`, và `agent_id` khi sự kiện đến từ subagent (ADR-0057) | Hooks reference |
| `claude.managed-settings.files` | File managed settings: `managed-settings.json` và `managed-settings.d/*.json` trong thư mục hệ thống cố định của từng OS (ADR-0050) | Deploy managed settings |
| `claude.gateway-sign-in` | `inferenceIdpOidc`, chỉ trong managed settings, từ v2.1.347, đăng nhập LLM gateway của công ty (ADR-0050) | Roll out an LLM gateway for your organization |
| `claude.process-wrapper` | Hợp đồng launcher, những tiến trình được bọc, phiên bản tối thiểu | Corporate launcher |
| `claude.agent-view` | Supervisor theo thư mục cấu hình, daemon stop --any | Agent view |
| `claude.cross-session` | SendMessage, ListAgents, crossSessionInbound | Cross-session messaging |
| `claude.model-config` | Bí danh model, best, opusplan, effortLevel | Model configuration |
| `claude.advisor` | advisorModel, điều kiện xếp hạng model | Advisor tool |
| `claude.code-mode` | Biến bật, phiên bản và model tối thiểu, phần chạy ngoài sandbox | Code Mode |
| `claude.code-review` | /code-review, --fix, mức ultra gửi lên cloud | Review locally |
| `claude.sandbox` | Sandbox Linux, luật Read thành đường dẫn denyRead, mẫu glob trên Linux, allowedDomains | Set up Bash sandboxing, Bash sandboxing reference, Settings reference |
| `claude.vscode` | claudeCode.claudeProcessWrapper, file khóa IDE | VS Code |
| `claude.vscode.terminal-tabs` | Đặt `claudeProcessWrapper` thì Claude không xem được lệnh terminal và tab đang mở | Troubleshoot the VS Code extension |
| `claude.plugin-eval` | claude plugin eval, định dạng ca, phần đóng góp Δ | Plugin evals |
| `claude.skill-practices` | Description của skill, kiểm với Haiku, Sonnet, Opus | Skill best practices |
| `api.wif` | Biến federation, ANTHROPIC\_CONFIG\_DIR, profile đang active | WIF reference |
| `api.models` | Model ID mà mỗi bí danh trỏ tới | Models overview |

Một id có thêm phần sau (`claude.auth-precedence.setup-token`, `claude.settings.<khóa>`) theo dõi một mục khác của cùng hành vi, khi một tiêu đề không chứa hết hành vi đó. `claude.settings.<khóa>` có cho mọi khóa trong `settings_keys` của `internal/compat/agents.toml` trừ `$schema`, vì `$schema` không phải là một thiết lập. Đầu file có một bảng `[[index]]` cho mỗi chỉ mục; trang của mọi mục phải thuộc host của một chỉ mục.

Cách chạy: `go run ./tools/docscheck` (hoặc `make docscheck`) tải ba chỉ mục docs: `https://code.claude.com/docs/llms.txt` của Claude Code, `https://platform.claude.com/llms.txt` cho trang Claude API và Workload Identity Federation, và `https://learn.chatgpt.com/llms.txt` của Codex (`developers.openai.com/codex/llms.txt` chuyển hướng về đó). Sau đó nó tải bản markdown của từng trang và cắt phần theo tiêu đề. Một phần chạy từ tiêu đề ATX có chữ đúng bằng `section` tới tiêu đề kế tiếp cùng cấp hoặc cao hơn, nên gồm cả mục con. Tiêu đề trong khối code và trong khối trích dẫn không tính. Phần cắt ra được chuẩn hóa: bỏ khoảng trắng ở hai đầu dòng, gộp khoảng trắng liền nhau, bỏ dòng trống. Rồi nó tính hash `sha256` và so. Kết quả mỗi mục:
- `same`;
- `changed`, kèm diff với bản đã lưu trong `tools/docscheck/sections/<id>.md`;
- `missing`: trang trả 404 hoặc 410, không còn tiêu đề, hoặc có hai tiêu đề trùng chữ;
- `error`: lỗi mạng, HTTP khác, hoặc chuyển hướng ra ngoài ba host. Kết quả này không nói gì về docs.

Danh sách trang của mỗi chỉ mục được so với `tools/docscheck/index/<host>.txt` để báo trang mới và trang mất. Mục có trang không còn trong chỉ mục cũng được báo. Mã thoát là tổng các bit:
- 0: không có gì đổi;
- bit 1: có mục `changed` hoặc `missing`, hoặc có trang thêm hay mất;
- bit 2: có phần không kiểm được.

Vì vậy 3 nghĩa là vừa có thay đổi vừa có phần không kiểm được, và lỗi ở một chỗ không che mất thay đổi ở chỗ khác.

`-record` ghi lại `sections/` và `index/` từ lần đọc đó, để lần sau có diff và danh sách trang. Công cụ không bao giờ ghi `docs.toml`: người duy trì kiểm squadrn với văn bản mới rồi tự sửa `hash` và `verified`.

`-commands` so mục Commands trong `--help` của `claude` và `codex` trên PATH với `session` và `non_session` (bỏ cờ). Có lệnh con mới thì bật bit 1. Lệnh có trong danh sách nhưng không có trong `--help` chỉ được in ra: agent ẩn một số lệnh (`claude daemon`), và `--help` không phân biệt lệnh ẩn với lệnh đã bỏ. Nhịp: bắt buộc sạch trước mỗi bản phát hành; CI chạy hằng tuần và mở issue khi có mục đổi; chạy lại khi nâng khoảng phiên bản trong `internal/compat/agents.toml`.

## Phụ lục: nguồn đã kiểm chứng

Tất cả kiểm chứng ngày 28/11/2026.

| Đã mở và đọc toàn văn | Dùng cho |
| --- | --- |
| [Claude Code: Authentication](https://code.claude.com/docs/en/authentication.md) | Đa tài khoản, thứ tự xác thực, `apiKeyHelper`, `setup-token` |
| [Claude Code: Subagents](https://code.claude.com/docs/en/sub-agents.md) | Model và effort của subagent, ghi đè Explore, `/tasks` |
| [Claude Code: Memory](https://code.claude.com/docs/en/memory.md) | AGENTS.md, CLAUDE.md, rules theo đường dẫn |
| [Claude Code: Create plugins](https://code.claude.com/docs/en/plugins/create.md) | `CLAUDE_CODE_PLUGIN_DIRS`, thư mục nhiều plugin, `hooks.json` |
| [Claude Code: Install plugins](https://code.claude.com/docs/en/plugins/install.md) | Lệnh plugin từ shell, scope |
| [Claude Code: Permissions](https://code.claude.com/docs/en/permissions) | Cú pháp quy tắc, giới hạn của quy tắc Bash, chế độ quyền, repo chưa tin cậy |
| [Claude Code: Best practices](https://code.claude.com/docs/en/best-practices.md) | Cấu hình nền, playbook, thói quen phiên |
| [Claude Code: Legal and compliance](https://code.claude.com/docs/en/legal-and-compliance.md) | Phạm vi OAuth, cấm làm trung gian đăng nhập |
| [Claude Code: Docs map](https://code.claude.com/docs/en/claude_code_docs_map.md) | Chỉ mục cho `tools/docscheck` |
| [Codex: Subagents](https://learn.chatgpt.com/docs/agent-configuration/subagents.md) | `[agents]`, custom agent, model gợi ý |
| [Codex: Authentication](https://learn.chatgpt.com/docs/auth.md) | Hai cách đăng nhập, `codex login status` |
| [GoReleaser: Signing](https://goreleaser.com/customization/sign/) | Ký checksum bằng cosign, lệnh kiểm chữ ký |
| [Claude Code: Test plugins with evals](https://code.claude.com/docs/en/plugin-evals) | claude plugin eval, bộ chấm điểm, đường cơ sở không plugin, chạy trong CI |
| [Claude Platform: Models overview](https://platform.claude.com/docs/en/models/overview) | Đội hình model hiện hành, effort mặc định, ngày ngừng hỗ trợ |
| [Claude Code: Model configuration](https://code.claude.com/docs/en/model-config) | Bí danh fable, best, opusplan; phiên bản tối thiểu cho từng model |
| [Claude Platform: Skill authoring best practices](https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices) | Mô tả skill, ví dụ đầu vào và đầu ra, kiểm với nhiều model |
| [Claude Platform: WIF with GitHub Actions](https://platform.claude.com/docs/en/manage-claude/wif-providers/github-actions) | Xác thực CI không cần API key lưu lâu dài |
| [Claude Platform: Programmatic tool calling](https://platform.claude.com/docs/en/agents-and-tools/tool-use/programmatic-tool-calling) | Tiết kiệm token khi gọi nhiều công cụ; phạm vi và giới hạn dữ liệu |
| [Claude Code: docs index (llms.txt)](https://code.claude.com/llms.txt) | Danh mục tính năng cho ma trận khai thác |
| [Claude Code: Corporate launcher](https://code.claude.com/docs/en/corporate-launcher) | processWrapper, các tiến trình đi vòng qua PATH, hợp đồng launcher |
| [Claude Code: Agent view](https://code.claude.com/docs/en/agent-view) | Supervisor theo CLAUDE\_CONFIG\_DIR, dispatch vào thư mục khác |
| [Claude Code: Cross-session messaging](https://code.claude.com/docs/en/cross-session-messaging) | Nhắn tin bật sẵn, crossSessionInbound, isolatePeerMachines |
| [Claude Code: Advisor tool](https://code.claude.com/docs/en/advisor) | advisorModel, cặp model hợp lệ, chi phí |
| [Claude Code: Code Mode](https://code.claude.com/docs/en/code-mode) | Bật theo workspace, giới hạn sandbox, tương tác với hook |
| [Claude Code: Review locally with /code-review](https://code.claude.com/docs/en/code-review-local) | Thay subagent review tự viết bằng lệnh có sẵn |

| Đọc qua trích đoạn chính thức, đã bao phủ các phần đặc tả dùng | Dùng cho |
| --- | --- |
| [Codex: AGENTS.md guide](https://learn.chatgpt.com/docs/agent-configuration/agents-md.md) | Thứ tự file chỉ dẫn, giới hạn 32 KiB, lệnh kiểm chuỗi chỉ dẫn |
| [Codex: Sandboxing](https://learn.chatgpt.com/docs/sandboxing.md) và [Agent approvals](https://learn.chatgpt.com/docs/agent-approvals-security.md) | Ba chế độ sandbox, `on-request`, mạng và `network_proxy` |

Tên sản phẩm đã loại vì trùng trong mảng AI agent hoặc CLI: `hangar`, `ostler`, `keelson`, `veilgate`, `hexward`, `hecate`, `coven`, `echelon`, `garrison`. Tên lệnh ngắn đã loại: `sq` (trùng lệnh của Sequoia PGP và một công cụ xử lý dữ liệu trên Homebrew), `wing` (CLI của Winglang).
