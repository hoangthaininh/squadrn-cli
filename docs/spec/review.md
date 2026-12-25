# Rà soát

Một phần của [đặc tả squadrn-cli](../spec.md).

## Rà soát theo vai trò

Rà soát dưới đây do tôi thực hiện lần lượt từ góc nhìn từng vai trò kỹ thuật; nó không thay cho người thật. Trước bản 0.2, nên mời ít nhất một người thật cho vai trò bảo mật và một người dùng hằng ngày.

Các bảng dưới được giữ nguyên theo từng vòng để truy vết quyết định. Khi hai vòng mâu thuẫn, vòng sau thắng; thiết kế hiện hành luôn là nội dung ở các mục quy phạm phía trên.

| Vai trò | Câu hỏi kiểm | Phát hiện và cách xử lý |
| --- | --- | --- |
| Kiến trúc sư phần mềm | Ranh giới module rõ chưa; thêm agent mới tốn bao nhiêu | Logic agent từng rải trong `sync`; đã gom về giao diện `Adapter` và tách plan khỏi apply, nên thêm agent chỉ là thêm một package |
| Kỹ sư bảo mật | Credentials, chuỗi cung ứng, mã đến từ hồ sơ | Không đọc credentials; checksum ký bằng cosign; chấp thuận riêng cho mã thực thi trong hồ sơ; kiểu bí mật tự che. Hook vẫn chạy với quyền người dùng, chấp nhận vì agent cũng vậy |
| Kỹ sư nền tảng và phát hành | Cài, cập nhật, quay về bản cũ, tương thích | Đổi tên nguyên tử; `self update --version` để quay về; giữ thư mục plugin bản cũ tới khi mọi workspace đã chuyển; quy tắc schema rõ |
| Kỹ sư kiểm thử | Kiểm chứng được mà không chạm tài khoản thật không | Agent giả trong testscript, chụp `HOME` cho kiểm tra gỡ sạch; phần chỉ máy thật làm được đã tách vào danh sách xác minh |
| Dev full-stack dùng hằng ngày | Mỗi ngày phải làm thêm thao tác nào | Không có: vào thư mục là đúng tài khoản. Ma sát còn lại là `direnv allow` mỗi khi `.envrc` đổi; giữ vì đó là rào an toàn, và `.envrc` chỉ đổi khi hồ sơ đổi |
| Tuân thủ và pháp lý | Có vi phạm điều khoản hay thương hiệu không | Không làm trung gian đăng nhập; tên không chứa nhãn hiệu; README ghi không liên kết. Còn mở: điều khoản OpenAI cho gói ChatGPT trong script |
| Người duy trì một mình | Chi phí bảo trì dài hạn | Go với thư viện chuẩn, bốn phụ thuộc trực tiếp, docs check tự động hằng tuần |

### Vòng rà soát 2: đặt tên, cấu trúc, logic

Vòng này rà lại toàn bộ đặc tả với trọng tâm là đặt tên và những chỗ thiết kế sẽ hỏng khi chạy thật. Mọi phát hiện đã được sửa trong các mục tương ứng.

| # | Vai trò | Phát hiện | Mức | Đã sửa |
| --- | --- | --- | --- | --- |
| 1 | Kiến trúc | `.envrc` chứa số phiên bản plugin, nên mỗi lần nâng cấp binary đổi mọi `.envrc` và buộc `direnv allow` lại, trái với cam kết "chỉ đổi khi hồ sơ đổi" | Cao | `.envrc` trỏ qua liên kết `core/current` |
| 2 | Kiến trúc | `go:embed` không nhúng file ngoài thư mục package và bỏ qua thư mục bắt đầu bằng dấu chấm: plugin ở `core/` gốc repo không nhúng được, `.claude-plugin/` sẽ biến mất âm thầm | Cao | Plugin chuyển vào `internal/assets/`, nhúng bằng tiền tố `all:` |
| 3 | Bảo mật | Hook gọi `squadrn` qua PATH; agent mở từ IDE có thể thiếu `~/.local/bin`, hook lỗi với mã khác 2 nên không chặn, guard tắt âm thầm | Cao | `sync` ghi đường dẫn tuyệt đối vào `hooks.json`; `doctor` kiểm |
| 4 | Bảo mật | `guard-bash` dựa trên mẫu nên có thể bị né | Trung bình | Ghi rõ hook là lưới an toàn; ranh giới thật là sandbox, quy tắc chặn và bảo vệ nhánh |
| 5 | Người dùng hằng ngày | Cổng Stop chạy typecheck toàn monorepo ở mọi lượt có thể mất hàng chục giây | Trung bình | `[workspace.<tên>.gate]` cấu hình lệnh và timeout |
| 6 | Nền tảng | Hai lệnh ghi chạy cùng lúc có thể ghi đè manifest | Trung bình | Khóa `state/lock` |
| 7 | Tuân thủ | Chưa nói rõ công cụ có gọi mạng hay gửi dữ liệu không | Trung bình | Mục Mạng và quyền riêng tư |
| 8 | Đặt tên | Tên account `claude-max` gắn gói vào tên | Trung bình | Quy ước `<chủ-sở-hữu>-<agent>[-<làn>]` |
| 9 | Kiến trúc | Thiếu thứ tự ưu tiên cấu hình, thuật ngữ, ADR, cấu trúc thư mục tài liệu | Trung bình | Bổ sung các mục tương ứng |
| 10 | Người dùng hằng ngày | Không có lệnh đăng xuất; `--purge` xóa thư mục khi agent vẫn còn phiên | Trung bình | Thêm `sqd account logout` |
| 11 | Đặt tên | Hook `stop-typecheck`, `format` đặt theo sự kiện, không theo vai trò | Thấp | `gate-typecheck`, `format-on-edit` |
| 12 | Đặt tên | Lệnh nội bộ ở cấp cao nhất chiếm chỗ của lệnh công khai tương lai | Thấp | Gom dưới `squadrn internal` |
| 13 | Đặt tên | `docs-depends.toml` dùng động từ làm danh từ; `versions.lock` không phải file khóa sinh tự động | Thấp | `internal/compat/docs.toml`, `internal/compat/agents.toml` |
| 14 | Đặt tên | Package `paths` dễ nhầm với `path` và `filepath`; `1password` không hợp lệ làm tên package Go | Thấp | `xdg`, `onepassword` |
| 15 | Logic | Khóa `allow` lặp thông tin của khóa `claude`, `codex` và tạo thêm một loại lỗi cấu hình | Thấp | Bỏ `allow`; có khóa nào thì agent đó được phép |
| 16 | Kiến trúc | Thiếu tầng hiển thị riêng sau khi có đặc tả UX | Thấp | Package `ui` |
| 17 | Kiểm thử | Chưa nói lỗi ở chế độ `--json` ra luồng nào | Thấp | Một đối tượng trên stdout, kể cả khi lỗi |

### Vòng rà soát 3: đối chiếu docs chính thức

Vòng này đọc toàn văn các trang trước đó mới đọc qua trích đoạn, và giải các giả định trả lời được bằng docs thay vì máy thật.

| Phát hiện | Nguồn | Đã sửa |
| --- | --- | --- |
| Có `claude auth login`, `claude auth logout`, và `claude auth status` trả JSON với mã thoát 0 hoặc 1 | [CLI reference](https://code.claude.com/docs/en/cli-reference) | `account login`, `account logout` và `doctor` dùng ba lệnh này; bỏ bước hỏi người dùng tự xem `/status` |
| Đặt `CLAUDE_CONFIG_DIR` thì mọi đường dẫn `~/.claude`, gồm `agents/`, chuyển vào thư mục đó | [.claude directory](https://code.claude.com/docs/en/claude-directory) | Gỡ khỏi danh sách xác minh |
| Plugin nạp từ `CLAUDE_CODE_PLUGIN_DIRS` hiện với hậu tố `@inline` trong `claude plugin list --json` | [Plugin loading](https://code.claude.com/docs/en/plugins/loading) | `doctor` kiểm `squadrn-core@inline`; thiết kế chỉ dùng một đường dẫn nên không phụ thuộc ký tự phân cách |
| Sandbox bật bằng `sandbox.enabled`; trên Linux cần `bubblewrap` và `socat`, thiếu thì chạy không sandbox | [Sandboxing](https://code.claude.com/docs/en/sandboxing) | Khóa cụ thể trong settings; `init` và `doctor` kiểm hai gói |
| Quy tắc Bash chỉ khớp đúng dạng lệnh; `git status`, `diff`, `log` đã là lệnh chỉ đọc có sẵn; có `disableBypassPermissionsMode` | [Permissions](https://code.claude.com/docs/en/permissions) | Rút gọn danh sách cho phép, thêm khóa chặn chế độ bỏ qua quyền |
| `claude -p` trong repo chưa tin cậy vẫn dùng hook và `env` của repo | [Permissions](https://code.claude.com/docs/en/permissions) | `sqd run` thêm `--setting-sources user` khi không có terminal |
| Danh sách tên miền của Codex chỉ có hiệu lực khi bật cả `network_access` và `network_proxy` | [Agent approvals](https://learn.chatgpt.com/docs/agent-approvals-security.md) | Sửa dòng Mạng trong cấu hình nền Codex |
| Docs chỉ khẳng định chế độ `file` tách theo `CODEX_HOME`; không nói gì về `keyring` | [Codex auth](https://learn.chatgpt.com/docs/auth.md) | Mặc định `cli_auth_credentials_store = "file"`; `keyring` vào danh sách xác minh |
| `codex logout` là lệnh ổn định | [Codex CLI reference](https://developers.openai.com/codex/cli/reference) | Gỡ khỏi danh sách xác minh |
| `~/.claude/CLAUDE.md` có thể lọt vào workspace qua cơ chế tìm CLAUDE.md ở thư mục tổ tiên (báo cáo cộng đồng) | Bài viết cộng đồng, chỉ tham khảo | `sync` ghi `claudeMdExcludes` tuyệt đối, `doctor` cảnh báo; hành vi gốc vào danh sách xác minh |

### Vòng rà soát 4: chạy thật trên macOS và Linux

Vòng này soi các chỗ đặc tả sẽ hỏng khi gặp máy thật, repo thật và hệ điều hành thật, thay vì chỉ đối chiếu nội bộ.

| # | Vai trò | Phát hiện | Mức | Đã sửa |
| --- | --- | --- | --- | --- |
| 1 | Người dùng hằng ngày | `sync` ghi đè `.envrc` có sẵn của repo khách hàng (nix, asdf, biến dự án) | Cao | Không ghi đè; dùng `.envrc.squadrn` và một dòng `source_env_if_exists` |
| 2 | Bảo mật | direnv chỉ nạp `.envrc` gần nhất: repo con có `.envrc` riêng làm biến tài khoản biến mất, agent chạy nhầm tài khoản mà không báo | Cao | `doctor` quét và báo `fail` khi thiếu `source_up`; hướng dẫn đặt workspace ở thư mục khách hàng |
| 3 | Nền tảng | So chuỗi đường dẫn thô sai trên macOS (không phân biệt hoa thường, `/tmp` là liên kết) | Cao | Chuẩn hóa bằng `EvalSymlinks`, so không phân biệt hoa thường trên macOS |
| 4 | Nền tảng | Timeout chỉ giết tiến trình con trực tiếp, để lại `tsc` mồ côi | Trung bình | Nhóm tiến trình riêng, SIGTERM rồi SIGKILL cả nhóm |
| 5 | Bảo mật | `.envrc` có thể bị commit nhầm vào repo khách hàng | Trung bình | `doctor` kiểm `git check-ignore`, gợi ý `.git/info/exclude` |
| 6 | Phát hành | Actions ghim theo tag có thể bị dời; build không tái lập được; không có SBOM | Trung bình | Ghim theo SHA, `mod_timestamp`, SBOM, cập nhật phụ thuộc tự động |
| 7 | Nền tảng | Xoay vòng `events.jsonl` trong hook có thể đua với hook khác | Thấp | Chỉ xoay vòng trong lệnh ghi đang giữ khóa |
| 8 | Người dùng hằng ngày | Thiếu lệnh shell completion trong cây lệnh | Thấp | Thêm `sqd completion bash \| zsh` |
| 9 | Kiến trúc | Chưa ghi hướng mở rộng nên dễ thiết kế lõi chặn đường sau này | Thấp | Mục Sau bản 1.0 |

### Vòng rà soát 5: cắt bỏ và chuẩn bị công khai

Tiêu chí: một phần chỉ ở lại bản 1.0 nếu lợi ích của nó lớn hơn độ phức tạp và bề mặt lỗi nó kéo theo, cho một công cụ công khai dùng bởi senior engineer.

| Quyết định | Lý do |
| --- | --- |
| `.envrc` và direnv thay bằng shim | Giải account lúc chạy; không ghi file vào repo người khác; bỏ được phụ thuộc direnv, lỗi repo con, nguy cơ commit nhầm, bước `direnv allow` |
| Bỏ liên kết `core/current` | Shim biết phiên bản của chính nó và tự giải nén plugin |
| `docs check` rời khỏi binary, thành `tools/docscheck` | Chỉ người duy trì cần; bớt mã và mạng trong binary phát hành |
| Bỏ `self update`, thêm Homebrew ở 1.0 | Kiểm chữ ký trong Go cần thư viện sigstore lớn; Homebrew và trình cài đã kiểm chữ ký |
| Hồ sơ chỉ chứa dữ liệu | Bỏ toàn bộ cơ chế tin cậy mã thực thi; plugin dùng chung đi qua marketplace chính thức của Claude Code |
| Bỏ `workspace remove`, `account remove`; thêm `account purge` | Hồ sơ là khai báo, `sync` hội tụ; xóa bảng TOML giữ chú thích là phức tạp mà ít giá trị |
| Bỏ hook `format-on-edit`, `guard-migrations` | Thuộc từng dự án; `guard-migrations` chặn nhầm migration vừa tạo chưa chạy |
| Bỏ nhật ký sự kiện ở 1.0 | Ít lợi, thêm bề mặt quyền riêng tư; chuyển thành tùy chọn sau 1.0 |
| Chỉ giữ profile `review` và agent `explorer` của Codex | Các profile khác chỉ là bí danh cho cờ có sẵn |
| Code intelligence và statusline thành khuyến nghị | Lựa chọn riêng của từng người; không đáng thêm cấu hình do `sync` quản lý |
| Thêm `SQUADRN_DISABLE`, tài liệu tiếng Anh làm bản chính, kênh báo lỗ hổng riêng | Người dùng công khai cần lối thoát, tài liệu đọc được, và quy trình bảo mật chuẩn |

### Vòng rà soát 6: tính đúng đắn, độ bền, hiệu năng, tầm quốc tế

Vòng này hỏi một câu khác các vòng trước: hệ thống giữ được những tính chất nào, chứng minh bằng cách nào, và hỏng ra sao khi gặp điều kiện bất lợi.

| # | Góc nhìn | Phát hiện | Mức | Đã sửa |
| --- | --- | --- | --- | --- |
| 1 | Kỹ sư full-stack dùng thật | Agent cài qua mise, asdf, volta hay npm toàn cục có shim riêng tìm lại `claude` qua PATH, nên hai shim gọi nhau vô hạn | Cao | Shim xóa thư mục của mình khỏi PATH tiến trình con; bộ đếm `SQUADRN_SHIM_DEPTH` (INV-8) |
| 2 | Kỹ sư hệ thống | Sập giữa lúc ghi file và cập nhật manifest làm manifest lệch khỏi đĩa, phá INV-5 | Cao | Nhật ký ý định, `fsync` file và thư mục cha, `Recover` (INV-7) |
| 3 | Nhà khoa học máy tính | Đặc tả mô tả hành vi nhưng không nêu tính chất phải giữ, nên không có tiêu chí chứng minh | Trung bình | Chín bất biến `INV-1` tới `INV-9`, mỗi bất biến gắn với test |
| 4 | Nhà nghiên cứu bảo mật | Đầu vào hook chịu ảnh hưởng của model qua prompt injection nhưng không có giới hạn kích thước hay thời gian | Trung bình | Giới hạn stdin, độ dài lệnh, thời hạn cứng; bốn fuzz target |
| 5 | Kỹ sư hiệu năng | Ngân sách hiệu năng có nhưng không có cơ chế chặn hồi quy | Trung bình | Benchmark đường nóng, so bằng `benchstat`, ngưỡng 20% |
| 6 | Kỹ sư hỗ trợ người dùng | Khi agent dùng nhầm account, người dùng không có cách xem shim đã quyết định gì | Trung bình | Lệnh `sqd which` |
| 7 | Kỹ sư DX | Lỗi trong `squadrn.toml` chỉ lộ ra khi chạy lệnh | Thấp | JSON Schema cho editor |
| 8 | Kỹ sư chuỗi cung ứng | Chưa nêu mức đảm bảo nguồn gốc build | Thấp | Nhắm SLSA Build Level 2, job kiểm build tái lập |
| 9 | Biên tập quốc tế | Ví dụ dùng tên khách hàng thật; thuật ngữ chưa có bản tiếng Anh | Thấp | Ví dụ chuyển sang `acme`, `globex`; bảng thuật ngữ thêm cột tiếng Anh |

### Vòng rà soát 7: sức mạnh của cấu hình agent

Vòng này rà riêng phần cấu hình agent, vốn ít được kiểm chứng nhất.

| # | Phát hiện | Mức | Đã sửa |
| --- | --- | --- | --- |
| 1 | Cấu hình nền ghi cứng lệnh của pnpm và cổng `typecheck`, sai với người dùng npm, yarn, bun, Go, Python | Cao | Sáu preset theo toolchain; một workspace khai báo được nhiều toolchain; cổng chọn lệnh theo lockfile của từng repo |
| 2 | Danh sách mạng của sandbox chỉ có registry npm và áp chung cho account, dễ khiến người dùng tắt hẳn sandbox | Cao | Tên miền theo preset và theo workspace |
| 3 | Cấu hình theo dự án không có chỗ đặt nếu không ghi file vào repo | Cao | Tách tầng account và tầng workspace; shim nạp tầng workspace bằng `claude --settings` |
| 4 | Định tuyến model dễ bị hiểu là tự động trong khi chỉ là hướng dẫn | Trung bình | Model mặc định theo workspace; ghi rõ giới hạn trong mục Vận hành thực chiến |
| 5 | Không đo được cấu hình agent có hiệu quả không | Trung bình | Bảy ca `claude plugin eval` với đường cơ sở không plugin, ngưỡng 0.8 |
| 6 | Bộ eval phải nằm trong thư mục plugin nhưng không được vào binary | Thấp | Chỉ thị nhúng liệt kê rõ thư mục; `TestAssets_ExcludesEvals` |

### Vòng rà soát 8: đối chiếu docs Claude Platform

Vòng này đối chiếu phần cấu hình với chỉ mục docs chính thức tại `platform.claude.com/llms.txt` và các trang Claude Code liên quan.

| # | Phát hiện | Mức | Đã sửa |
| --- | --- | --- | --- |
| 1 | Biến `ANTHROPIC_AUTH_TOKEN` và các biến WIF còn sót trong shell được Claude Code ưu tiên hơn đăng nhập đã lưu, nên workspace subscription có thể chạy bằng danh tính khác | Cao | Shim bỏ đặt cả nhóm biến; `doctor` cảnh báo |
| 2 | Bí danh `haiku` của bậc `fast` trỏ tới Haiku 5.5, cần Claude Code từ v2.1.293, trong khi mốc tối thiểu đang là v2.1.280 | Cao | Nâng mốc tối thiểu lên v2.1.293 |
| 3 | Bậc `deep` ghi cứng `opus`, bỏ lỡ Fable là model mạnh nhất của Claude Code | Trung bình | `deep` nhận `fable` cho gói có quyền Fable (`best` chỉ dùng ở `agent.model`, vì subagent không nhận nó); thêm `agent.model` nhận cả `opusplan` |
| 4 | Làn CI trên GitHub Actions dùng API key lưu lâu dài trong khi đã có Workload Identity Federation | Trung bình | Kiểu `auth = "wif"`, rule ghim repo và nhánh; API key là phương án dự phòng |
| 5 | Hai skill chưa có mô tả viết sẵn; `commit-message` thiếu ví dụ; eval chỉ chạy một model | Trung bình | Frontmatter theo hướng dẫn chính thức, ba ví dụ, eval chạy với Haiku, Sonnet, Opus |
| 6 | Chưa có hướng dẫn tiết kiệm token khi dùng công cụ ngoài | Thấp | Thứ tự CLI, MCP kiểu Code Mode, MCP truyền thống; lọc output bằng script; ghi rõ phạm vi và giới hạn dữ liệu của programmatic tool calling |
| 7 | Agent build có thể dựa vào kiến thức cũ về model và API | Thấp | Mẫu `CLAUDE.md` yêu cầu đối chiếu `llms.txt` của hai trang docs |

### Vòng rà soát 9: khai thác toàn bộ Claude Code

Vòng này đi qua toàn bộ chỉ mục docs của Claude Code, xét từng nhóm tính năng, và đọc kỹ các trang chạm tới cách ly, chi phí và bảo trì.

| # | Phát hiện | Mức | Đã sửa |
| --- | --- | --- | --- |
| 1 | Background service, phiên agent view, Remote Control và teammate khởi động từ binary mà không tra PATH, nên đi vòng qua shim; phiên dispatch bằng `@<repo>` có thể chạy sai account | Cao | Launcher qua `processWrapper` ở tầng account; bất biến INV-10 |
| 2 | Nhắn tin giữa các phiên bật sẵn và không phân biệt account; Claude có thể tự gửi tóm tắt sang phiên của khách hàng khác | Cao | Tầng account từ chối nhận, cô lập máy; tầng workspace chặn `ListAgents`; mở lại theo workspace |
| 3 | Kết nối IDE hỏng với mọi account ngoài mặc định vì file khóa IDE nằm trong thư mục account | Cao | `sync` tạo liên kết `ide`; lệnh `sqd ide` cho extension VS Code |
| 4 | Không phát hiện được khi account đăng nhập nhầm danh tính | Trung bình | Khóa `identity`, kiểm khi đăng nhập và khi `doctor` |
| 5 | Subagent review tự viết trùng với `/code-review` có sẵn trên mọi gói | Trung bình | Bỏ subagent; plugin còn hai hook, hai skill; eval còn năm ca |
| 6 | Advisor tool, effort và Code Mode chưa được dùng | Trung bình | Khóa `agent.advisor`, `agent.effort`, `agent.code_mode` (tắt mặc định, có cảnh báo sandbox) |
| 7 | Cấm lồng workspace quá chặt với người để mọi dự án trong một thư mục | Trung bình | Cho lồng, thư mục cụ thể nhất thắng |
| 8 | Worktree do công cụ ngoài đặt bên ngoài workspace bị giải sai account | Trung bình | Đọc file `.git` của worktree để giải theo repo gốc |
| 9 | Chưa có cách nhìn tổng thể tính năng nào được dùng, tính năng nào bỏ qua, và vì sao | Thấp | Ma trận khai thác Claude Code; mục điểm mở rộng và hợp đồng ổn định |
| 10 | Preset toolchain viết cứng trong mã | Thấp | Chuyển thành dữ liệu `internal/compat/toolchains.toml` |

### Vòng rà soát 10: account và workspace

| # | Phát hiện | Mức | Đã sửa |
| --- | --- | --- | --- |
| 1 | Đặc tả trộn hai khái niệm: account (danh tính, người trả tiền) và workspace (bối cảnh khách hàng), hàm ý mỗi khách hàng một account, trong khi người dùng thực tế dùng account của công ty A cho khách hàng B hay account cá nhân cho việc công ty | Trung bình | Mục Account và workspace: tách hai khái niệm, ghép tự do, cách ly theo workspace |
| 2 | Hệ quả hợp đồng của việc dùng chung account (quản trị viên tổ chức thấy dữ liệu phiên, điều khoản gói cá nhân) chưa được nói ra | Trung bình | Nêu rõ trong đặc tả và tài liệu người dùng; khóa `client`, dòng info trong `which` và `doctor`, không chặn |
| 3 | Quy ước tên account dễ hiểu nhầm là đặt theo khách hàng | Thấp | Account đặt theo chủ sở hữu; workspace đặt theo khách hàng; hồ sơ mẫu có khách hàng Globex dùng account cá nhân |

### Vòng rà soát 11: trace vòng đời người dùng

Vòng này không thêm tính năng. Nhóm đi theo vòng đời của một người dùng thật (cài, khởi tạo, thêm account, thêm workspace, sync, làm việc hằng ngày kể cả phiên nền, nâng cấp, gỡ) và kiểm ở mỗi bước xem phần sửa ở vòng 8 đến 10 còn khớp với phần viết từ các vòng trước không. Cả bốn lỗi mức cao đều cùng một kiểu: một quyết định mới không được truyền tới mọi chỗ phụ thuộc vào nó.

| # | Phát hiện | Mức | Đã sửa |
| --- | --- | --- | --- |
| 1 | Luồng `workspace add` vẫn từ chối thư mục lồng nhau, trái quy tắc lồng của vòng 9 | Cao | Chỉ từ chối thư mục trùng; báo khi thư mục chuyển sang workspace mới |
| 2 | Launcher chỉ so account; khi nhiều workspace dùng chung account (vòng 10), phiên dispatch sang workspace khác chạy với quyền, tên miền, model và chính sách của workspace cũ | Cao | Launcher so theo workspace qua `SQUADRN_WORKSPACE`; INV-10 mở rộng |
| 3 | Gỡ cài đặt giữ thư mục account nhưng không nói gỡ `processWrapper` và `apiKeyHelper`; sót `processWrapper` làm Claude Code từ chối mọi phiên nền | Cao | Bước gỡ khóa, liên kết `ide`, supervisor và setting VS Code |
| 4 | Đường dẫn binary trong hook, `processWrapper`, `apiKeyHelper` có thể là đường dẫn Cellar của Homebrew, bị xóa khi nâng cấp | Cao | Dùng đường dẫn ổn định trên PATH, không giải liên kết; thêm dòng xác minh |
| 5 | Shim chèn `--settings` và `--setting-sources user` vào cả lệnh con không mở phiên như `claude auth status`, `claude update` | Trung bình | Chỉ chèn khi mở phiên; danh sách lệnh con trong compat; dòng xác minh |
| 6 | Luồng `account login` không kiểm `identity`, không có dòng cho `wif`; danh mục lỗi thiếu mã cho hai tính năng mới | Trung bình | Kiểm identity; dòng `wif`; mã `auth.identity_mismatch`, `launch.wrong_workspace` kèm chuỗi thông điệp |
| 7 | Trình tự `sync` và mô tả adapter Claude chưa nhắc file tầng workspace và liên kết `ide` | Trung bình | Cập nhật thứ tự `Apply` và phạm vi ghi |
| 8 | Bảng cấu hình nền còn ghi model chỉ theo `agent.tier` và statusline không do squadrn hỗ trợ | Trung bình | Cập nhật hai dòng |
| 9 | Làn tự động ghi "luôn dùng account riêng", mâu thuẫn với dòng `setup-token` và mô hình account mới | Thấp | Viết lại theo kiểu xác thực của làn |
| 10 | Tóm tắt chưa nhắc launcher | Thấp | Cập nhật quyết định 2 |
| 11 | Quy tắc kiểm hồ sơ thiếu ràng buộc cho các khóa mới (`effort`, `model`, `advisor`, `identity`, `wif`, gói `team`) | Thấp | Thêm một quy tắc |
| 12 | Mô tả dọn dẹp của `sync` chưa tính file tầng workspace của workspace đã bỏ | Thấp | Đưa vào phần dọn dẹp |

### Vòng rà soát 12: kiểm trên máy và chốt mặc định

Vòng này chạy các giả định không cần đăng nhập trên Linux với Claude Code 2.1.334, codex-cli 0.173.0 và Go 1.24.7, đọc lại docs Authentication và WIF reference, trace các mục CI, phát hành, docscheck, kiểm thử, rồi chốt các quyết định mặc định với chủ dự án.

- **Cao:** shim chèn cờ trước lệnh con làm sáu lệnh phiên nền (`daemon`, `attach`, `logs`, `stop`, `rm`, `respawn`) thành prompt và mở phiên tốn token. Sửa: danh sách lệnh không mở phiên đầy đủ, chỉ chèn ngay sau tên lệnh, `sync` lưu mục Commands của `--help` làm lưới an toàn.
- **Cao:** danh sách biến bị bỏ đặt thiếu `CLAUDE_CODE_OAUTH_TOKEN` và ba biến chọn nhà cung cấp đám mây, cả bốn đều xếp trên đăng nhập subscription; profile trong `~/.config/anthropic` dùng chung giữa các account. Sửa: bỏ đặt cả nhóm cho mọi kiểu auth, đặt `ANTHROPIC_CONFIG_DIR` theo account, `doctor` cảnh báo.
- **Trung bình:** trên Linux sandbox bỏ qua mẫu glob của luật Read với lệnh shell. Sửa: `guard-bash` chặn lệnh shell đọc `.env*`, `*.pem`, `*.key`.
- **Trung bình:** mẫu `doctor` ghi khoảng kiểm thử tới 2.1.320 trong khi Code Mode cần 2.1.323; `docs.toml` thiếu 15 trang mà đặc tả đã dựa vào; `eval.yml` và lệnh eval chưa theo ba model; kịch bản test thiếu launcher, lệnh con không mở phiên, gỡ cài; cây repo còn `agents/` của plugin lõi và thiếu `eval.yml`; Homebrew tap vừa ghi "sau 1.0" vừa ghi "có từ 1.0". Đã sửa tất cả.
- **Thấp:** `claude doctor` không báo khóa lạ trong settings, nên squadrn tự giữ danh sách khóa hợp lệ.
- **Quyết định:** Apache-2.0; repo công khai từ commit đầu; chỉ tiếng Anh, bỏ `docs/vi/`; một người review bảo mật thật trước v0.2.0. Shell (bash, zsh, `sqd env --format fish`) và kênh hỗ trợ giữ như mặc định.
