# Vận hành

Một phần của [đặc tả squadrn-cli](../spec.md).

## Làn tự động

Làn tự động là mọi lần agent chạy không có người ngồi trước terminal: script trên máy cá nhân, CI, tác vụ theo lịch. Làn này tắt mặc định và dùng account có kiểu xác thực hợp với làn: token từ `claude setup-token` cho script cá nhân, API key có trần chi phí hoặc Workload Identity Federation cho CI. Token từ `claude setup-token` chỉ dùng cho suy luận: không mở được Remote Control, không tải connector của claude.ai, và không được đọc khi chạy với `--bare` (Authentication). Không bao giờ dùng đăng nhập tương tác của người dùng cho việc chạy thay người khác.

| Trường hợp | Claude Code | Codex |
| --- | --- | --- |
| Script cá nhân, chạy binary chính thức trên máy của mình | Account `oauth-token`: token từ `claude setup-token` sau một tham chiếu bí mật (ADR-0078) | Account `api-key` riêng |
| CI dùng chung, sản phẩm, chạy thay người khác | Account `api-key` (Claude Console), key cấp qua `apiKeyHelper` | Account `api-key`, theo khuyến nghị của docs Codex |
| Chế độ chạy | `claude -p` với `--permission-mode dontAsk` và `--allowedTools` liệt kê rõ | `codex exec` với profile phù hợp |

Công cụ không đếm được token, nên trần chi tiêu phải đặt ở phía nhà cung cấp, trên trang quản lý của account API key. Trong CI, `sqd run <agent> --account <tên> -- <đối số>` thay cho shim khi PATH của CI không có thư mục shim: nó đặt đúng biến môi trường, bỏ đặt các biến chọn nguồn xác thực như shim (mục Shim), chỉ giữ biến WIF cho account `wif`, rồi chạy binary.

Một rủi ro riêng của làn này: khi chạy `claude -p` trong repo chưa được tin cậy, hook, khối `env` và các lệnh trợ giúp như `apiKeyHelper` trong settings của repo vẫn được dùng ([Permissions](https://code.claude.com/docs/en/permissions)). Vì vậy shim và `sqd run` thêm `--setting-sources user` khi có `-p` hoặc stdout không phải terminal, trừ workspace có `trust_repos` (ADR-0087), để repo không do mình viết không chạy được mã của nó trong làn tự động.

**GitHub Actions: ưu tiên Workload Identity Federation thay cho API key.** Với WIF, mỗi lần chạy workflow đổi token định danh do GitHub ký lấy một token truy cập Anthropic sống ngắn, nên repo không cần lưu secret `ANTHROPIC_API_KEY` nào ([WIF with GitHub Actions](https://platform.claude.com/docs/en/manage-claude/wif-providers/github-actions)). Account `auth = "wif"` trong hồ sơ không có `secret`; `sqd run` giữ nguyên các biến WIF của job thay vì bỏ đặt chúng; `doctor` trong CI kiểm đủ `ANTHROPIC_FEDERATION_RULE_ID`, `ANTHROPIC_ORGANIZATION_ID`, `ANTHROPIC_SERVICE_ACCOUNT_ID` và file mà `ANTHROPIC_IDENTITY_TOKEN_FILE` trỏ tới. Federation rule phải ghim đúng repo, đúng nhánh được bảo vệ và chủ sở hữu, để pull request từ fork không lấy được token. Docs WIF mới nêu SDK và CLI `ant`; việc Claude Code đọc các biến này nằm trong danh sách xác minh, và nếu không được, làn CI quay về API key có trần chi phí như cũ.

## Kho bí mật

Hồ sơ chỉ chứa tham chiếu; công cụ giải tham chiếu ngay trước khi dùng, chuyển giá trị thẳng vào tiến trình cần nó, và không bao giờ lưu giá trị.

| Tham chiếu | Backend | Lệnh giải | Hợp với |
| --- | --- | --- | --- |
| `pass:openai/acme-ci` | pass | `pass show openai/acme-ci` (dòng đầu) | Linux; macOS nếu đã cài pass |
| `keychain:squadrn/openai-acme-ci` | macOS Keychain | `security find-generic-password -s squadrn -a openai-acme-ci -w` | macOS |
| `op://Dev/OpenAI CI/credential` | 1Password CLI | `op read "op://Dev/OpenAI CI/credential"` | Cả hai, nếu dùng 1Password |
| `env:OPENAI_CI_KEY` | Biến môi trường | Đọc biến | CI, nơi hệ thống CI đã cấp bí mật |

- Dạng hợp lệ, kiểm khi nạp hồ sơ (ADR-0019): `pass:<đường-dẫn>` tương đối trong kho, không phần rỗng, `.` hay `..`, không bắt đầu bằng `-`; `keychain:<service>/<account>`, hai phần không rỗng, account được chứa `/`; `op://<vault>/<item>/[<section>/]<field>`, như tham chiếu bí mật của 1Password; `env:<TÊN>` là tên biến hợp lệ. Tên trong `pass:`, `keychain:` và `op://` được chứa dấu cách thường nhưng không ở hai đầu; không tham chiếu nào có ký tự điều khiển.
- Giá trị chỉ đi qua stdin hoặc biến môi trường của đúng tiến trình con, không qua đối số dòng lệnh, file tạm hay log.
- Chương trình của backend chạy với môi trường của tiến trình, stdin rỗng và stderr bị bỏ: chỉ stdout mang giá trị, và không gì backend in ra lọt qua squadrn. Mỗi lần giải tối đa 30 giây, output tối đa 1 MiB; `pass` lấy dòng đầu, các backend khác bỏ một ký tự xuống dòng cuối; giá trị rỗng là lỗi.
- `sqd secret check` giải mỗi tham chiếu một lần (một tham chiếu dùng chung cho nhiều account chỉ hỏi mật khẩu một lần), in mỗi account một dòng `ok` hoặc `fail` kèm lý do lấy từ loại lỗi (`pass exited with status 1`, `op is not installed`, `the value is empty`), rồi một dòng tóm tắt đếm tham chiếu, không đếm account; có tham chiếu không giải được thì thoát 3, mỗi tham chiếu đó thêm một lỗi `secret.unresolved` vào JSON. Không in giá trị.
- `squadrn internal secret-resolve <account>` là lệnh nội bộ cho `apiKeyHelper`: in giá trị không kèm xuống dòng. Nó chỉ ghi vào pipe hay socket, nơi `apiKeyHelper` đọc: stdout là terminal (key hiện lên màn hình) hay file (key nằm trên đĩa) thì từ chối với `usage.invalid` (ADR-0019). Chương trình backend bị ngắt bởi tín hiệu là `ErrInterrupted`. Claude Code chạy helper qua `/bin/sh`, gửi output trong cả `X-Api-Key` và `Authorization: Bearer`, cache 5 phút và chạy lại khi gặp 401 hay 403 ([Settings reference § apiKeyHelper](https://code.claude.com/docs/en/settings-reference.md)); sync quote đường dẫn binary cho shell.
- Token của account `oauth-token` đi vào biến `CLAUDE_CODE_OAUTH_TOKEN` của đúng tiến trình `claude`, giải ngay trước `exec`. Launcher chỉ giải khi biến đó thiếu, tối đa 2 giây, và gọi `pass` với `PASSWORD_STORE_GPG_OPTS` có `--pinentry-mode=error` để không hỏi mật khẩu. Tham chiếu `op://` bị từ chối với kiểu này, vì `op` có thể ra mạng (INV-9, ADR-0078).
- Công cụ không tạo hay xoay vòng bí mật; việc đó thuộc người dùng và kho bí mật của họ. `sqd account token` chỉ mở chương trình của kho trên terminal của người dùng để họ tự dán token (ADR-0078).

## Vận hành thực chiến

Mỗi việc bắt đầu bằng việc chọn đúng playbook và chỉ được coi là xong khi qua cổng kiểm chứng của playbook đó; người viết code và người review luôn là hai context khác nhau. Lý do theo docs: Claude dừng khi việc *trông* đã xong, nên nếu không có phép kiểm tra máy chạy được, bạn trở thành vòng kiểm tra ([Best practices](https://code.claude.com/docs/en/best-practices.md)).

### Playbook theo loại việc

| Loại việc | Agent và bậc | Trình tự | Cổng "xong" |
| --- | --- | --- | --- |
| Tính năng lớn, nhiều file | Claude; `deep` lập kế hoạch, `balanced` viết | Claude phỏng vấn rồi viết `SPEC.md`; `/clear`; plan mode, sửa kế hoạch bằng `Ctrl+G`; code trong worktree riêng | Test, typecheck, lint xanh; `/code-review` không còn lỗi về tính đúng; Codex profile `review` đã xem |
| Sửa lỗi | Claude `balanced` | Viết test tái hiện lỗi và thấy nó đỏ; sửa nguyên nhân gốc | Test tái hiện chuyển xanh, bộ test liên quan xanh |
| Việc nhỏ, mô tả được bằng một câu | Claude `balanced` | Bỏ plan mode, làm thẳng | Typecheck xanh |
| Đọc tài liệu, nghiên cứu | Subagent `Explore`, hoặc agent `explorer` của Codex | Giao câu hỏi hẹp; kết quả ghi ra file có nguồn | Tóm tắt có đường dẫn nguồn |
| Review PR | Codex profile `review` cùng `/code-review` của Claude | Hai reviewer độc lập, khác hãng model | Danh sách lỗi chỉ gồm vấn đề về tính đúng hoặc yêu cầu |
| Commit và PR | Skill `commit-message` ở phiên chỉ nạp diff; `gh pr create` | Theo mẫu PR của repo | CI xanh trên server |
| Sửa hàng loạt nhiều file | Claude với `/batch` | Chia cho 5 đến 30 subagent, mỗi cái một worktree; thử trên 2 đến 3 file trước | Mỗi worktree tự qua typecheck và test |

**Token và công cụ ngoài.** Mô tả của mỗi công cụ MCP chiếm context ở mọi lượt, nên thứ tự ưu tiên khi dự án cần một dịch vụ ngoài là: CLI trước (`gh`, `aws`, `wrangler`), vì agent tự khám phá dần qua `--help` và output lọc được bằng shell; MCP server kiểu Code Mode, chỉ gồm hai công cụ `search` và `execute` với chi phí context cố định, khi API quá lớn ([Cloudflare Code Mode](https://blog.cloudflare.com/code-mode-mcp)); MCP truyền thống sau cùng, khai báo trong subagent cần nó. Khi một lệnh trả kết quả lớn, agent nên viết script lọc rồi chỉ đưa kết quả đã lọc vào context. Đây là cùng ý tưởng với programmatic tool calling của Claude API; nhưng tính năng đó thuộc Messages API cho ứng dụng tự build, không phải thiết lập của Claude Code, và nếu dùng trong dự án khách hàng thì lưu ý nó không đủ điều kiện ZDR, container giữ dữ liệu tới 30 ngày ([Programmatic tool calling](https://platform.claude.com/docs/en/agents-and-tools/tool-use/programmatic-tool-calling)).

Giới hạn của định tuyến, nói rõ để không ai hiểu nhầm: squadrn đặt model mặc định cho phiên chính theo `agent.tier` của workspace, và model của subagent theo bậc của gói. Chọn model cho từng việc trong phiên vẫn là quyết định của người dùng (`/model`, `/effort`) hoặc của agent khi giao việc cho subagent. Cột "Agent và bậc" trong bảng trên là hướng dẫn, không phải cơ chế tự động; tự chuyển model theo loại việc là một orchestrator, thuộc phi mục tiêu của bản 1.0.

### Thói quen trong phiên

- `/clear` giữa hai việc không liên quan; sửa sai cùng một chỗ quá hai lần thì `/clear` và viết lại prompt tốt hơn.
- Đặt tên phiên bằng `/rename` theo việc và quay lại bằng `claude --resume`.
- Câu hỏi bên lề dùng `/btw` để không làm phình context.
- Yêu cầu bằng chứng thay vì lời khẳng định: output của test, lệnh đã chạy và kết quả.
- Phiên chạy dài không giám sát đặt điều kiện bằng `/goal` để một bộ đánh giá riêng kiểm lại sau mỗi lượt.

### Đo hiệu quả

Bản 1.0 không thu thập số liệu nào: công cụ không thấy nội dung hội thoại hay số token, và một nhật ký sự kiện trên máy người dùng là thêm một bề mặt quyền riêng tư không tương xứng với lợi ích. Đo hiệu quả dựa vào nguồn sẵn có:

| Chỉ số | Nguồn | Hành động khi xấu |
| --- | --- | --- |
| Mức dùng theo account | Trang quản lý của nhà cung cấp và lệnh xem mức dùng trong phiên | Chuyển việc đọc sang bậc `fast` hoặc Codex |
| Lỗi lặp lại bị `gate-typecheck` chặn | Lý do chặn hiện ngay trong phiên; ghi vào `HANDOFF.md` khi lặp lại | Bổ sung CLAUDE.md hoặc skill |
| Phát hiện của reviewer bị bác bỏ | `HANDOFF.md` | Siết prompt reviewer |

Nhật ký sự kiện cục bộ, chỉ bật khi người dùng chọn, nằm trong mục Sau bản 1.0.
