# Lệnh

Một phần của [đặc tả squadrn-cli](../spec.md).

## Đặc tả CLI

Mọi lệnh thay đổi máy hỗ trợ `--dry-run` và chạy lại an toàn. Mọi lệnh gọi được bằng `sqd` hoặc `squadrn`; tài liệu dùng `sqd`.

### Cây lệnh

| Lệnh | Việc làm | Thay đổi máy |
| --- | --- | --- |
| `sqd` | Không đối số: máy chưa có hồ sơ (hay không xác định được home) thì in help; có thì in thư mục hiện tại thuộc workspace nào, account mỗi agent chạy (`which.workspace`) hoặc `status.outside`, một bước tiếp theo (`sqd sync` khi hồ sơ trong thư mục có account hay workspace khác bản chụp đã duyệt, hoặc init chưa sync; `sqd account add claude <name>` khi chưa có account; `sqd workspace add <name>` khi ngoài mọi workspace; không thì tên agent), rồi `status.help` (ADR-0044) | Không |
| `sqd init [--profile <git-url> \| --template]` | Tạo thư mục, nạp hoặc tạo hồ sơ, tạo shim và đưa thư mục shim lên đầu PATH | Có |
| `sqd doctor [--workspace <tên>] [--report]` | Kiểm shim, danh tính, phiên bản, plugin, bí mật; không tiêu token. `--report` in kết quả thành báo cáo lỗi Markdown đã thay mọi tên, thư mục, email và chuỗi dạng token, thoát 0 (ADR-0048) | Không |
| `sqd sync` | Hội tụ máy về hồ sơ: shim, plugin lõi, thư mục account, subagent, `settings.json`; dọn những gì hồ sơ không còn khai báo, trừ thư mục account | Có |
| `sqd env [--format sh\|fish\|json]` | In biến môi trường mà shim sẽ đặt cho thư mục hiện tại; ẩn khỏi help vì `which` đã hiện các biến đó, vẫn dùng cho `eval "$(sqd env)"` (ADR-0044) | Không |
| `sqd run <agent> [flags] [-- args...]` (`--account <tên>`) | Như shim nhưng gọi tường minh; dùng trong CI và script. Không theo `SQUADRN_DISABLE` hay `SQUADRN_SHIM_DEPTH`; ngoài mọi workspace báo `workspace.not_found`, trừ khi có `--account` (khi đó không chèn `--settings`) (ADR-0015) | Không |
| `sqd use [account\|--next] [--agent claude\|codex] [--reset] [--continue [--pick]]` | Chọn account của workspace thư mục hiện tại trong pool của nó, chỉ trên máy này, ghi `selected.json` trong thư mục state, không sửa hồ sơ. Không đối số: liệt kê pool từng agent với cột `5H`, `7D` từ số đo đã lưu như `sqd usage`, đánh dấu account đang dùng và mặc định, cùng `limited until <giờ>` cho account đang bị đánh dấu (ADR-0046). Agent suy ra từ account; account ngoài pool là lỗi dùng sai kèm gợi ý tên gần nhất. `--reset` quay về mặc định, hay với `pick = "least-used"` về chọn tự động (`use.reset_least_used`, ADR-0046). `--next` đổi sang account Claude tốt nhất còn lại theo quy tắc xếp hạng, không còn thì `workspace.no_spare_account`, và với `least-used` thì bỏ lựa chọn của người dùng để squadrn tự chọn tiếp; đổi sang account đang hết hạn mức thì vẫn đổi và cảnh báo `use.limited`; với `least-used`, in `use.until_limit` vì lựa chọn hết hiệu lực khi account đó hết hạn mức (ADR-0063). `--continue` sau khi đổi chạy `claude --resume <đường-dẫn> --fork-session` theo đường của `sqd run` (ADR-0053), với transcript mới nhất của thư mục hiện tại trong thư mục account dùng trước đó, hay với `least-used` là mới nhất trong mọi account của pool (ADR-0063); không thấy thì `session.no_transcript`; Codex báo `session.resume_unsupported` (ADR-0039). `--pick` cùng `--continue` liệt kê tối đa 10 transcript ấy, mới ghi trước, chỉ từ tên file, giờ sửa và cỡ, rồi hỏi chọn số nào (Enter là 1) trước khi đổi; thiếu `--continue` hay không có terminal là lỗi dùng sai và account giữ nguyên (ADR-0049) | Có, chỉ `selected.json` |
| `sqd version` | In phiên bản, khoảng phiên bản agent đã kiểm thử và ngưỡng chấp nhận (`ceiling`), và lệnh cập nhật đúng với cách đã cài | Không |
| `sqd workspace add <tên> [--dir <đường-dẫn>] [--claude <account>] [--codex <account>]` | Nối workspace vào hồ sơ, kèm account của từng agent (ít nhất một trong hai cờ, ADR-0031) và toolchains suy từ lockfile | Có |
| `sqd account token <tên>` `[--secret <ref>] [--expires <ngày>] [--dry-run] [--commit] [--yes]` | Cho account Claude đăng nhập bằng token của `claude setup-token`, hoặc thay token cũ: cất token, đổi `auth`, `secret`, `secret_expires` trong hồ sơ, rồi `sync` (ADR-0078) | Có, sau khi hỏi |
| `sqd account remove <tên>`, `sqd workspace remove <tên>` `[--dry-run] [--commit] [--yes]` | Hiện các dòng sẽ xóa khỏi `squadrn.toml`, hỏi, rồi xóa; mọi dòng khác giữ nguyên; thư mục và đăng nhập ở lại tới `account purge` (ADR-0065) | Có, chỉ `squadrn.toml` |
| `sqd workspace list \| show <tên>` | Xem workspace | Không |
| `sqd account add <agent> <tên> [--auth <kiểu>] [--plan <gói>] [--secret <tham-chiếu>] [--dry-run]` | Nối account vào hồ sơ, tạo thư mục account | Có |
| `sqd account login \| logout <tên>` | Chạy luồng đăng nhập hoặc đăng xuất chính thức trong đúng thư mục | Agent tự ghi hoặc xóa credentials |
| `sqd account list [--status] \| show <tên>` | Xem account: agent, gói, kiểu đăng nhập, tham chiếu bí mật (không bao giờ giá trị), `identity`, thư mục account và workspace dùng nó. `show` và `list --status` còn hỏi agent cách đăng nhập thật, gói và ngày hết hạn, cảnh báo khi khác hồ sơ; chỉ `show` in email và tổ chức (ADR-0064). Account `oauth-token` hiện `OAuth token, not checked` và ngày trong `secret_expires` (ADR-0078) | Không |
| `sqd account purge <tên> [--dry-run]` | Xóa thư mục của account đã bỏ khỏi hồ sơ, sau khi người dùng gõ đủ tên account để xác nhận; không còn thư mục thì báo và thoát 0 | Có |
| `sqd profile pull [--dry-run\|--sync] [--yes]` | Lấy thay đổi hồ sơ, hiển thị diff, chờ chấp thuận, rồi đi tiếp sang `sync` khi có terminal hay `--sync` (ADR-0070) | Có |
| `sqd profile status \| path` | Xem hồ sơ không dùng mạng: thư mục, remote, nhánh, commit đã tin, HEAD, cây sạch hay không và số commit sau commit đã tin; `path` in đường dẫn tuyệt đối của thư mục hồ sơ, dùng được với `cd` | Không |
| `sqd secret check` | Kiểm mọi tham chiếu bí mật giải được, không in giá trị | Không |
| `sqd completion bash \| zsh \| fish` | In script tự hoàn thành lệnh cho shell, cho cả hai tên `sqd` và `squadrn`; script gọi lệnh ẩn `__complete` của cobra (ADR-0038); `init` đề nghị thêm dòng nạp script (ADR-0041) | Không |
| `sqd self uninstall [--purge] [--dry-run] [--yes]` | Gỡ công cụ, shim, dòng PATH và dòng completion; khôi phục mọi file đã sửa (ADR-0025) | Có |
| `sqd which <agent>` | Giải thích shim sẽ làm gì ở thư mục hiện tại: workspace, account (account đang chọn trong pool; dòng `pool` khi pool có hơn một account, ADR-0039), binary thật, biến môi trường, và lý do. Lệnh đầu tiên cần chạy khi agent dùng nhầm account. In một câu lý do rồi bảng hai cột `workspace`, `account`, `binary`, `settings`, `args`, `env`; mã lý do (`reason`) chỉ có trong JSON (ADR-0038); workspace không cho agent là câu trả lời, thoát 0, kèm hai dòng cách sửa: thêm khóa agent vào bảng workspace, hoặc chạy một lần với `SQUADRN_DISABLE=1` (ADR-0015, ADR-0038); thiếu binary agent thì vẫn giải thích, dòng `binary` ghi `(missing)`, rồi báo `dependency.missing`, thoát 4 (ADR-0031) | Không |
| `sqd statusline` | In một dòng cho statusline của Claude Code: workspace và account đang dùng, đọc từ biến shim đặt; không gọi mạng, không đọc credentials. Dạng `{workspace} ({account})`; thiếu biến thì không in gì; luôn thoát 0, vì Claude Code ẩn dòng của lệnh lỗi (ADR-0015); ẩn khỏi `--help` vì Claude Code gọi nó, vẫn có trang trong `docs/reference` (ADR-0031). Khi JSON phiên trên stdin (tối đa 1 MiB) có `rate_limits`, dòng thêm từng cửa sổ có mặt, như `acme (acme-claude) · 5h 87% ↻14:30 · 7d 41%` (phần trăm làm tròn xuống, giờ reset 5h theo giờ máy); cửa sổ từ `usage_warn` trở lên có dấu `⚠` và màu vàng khi được phép màu, theo `--color`, `NO_COLOR` như với terminal vì Claude Code vẽ màu ANSI; và ghi số đo vào `usage/<account>.json` trong thư mục state, chỉ khi giá trị đổi hay bản cũ đã quá 60 giây; khi một cửa sổ từ `usage_warn` trở lên và pool Claude của workspace (đọc từ bản chụp đã duyệt) có account khác đã biết còn dưới 90% (số đo mới, hoặc cửa sổ 5h đã reset), dòng thêm `→ sqd use <account> --continue (12%)` cho account đứng đầu quy tắc xếp hạng, với phần trăm của cửa sổ đầy hơn (ADR-0063); lỗi nào cũng chỉ bỏ gợi ý (ADR-0039) | Ghi số đo hạn mức trong thư mục state |
| `sqd usage` | Liệt kê mọi account của hồ sơ đã duyệt với số đo hạn mức gần nhất: cột `ACCOUNT`, `AGENT`, `5H`, `7D`, `RESETS` (giờ reset 5h; account đang bị đánh dấu thì `limited until <giờ>` hay `limited`, ADR-0046), `OBSERVED` (bao lâu trước, kèm `stale` khi cũ hơn 5 giờ); cửa sổ đã qua `resets_at` hiện `0% (reset)`; account Codex và account chưa có số đo hiện `no reading`. Không gọi mạng, không đọc credentials; số đo chỉ mới bằng phiên gần nhất của account (ADR-0039) | Không |
| `sqd ps [--all]` | Liệt kê phiên Claude Code và Codex trên account của squadrn mà `track-session` và `track-codex-session` ghi lại (ADR-0073), mới nhất trước: cột `WORKSPACE`, `ACCOUNT`, `FOLDER`, `STATE`, `SINCE`. Mặc định là phiên chưa `ended`; `--all` thêm phiên kết thúc trong 24 giờ. Phiên chưa kết thúc mà 6 giờ không có sự kiện hook hay thay đổi transcript hiện `stale`; phiên `limited` kèm `sqd use <account> --continue` theo quy tắc xếp hạng của ADR-0046. Không có phiên thì in `ps.none` và thoát 0 (ADR-0047) | Không |
| `sqd ide vscode install \| status \| uninstall` | Tùy chọn: trỏ setting claudeCode.claudeProcessWrapper của VS Code, Insiders, VSCodium, Cursor và Windsurf tới liên kết `claude-ide` trong thư mục shim, để agent do extension khởi động dùng đúng account; chỉ sửa file settings đã có, giữ chú thích, không ghi đè giá trị người dùng tự đặt, kể cả giá trị họ đổi sau khi squadrn đã đặt (cảnh báo `ide.changed`), ghi manifest theo khóa, trước khi ghi file khi setting chưa có, để sập ở giữa không để lại giá trị mà manifest không biết; `uninstall` chỉ gỡ giá trị còn đúng như squadrn đã ghi (ADR-0024); khi đã đặt process wrapper, Claude trong khung chat không xem được lệnh terminal và tab đang mở, và hội thoại có thể bắt đầu ở chế độ quyền khác ([VS Code settings](https://code.claude.com/docs/en/vs-code-settings), "Run your own Claude Code binary"; [Troubleshoot the VS Code extension](https://code.claude.com/docs/en/vs-code-troubleshooting), "Claude can't see your terminal commands or open tabs") | Có, khi install hoặc uninstall |

Không có lệnh xóa workspace hay account khỏi hồ sơ: hồ sơ là khai báo, người dùng sửa `squadrn.toml` rồi chạy `sync` để máy hội tụ theo (ADR-0008). Không có lệnh tự cập nhật: cập nhật bằng Homebrew hoặc chạy lại trình cài, cả hai đều kiểm chữ ký.

`squadrn internal hook <tên>`, `squadrn internal secret-resolve <account>` và `squadrn internal render-plugin --out <thư-mục>` là lệnh nội bộ: không hiện trong `--help` và không cam kết ổn định giữa các bản. Lệnh đầu được hook của plugin lõi gọi, lệnh thứ hai được `apiKeyHelper` gọi, cả hai bằng đường dẫn tuyệt đối do `sync` ghi; lệnh thứ ba sinh plugin lõi kèm bộ eval ra một thư mục để `make eval` chạy. squadrn internal launch là launcher mà processWrapper ở tầng account trỏ tới (mục Launcher). Khi được gọi dưới tên `claude` hoặc `codex`, binary chạy ở chế độ shim (mục Mô hình dữ liệu), không phải CLI. Dưới tên `claude-ide`, liên kết mà `sqd ide vscode` trỏ extension tới, binary chạy như shim của `claude` cho thư mục hiện tại nhưng exec bản Claude Code đi kèm extension, đường dẫn tuyệt đối mà extension truyền làm đối số đầu; không có đối số đó thì dùng `claude` trên PATH (ADR-0024).

### Cờ toàn cục

| Cờ | Ý nghĩa |
| --- | --- |
| `-h`, `--help` | Trợ giúp cho lệnh hiện tại |
| `--json` | Output máy đọc, schema ổn định, có trường `schema_version` |
| `--dry-run` | In mọi thay đổi sẽ làm, không làm gì |
| `-y`, `--yes` | Trả lời có cho câu hỏi xác nhận; không vượt rào an toàn |
| `-q`, `--quiet` | Chỉ in lỗi |
| `--color <auto\|always\|never>` | `Mặc định auto; --no-color là bí danh của --color never; cờ nào đứng sau thắng (mục Đặc tả UX dòng lệnh, ADR-0011)` |
| `-v`, `--version` | Chỉ ở gốc: in như `sqd version` (ADR-0042) |

Quy ước cờ (ADR-0042, giữ bởi một test duyệt cây lệnh): lệnh nào có kết quả thì có `--json`, trừ `completion`, `run`, `account login`, `account logout` và `help`; lệnh nào hỏi trước khi ghi (có `--yes`) thì có thêm `--dry-run` và `-q`; lệnh kiểm thoát 3 (`doctor`, `secret check`) có `-q`. `--json` mà lệnh cần hỏi thì phải kèm `--yes`.

### Mã thoát

| Mã | Nghĩa |
| --- | --- |
| 0 | Thành công |
| 1 | Lỗi khi chạy, hoặc người dùng trả lời không ở câu hỏi xác nhận (ADR-0038) |
| 2 | Sai cú pháp, thiếu cờ, hoặc cần xác nhận mà không có terminal |
| 3 | Kiểm tra phát hiện vấn đề (`doctor`, `secret check`, phương thức đăng nhập sai) |
| 4 | Thiếu phụ thuộc (`git`, binary agent thật) |
| 5 | Bị chính sách của workspace chặn |
| 130 | Người dùng ngắt (Ctrl+C), kể cả khi đang hỏi |

## Luồng lệnh chi tiết

Bốn lệnh thay đổi máy nhiều nhất được đặc tả từng bước; cả bốn kiểm mọi điều kiện trước khi ghi, in thay đổi trước khi làm, và dừng ở bước lỗi đầu tiên mà không để máy ở trạng thái dở dang.

### Nguyên tắc chung

- Kiểm tiền điều kiện trước; chưa ghi gì cho tới khi mọi kiểm tra qua.
- Mọi file bị tạo hoặc sửa đi qua manifest, nên `self uninstall` hoàn tác được.
- Không có terminal (script, CI): không bao giờ hỏi; thiếu `--yes` thì dừng với mã 2 và nói cờ nào cần thêm. Ngoại lệ duy nhất là dòng PATH của `init`: việc chính đã xong, nên `init` in dòng đó để người dùng tự thêm rồi thoát 0 (ADR-0030).
- Ctrl+C: dừng ở ranh giới bước, mã 130, in các bước đã xong.

### `sqd init`

1. **Phụ thuộc:** kiểm `git`; thiếu thì dừng với mã 4. Thiếu `claude` hay `codex` chỉ là cảnh báo, vì người dùng có thể chỉ dùng một agent. Trên Linux, thiếu `bubblewrap` hoặc `socat` là cảnh báo nổi bật, vì khi đó sandbox của Claude Code âm thầm không chạy; kiểm sau khi có hồ sơ, và bỏ qua khi không workspace nào ở mức `safety = "full"` (ADR-0080).
2. **Thư mục:** tạo `~/.config/squadrn`, `~/.local/share/squadrn` (quyền 0700), `~/.local/state/squadrn`.
3. **Nguồn hồ sơ:** `--profile <git-url>` thì clone vào `~/.config/squadrn/profile`; `--template` thì tạo hồ sơ mẫu chỉ có dòng `#:schema`, `schema = 1` và chú thích hướng dẫn (cách thêm account và workspace, cách thêm remote rồi push để chia sẻ) trong một repo Git mới, commit nó và in thư mục đã tạo; git không commit được (ví dụ đòi khóa ký mà thư mục hồ sơ không có) thì hồ sơ mẫu để nguyên chưa commit, `init` in `init.template_uncommitted` và đi tiếp, vì hồ sơ không có remote không cần commit (ADR-0054); không có cờ nào thì hỏi khi có terminal, dừng với mã 2 khi không có. Commit hồ sơ mẫu mang danh tính Git của người dùng; git chưa có danh tính (không đoán từ tên máy, `user.useConfigOnly`) thì riêng commit này mang `squadrn <squadrn@localhost>` (ADR-0030). Hồ sơ đã tồn tại thì không clone lại và không bị thay: với `--profile <url>`, hồ sơ đó phải đến từ đúng URL (bỏ qua `/` và `.git` ở cuối), không thì dừng với `profile.no_remote` (hồ sơ chưa có remote; gợi ý thêm URL làm remote rồi push) hoặc `profile.other_remote` (remote khác; gợi ý dời hồ sơ cũ sang chỗ khác rồi chạy lại). Bản clone không có `squadrn.toml`: repo rỗng (chưa có commit) thì ghi hồ sơ mẫu vào đó, commit tại chỗ và gợi ý push; repo đã có commit thì xóa bản clone và dừng với `profile.no_toml`, để lần chạy sau clone được.
4. **Kiểm hồ sơ.** Có lỗi thì in danh sách và dừng với mã 1, nhưng giữ nguyên bản clone để người dùng sửa.
5. **Ghim commit:** ghi `profile_dir` và `trusted_commit` vào `config.toml`. Nếu `config.toml` đã có `require_signed = true`, commit sắp ghim phải có chữ ký hợp lệ (`git verify-commit`), không thì dừng với `profile.unsigned` và giữ bản clone (ADR-0029); commit hồ sơ mẫu do chính `init` vừa tạo trên máy này không cần chữ ký. Dòng `Cloning {url}` bỏ phần thông tin đăng nhập của URL. Sau đó ghi bản chụp hồ sơ đã duyệt từ nội dung vừa tin (commit đã ghim khi HEAD đã duyệt và sạch; hồ sơ không có `trusted_commit` thì file trong thư mục, chỉ khi chưa có bản chụp), để các bước tiếp theo như đăng nhập chạy được trước lần `sync` đầu (ADR-0037).
6. **Shim:** tạo hai liên kết `claude` và `codex` trong thư mục shim. Xác định shell từ `$SHELL` và file cấu hình tương ứng (bảng Tính di động); nếu file chưa có dòng PATH của squadrn, in câu dẫn nêu file đích (`init.path_line`) rồi đúng dòng `export PATH="$HOME/.local/share/squadrn/shims:$PATH"`, hỏi, rồi thêm kèm chú thích `# added by squadrn` và ghi vào manifest. Không có terminal mà thiếu `--yes` thì không hỏi và không dừng: in `init.path_manual` và dòng đó để người dùng tự thêm (ADR-0030). Với zsh và bash, sau đó đề nghị theo cùng cách dòng tự hoàn thành lệnh (`init.completion_line`), trừ khi file đã có `sqd completion`; dòng chỉ chạy khi có `sqd` trên PATH và hệ thống completion của shell đã nạp (`compdef` của zsh, gói bash-completion). Với fish, in lệnh ghi script vào `~/.config/fish/completions/sqd.fish` (ADR-0041). Nhắc người dùng mở shell mới.
7. **Bước tiếp theo:** hồ sơ mẫu vừa ghi vào repo rỗng thì trước hết `git -C <thư-mục> push -u origin HEAD`; máy đã cài xong (hồ sơ có sẵn, có account và workspace, như khi chạy lại `init` để thêm dòng shell) thì chỉ `sqd doctor` (ADR-0044); hồ sơ chưa có account thì `sqd account add claude <name>`, như chú thích của hồ sơ mẫu; có account thì liệt kê `sqd account login <tên>` cho từng account, sau đó `sqd sync`.
8. **Dẫn dắt** (ADR-0044): có terminal, không `--yes` và không `--json`, và máy còn đang cài (hồ sơ vừa tạo hay clone, hoặc chưa có account hay workspace; chạy lại `init` trên máy đã cài xong chỉ in `sqd doctor`) thì sau khi nhả khóa, thay cho bước 7, `init` hỏi từng câu, Enter lấy mặc định: hồ sơ chưa có account thì `guide.add_account` và tên (`guide.account_name`, mặc định `personal`), rồi chạy `account add` không hỏi lại; hồ sơ có đúng một account Claude và thư mục hiện tại không phải home, gốc hệ thống file hay thư mục đã thuộc workspace thì `guide.add_workspace`, rồi hỏi tên với mặc định suy từ tên thư mục (`guide.workspace_name_default`; chữ thường, ký tự khác thành `-`, tối đa 32; không hợp lệ hay đã có thì hỏi `guide.workspace_name`, tên đã có thì `guide.workspace_taken` và hỏi lại), rồi chạy `workspace add`; có workspace thì chạy `sync` (vẫn in kế hoạch và hỏi như thường); mỗi account `sync` thấy chưa đăng nhập thì hỏi `guide.login` rồi chạy `account login`. Trả lời không ở câu nào thì dừng và in các lệnh còn lại. Bước chỉ người dùng làm được (push hồ sơ vừa ghi vào repo rỗng, push commit của hồ sơ có remote) được giữ lại và in ở đầu bước tiếp theo cuối cùng. Dòng `init.new_shell` chuyển xuống ngay trước bước tiếp theo cuối cùng (`claude` khi thư mục hiện tại thuộc workspace, không thì `cd <thư-mục> && claude`).

### `sqd account add <agent> <tên>`

Lệnh không viết lại `squadrn.toml`, vì viết lại sẽ mất chú thích và thứ tự người dùng tự sắp. Nó chỉ **nối thêm** một bảng mới vào cuối file sau khi hiển thị và được đồng ý, không sửa bảng có sẵn. Lệnh commit khi có `--commit`; không có cờ thì commit khi hồ sơ không có remote (hồ sơ chỉ trên máy này, nội dung do chính lệnh ghi và người dùng vừa xem), còn hồ sơ có remote thì hỏi `profile.commit_confirm`; `--yes` không trả lời câu này, vì commit vào hồ sơ nhóm chỉ làm khi có chủ đích (`--commit` hay trả lời có trên terminal) (ADR-0037, ADR-0044).

1. Kiểm tên, `agent`, `--auth` (mặc định `subscription`, ADR-0044), `--plan` (tùy chọn, có thì là một trong các gói; `--auth wif` của Claude cần `--plan api`; ADR-0044), `--secret` (bắt buộc với `api-key` và `oauth-token`, phải là tham chiếu), `--expires` (chỉ với `oauth-token`, ghi thành `secret_expires`; ADR-0078). Cờ sai là `usage.invalid` (thoát 2), không bao giờ là vấn đề của hồ sơ (ADR-0031).
2. Từ chối nếu tên đã có (`account.exists`, thoát 1).
3. Với `api-key` và `oauth-token`: kiểm tham chiếu giải được, không in giá trị. Token chưa có: trên terminal thì mời cất ngay như `account token`; không có terminal thì in các bước và dừng với `auth.token_missing`; có mà không giống token thì `auth.token_malformed` (ADR-0078).
4. In bảng TOML sẽ nối và hỏi (hoặc nhận `--yes`). Account Claude có gói mà hồ sơ chưa có bảng `tier.claude.<gói>` thì nối thêm bảng đó trong cùng lần nối, với model của hồ sơ mẫu (`fast = "haiku"`, `balanced = "sonnet"`, `deep = "opus"` cho mọi gói, kể cả `pro`, vì model mặc định của Claude Code trên mọi gói là Opus, ADR-0044), vì quy tắc kiểm bắt mọi gói đang dùng phải có bảng bậc; không có bước này thì lệnh mà hồ sơ mẫu gợi ý hỏng ngay trên hồ sơ mới (ADR-0027).
5. Nối bảng qua `profile.AppendTable`: kiểm toàn bộ hồ sơ sau khi nối trước khi ghi; không hợp lệ thì báo lỗi và không chạm file, nên không cần bản sao lưu. Ghi nguyên tử, xuyên qua liên kết; file bị lưu trong lúc kiểm thì giữ nguyên và báo `state.file_changed` (ADR-0013).
6. Tạo thư mục tài khoản quyền 0700.
7. **Commit và chấp thuận** (ADR-0037): với `--commit`, trước bước 4 lệnh kiểm thư mục hồ sơ là repo Git (`profile.not_a_repo`), HEAD đã được duyệt (`profile.not_approved`) và `squadrn.toml` không có thay đổi chưa commit (`profile.uncommitted`), để commit không duyệt hộ một chỉnh sửa người dùng chưa thấy; sau khi nối, commit riêng `squadrn.toml` với thông điệp `Add account <tên>` rồi ghim commit đó làm `trusted_commit`. Không có `--commit`: hồ sơ không có remote thì không commit, `sync` hiện thay đổi và hỏi (ADR-0054); hồ sơ có remote, khi các điều kiện trên thỏa, thì hỏi `profile.commit_confirm` khi có terminal và không `--yes` (mặc định có), với `--yes` thì không commit; không thỏa thì không commit (ADR-0044).
8. In bước tiếp theo theo thứ tự của tài liệu (account, workspace, sync, đăng nhập): đã commit và hồ sơ có remote thì trước hết `git -C <thư-mục> push`; hồ sơ Git chưa commit thì trước hết `git -C <thư-mục> commit -m '<thông điệp>' -- squadrn.toml` và `sqd profile pull`; sau cùng `sqd workspace add <name> --<agent> <tên>` (ADR-0031, ADR-0044).

Khi thêm tài khoản Claude Console thứ hai không dùng API key, lệnh cảnh báo rằng hai đăng nhập loại này không tách được theo thư mục, theo ngoại lệ nêu trong docs ([Authentication](https://code.claude.com/docs/en/authentication)).

### `sqd account login <tên>`

Công cụ không làm trung gian đăng nhập: nó chỉ đặt biến môi trường của tài khoản rồi chạy lệnh chính thức, nối thẳng vào terminal của người dùng; không đọc output của bước đăng nhập và không mở file credentials.

| Agent và kiểu | Công cụ làm gì | Xác nhận sau đó |
| --- | --- | --- |
| Claude, `subscription` | Chạy `claude auth login` với `CLAUDE_CONFIG_DIR` của account và không có `ANTHROPIC_API_KEY`, thêm `--console` khi `plan = "api"` (đăng nhập Claude Console) và `--email <identity>` khi account có `identity`; việc đăng nhập hoàn tất trong luồng của chính Anthropic ([CLI reference](https://code.claude.com/docs/en/cli-reference)) | `claude auth status` thoát mã 0, báo đúng phương thức, và email khớp `identity` nếu account có khóa này (lệch là lỗi mã 3) |
| Claude, `api-key` | Không có bước đăng nhập; `sync` đặt `apiKeyHelper`; lệnh chỉ kiểm tham chiếu giải được | Kết quả kiểm tham chiếu |
| Claude, `oauth-token` | Không có bước đăng nhập; lệnh chỉ kiểm tham chiếu giải được; tạo và thay token là việc của `sqd account token` (ADR-0078) | Kết quả kiểm tham chiếu; không có token thì `auth.token_missing`, có mà không đọc được thì `secret.unresolved`, không giống token thì `auth.token_malformed`, đều thoát 1 |
| Codex, `subscription` | Chạy `codex login` với `CODEX_HOME` của account | `codex login status` phải báo đăng nhập bằng ChatGPT |
| Codex, `api-key` | Giải tham chiếu, chuyển giá trị qua stdin vào `codex login --with-api-key` | `codex login status` phải báo đăng nhập bằng API key |
| Claude, `wif` | Không có bước đăng nhập; account chỉ dùng trong CI, nơi job cung cấp các biến Workload Identity Federation; lệnh in hướng dẫn tạo federation rule | doctor trong CI kiểm đủ biến WIF |
| Codex, `wif` | Không có bước đăng nhập; Codex chọn WIF khi có `OPENAI_FEDERATION_RULE_ID` và `OPENAI_IDENTITY_TOKEN_FILE` ([OpenAI: Workload identity federation](https://developers.openai.com/api/docs/guides/workload-identity-federation)) | doctor kiểm đủ hai biến và file token tồn tại; output của `codex login status` với WIF chưa có trong docs (mục Việc cần xác minh) |

Phương thức thực tế khác `auth` trong hồ sơ là lỗi mã 3, vì hai cách đăng nhập áp dụng chính sách dữ liệu và tính phí khác nhau ([Codex auth](https://learn.chatgpt.com/docs/auth.md)).

### `sqd account token <tên>`

Một lệnh cho cả lần chuyển đầu tiên lẫn lần thay token hằng năm (ADR-0078). Account phải là Claude, `subscription` hay `oauth-token`, không `plan = "api"`.

1. Chỗ cất: `--secret`, không thì tham chiếu account đang có, không thì `pass:claude/<tên>` (Linux) hay `keychain:squadrn/<tên>` (macOS).
2. Trên terminal: hồ sơ mà `sync` sẽ từ chối (`profile.not_approved`, `profile.uncommitted`) thì dừng ngay với lỗi đó, trước khi hỏi token. Token đã có ở đó thì hỏi có thay không (mặc định có khi account đang dùng nó). Cần token mới thì chỉ chạy `claude setup-token` ở terminal khác, rồi mở `pass insert -f` hay `security add-generic-password ... -w` nối thẳng vào terminal; chương trình đó tự hỏi token, squadrn không thấy giá trị. Thiếu `pass` thì `dependency.missing`. Tham chiếu `env:` thì chỉ in các bước.
3. Không có terminal, hay có `--yes`: token phải có sẵn, không thì in các bước và dừng với `auth.token_missing`, hồ sơ không đổi.
4. Kiểm tham chiếu giải được và giá trị có dạng một token, không thì dừng với `auth.token_malformed`, hồ sơ không đổi; lần chạy sau mặc định thay giá trị đó. Hỏi ngày cuối của token (Enter lấy một năm sau hôm nay khi vừa cất).
5. Hiện thay đổi, hỏi, rồi chỉ sửa `auth`, `secret`, `secret_expires` trong bảng của account. Kết quả được đọc lại và so với hồ sơ mong đợi trước khi ghi, như `account remove`; dạng không sửa được là `profile.not_editable`. Commit theo cùng quy tắc như `account add`.
6. Trên terminal thì chạy tiếp `sync` (không hỏi lại đúng thay đổi vừa được đồng ý; hồ sơ còn thay đổi khác, hay có file phải ghi, thì vẫn hiện và hỏi), hỏi có dừng background service đang giữ đăng nhập cũ không (mặc định không, vì các phiên nền của nó sẽ kết thúc), rồi in bước tiếp theo: mở thử một phiên và, với account vừa chuyển từ `subscription`, `sqd account logout <tên>`. Với `--yes` hay `--json` thì chỉ in `sqd sync`.

### `sqd profile pull`

Hồ sơ chỉ chứa dữ liệu (ADR-0007), nhưng vẫn quyết định account nào xử lý mã của khách hàng nào, nên mọi thay đổi phải được thấy và chấp thuận trước khi có hiệu lực.

1. **Cây làm việc phải sạch;** có thay đổi chưa commit thì dừng với mã 1.
2. **Lấy về** bằng `git fetch`; không có commit mới thì thoát với mã 0. Hồ sơ không có remote thì dừng với `profile.no_remote`, nhánh chưa theo dõi nhánh nào của remote thì dừng với `profile.no_upstream`, cả hai kèm lệnh git để sửa, thay cho lỗi thô của git (ADR-0030). Riêng khi HEAD của thư mục hồ sơ có commit chưa được chấp thuận (commit tại chỗ, sau `trusted_commit`), các bước dưới áp cho chúng thay cho commit từ remote: kiểm, hiển thị từ `trusted_commit` tới HEAD, hỏi `profile.confirm_local`, không merge, rồi ghim HEAD. Nhờ vậy gợi ý của `profile.not_approved` luôn làm được (ADR-0029).
3. **Kiểm trước khi áp:** hồ sơ ở commit mới chỉ được chứa `squadrn.toml`, `policies/*.md`, `AGENTS.md` và `README.md`; file khác, file có quyền thực thi hay liên kết đều làm hồ sơ không hợp lệ. `squadrn.toml` được đọc trong bộ nhớ và kiểm đủ quy tắc. Không hợp lệ thì dừng, không đổi gì.
4. **Hiển thị** số commit, tác giả và diff đầy đủ, tính từ `trusted_commit` khi nó nằm trong lịch sử của commit mới, để commit tại chỗ chưa duyệt cũng hiện ra. URL remote in ra được bỏ phần thông tin đăng nhập (`https://user:***@…`, ADR-0029).
5. **Chấp thuận** một lần; không có terminal thì cần `--yes`.
6. **Áp** bằng `git merge --ff-only`. Không fast-forward được mà nhánh remote vẫn chứa `trusted_commit` là hai bên cùng có commit mới sau commit đã duyệt (như `account add` commit trên hai máy): dừng với `profile.diverged`, gợi ý `git pull --rebase` rồi `sqd profile pull` để duyệt kết quả. Nhánh remote không còn chứa `trusted_commit` (hoặc máy chưa ghim commit nào) nghĩa là lịch sử bị viết lại; công cụ dừng và cảnh báo rõ (`profile.history_rewritten`), vì đây có thể là dấu hiệu repo bị can thiệp (ADR-0030).
7. **Ghim** `trusted_commit` mới; nếu `require_signed = true`, mọi commit mới phải có chữ ký hợp lệ.
8. **Đi tiếp sang `sync`** (ADR-0070): vừa duyệt commit mới trên terminal thì trả khóa rồi chạy `sync`, vốn tự hiện kế hoạch và hỏi; trả lời không thì commit vẫn được duyệt, in `Next: sqd sync` và thoát 0. `--yes` một mình, `--json` và `--quiet` dừng sau khi duyệt và gợi ý `sqd sync --dry-run`. `--sync` luôn chạy `sync`, kể cả khi không có commit mới, và mã thoát là của `sync`; không đi cùng `--dry-run` hay `--json`. Bản thân bước duyệt không ghi bản chụp hồ sơ đã duyệt: commit mới chỉ có hiệu lực với agent và hook sau `sync`, để bản chụp và các file `sync` sinh ra luôn đổi cùng nhau (ADR-0037).

### Các lệnh còn lại

| Lệnh | Trình tự | Dừng khi |
| --- | --- | --- |
| `sqd sync` | Lấy khóa và hoàn tất journal còn sót (`--dry-run` không làm cả hai, vì không ghi gì); lấy nội dung hồ sơ đã được chấp thuận (ADR-0037): có `trusted_commit` thì HEAD của thư mục hồ sơ phải là commit đó hay commit trước nó, không thì dừng với `profile.not_approved`, và khi `squadrn.toml`, `AGENTS.md`, `policies/` có thay đổi chưa commit (file chưa theo dõi không tính) thì hồ sơ có remote dừng với `profile.uncommitted`, còn hồ sơ không có remote dùng thư mục như hồ sơ không có `trusted_commit` (ADR-0054); thư mục sạch thì nội dung được đọc từ commit bằng `git cat-file`, không từ thư mục, và kiểm như `profile pull`; không có `trusted_commit` (thư mục không phải repo Git, hay repo `init` thấy chưa có commit) hay hồ sơ không có remote có thay đổi chưa commit thì nội dung là `squadrn.toml` và `AGENTS.md` của thư mục, `sync` in các dòng đổi của từng file so với bản chụp (cả file ở lần đầu) dưới `profile.changes` (ADR-0058) và hỏi cùng câu hỏi của kế hoạch, hay `profile.approve_confirm` khi kế hoạch rỗng; không có cờ nào bỏ qua bước này; kiểm phiên bản agent theo `internal/compat/agents.toml`, bỏ qua agent chưa cài; đọc mục Commands trong `--help` của agent đã cài; mỗi adapter gọi `Plan`; `state.Reconcile` đối chiếu với manifest và đĩa, và thêm thay đổi dọn dẹp cho những gì manifest có mà hồ sơ không còn khai báo (subagent, khóa `settings.json` của account, file tầng workspace đã bỏ, file Codex, skill chung), chỉ trong thư mục account, thư mục workspace và `~/.agents/skills/squadrn-*`; thư mục plugin cũ hơn bản liền trước được dọn theo danh sách thư mục `core/`, vì shim giải nén không qua manifest; in, cảnh báo, hỏi; `Apply` theo thứ tự: link shim, plugin lõi, skill chung, liên kết `ide`, subagent, file khác của account, `settings.json` của account, file tầng workspace, `agent-commands.json`, `dirs.json` (ADR-0043); lưu manifest một lần sau file cuối (mục An toàn khi sập; ADR-0021); sau cùng ghi bản chụp hồ sơ đã duyệt khi nó khác bản đang có | Hồ sơ lỗi (1); HEAD chưa được duyệt (3); thay đổi chưa commit của hồ sơ có remote (1); agent cũ hơn khoảng kiểm thử, từ `ceiling` trở lên hay không đọc được phiên bản mà không có `--force` (1); khóa bận (1); `settings.json` không phải JSON hợp lệ: `config.invalid` (1) |
| `sqd workspace add <tên>` | `--dir` mặc định là thư mục hiện tại; không có `--claude` lẫn `--codex` mà hồ sơ có đúng một account Claude thì `--claude` là account đó (ADR-0044). Kiểm cờ trước khi đọc hồ sơ: tên, thư mục tồn tại, có `--claude` hoặc `--codex`; rồi account mỗi cờ nêu có thật và đúng agent, thư mục không phải thư mục của workspace khác (cả bốn là `usage.invalid`, thoát 2); tên đã có là `workspace.exists` (thoát 1); kiểm bảng sẽ nối như `account add`; chỉ sau khi mọi kiểm tra qua, nếu thư mục nằm trong một workspace khác, in một dòng cho biết từ nay thư mục này thuộc workspace mới (quy tắc tiền tố dài nhất); nối bảng kèm bảng agent với toolchains suy từ lockfile (ADR-0031); `--commit` và lời mời commit như bước 7 của `account add`, thông điệp `Add workspace <tên>` (ADR-0037) | Cờ sai (2); tên đã có (1); `--commit` không làm được (1 hay 3) |
| `sqd account purge <tên>` | Từ chối nếu account vẫn còn trong hồ sơ; lấy khóa trạng thái; in lệnh đăng xuất chính thức của agent với đúng thư mục account (`env SQUADRN_DISABLE=1 CLAUDE_CONFIG_DIR=<thư-mục> claude auth logout`, hay `CODEX_HOME` với `codex logout`); yêu cầu gõ đủ tên account; dừng supervisor phiên nền của account Claude như `self uninstall`; xóa thư mục account, cả hai nếu tên có ở `claude/` lẫn `codex/` (ADR-0031) | Account còn trong hồ sơ (1) |
| `sqd account logout <tên>` | Claude: chạy `claude auth logout` với đúng `CLAUDE_CONFIG_DIR`; Codex: chạy `codex logout` với đúng `CODEX_HOME` | Thiếu binary (4) |
| `sqd secret check` | Giải từng tham chiếu trong hồ sơ; in `ok` hoặc `fail`, không in giá trị | Có tham chiếu không giải được (3) |
| `sqd run <agent>` | Như sáu bước của shim, nhưng ngoài mọi workspace thì dừng thay vì chạy thẳng | Ngoài mọi workspace (1); agent không được phép (5); thiếu binary (4) |
| `sqd self uninstall` | Như mục Phát hành, cài đặt, cập nhật, gỡ bỏ | Như mục đó |

### Bảng lỗi của bốn lệnh

| Tình huống | Mã | Dòng đầu thông báo |
| --- | --- | --- |
| Thiếu `git` | 4 | `error: git is not installed` |
| Không có terminal và thiếu `--yes` | 2 | `error: confirmation needed but no terminal is attached` |
| Hồ sơ không hợp lệ, kể cả chứa file không phải dữ liệu | 1 | `error: profile has 2 problems` |
| Tên account đã có | 1 | `error: account "acme-claude" already exists` |
| Tham chiếu bí mật không giải được | 1 | `error: secret pass:openai/acme-ci could not be resolved` |
| Phương thức đăng nhập khác hồ sơ | 3 | `error: acme-codex is signed in with an API key, profile says subscription` |
| Hồ sơ có thay đổi chưa commit | 1 | `error: profile has uncommitted changes` |
| Lịch sử hồ sơ bị viết lại | 1 | `error: profile history was rewritten upstream` |
| Hồ sơ có commit tại chỗ và commit mới trên remote | 1 | `error: profile has local commits and new commits on origin` |
| Commit hồ sơ mới thiếu chữ ký khi `require_signed = true` | 1 | `error: profile commit 1a2b3c4d5e6f has no valid signature` |
