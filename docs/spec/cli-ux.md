# UX dòng lệnh

Một phần của [đặc tả squadrn-cli](../spec.md).

## Đặc tả UX dòng lệnh

Output viết cho người đọc trước, cho máy khi được yêu cầu; im lặng khi mọi thứ ổn, và mọi output kết thúc bằng câu trả lời cho câu hỏi "làm gì tiếp".

### Nguyên tắc

1. **Kết quả trước, chi tiết khi cần:** dòng tóm tắt luôn có; chi tiết chỉ hiện khi có vấn đề (không có `-v`, ADR-0031).
2. **Hành động luôn có lệnh cụ thể:** mọi cảnh báo và lỗi kết thúc bằng lệnh để chạy tiếp, không phải lời khuyên chung chung.
3. **Không bất ngờ:** mọi lệnh ghi in kế hoạch thay đổi trước khi làm.
4. **Màu chỉ bổ trợ:** mọi ý nghĩa đều có nhãn chữ hoặc ký hiệu đi kèm.
5. **Ổn định cho máy:** `--json` có schema, mã lỗi và mã thoát nhất quán.

### Ba chế độ output

| Chế độ | Kích hoạt | Hành vi |
| --- | --- | --- |
| Người dùng, có terminal | stdout là terminal | Màu, dòng tiến trình trên stderr, hỏi xác nhận (khi stdin và stderr là terminal) |
| Người dùng, không terminal | Pipe, file, CI | Không màu, không dòng tiến trình, không hỏi (thiếu `--yes` thì mã 2); nhãn chữ giữ nguyên |
| Máy | `--json` | Đúng một đối tượng JSON trên stdout; không tiến trình, không cảnh báo dạng chữ; lỗi cũng nằm trong cùng đối tượng đó, stderr để trống |

Kết quả ra stdout; tiến trình, cảnh báo và lỗi dạng chữ ra stderr. Nhờ vậy `sqd workspace list | grep acme` không bao giờ dính dòng tiến trình.

### Hệ màu

Màu chủ đạo là **neon cyan** `#00F0FF` (ADR-0042): hợp chủ đề bầu trời của phi đội, khác hẳn màu cam của Claude Code, và trung tính về nghĩa, không trùng với màu của `ok`, `info`, `warn`, `fail`, nên dùng làm nhận diện mà không gây hiểu nhầm.

&#91;embedded content: hệ màu · cùng output trên nền tối và sáng\]

| Vai trò | Kiểu ANSI | Dùng cho |
| --- | --- | --- |
| Chủ đạo | neon cyan: `38;2;0;240;255` khi `COLORTERM` là `truecolor` hay `24bit`, `38;5;51` khi `TERM` chứa `256color`, còn lại bright cyan (màu 14, SGR 96) | Lệnh trong dòng `Run:` và `Next:`, dấu `?` của câu hỏi, tên sản phẩm ở đầu dòng `Usage` của `--help` |
| Thành công | green (màu 2) | Nhãn `ok`, ký hiệu `+` trong kế hoạch |
| Thông tin | blue (màu 4) | Nhãn `info` |
| Cảnh báo | yellow (màu 3) | Nhãn `warn`, ký hiệu `~` trong kế hoạch |
| Lỗi | red (màu 1) | Nhãn `fail`, tiền tố `error:`, ký hiệu `-` trong kế hoạch |
| Phụ | dim (SGR 2) | Nhãn `Run:` và `Next:`, `[y/N]`, mục không đổi, thông tin phụ |
| Nhấn | bold (SGR 1) | Tiêu đề nhóm như `workspace acme`, dòng `Plan for ...` |

Quy tắc màu:

- **Trạng thái chỉ dùng 8 màu ANSI cơ bản, bold và dim.** Các màu này hiển thị theo bảng màu terminal của người dùng, nên tự đọc được trên cả nền tối lẫn nền sáng; không tô nền. Riêng màu chủ đạo dùng truecolor hay 256 màu khi terminal tự báo có, và lùi về bright cyan của bảng 16 màu.
- **Màu không bao giờ mang nghĩa một mình:** luôn có nhãn `ok`, `warn`, `fail` hoặc ký hiệu `+ ~ -`, để người mù màu đỏ-xanh và log CI không màu vẫn đọc được.
- **Thứ tự quyết định bật màu**, xét riêng cho stdout và stderr: cờ `--color always|never` cao nhất; rồi `CLICOLOR_FORCE` khác rỗng và khác `0` thì bật; rồi `NO_COLOR` có mặt và khác rỗng thì tắt, đúng như chuẩn quy định ([no-color.org](https://no-color.org)); rồi `TERM=dumb` thì tắt; rồi luồng không phải terminal thì tắt; còn lại thì bật.

### Ký hiệu và nhãn

- **Nhãn trạng thái:** `ok`, `info`, `warn`, `fail`, căn rộng 5 ký tự để cột thẳng.
- **Kế hoạch thay đổi:** `+` tạo, `~` sửa, `-` xóa; mục không đổi không hiện. Nhóm theo máy, rồi account (`Plan for account <tên>`), rồi file tầng workspace (`Plan for workspace <tên>`) (ADR-0031).
- **Chỉ ASCII:** output dán an toàn vào issue, log CI và terminal không hỗ trợ Unicode. Không emoji. Ngoại lệ duy nhất là dòng `sqd statusline`, do Claude Code vẽ trong giao diện của nó và không bao giờ được dán vào log: dấu ngăn `·`, dấu cảnh báo `⚠` và mũi tên reset `↻` (loại chuỗi `kindStatus`, ADR-0039).

### Bố cục

- Thụt lề 2 dấu cách mỗi cấp, tối đa 2 cấp; nhóm theo phạm vi (`machine`, `workspace <tên>`), tiêu đề nhóm in đậm.
- Cột căn thẳng; đường dẫn dưới thư mục home hiển thị bằng `~`.
- Bọc dòng theo chiều rộng terminal, tối đa 100 ký tự; không bẻ giữa đường dẫn hay lệnh.
- Thứ tự cuối output: dòng tóm tắt đếm, rồi `Next:` hoặc `Run:` nếu còn việc cần làm.
- Lệnh ghi không có gì để làm in đúng một dòng: `Nothing to change.`
- Lỗi gồm ba phần: chuyện gì xảy ra, vì sao, làm gì tiếp. Dòng đầu viết thường sau `error:` và không chấm cuối; giá trị bí mật không bao giờ xuất hiện.

### Mẫu output

`sqd sync` khi có thay đổi:

```text
Plan for account acme-claude
  + ~/.local/share/squadrn/accounts/claude/acme-claude/agents/Explore.md
  ~ ~/.local/share/squadrn/accounts/claude/acme-claude/settings.json  (permissions.deny)

1 to create, 1 to modify
? Apply these changes? [y/N] y
Applied 2 changes.
```

Với `--dry-run`, kế hoạch giống hệt, nhưng không có câu hỏi và dòng cuối là `Dry run: nothing was changed.`

`sqd doctor`:

```text
machine
  ok    git     found 2.47.1
  ok    shim    claude and codex resolve to ~/.local/share/squadrn/shims
  info  claude  version 2.1.340 (tested up to 2.1.337, accepted below 2.2.0)
  warn  codex   codex 0.180.0 is 0.179.0 or newer, past the tested range 0.171.0 to 0.174.0
                agent.version_untested  Run: sqd sync --force

workspace acme  (~/work/acme)
  ok    claude  account acme-claude, signed in with a claude.ai subscription
  ok    plugin  squadrn-core 1.0.0 loaded, hooks point to /home/you/.local/bin/squadrn
  fail  codex   acme-codex is not signed in
                auth.signed_out  Run: sqd account login acme-codex

1 failure, 1 warning
Next steps:
  1. sqd account login acme-codex
  2. sqd sync --force
```

Dưới mỗi dòng `fail` hay `warn`, `doctor` in mã lỗi và dòng `Run:` của nó (hoặc câu giải thích khi không có lệnh sửa), thụt tới cột thông điệp; cuối output là các lệnh đó, mỗi lệnh một lần, lỗi trước cảnh báo: một lệnh thì `Next:`, nhiều lệnh thì `Next steps:` đánh số. `workspace.not_synced` chỉ báo một lần cho mỗi workspace, ở mức nặng nhất trong các file thiếu. Mỗi workspace còn có hai cảnh báo: thư mục `dir` không có trên máy (`workspace.dir_missing`), và từ đầu của `gate.command` không có trên PATH (`workspace.gate_missing`) (ADR-0038). Với pool (ADR-0039), account đang dùng được kiểm đầy đủ và lỗi của nó là `fail`; các account khác trong pool chỉ được kiểm đã `sync` và đã đăng nhập, lỗi là `warn`; lựa chọn của `sqd use` không còn trong pool là cảnh báo `workspace.selection_stale`.

`sqd sync` áp xong in `Next: sqd doctor`, hoặc `sqd account login <tên>` cho từng account đang dùng mà chưa đăng nhập; `--json` thêm `"dry_run": true|false` vào `data` (ADR-0038).

`sqd workspace list`:

```text
NAME      DIR           CLAUDE            CODEX
acme      ~/work/acme   acme-claude       acme-codex
personal  ~/code        personal-claude   -
```

Lỗi:

```text
error: workspace "globex" has no Claude account
  The profile maps globex to account "globex-claude", which does not exist on this machine.
  Run: sqd account add claude globex-claude --auth subscription --plan pro
```

Các số phiên bản trong mẫu chỉ minh họa định dạng.

### Hỏi và xác nhận

- **Định dạng:** `? <câu hỏi> [y/N]`; chữ hoa là lựa chọn khi nhấn Enter.
- **Mặc định an toàn:** hành động sửa file của người dùng (thêm hook vào file cấu hình shell, nối bảng vào hồ sơ, xóa) mặc định là không; hành động chỉ xem hoặc tiếp tục mà không phá gì mặc định là có.
- **Xóa dữ liệu không lấy lại được**, như `account purge`, không chấp nhận Enter hay `y`: người dùng phải gõ đủ tên account, vì thư mục đó chứa đăng nhập và lịch sử phiên. `--yes` vẫn trả lời câu hỏi này, để dòng `Run:` của `usage.confirmation_required` luôn đúng và script dùng được (ADR-0010).
- **Không terminal:** chỉ hỏi khi cả stdin (nơi đọc câu trả lời) lẫn stderr (nơi in câu hỏi) là terminal; ngược lại, hoặc với `--json` hay `--quiet` (vì `--quiet` giấu kế hoạch đang được xác nhận), không bao giờ hỏi: thiếu `--yes` thì dừng với mã 2, dòng đầu nói lý do (`confirmation needed but --quiet hides what would change`) và dòng `Run:` nói đúng cờ cần thêm (ADR-0011).
- **Ctrl+C khi đang hỏi:** hủy với mã 130 và in `Cancelled; nothing was changed.` chỉ khi tiến trình chưa ghi file nào; đã ghi thì chỉ thoát 130 (ADR-0011).
- **Trả lời không, hay hết đầu vào (Ctrl+D):** in cùng câu đó khi chưa ghi gì và thoát 1, để script phân biệt được với thành công; 130 chỉ dành cho Ctrl+C (ADR-0038).

### Tiến trình

- Việc dưới 1 giây: không hiển thị gì.
- Việc lâu hơn (clone hồ sơ, tải bản cập nhật): một dòng trạng thái tự cập nhật trên stderr, chỉ khi stderr là terminal; xong thì thay bằng dòng kết quả.
- Không terminal: một dòng khi bắt đầu, một dòng khi xong; không ký tự điều khiển con trỏ.

### Trợ giúp

Mọi `--help` theo cùng một khuôn: một dòng mô tả, `Usage`, `Arguments` (mô tả từng đối số của dòng `Usage`, theo đúng thứ tự, khi lệnh có đối số), `Examples` (hai đến ba ví dụ thật, đặt trước danh sách cờ), `Flags` (cờ riêng của lệnh), `Global flags` (`--color`, `--no-color`, `-h`, mà mọi lệnh đều nhận), và đường dẫn tới tài liệu của đúng bản phát hành (tag `v<phiên bản>`; bản build không phải phát hành thì `main`) (ADR-0042). `sqd help <lệnh>` tương đương `sqd <lệnh> --help`. Gõ sai tên lệnh thì gợi ý tên gần nhất, kể cả `help`. Ở `sqd --help`, lệnh được chia ba nhóm theo mục đích: *Daily commands* (`doctor`, `run`, `usage`, `use`, `which`), *Setup commands* (`account`, `ide`, `init`, `profile`, `secret`, `sync`, `workspace`) và *Other commands*; lệnh con vẫn một danh sách `Commands:` (ADR-0041). Đường dẫn tài liệu trỏ tới thư mục `docs/reference/`, nơi mỗi lệnh có một trang `sqd_<lệnh>.md` mà `make docs` sinh từ cây lệnh; trỏ thẳng tới trang của từng lệnh thì vượt 80 cột (ADR-0027). Tên chương trình ở đầu dòng `Usage` là tên sản phẩm được tô màu chủ đạo. Thiếu tên account hay workspace thì lỗi in dòng `Usage: …` thay cho câu lý do và `Run:` trỏ tới lệnh liệt kê (`sqd account list`, `sqd workspace list`) (ADR-0042). Lệnh ẩn `__complete` mà cobra tự thêm trả lời script của `sqd completion` (ADR-0038); mọi đối số và cờ nhận giá trị đều có gợi ý, chỉ đọc hồ sơ đã duyệt và thư mục của squadrn, không mạng, không resolve secret, lỗi thì không trả gì (ADR-0041). Cờ gõ sai cũng được gợi ý cờ dài gần nhất; khi có gợi ý, dòng `Run:` là cả dòng lệnh đã sửa (ADR-0038).

```text
Apply the profile to this machine: shims, plugin, account files.

Usage:
  sqd sync [flags]

Examples:
  sqd sync --dry-run         Show what would change
  sqd sync --workspace acme  Apply only one workspace

Flags:
      --dry-run          Show changes without making them
      --force            Allow an agent version squadrn does not accept
      --json             Print one JSON object for scripts
  -q, --quiet            Print only errors
  -w, --workspace name   Limit to one workspace
  -y, --yes              Answer yes to confirmations

Global flags:
      --color when   When to use color: auto, always or never (default auto)
  -h, --help         Show help for this command
      --no-color     Same as --color never

Docs: https://github.com/hoangthaininh/squadrn-cli/tree/main/docs/reference
```

Mẫu help cũ vượt 80 cột, giới hạn mọi trang help phải giữ, và thiếu `--json`, `--quiet` mà bảng JSON và bảng cờ chung đã định cho `sync`. `--workspace` giới hạn thay đổi theo account và phần dọn dẹp vào các account của workspace đó cùng file tầng workspace của nó; thay đổi của máy (shim, plugin lõi) vẫn áp. Trả lời không ở câu hỏi xác nhận in `Cancelled; nothing was changed.` và thoát 1 (ADR-0021, ADR-0038). Áp xong, hoặc không có gì để đổi, `sync` in bước tiếp: `sqd account login <tên>` cho từng account đang dùng mà chưa đăng nhập, ngược lại `sqd doctor`; JSON có thêm `"dry_run"` (ADR-0038).

```text
error: unknown command "wokspace"
  Did you mean "workspace"?
  Run: sqd --help
```

### Hợp đồng JSON

```json
{
  "schema_version": 1,
  "command": "doctor",
  "ok": false,
  "data": { "checks": [] },
  "errors": [
    { "code": "secret.unresolved", "message": "secret pass:openai/acme-ci could not be resolved", "hint": "sqd secret check", "note": "" },
    { "code": "agent.version_untested", "message": "claude 3.0.0 is 2.2.0 or newer, past the tested range 2.1.293 to 2.1.337", "hint": "sqd sync --force", "note": " after reading the squadrn release notes" }
  ]
}
```

- Mọi lệnh có `--json` trả cùng vỏ này; `data` khác nhau theo lệnh và được ghi trong tài liệu tham chiếu. Một lỗi đếm danh sách, như `profile.invalid`, có thêm `problems`: mảng `{path, message}` (ADR-0031). Lỗi cờ cũng theo `--json` dù cờ sai đứng trước nó.
- Mã lỗi dạng `<miền>.<lý-do>` (`profile.invalid`, `secret.unresolved`, `auth.mismatch`) ổn định qua các bản phụ; câu chữ của `message` có thể đổi, mã thì không.
- Mã thoát vẫn áp dụng như ở chế độ chữ, nên script có thể kiểm mã thoát mà không cần đọc JSON.
- `hint` chỉ là lệnh, chạy được nguyên văn, rỗng khi không lệnh nào sửa được; `note` là phần chữ đi sau lệnh đó, hoặc câu giải thích thay cho nó khi `hint` rỗng. Một mã không có trong danh mục (lỗi của squadrn) được báo là `internal.unexpected`, nên script chỉ gặp mã trong danh mục (ADR-0014).

### Phần `data` theo lệnh

Mọi khóa JSON dùng snake\_case, thống nhất với khóa TOML.

| Lệnh | Khóa trong `data` |
| --- | --- |
| `version` | `version`, `commit`, `built_at`, `install_method` (`installer`, `homebrew` hoặc `source`), `tested` (`claude` và `codex`, mỗi cái có `min`, `max`, `ceiling`) |
| `doctor` | `checks`: mảng `{scope, level, area, message, code}`; `level` là `ok`, `info`, `warn` hoặc `fail`, `code` rỗng với `ok` và `info`; `errors` chứa mọi `warn` và `fail`, nên `ok` là `false` đúng khi mã thoát là 3 (ADR-0023) |
| `sync` | `changes`: mảng `{action, path, account}` với `action` là `create`, `modify` hoặc `delete`, `account` là `null` với thay đổi của máy; `applied`: số thay đổi đã áp (0 với `--dry-run` hay khi không có gì); `kept`: mảng `{path, key}` những gì người dùng đã sửa nên được giữ, `key` là `null` với cả file (ADR-0021); `grants` như `profile pull`, rỗng khi không có gì để duyệt (ADR-0089) |
| `init`, `self uninstall` | Cùng khóa với `sync` (`changes`, `applied`, `kept`, `dry_run`); `init` thêm `next`: mảng lệnh nên chạy tiếp, và khi vừa clone thì `grants` như `profile pull` (ADR-0089). Kế hoạch của `init` liệt kê thư mục, hồ sơ (clone hay mẫu), shim và file khởi động shell mà nó đề nghị sửa; dòng người dùng từ chối thì không được thêm (ADR-0042) |
| `account add`, `workspace add` | `account` hoặc `workspace` (tên), `profile` (đường dẫn `squadrn.toml`), `table` (bảng TOML nối vào), `appended`, `committed`, `dry_run`, `next` (ADR-0042) |
| `account adopt` | Như `sync`, thêm `adopted`: tên account đang nhận `~/.claude`, `null` khi không có (ADR-0079) |
| `account purge` | `account`, `folders`: mảng thư mục tìm thấy, `deleted`, `dry_run` (ADR-0042) |
| `account token` | `account`, `profile`, `diff` (các dòng bớt và thêm), `edited`, `committed`, `dry_run`, `next` (ADR-0078) |
| `account remove`, `workspace remove` | `account` hay `workspace`, `profile`, `table` (các dòng xóa), `removed`, `committed`, `dry_run`, `next` (ADR-0065) |
| `ide vscode install`, `ide vscode uninstall` | `files`: mảng file settings sửa (hay sẽ sửa với `--dry-run`), `applied`, `dry_run` (ADR-0042) |
| `profile pull` | `commit` (commit đích, `null` khi không có), `commits`: mảng commit đem ra duyệt, `grants`: mảng `{workspace, kind, value, was}` những gì hồ sơ mới cho agent làm thêm, `kind` là `gate`, `allow`, `domain`, `trust_repos`, `cross_session`, `code_mode`, `account` hay `safety`, `was` là `null` khi không có giá trị trước (ADR-0089), và với `gate` có thêm `sandboxed` (ADR-0090), `approved`, `dry_run`; `--dry-run` vẫn fetch, chỉ dời ref của remote, không duyệt và không dời nhánh (ADR-0042) |
| `env` | `workspace` (`null` ngoài mọi workspace), `env`: ánh xạ tên biến sang giá trị, hoặc `null` nghĩa là bỏ đặt |
| `workspace list` | `workspaces`: mảng `{name, dir, claude, codex, pools, in_use}`; agent không có là `null`; `claude`, `codex` là account mặc định, `pools` ánh xạ agent sang mảng pool, `in_use` ánh xạ agent sang account đang dùng trên máy này (ADR-0039) |
| `workspace show` | `workspace`: `{name, dir, claude, codex, pools, in_use, policy, client, agent, settings_file}`; `agent` gồm `toolchains`, `tier`, `model`, `effort`, `advisor`, `allow`, `domains` (ADR-0015) |
| `agent list` | `agents`: mảng mọi agent squadrn biết, `{name, installed, needed, version, binary, accounts, state, install_url}`; `needed` là hồ sơ có account cho nó, `accounts` là tên các account, `version` và `binary` là `null` khi không biết, `state` là `ready`, `no_account`, `too_old`, `too_new`, `unknown_version` hay `not_installed` (ADR-0081) |
| `account list` | `accounts`: mảng `{name, agent, plan, auth, identity, config_dir}`; `plan` và `identity` là `null` khi không đặt; với `--status` thêm `status`: `{state, method, plan, expires_at, email, organization}` (ADR-0084), `state` là `signed_in`, `signed_out` hay `unknown` (ADR-0064); account `oauth-token` là `unknown`, hoặc `signed_out` khi bí mật không có (ADR-0078) |
| `account show` | `account`: `{name, agent, plan, auth, secret, identity, config_dir, workspaces, status}`; `status` như của `account list` (ADR-0064); `secret` là tham chiếu, không bao giờ là giá trị; khóa không đặt là `null` |
| `profile status` | `dir`, `remote`, `branch`, `trusted_commit`, `head` (`null` khi không có), `clean`, `untrusted_commits` (số commit sau `trusted_commit`, `null` khi chưa ghim) |
| `profile path` | `path` |
| `ide vscode status` | `editors`: mảng `{editor, file, value, squadrn, readable}`; `value` là giá trị setting hoặc `null`; `readable` là `false` khi file không đọc được, để phân biệt với setting chưa đặt (ADR-0031) |
| `secret check` | `secrets`: mảng `{ref, account, ok}` |
| `usage` | `usage_warn`; `accounts`: mảng `{name, agent, observed_at, fresh, five_hour, seven_day, limited, limited_until, refused}` theo tên account; `refused` là `{reason, since}` với `reason` là lỗi của Claude Code, `null` khi account không bị từ chối (ADR-0086); `limited` là `true` khi account đang bị `notify-limit` đánh dấu, `limited_until` là thời điểm RFC 3339 UTC hết đánh dấu hoặc `null` khi không bị đánh dấu hay không rõ (ADR-0046); `observed_at` là thời điểm RFC 3339 UTC hoặc `null` khi chưa có số đo (luôn `null` với Codex); `fresh` là `false` khi số đo cũ hơn 5 giờ; mỗi cửa sổ là `null` hoặc `{used_percent, resets_at, reset}`, `used_percent` là 0 khi `reset` là `true` vì `resets_at` đã qua (ADR-0039) |
| `help` | `command`: `{path, short, usage, group, aliases, examples, flags, commands}`; `path` như trường `command` của envelope (`""` cho gốc); `flags` là cờ riêng của lệnh `{name, shorthand, type, default, usage}`, cờ chung nằm ở gốc; `commands` lồng mọi lệnh `--help` liệt kê, không có lệnh ẩn (ADR-0049) |
| `ps` | `sessions`: mảng `{session_id, agent, workspace, account, name, address, cwd, transcript_path, state, stale, gate, started, since, updated}` mới nhất trước; `workspace`, `name` và `transcript_path` là `null` khi không có; `address` là nơi nhắn cho phiên, `null` khi phiên không nhận tin hay workspace không bật `cross_session` (ADR-0082); `state` là `working`, `waiting`, `idle`, `limited`, `failed` hoặc `ended`; `stale` là `true` khi phiên chưa kết thúc mà 6 giờ không có dấu hiệu; `gate` là `passed`, `failed`, `not_run`, hay `null` khi lượt còn chạy hoặc không có gate (ADR-0090); thời điểm theo RFC 3339 UTC (ADR-0047) |
| `use` | Liệt kê: `workspace`, `accounts`: mảng `{agent, account, in_use, default, five_hour, seven_day, limited, limited_until, refused}`, cửa sổ, `refused`, `limited` và `limited_until` như của `usage`. Đổi: `workspace`, `agent`, `account`, `previous`, `limited`, `limited_until`, `refused` (ADR-0063). `--reset`: `workspace`, `accounts` ánh xạ agent sang account mặc định (ADR-0039) |
| `which` | agent, workspace, account, pool, picked\_by, real\_binary, env, args, settings\_file, reason; reason là workspace, outside\_workspace, disabled hoặc not\_allowed; real\_binary là `null` và binary\_found là `false` khi thiếu binary (ADR-0031); workspace, account, settings\_file là `null` khi không có; args là đối số shim chèn (ADR-0015); picked\_by là `default`, `use`, `least_used`, `no_reading` hoặc `all_limited`, `null` khi không có account (ADR-0046); bảng chữ có hàng `picked` khi pool có hơn một account |
