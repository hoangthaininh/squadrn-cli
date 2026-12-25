# Codex

Một phần của [đặc tả squadrn-cli](../spec.md).

## Adapter Codex

Mỗi tài khoản Codex là một thư mục `CODEX_HOME` riêng; tài khoản đăng nhập bằng gói ChatGPT và tài khoản dùng API key luôn là hai thư mục khác nhau, vì hai cách tính phí và chính sách dữ liệu khác nhau. Vai trò của Codex trong workflow là reviewer chéo và kiểm toán song song nặng về đọc.

### Cơ chế từ docs chính thức

- **Thông tin đăng nhập theo thư mục:** chế độ lưu `file` đặt credentials trong `auth.json` dưới `CODEX_HOME`; các chế độ khác là `keyring`, `auto`, `ephemeral`; `codex login status` cho biết phương thức đang dùng ([Codex auth](https://learn.chatgpt.com/docs/auth.md)).
- **Chỉ dẫn:** file toàn cục nằm trong `CODEX_HOME`; mỗi thư mục dự án lấy tối đa một file; tổng bị giới hạn bởi `project_doc_max_bytes`, mặc định 32 KiB ([AGENTS.md guide](https://learn.chatgpt.com/docs/agent-configuration/agents-md.md)).
- **Subagent:** mặc định toàn cục trong `[agents]`; custom agent là file TOML với `name`, `description`, `developer_instructions`; custom agent không ghi đè được sandbox, phê duyệt hay MCP của phiên cha ([Subagents](https://learn.chatgpt.com/docs/agent-configuration/subagents.md)).
- **Skill:** skill cá nhân ở `~/.agents/skills`, dùng chung cho mọi tài khoản trên máy; skill của repo ở `.agents/skills`.
- **Cấu hình theo dự án:** chỉ dự án được đánh dấu tin cậy mới nạp `.codex/config.toml` ([Config reference](https://learn.chatgpt.com/docs/config-file/config-reference.md)).

### Việc `sqd sync` làm với một tài khoản Codex

1. Ghi `config.toml` của account: `[agents]` lấy model và effort từ bậc `fast`; sandbox và phê duyệt đặt ở đây vì custom agent không tự đặt được. Codex có thể tự ghi trạng thái vào file này (bảng `[projects."<path>"]` với `trust_level`, các khóa `notice.*` trong [Config reference](https://learn.chatgpt.com/docs/config-file/config-reference.md)), nên sync chỉ quản lý từng khóa của mình như với `settings.json`: sửa đúng dòng của khóa, giữ nguyên từng byte phần còn lại, đọc lại để kiểm trước khi ghi; khóa người dùng đã đổi thì giữ và cảnh báo `apply.kept_key`; file chưa có thì tạo nguyên theo mẫu (ADR-0071).
2. Sinh `review.config.toml` cạnh `config.toml` để dùng với `codex --profile review`.
3. Sinh custom agent `agents/explorer.toml`, ghi đè bản dựng sẵn với bậc `fast` và chỉ dẫn chỉ đọc.
4. Ghi `AGENTS.md` toàn cục của account từ `AGENTS.md` đã duyệt của hồ sơ, nếu có (ADR-0058).
5. Thêm `guard-bash` và `track-codex-session` (ADR-0073) vào `hooks.json` của account, mỗi hook là một phần tử của danh sách sự kiện, giữ nguyên hook của người dùng. Codex bỏ qua hook tới khi người dùng duyệt đúng định nghĩa đó trong `/hooks`, nên định nghĩa không đổi giữa các bản nếu không cần, và lệnh chỉ dùng cú pháp mọi shell đăng nhập đều có ([Hooks](https://learn.chatgpt.com/docs/hooks.md), ADR-0072).
6. Đồng bộ skill dùng chung vào `~/.agents/skills/squadrn-*`; skill gắn với khách hàng nằm trong `.agents/skills` của repo dự án.

### Cấu hình nền

| Mảng | squadrn áp | Lý do |
| --- | --- | --- |
| Sandbox | `sandbox_mode = "workspace-write"` | Đọc, sửa, chạy lệnh trong workspace; hỏi khi ra ngoài biên ([Sandboxing](https://learn.chatgpt.com/docs/sandboxing.md)) |
| Phê duyệt | `approval_policy = "on-request"` | Lệnh sandbox cho phép chạy không cần duyệt; giá trị `untrusted` cũ đã bị bỏ và có thể làm Codex không khởi động ([Agent approvals](https://learn.chatgpt.com/docs/agent-approvals-security.md)) |
| Mạng | Tắt: `sandbox_workspace_write.network_access = false` (mặc định) | Khi cần mạng có giới hạn, phải bật cùng lúc `network_access = true` và `[features.network_proxy]` kèm `domains`. Chỉ khai báo tên miền thì proxy không bật; bật mạng mà thiếu proxy thì mạng mở hoàn toàn (cùng trang) |
| Chỉ dẫn | `AGENTS.md` toàn cục ngắn, tổng dưới 32 KiB | Codex bỏ qua file rỗng và dừng thêm file khi chạm `project_doc_max_bytes` ([AGENTS.md guide](https://learn.chatgpt.com/docs/agent-configuration/agents-md.md)) |

| Profile | Dùng khi | Thiết lập chính |
| --- | --- | --- |
| `review` | Review chéo code do Claude viết | `sandbox_mode = "read-only"`, `approval_policy = "on-request"`, model bậc `balanced`, effort cao |

Profile `review` quan trọng nhất: vì custom agent không tự đặt được sandbox, cách duy nhất để reviewer thật sự chỉ đọc là chạy cả phiên ở chế độ chỉ đọc, đúng tổ hợp docs nêu cho dùng tương tác chỉ đọc.

### Mẫu cấu hình do `sync` sinh

Tên model lấy từ bậc trong hồ sơ; mẫu dưới đây dùng bảng `tier.codex` của hồ sơ mẫu. Mỗi khối là nguyên file, đúng từng byte `sync` ghi khi tạo file (ADR-0020). Khi hồ sơ không có bảng `tier.codex`, các dòng `model` và `default_subagent_model` bị bỏ, để Codex dùng model mặc định của nó.

`$CODEX_HOME/config.toml`. `cli_auth_credentials_store = "file"` giữ credentials trong `auth.json` dưới `CODEX_HOME` (quyền 0700), nên tách được theo account; chưa dùng keyring cho tới khi xác minh keyring cũng tách theo `CODEX_HOME`.

```toml
# Managed by squadrn. Regenerate with: sqd sync
model           = "gpt-6.2-sol"   # tier.codex.balanced
sandbox_mode    = "workspace-write"
approval_policy = "on-request"

# Credentials stay in auth.json under this CODEX_HOME, one login per account.
cli_auth_credentials_store = "file"

[sandbox_workspace_write]
network_access = false

[agents]
default_subagent_model            = "gpt-6-luna"   # tier.codex.fast
default_subagent_reasoning_effort = "medium"
```

`$CODEX_HOME/review.config.toml`, dùng với `codex --profile review`. Từ Codex 0.134.0, mỗi profile là một file `<tên>.config.toml` riêng; `--profile` không còn đọc bảng `[profiles.<tên>]` trong `config.toml` ([Advanced config](https://learn.chatgpt.com/docs/config-file/config-advanced), mục Profiles).

```toml
# Managed by squadrn. Regenerate with: sqd sync
# Used with: codex --profile review
model                  = "gpt-6.2-sol"   # tier.codex.balanced
model_reasoning_effort = "high"
sandbox_mode           = "read-only"
approval_policy        = "on-request"
```

`$CODEX_HOME/agents/explorer.toml`:

```toml
# Managed by squadrn. Regenerate with: sqd sync
name        = "explorer"
description = "Read-only codebase explorer that gathers evidence before changes are proposed."
model                  = "gpt-6-luna"   # tier.codex.fast
model_reasoning_effort = "medium"
developer_instructions = """
Do not edit files. Trace the real execution path and cite files and symbols.
"""
```

`review` là profile duy nhất squadrn sinh. Muốn đổi model hay effort cho một lần chạy khác, dùng thẳng cờ của Codex; thêm profile chỉ khi có nhu cầu lặp lại rõ ràng.

### Kiểm chứng

`doctor` đọc file cấu hình, chạy `codex --version` và `codex login status`; phương thức thực tế phải khớp `auth` trong hồ sơ. `codex login status` in ra stderr, stdout để trống, và thoát 1 khi chưa đăng nhập (`Not logged in`); dòng đầu bắt đầu bằng `Logged in using ChatGPT` là `subscription`, bằng `API key configured` là `api-key` (codex-cli 0.171.0). Phần sau của dòng có thể chứa một phần key đã che, nên adapter chỉ đọc phần đầu và không bao giờ in nó. Hai kiểm tra thủ công được in ra để người dùng tự chạy: `codex status` để xem thư mục gốc workspace mà Codex nhận, và lệnh docs gợi ý để xem chuỗi chỉ dẫn theo thứ tự ưu tiên, `codex --ask-for-approval never "Summarize the current instructions."` (lệnh này tiêu token).
