# Mã nguồn

Một phần của [đặc tả squadrn-cli](../spec.md).

## Công nghệ và cấu trúc mã

Đề xuất viết bằng **Go**, phát hành bằng **GoReleaser**; Rust và TypeScript trên Bun đều được cân nhắc và có lý do loại.

### Yêu cầu quyết định lựa chọn

- Một file thực thi tĩnh, không cần runtime cài sẵn.
- Khởi động nhanh: hook chạy ở mọi lần agent dùng công cụ.
- Biên dịch chéo bốn đích (macOS và Linux, x64 và arm64) từ một máy CI.
- Ít phụ thuộc, vì công cụ nằm cạnh thông tin đăng nhập.
- Một người duy trì lâu dài được.

### So sánh

| Tiêu chí | Go | Rust | TypeScript trên Bun |
| --- | --- | --- | --- |
| Kích thước binary | Nhỏ, không kèm runtime nặng; đo chính xác trong spike | Nhỏ nhất | Khoảng 96 MB mỗi file (đã đo); gzip 23 đến 40 MB |
| Khởi động | Vài mili giây | Vài mili giây | Khoảng 25 ms (đã đo) |
| Biên dịch chéo | Có sẵn trong toolchain qua `GOOS` và `GOARCH`, tắt CGO | Cần công cụ thêm, ví dụ cargo-zigbuild, nhất là cho macOS ([GoReleaser](https://goreleaser.com/blog/rust-zig)) | Có sẵn, đã chạy thử |
| Thư viện chuẩn cho việc của công cụ | Đủ: tiến trình con, hash, nhúng file bằng `embed` | Cần nhiều crate | Đủ |
| Tiền lệ cùng loại | `gh`, `direnv`, `chezmoi` đều viết bằng Go | Có, ít hơn | Ít |
| Học với dev TypeScript | Nhanh, ngôn ngữ nhỏ | Chậm nhất | Không cần học |

Go thắng ở chỗ quan trọng nhất với công cụ này: binary nhỏ, khởi động tức thì, biên dịch chéo không cần công cụ phụ, và thư viện chuẩn đủ cho gần như mọi việc. Rust mạnh hơn ở hiệu năng và an toàn bộ nhớ, nhưng công cụ này chủ yếu đọc ghi file và chạy tiến trình con, nên lợi thế đó không đáng chi phí học và build. Bun cho tốc độ viết nhanh nhất, nhưng mỗi binary gần 100 MB và gắn chặt với một runtime.

### Phụ thuộc

| Nhu cầu | Lựa chọn | Lý do |
| --- | --- | --- |
| Đọc TOML | `github.com/pelletier/go-toml/v2` | Thuần Go, ít phụ thuộc bắc cầu |
| Lệnh con, trợ giúp, shell completion | `github.com/spf13/cobra` | Chuẩn của `gh` và `kubectl`, sinh completion cho bash, zsh và fish |
| Phân tích lệnh shell cho `guard-bash` | `mvdan.cc/sh/v3/syntax` | Bộ phân tích shell của `shfmt`; bắt được lệnh lồng trong đường ống và subshell mà biểu thức chính quy bỏ sót |
| Phát hiện terminal | `golang.org/x/term` | Thư viện phụ chính thức của Go |
| Kiểu giá trị cờ, lỗi cờ có kiểu | `github.com/spf13/pflag` | Đã đi kèm cobra; import trực tiếp để `--color` kiểm giá trị lúc phân tích và để đổi lỗi cờ sang chuỗi của `msg` (ADR-0011) |
| Test CLI đầu cuối (chỉ trong test) | `github.com/rogpeppe/go-internal` (testscript) | Chỉ import từ file `_test.go`, không vào binary phát hành (ADR-0009) |
| Mọi thứ khác | Thư viện chuẩn | `os/exec`, `crypto/sha256`, `embed`, `io/fs`, `text/template` |

Quy tắc: mỗi phụ thuộc mới cần một dòng lý do trong ghi chú quyết định; CI chạy `govulncheck` ở mọi commit. Công cụ phát triển chạy bằng `go run <module>@<phiên-bản>` ghim cố định, như `govulncheck`, không phải phụ thuộc của module và không nằm trong `go.mod`.

### Cấu trúc mã

```text
squadrn-cli/
  cmd/squadrn/main.go           # điểm vào duy nhất; chọn chế độ shim hay CLI theo argv[0]
  internal/
    cli/                        # lệnh cobra, một file một lệnh: sync.go, account_login.go
    shim/                       # chế độ shim: tìm binary thật, giải workspace, exec
    ui/                         # màu, bảng, câu hỏi, dòng tiến trình, output JSON
    msg/                        # danh mục chuỗi hiển thị, khóa trùng với mã lỗi
    xdg/                        # thư mục XDG, mở rộng ~, chuẩn hóa và so khớp đường dẫn
    profile/                    # đọc, kiểm, nối bảng vào squadrn.toml
    workspace/                  # giải workspace theo thư mục, dựng biến môi trường
    config/                     # đọc config.toml của máy (ADR-0015)
    agent/                      # giao diện Adapter và kiểu dùng chung
      claude/                   # adapter Claude Code
      codex/                    # adapter Codex
    secret/                     # Ref, Value, Resolver; bốn backend là file trong package (ADR-0019)
    state/                      # manifest, sao lưu, ghi nguyên tử, khóa tiến trình
    hook/                       # guard-workspace, guard-bash, gate-typecheck, notify-limit, track-session, note-peers
    doctor/                     # kiểm tra offline
    usage/                      # số đo hạn mức statusline ghi lại cho từng account (ADR-0039)
    spectest/                   # đọc đặc tả cho test, để mã và đặc tả không lệch nhau
    session/                    # trạng thái từng phiên do hook track-session và track-codex-session ghi, cho sqd ps (ADR-0047, ADR-0073)
    compat/                     # nhúng agents.toml: khoảng phiên bản agent đã kiểm thử
      compat.go  agents.toml  toolchains.toml
    assets/                     # nhúng plugin lõi
      assets.go                 # go:embed liệt kê từng thư mục, không gồm evals/
      plugins/squadrn-core/     # .claude-plugin/, hooks/, skills/, evals/
  tools/docscheck/              # công cụ của người duy trì, không nằm trong binary phát hành
    main.go  docs.toml
  schema/squadrn.schema.json    # JSON Schema của hồ sơ, sinh từ kiểu Go
  testdata/script/              # test CLI đầu cuối, mỗi kịch bản một file .txtar
  internal/<pkg>/testdata/fuzz/<Target>/  # corpus của từng fuzz target, cạnh package của nó
  docs/
    adr/                        # ghi chú quyết định, 0001-write-in-go.md, ...
    reference/                  # tham chiếu lệnh, sinh từ cobra
    verification.md             # kết quả kiểm chứng trên máy thật, theo phiên bản agent
  .github/workflows/            # ci.yml, release.yml, docs-check.yml, fuzz.yml (eval chạy tay: make eval)
  .github/dependabot.yml        # cập nhật module Go và GitHub Actions hằng tuần, gộp bản minor và patch
  .github/ISSUE_TEMPLATE/       # form báo lỗi và đề xuất; issue trống bị tắt
  .github/pull_request_template.md
  .claude/settings.json         # cấu hình Claude Code dùng chung cho người đóng góp: tắt attribution
  .claude/skills/               # skill của dự án, nguồn duy nhất cho mọi agent
  .agents/ .codex/ .gemini/ .cursor/  # chỉ trỏ về AGENTS.md, .claude/skills/ và MCP server codegraph (CONTRIBUTING.md, "Coding agents")
  scripts/verify-assumptions.sh # kiểm giả định trên máy thật; kết quả được chép tay vào docs/verification.md
  scripts/check-coverage.sh     # kiểm ngưỡng độ phủ từ một coverprofile
  scripts/bench-compare.sh      # so benchmark đường nóng với nhánh gốc bằng benchstat
  install.sh  Makefile  .goreleaser.yaml  .golangci.yml  go.mod  go.sum
  README.md  SECURITY.md  CONTRIBUTING.md  CHANGELOG.md  LICENSE
  AGENTS.md                     # chỉ dẫn cho agent, dùng chung cho Claude Code và Codex; bàn giao giữa các phiên nằm trong mô tả PR
  CLAUDE.md                     # chỉ một dòng @AGENTS.md
```

Hai ràng buộc của `go:embed` quyết định vị trí file nhúng: mẫu nhúng không được đi lên thư mục cha, nên plugin và dữ liệu tương thích phải nằm bên trong package nhúng chúng; và file hoặc thư mục bắt đầu bằng dấu chấm bị bỏ qua nếu không có tiền tố `all:`. Chỉ thị nhúng vì vậy liệt kê rõ `all:plugins/squadrn-core/.claude-plugin`, `plugins/squadrn-core/hooks`, `plugins/squadrn-core/skills`, và cố ý không gồm `evals/` (mục Đánh giá cấu hình agent). Hai test `TestAssets_IncludesPluginManifest` và `TestAssets_ExcludesEvals` kiểm điều này ở mọi commit.

### Giao diện adapter

Mọi khác biệt giữa các agent nằm sau một giao diện; thêm một agent là:

1. thêm tên vào `profile.Agents()`, danh sách duy nhất mà profile, shim, completion, bảng và JSON cùng đọc;
2. viết adapter, trả về từ `workspace.Machine.Adapter`;
3. thêm biến trỏ tới thư mục account vào `xdg.AccountVars`, mục trong `internal/compat/agents.toml`, chữ trong `textsOf` (`internal/cli/agents.go`) và mục trong `tools/docscheck/docs.toml`.

`TestAgents_EachIsComplete` và `TestTextsOf_EveryAgent` báo mục 2, 3 còn thiếu. Chỗ nào chỉ dành cho một agent thì nêu tên agent đó, nên agent mới không vô tình nhận cách xử lý của Claude: gói và số liệu dùng (`plan`, `usage`, `use --next`), `[tier.<agent>]`, hook, câu của `sqd version` và `sqd doctor --report`.

```go
type Adapter interface {
    Name() string                                         // "claude", "codex"
    Detect(ctx context.Context) (Install, error)          // đường dẫn, phiên bản; không mở phiên
    Env(a profile.Account, w profile.Workspace) []EnvVar  // biến shim đặt khi chạy agent; không bao giờ có bí mật
    StartSecret(a profile.Account) (StartSecret, bool)    // bí mật đọc ngay trước exec (ADR-0078)
    Plan(a profile.Account, p profile.Profile) []state.Change // file sẽ ghi khi sync
    LaunchArgs(a profile.Account, w profile.Workspace) []string // đối số shim chèn trước đối số của người dùng
    Login(ctx context.Context, a profile.Account, t Terminal) error // chạy lệnh đăng nhập chính thức
    Status(ctx context.Context, a profile.Account) (AuthStatus, error) // không tiêu token; ErrUnsupported nếu agent không có lệnh
}
```

### Nguyên tắc viết mã

- **Plan rồi apply:** mọi lệnh ghi tạo danh sách thay đổi trước; `--dry-run` chỉ in danh sách đó, nên không bao giờ lệch với lần chạy thật.
- **Ghi nguyên tử:** ghi file tạm cùng thư mục rồi đổi tên.
- **Tiến trình con luôn có timeout** qua `context`.
- **Không trạng thái toàn cục:** đường dẫn, biến môi trường và đồng hồ được truyền vào, để test chạy song song với `HOME` giả.
- **Bí mật có kiểu riêng:** kiểu `secret.Value` in ra `[redacted]` khi bị format, nên không thể vô tình lọt vào log.

### Quy ước đặt tên trong mã nguồn

Một tên chỉ có một nghĩa trong toàn dự án: cùng một khái niệm dùng cùng một từ ở tên package, tên lệnh, khóa TOML, mã lỗi và tài liệu.

| Đối tượng | Quy ước | Ví dụ đúng | Tránh |
| --- | --- | --- | --- |
| Package | Một từ, chữ thường, số ít, không gạch dưới, không chung chung | `profile`, `secret`, `docscheck`, `onepassword` | `utils`, `common`, `helpers`, `paths` |
| File Go | snake\_case theo khái niệm; test đặt cạnh file | `envrc.go`, `envrc_test.go` | `Envrc.go`, `envrcUtils.go` |
| File lệnh trong `cli` | Một file một lệnh, tên theo đường lệnh | `account_login.go`, `self_uninstall.go` | `commands.go` chứa mọi lệnh |
| Kiểu | PascalCase, danh từ; không lặp tên package khi tránh được | `agent.Adapter`, `state.Change`, `secret.Ref`, `secret.Value` | `agent.AgentAdapter` |
| Interface | Đặt theo hành vi; một phương thức thì đuôi `-er` | `Adapter`, `Resolver` | `IAdapter`, `AdapterInterface` |
| Hàm và phương thức | Động từ cho hành động, danh từ cho truy vấn; không tiền tố `Get` | `Plan`, `Apply`, `Resolve`, `WorkspaceFor(dir)` | `GetWorkspace`, `DoSync` |
| Hàm tạo | `New` hoặc `NewX` | `state.NewManifest` | `CreateManifest` |
| Biến | camelCase; ngắn khi phạm vi hẹp, đủ nghĩa khi phạm vi rộng | `ws`, `acct`, `profilePath` | `data`, `tmp2`, `theWorkspace` |
| Từ viết tắt | Viết hoa toàn bộ | `JSON`, `URL`, `ID`, `TTY`, `XDG` | `Json`, `Url` |
| Hằng số | Như biến, không viết hoa toàn bộ | `defaultTimeout`, `MaxSchema` | `DEFAULT_TIMEOUT` |
| Lỗi | Sentinel `ErrX`, kiểu `XError`; thông điệp viết thường, không chấm cuối | `ErrProfileNotFound`, `ValidationError` | `ProfileNotFoundErr` |
| Mã lỗi công khai | `<miền>.<lý-do>`; cùng chuỗi làm khóa thông điệp trong `msg` | `profile.invalid`, `secret.unresolved`, `state.locked` | `ERR_042` |
| Khóa TOML | snake\_case; tên bảng số ít | `trusted_commit`, `[account.acme-claude]` | `trustedCommit`, `[accounts]` |
| Biến môi trường | `SQUADRN_` + SNAKE\_CASE | `SQUADRN_PROFILE_DIR` | `SQD_DIR` |
| Account | `<chủ-sở-hữu>-<agent>[-<làn>]` | `acme-claude`, `acme-codex-ci`, `personal-claude` | `claude-max` (gắn gói vào tên) |
| Hook | `<vai-trò>-<đối-tượng>`; vai trò là `guard`, `gate`, `format`, `notify` hoặc `track` | `guard-bash`, `gate-typecheck` | `stop-typecheck` (tên sự kiện thay vai trò) |
| Test | `TestX_Hành-vi` mô tả kết quả; kịch bản `<lệnh>_<tình-huống>.txtar` | `TestWorkspaceFor_NestedRejected`, `sync_idempotent.txtar` | `TestSync2` |
| Nhánh, commit, tag, PR | Conventional Commits; nhánh `<type>/<chủ-đề>` như `feat/...`, `fix/...`; tag `vX.Y.Z`; tiêu đề PR theo Conventional Commits và merge bằng squash; không mã mốc trong tên nhánh, commit hay PR; không dòng attribution AI | `feat(sync): render hooks with absolute path`, nhánh `feat/profile` | `update stuff`, `feat/m2-profile`, `feat: add profile (M2)` |

Tên account không chứa tên gói, vì gói có thể đổi (Pro lên Max) trong khi đường dẫn thư mục, lịch sử phiên và các workspace trỏ tới account thì không nên đổi theo.

## Tên và quy ước

Sản phẩm, repo và gói là `squadrn-cli`; lệnh gõ hằng ngày là `sqd`, kèm tên đầy đủ `squadrn`. Squadron là một phi đội: nhiều chiếc bay chung đội hình, mỗi chiếc có phi công riêng, đúng mô hình nhiều agent với tài khoản tách biệt. `sqd` là ba chữ dễ nhận ra của squad, ngắn và gợi đúng tên sản phẩm. Tên này trùng với lệnh `sqd` của Subsquid (gói npm `@subsquid/cli`), một CLI cho dev blockchain, nên trình cài kiểm `command -v sqd` trước khi tạo liên kết: nếu đã có lệnh khác mang tên đó, nó chỉ cài tên đầy đủ `squadrn` kèm cảnh báo, và `doctor` báo xung đột. Tên sản phẩm được chọn sau khi loại chín ứng viên đã bị dùng (phụ lục).

### Ngữ pháp lệnh

Cấu trúc `sqd <danh-từ> <động-từ> [đối số] [cờ]`, theo cách của `gh` và `kubectl`. Các động từ dùng thường xuyên và không thuộc danh từ nào đứng ở cấp cao nhất: `init`, `doctor`, `sync`, `env`, `which`, `run`, `version`. Danh từ giữ nghĩa đen (`workspace`, `account`, `agent`), không đổi theo chủ đề phi đội: chủ đề nằm ở tên sản phẩm, còn lệnh phải tự giải thích cho người mới.

| Loại | Quy ước | Ví dụ đúng | Tránh |
| --- | --- | --- | --- |
| Danh từ | Số ít, chữ thường | `workspace`, `account`, `profile`, `secret`, `ide`, `self` | `workspaces`, `Accounts` |
| Động từ | Tập cố định | `add`, `list`, `show`, `login`, `logout`, `purge`, `adopt`, `pull`, `status`, `path`, `check`, `install`, `uninstall` | `create`, `delete`, `remove` làm tên chính; không có lệnh xóa bảng khỏi hồ sơ (ADR-0008) |
| Alias | Chỉ cho lệnh hay gõ | `ws` cho `workspace`, `ls` cho `list` | Alias chồng alias |
| Cờ | Kebab-case, có dạng dài | `--dry-run`, `--json`, `--yes` | `--dryRun`, `--dry_run` |
| Cờ ngắn | Chỉ cho cờ an toàn | `-y`, `-q`, `-h` | Cờ ngắn cho `--dry-run` hay `--purge` |
| Xác nhận | `--yes` trả lời có cho câu hỏi | `account add --yes` | Dùng `--force` để bỏ qua câu hỏi |
| Vượt kiểm tra | `--force` chỉ vượt một rào an toàn cụ thể | `sync --force` khi phiên bản agent chưa kiểm chứng | `--force` mặc định trong script |

### Định danh, biến môi trường và file

- **Binary và shim:** cài `squadrn` và liên kết `sqd`; nếu máy đã có một `sqd` khác, chỉ cài tên đầy đủ. Shim là hai script `claude` và `codex` trong `~/.local/share/squadrn/shims/` (ADR-0091).
- **Tên workspace và account**: `^[a-z][a-z0-9-]{1,31}$`. Account đặt theo chủ sở hữu của account, tức công ty hay cá nhân cấp và trả tiền cho nó, không theo khách hàng mà nó phục vụ: mẫu `<chủ-sở-hữu>-<agent>[-<làn>]`, ví dụ `acme-claude` (account do Acme cấp), `acme-codex-ci`, `personal-claude`. Workspace đặt theo khách hàng hay dự án, ví dụ `acme`, `globex`, `personal`.
- **Biến môi trường:** tiền tố đầy đủ `SQUADRN_`, danh sách ở mục Hành vi hệ thống; tôn trọng chuẩn chung `NO_COLOR`.
- **File:** `squadrn.toml` (hồ sơ), `config.toml` (thiết lập máy); khoảng phiên bản agent nhúng ở `internal/compat/agents.toml`; danh sách hành vi docs ở `tools/docscheck/docs.toml`.
- **Repo và plugin:** lõi `squadrn-cli`, hồ sơ cá nhân `squadrn-profile` (riêng tư), plugin Claude Code `squadrn-core`.
- **Ngôn ngữ:** lệnh, cờ và thông báo bằng tiếng Anh để lỗi tra cứu được; tài liệu cũng chỉ bằng tiếng Anh.
- **Mã nguồn:** theo bảng ở mục Quy ước đặt tên trong mã nguồn.
