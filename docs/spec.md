# Đặc tả thiết kế squadrn-cli: công cụ điều phối AI coding agent đa tài khoản

Nov 28, 2026 · @Tainjiao

## Tóm tắt

`squadrn-cli` (lệnh `sqd`) là một CLI cài bằng một lệnh trên macOS và Linux, biến một máy dev thành môi trường làm việc với nhiều tài khoản Claude Code và Codex: mỗi thư mục dự án tự gắn đúng tài khoản, agent được cấu hình mạnh hơn mặc định, và mọi hành vi công cụ dựa vào đều bám docs chính thức.

Vấn đề gốc không phải thiếu model mạnh. Khi dùng nhiều tài khoản và nhiều agent, năm việc đang làm tay: chọn danh tính, nạp chỉ dẫn, chọn model, kiểm chứng kết quả, theo dõi chi phí. Mỗi việc làm tay là một chỗ rò rỉ: token, thời gian, và nguy hiểm nhất là dữ liệu giữa các khách hàng.

Sáu quyết định chính:

1. **Chỉ cấu hình và khởi chạy binary chính thức.** Không gọi API bằng token subscription, không đọc hay sao chép credentials.
2. **Account được chọn theo thư mục ngay lúc agent khởi chạy**, qua shim `claude` và `codex` đặt đầu PATH, và qua launcher `processWrapper` cho các phiên Claude Code tự khởi động; không ghi file nào vào thư mục dự án.
3. **Lõi công khai tách khỏi hồ sơ riêng**, và hồ sơ chỉ chứa dữ liệu, không chứa mã thực thi.
4. **Plugin lõi nạp qua `CLAUDE_CODE_PLUGIN_DIRS`**, không cài vào thư mục account.
5. **Viết bằng Go**, phát hành bằng GoReleaser với checksum ký bằng cosign; cài bằng script hoặc Homebrew.
6. **Bí mật chỉ lưu dạng tham chiếu** tới pass, Keychain hoặc 1Password, không bao giờ lưu giá trị.

Trạng thái: đủ để build theo mục Kế hoạch triển khai; chủ dự án cần duyệt mục Quyết định mặc định trước bản 0.2. Một bản thử vứt đi đã cung cấp dữ kiện cho quyết định 4 và 5.

## Thuật ngữ

| Thuật ngữ | Tiếng Anh trong mã và tài liệu quốc tế | Nghĩa trong tài liệu này |
| --- | --- | --- |
| Workspace | workspace | Một cây thư mục, thường là thư mục của một khách hàng chứa nhiều repo, gắn với một bộ account; khai báo bằng `[workspace.<tên>]` |
| Account | account | Một danh tính đăng nhập của một agent, có thư mục cấu hình riêng |
| Hồ sơ | profile | Repo riêng của mỗi người, chứa `squadrn.toml` và chính sách; chỉ chứa dữ liệu |
| Lõi | core | Mã và plugin công khai đi kèm binary |
| Shim | shim | Liên kết tên `claude` hoặc `codex` trỏ tới `squadrn`, đặt đầu PATH; chọn account theo thư mục rồi chạy binary thật |
| Bậc | tier | `fast`, `balanced`, `deep`: mức năng lực model, ánh xạ sang model cụ thể theo gói |
| Làn | lane | Tương tác hoặc tự động; quyết định cách xác thực |
| Guard | guard | Hook chặn một hành động trước khi nó chạy |
| Gate | gate | Hook chặn agent kết thúc khi điều kiện chưa đạt |
| Kế hoạch | plan | Danh sách thay đổi một lệnh ghi sẽ làm, in ra trước khi áp |
| Bất biến | invariant | Tính chất hệ thống phải giữ ở mọi phiên bản, mã `INV-n` |

## Cách đọc đặc tả này

Đặc tả này là nguồn sự thật duy nhất để build `squadrn-cli`. Người hay agent build đọc theo bốn quy tắc:

- **Mục quy phạm, mặc định phải làm đúng:** Ràng buộc nền tảng, Kiến trúc tổng thể, Công nghệ và cấu trúc mã, Hợp đồng mã nguồn, Tên và quy ước, Mô hình dữ liệu, Hành vi hệ thống, Tính đúng đắn và hiệu năng, Đặc tả CLI, Đặc tả UX dòng lệnh, Luồng lệnh chi tiết, Adapter Claude Code, Nội dung plugin lõi, Adapter Codex, Làn tự động, Kho bí mật, Phát hành, Bảo mật, Theo dõi docs chính thức, Kiểm thử và CI, Nâng cấp và tương thích, Kế hoạch triển khai.
- **Mục tham khảo, giải thích lý do, không tạo yêu cầu mới:** Tóm tắt, Mục tiêu, Vận hành thực chiến, Lộ trình, Rủi ro, Rà soát theo vai trò, Phụ lục.
- **Đặc tả là mặc định, không phải giới hạn:** câu mô tả hành vi là yêu cầu mặc định ("lệnh dừng với mã 2" nghĩa là dừng với mã 2). Khi đặc tả sai, thiếu hoặc đã lỗi thời, người build được làm tốt hơn, theo ba nhóm: *tự quyết và ghi lại* với chi tiết nội bộ không đổi hành vi nhìn thấy được; *đề xuất và chờ duyệt* với mọi thứ người dùng hay script nhìn thấy (lệnh, cờ, output, JSON, mã lỗi, định dạng file, quy tắc hồ sơ), phụ thuộc mới, ranh giới package và tính năng mới, rồi ghi ADR trong `docs/adr/` sau khi được duyệt; *không bao giờ* vi phạm Ràng buộc nền tảng hay một bất biến `INV-n`. Docs chính thức hiện hành của Claude Code và Codex đứng trên đặc tả về hành vi của hai agent: làm theo docs, trích nguồn, và liệt kê mục đặc tả cần sửa.
- **Giả định chưa kiểm trên máy thật** nằm ở mục Việc cần xác minh. Mã dựa vào chúng phải có test hợp đồng và phải báo lỗi rõ khi giả định sai, không được âm thầm bỏ qua.

## Quyết định mặc định

Các quyết định dưới đây được chốt theo đề xuất để việc build không bị chặn; chủ dự án có thể đổi trước bản 0.2 bằng một ADR mới.

| Quyết định | Mặc định | Lý do |
| --- | --- | --- |
| Phạm vi người dùng | Công khai cho dev dùng nhiều account agent; các bản 0.x dành cho nhóm nhỏ dùng thử | Thiết kế, bảo mật và tài liệu viết cho người lạ ngay từ đầu |
| Giấy phép | Apache-2.0 (đã chốt 2026-12-02) | Điều khoản bằng sáng chế rõ ràng, phổ biến với công cụ dev |
| Repo lõi | Công khai từ commit đầu (đã chốt 2026-12-02) | Người dùng phải tự đọc được mã cài lên máy mình |
| Shell ở 1.0 | bash và zsh cho dòng PATH của shim; `sqd env --format fish` vẫn có | Hai shell phổ biến nhất trên macOS và Linux |
| Hỗ trợ | GitHub Issues và Discussions, theo khả năng; lỗ hổng bảo mật báo riêng qua GitHub Security Advisories | Không để lỗ hổng bị công bố trước khi có bản sửa |
| Review bảo mật | Một người review bảo mật thật, ngoài các agent, đọc mã shim, launcher, phần bỏ đặt biến xác thực, phần sync ghi settings, trình cài và hook trước khi gắn tag v0.2.0; phát hiện mức cao phải sửa xong trước tag (đã chốt 2026-12-02) | Shim và launcher chạy trước mọi phiên agent và quyết định phiên chạy bằng danh tính nào; tác giả và agent review dễ có chung điểm mù |
| Ngôn ngữ tài liệu | Chỉ tiếng Anh, cho mã, thông báo và tài liệu (đã chốt 2026-12-02) | Người dùng công khai; một bản duy nhất nên không có bản dịch phải giữ khớp |
| Phiên bản Go | Bản ổn định mới nhất lúc khởi tạo repo, ghi bằng `go` và `toolchain` trong `go.mod`; CI đọc phiên bản từ `go.mod`. Repo khởi tạo với `go 1.27.0` và `toolchain go1.27.4`: hai giá trị phải khác nhau, vì khi bằng nhau `go mod tidy` xóa dòng `toolchain` | Một nguồn phiên bản duy nhất |
| Module path | `github.com/hoangthaininh/squadrn-cli` (đã chốt 2026-12-04) | Khớp tên repo |
| Thỏa thuận AI với khách hàng | Ghi trong `policy` của workspace, trong hồ sơ riêng | Dữ liệu của từng người dùng, không thuộc lõi |

## Mục tiêu và tiêu chí thành công

Người dùng mục tiêu là dev full-stack và senior engineer dùng từ hai account agent trở lên, thường làm cho nhiều khách hàng hoặc nhiều tổ chức. Công cụ công khai, nên mọi thiết kế, thông điệp và tài liệu được viết cho người lạ dùng, không chỉ cho người viết ra nó.

### Mục tiêu

- **Cách ly theo workspace:** mỗi workspace, thường là một khách hàng hay một dự án, có bối cảnh riêng: settings, quyền, chỉ dẫn, chính sách. Phiên của workspace này không mang bối cảnh và không nhắn tin sang workspace khác. Account là danh tính và người trả tiền, ghép tự do với workspace.
- **Một nguồn cấu hình:** skill, subagent, hook và chỉ dẫn dùng chung được phân phối tới mọi tài khoản từ một repo có phiên bản.
- **Định tuyến theo việc:** bậc model và effort gắn với loại việc và với gói của từng tài khoản.
- **Kiểm chứng được:** một lệnh cho biết máy đang đúng hay sai, và sai ở đâu, mà không tiêu token.
- **Bám docs chính thức:** dự án biết công cụ phụ thuộc vào hành vi nào của agent, và người duy trì được báo ngay khi docs thay đổi.
- **Cài và gỡ sạch:** một lệnh cài, một lệnh gỡ, không để lại rác.

### Account và workspace

Hai khái niệm này tách biệt, và squadrn không áp đặt quan hệ giữa chúng:

|  | Account | Workspace |
| --- | --- | --- |
| Là gì | Danh tính và người trả tiền: ai đăng nhập, gói nào, tổ chức nào | Bối cảnh công việc: thư mục, chỉ dẫn, quyền, chính sách của một khách hàng hay dự án |
| Quan hệ | Một account phục vụ được nhiều workspace | Mỗi workspace chọn một account cho mỗi agent, đổi lúc nào cũng được |
| Cách ly | Không bắt buộc | Luôn luôn |

Người dùng có thể dùng account do công ty A cấp cho việc của khách hàng B, hay account cá nhân cho việc của công ty. Đó là quyết định của họ, không phải của công cụ. Nhưng hai hệ quả sau không phụ thuộc squadrn, và tài liệu người dùng nêu rõ chúng:

- **Account Team hoặc Enterprise của một tổ chức:** quản trị viên của tổ chức đó có công cụ quản trị trên dữ liệu phiên, gồm API lấy transcript phiên và API thống kê mức dùng, và mã được xử lý theo thỏa thuận giữa tổ chức đó với Anthropic. Dùng account này cho khách hàng khác cần đối chiếu với NDA của khách hàng.
- **Account cá nhân:** dữ liệu đi theo điều khoản của gói cá nhân. Trước khi dùng cho mã của công ty hay khách hàng, kiểm thiết lập quyền riêng tư về việc dùng dữ liệu để cải thiện model trong cài đặt claude.ai.

squadrn chỉ cho người dùng thấy, không chặn: workspace có khóa tùy chọn `client`; `sqd which` và `doctor` lấy tên tổ chức từ `claude auth status` và in một dòng thông tin khi tổ chức của account khác `client` của workspace, ví dụ `info  workspace globex runs on an account of Acme Inc.`. Người dùng ghi thỏa thuận áp dụng vào tệp `policy` của workspace.

### Phi mục tiêu (bản 1.0)

- Không tự viết orchestrator gọi API, không thay thế tính năng song song có sẵn của Claude Code hay Codex.
- Không hỗ trợ Windows gốc; WSL có thể chạy như Linux nhưng không được cam kết.
- Không tự cài Claude Code hay Codex; chỉ kiểm tra và trỏ tới hướng dẫn cài chính thức.
- Không có giao diện đồ họa.
- Không tự xoay account: đổi account luôn do người dùng ra lệnh. squadrn cho thấy mức dùng hạn mức và gợi ý, người dùng quyết định; tuân thủ điều khoản của từng nhà cung cấp là trách nhiệm của người dùng (ADR-0039).

### Tiêu chí thành công đo được

| Tiêu chí | Ngưỡng | Cách đo |
| --- | --- | --- |
| Thời gian từ máy trắng tới workspace đầu tiên chạy được | Dưới 10 phút, không tính thời gian đăng nhập | Bấm giờ với người dùng mới |
| Rò rỉ danh tính giữa workspace | 0 trường hợp | Test tích hợp kiểm biến môi trường và thư mục của từng workspace |
| Gỡ bỏ trả về trạng thái ban đầu | 100% file bị chạm được khôi phục | So snapshot trước khi cài và sau khi gỡ trong CI |
| Độ trễ shim và hook | Dưới 10 ms ở trung vị | Benchmark trong CI và đo trên máy thật trong spike |
| `doctor` phát hiện cấu hình sai | Mọi lỗi trong bộ lỗi mẫu | Test với các máy cố ý cấu hình sai |
| Nền tảng được kiểm thử | macOS Intel, macOS Apple Silicon, Fedora, Ubuntu | Ma trận CI và máy thật |

## Ràng buộc nền tảng

Các ràng buộc dưới đây không thương lượng; mọi quyết định phía sau phải thỏa mãn chúng.

### Pháp lý và điều khoản

- **OAuth subscription chỉ qua binary chính thức.** OAuth dành cho việc dùng thông thường Claude Code và ứng dụng gốc của Anthropic; ai xây sản phẩm hay dùng Agent SDK thì dùng API key ([Legal and compliance](https://code.claude.com/docs/en/legal-and-compliance.md)).
- **Không làm trung gian đăng nhập.** Bên thứ ba không được thu thập, lưu trữ hay làm trung gian thông tin đăng nhập hoặc session token claude.ai; đăng nhập phải hoàn tất qua luồng của chính Anthropic (cùng trang).
- **Mỗi người tự xác thực** bằng tài khoản hoặc key của chính mình; không bán lại hay làm trung gian việc dùng Claude (cùng trang).
- **Tự động hóa:** Claude Code có `claude setup-token` cho script và CI cá nhân ([Authentication](https://code.claude.com/docs/en/authentication)); Codex khuyên dùng API key cho workflow chạy bằng chương trình như CI/CD ([Codex auth](https://learn.chatgpt.com/docs/auth.md)).
- **Thương hiệu:** tên công cụ không chứa "Claude", "Anthropic", "Codex" hay "OpenAI"; README ghi rõ công cụ độc lập, không liên kết với hai công ty.

Hệ quả cho mã: công cụ không đọc `.credentials.json` hay `auth.json`, không sao chép token giữa thư mục, không gọi endpoint model, không vá hay bọc lại binary agent.

### Bảo mật

- Giá trị bí mật không bao giờ xuất hiện trên đĩa, trong log hay output; chỉ lưu tham chiếu.
- Không tự dùng `sudo`; cần quyền hệ thống thì in lệnh và hỏi.
- Repo hồ sơ chỉ chứa dữ liệu; `profile pull` từ chối mọi file thực thi, và mọi thay đổi phải được thấy và chấp thuận trước khi có hiệu lực.

### Official-first và nguồn sự thật

Thứ tự ưu tiên: tính năng chính thức, rồi lớp keo mỏng tự viết, cuối cùng mới tới công cụ bên thứ ba đã kiểm duyệt. Docs chính thức của Claude Code và Codex là nguồn sự thật duy nhất cho hành vi của hai agent; bài viết cộng đồng chỉ để tham khảo. Mọi hành vi công cụ dựa vào được ghi trong `tools/docscheck/docs.toml` (mục Theo dõi docs chính thức).

## Kiến trúc tổng thể

Ba nguồn vào (lõi, hồ sơ, kho bí mật) đi qua một CLI để tạo ba loại đầu ra trên máy; phía dưới cùng luôn là binary chính thức do người dùng tự đăng nhập.

&#91;embedded content: kiến trúc squadrn · 3 nguồn vào, 1 CLI, 3 đầu ra\]

Đọc từ trên xuống: lõi và hồ sơ chỉ là dữ liệu và cấu hình; CLI biến chúng thành thư mục account và plugin trên máy. Khi người dùng gõ `claude` hoặc `codex`, shim giải workspace từ thư mục hiện tại, đặt đúng biến môi trường, rồi chạy binary chính thức.

| Lớp | Trách nhiệm | Lệnh dùng lớp này |
| --- | --- | --- |
| L0 Danh tính | Ánh xạ thư mục sang account; shim đặt biến môi trường lúc agent khởi chạy | shim, `account`, `workspace`, `env` |
| L1 Tri thức | Plugin lõi, AGENTS.md toàn cục, skill | `sync` |
| L2 Định tuyến | Subagent Claude và custom agent Codex theo bậc và theo gói | `sync` |
| L3 Thực thi | Chạy binary chính thức với đúng môi trường | shim, `run`, `account login` |
| L4 Cưỡng chế | Ba hook, quy tắc quyền, sandbox | `internal hook` |
| L5 Quan sát | Kiểm tra offline, không tiêu token | `doctor`, `version` |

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
    hook/                       # guard-workspace, guard-bash, gate-typecheck, notify-limit, track-session
    doctor/                     # kiểm tra offline
    usage/                      # số đo hạn mức statusline ghi lại cho từng account (ADR-0039)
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

Mọi khác biệt giữa các agent nằm sau một giao diện; thêm Gemini hay Grok sau này là viết một adapter mới, thêm mục vào `tools/docscheck/docs.toml` và test, không sửa phần còn lại.

```go
type Adapter interface {
    Name() string                                         // "claude", "codex"
    Detect(ctx context.Context) (Install, error)          // đường dẫn, phiên bản; không mở phiên
    Env(a profile.Account, w profile.Workspace) []EnvVar  // biến shim đặt khi chạy agent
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

### Ghi chú quyết định (ADR)

Mỗi quyết định kiến trúc có một file trong `docs/adr/`, tên `NNNN-decision-name.md` bằng tiếng Anh, gồm bốn phần: bối cảnh, quyết định, hệ quả, trạng thái. Tám ADR đầu (0001 đến 0008) ghi lại các quyết định đã chốt trong đặc tả này và được viết ở M12; từ 0009 là quyết định phát sinh khi build:

| Số | Quyết định |
| --- | --- |
| 0001 | Viết bằng Go, phát hành bằng GoReleaser |
| 0002 | Nạp plugin lõi qua `CLAUDE_CODE_PLUGIN_DIRS`, không cài vào thư mục account |
| 0003 | Chọn account bằng shim lúc agent khởi chạy, không dùng `.envrc` |
| 0004 | Bí mật chỉ lưu dạng tham chiếu |
| 0005 | Không đọc credentials, không làm trung gian đăng nhập |
| 0006 | Mọi lệnh ghi theo mô hình plan rồi apply |
| 0007 | Hồ sơ chỉ chứa dữ liệu; plugin dùng chung phân phối qua marketplace chính thức của Claude Code |
| 0008 | Hồ sơ là khai báo, `sync` hội tụ máy về hồ sơ; không có lệnh xóa bảng trong TOML |
| 0009 | Dùng testscript (`github.com/rogpeppe/go-internal`) cho test CLI đầu cuối, chỉ trong test (đã có từ M0) |
| 0010 | Lấp chỗ trống của nền tảng: mã `state.invalid`, `plan.machine`, `apply.recovery_conflict`, chỉ hỏi khi stdin và stderr là terminal, bố cục `SQUADRN_HOME`, cờ toàn cục đến cùng lệnh đầu tiên dùng nó, khuôn trợ giúp, `--yes` trả lời cả xác nhận gõ tay (M1) |
| 0011 | Làm cứng nền tảng: thoát ký tự điều khiển trong output, lỗi cú pháp qua catalog, `--quiet` không hỏi khi thiếu `--yes`, cờ màu đứng sau thắng, mã `state.no_home`, chỉ in `Cancelled; nothing was changed.` khi đúng là chưa ghi gì; so khớp đường dẫn chưa chuẩn hóa Unicode là giới hạn đã biết |
| 0012 | Mã `state.io_failed` và `state.file_changed` thay `internal.unexpected` cho lỗi hệ thống khi đọc ghi file và cho file bị lưu giữa lúc `Apply` |
| 0013 | Quy tắc kiểm hồ sơ và cách `AppendTable` thêm bảng |
| 0014 | Đối chiếu docs Claude Code và Codex: gói `ultra`, effort không có `max`, giá trị advisor và bậc, quy tắc quyền bị bỏ qua; mã `state.symlink`; lỗi I/O của stdin, stderr và JSON; `hint` và `note` trong JSON; sửa trợ giúp; shim bỏ đặt biến Codex; thêm hàm của Printer |
| 0015 | Shim và workspace: `CLAUDE_CODE_PLUGIN_DIRS` đặt lên đầu, mã `workspace.not_synced` và `config.invalid`, shim dừng khi hồ sơ thiếu hay sai, ranh giới package và package `config`, tên account hay workspace lạ là `usage.invalid` có gợi ý, `run --account` ngoài workspace, định dạng `which`, `workspace show`, `statusline`, chuỗi `io.run`; shim luôn bỏ thư mục shim khỏi PATH và đặt độ sâu |
| 0016 | Kiểm trên máy thật: INV-10 do hook `guard-workspace` trên `UserPromptSubmit` thực thi, launcher là lớp chặn sớm; `processWrapper` là chuỗi; compat có danh sách lệnh mở phiên đứng trước cache `--help`, cập nhật danh sách lệnh con |
| 0017 | Hook `guard-workspace` có trước mốc hook: package `internal/hook` chỉ có hook này, lệnh `internal hook`, shim sinh `hooks.json` khi giải nén; hồ sơ hỏng thì chặn, đầu vào lạ thì cho qua, tên hook lạ thì chặn; xác nhận mục 10 của ADR-0015 |
| 0018 | Shim đặt lại độ sâu và giải lại khi thư mục hiện tại thuộc workspace khác `SQUADRN_WORKSPACE` thừa kế; ngoài mọi workspace thì không |
| 0019 | Bí mật: backend là file trong package `secret`; `Value` giữ byte sau closure; dạng tham chiếu chặt hơn và `op://` nhận dấu cách; định dạng `secret check`; `secret-resolve` chỉ ghi vào pipe, từ chối terminal và file bằng `usage.invalid`; INV-6 có ngoại lệ cho stdout của `secret-resolve` |
| 0020 | Adapter: `workspace.Machine.Adapters()` thay `agent.All()`; `agent.Host` truyền vào lúc khởi tạo; mẫu cấu hình trong đặc tả là nguyên file và được test so từng byte; mẫu `Explore.md`; thiếu `tier.codex` thì không ghi model; luật nhận ra cách cài; chiều phụ thuộc mới của adapter và `profile` (M5) |
| 0021 | Sync: file sinh nguyên bị sửa thì sinh lại kèm bản sao và cảnh báo, `config.toml` của Codex thì giữ; `settings.json` chỉ có mục theo khóa trong manifest, mục luôn là `created`, khóa người dùng đặt trước không bị nhận về; dạng khóa phần tử `path["giá trị"]`; chuỗi `apply.kept`, `apply.kept_key`, `apply.replaced`, khóa JSON `kept`; `--json`, `-q`, ngữ nghĩa `-w`; đường dẫn squadrn tự sở hữu ngoài manifest, plugin lõi ghi cả thư mục; skill Codex chung; agent chưa cài không kiểm phiên bản |
| 0022 | Hook: `hooks.json` đặt timeout Stop cố định 180 giây, `gate.timeout` là thời hạn của lệnh gate (chặn trên 175 giây) và hết hạn thì dừng cả nhóm tiến trình; cách gate chọn lệnh theo lockfile; `guard-bash` thêm refspec `+`, mục tiêu `rm` bỏ `/*` ở cuối, miễn `/dev/null` cho `dd`, process substitution và here-document đưa vào shell, `exec`/`nice`/`doas`/`eval`, `export` trần, chuyển hướng đọc file bí mật; lệnh xét bất kể tên công cụ; kiểm phần trước lỗi cú pháp; giới hạn độ sâu và thời hạn chặn; log `info:` ra stderr; `make eval` thêm `--ablation with-without` |
| 0023 | Doctor: 15 mã lỗi riêng (mã thoát 3); mức `info`; thoát 3 khi có cảnh báo hay lỗi, `errors` chứa mọi cảnh báo và lỗi; bí mật chỉ kiểm có tồn tại, không giải; kiểm `configDirectory` và `loginExpiresAt`; managed settings phát hiện qua plugin không nạp; ngân sách thời gian và nhóm tiến trình; khối kiểm tra trong phiên |
| 0024 | Lệnh quản lý: `account list/show` và JSON; account Claude Console đăng nhập bằng `--console`, `--email` theo `identity`; `workspace add --claude --codex`; liên kết `claude-ide` cho processWrapper của VS Code và các bản fork, sửa settings giữ chú thích; `profile status/path`; trường `line` trong manifest cho dòng PATH; `init` hỏi URL hồ sơ; mã `profile.unsigned`; in danh sách vấn đề của `profile.invalid` |
| 0025 | Phát hành: cask Homebrew, bản snapshot không ký, cờ và output của `sqd self uninstall` (M10) |
| 0026 | Docscheck: cắt mục theo tiêu đề, lưu văn bản mục và danh sách trang, mã thoát theo bit, so lệnh con của agent (M11) |
| 0027 | Tài liệu người dùng: tham chiếu lệnh sinh bằng golden test thay `cobra/doc`, dòng `Docs:` trỏ thư mục `docs/reference`, `account add` nối bảng bậc còn thiếu, script xác minh bằng tiếng Anh (M12) |
| 0028 | Release notes: nhóm commit theo Conventional Commits, phần đầu từ `tools/releasenotes`, `CHANGELOG.md` trỏ tới Releases; tag rc là pre-release không lên latest hay tap |
| 0029 | Gia cố bảo mật: gate chỉ chạy `gate.command` của hồ sơ; chặn `secret-resolve` bằng quy tắc deny và `guard-bash`; bỏ đặt biến account của agent không được phép; input hook không đọc được theo chính sách panic; `profile.not_approved` ở `sync` và `doctor`, `profile pull` duyệt commit tại chỗ, `init` kiểm chữ ký khi `require_signed`; che thông tin đăng nhập trong URL; khóa lạ trong `config.toml` là lỗi; `guard-bash` thêm dạng `${HOME:?}`, đọc file bí mật qua bộ lọc, xóa nhánh remote; hook Stop thoát 0 khi thiếu binary; shim sửa thư mục plugin có `hooks.json` lệch; `handoff` chỉ do người dùng gọi |
| 0030 | Luồng hồ sơ: `init --profile` không thay hồ sơ đã có (`profile.no_remote`, `profile.other_remote`), repo rỗng được ghi hồ sơ mẫu, repo không có `squadrn.toml` bị xóa (`profile.no_toml`); hồ sơ mẫu được commit và ghim, không còn `secret_backend`, `#:schema` theo tag; `init` không có terminal in dòng PATH thay vì dừng; `profile pull` có `profile.no_upstream` và `profile.diverged`; `policy` trong `policies/*.md` và có trong commit; workspace Codex đặt `agent.tier` cần `[tier.codex]`; schema có quy tắc `if`/`then` |
| 0031 | UX dòng lệnh: dòng `Run:` của `usage.confirmation_required` lặp lại đúng lệnh đã gõ kèm `--yes`; lỗi nhóm cờ của cobra và đối số thừa là `usage.invalid`; `--json` áp cho lỗi cờ bất kể thứ tự; `sqd <lệnh-sai> --help` báo như khi không có `--help`; `problems` trong JSON của `profile.invalid` và danh sách vấn đề dưới dòng `profile` của `doctor`; `account add` và `workspace add` kiểm cờ trước (`usage.invalid`), trùng tên là `account.exists` hay mã mới `workspace.exists` (thoát 1); `workspace add` cần `--claude` hoặc `--codex`; `account purge` lấy khóa, dừng supervisor, xóa cả hai thư mục cùng tên; mã mới `shim.missing`; câu chữ mới của `state.invalid`, `state.core_missing`, `secret.unresolved`, `shim.not_first`; `which` khi thiếu binary; `statusline` ẩn khỏi help; bỏ `-v`/`--verbose` và nhãn `skip`; tiêu đề `Plan for workspace` |
| 0032 | Ngưỡng phiên bản agent: `ceiling` trong `agents.toml` (minor kế tiếp từ 1.0, năm minor với 0.x); dưới ngưỡng thì `sync` chạy, `doctor` in `info`; mã `agent.version_unsupported` và `agent.version_unreadable`; `ceiling` trong `sqd version --json` |
| 0033 | Cài đặt và phát hành: `install.sh` chỉ cách cài pre-release khi chưa có bản chính thức và in bước `sqd init` (trước ADR-0044 là `sqd init --template`) đúng khi thư mục cài chưa ở `PATH`; `checksums.txt` gồm `install.sh`; cask không do GoReleaser đẩy mà do `release.yml` đẩy sau khi công bố; banner pre-release và khoảng trắng của release notes, bỏ scope `ci`/`docscheck`; `version.update_prerelease`; `make verify` không ghi đè `docs/verification.md` |
| 0034 | GitHub: lint một lần và test trên bốn nền tảng, job `ci` gom kết quả cho branch protection, release có `preflight`, build provenance, cask đẩy sau khi công bố, actionlint và zizmor, form issue và template PR |
| 0035 | Skill `commit-message` theo quy ước commit của chính repo, chỉ dùng Conventional Commits khi repo không có; mô tả không còn đọc như điều kiện kích hoạt cho model |
| 0036 | Siết guard và phiên: `SQUADRN_WORKSPACE` không thay cho phép so account (INV-10); `guard-bash` chặn input quá 1 MiB, kiểm tiếp sau lỗi cú pháp và đọc cú pháp zsh, đọc tùy chọn dài viết tắt của `git push`, `--force` chặn dù có lease, `-c remote.*`; thêm shell, lệnh bọc, lệnh in môi trường, lệnh đọc file và glob bí mật, `secret-resolve` qua biến và `xargs`; `guard-workspace` không có `cwd` thì kiểm thư mục của hook; shim bỏ biến của phiên cha khi đổi workspace hay account; sửa plugin lõi bằng hoán đổi nguyên tử |
| 0037 | Shim, launcher và mọi hook chỉ đọc bản chụp hồ sơ đã duyệt trong thư mục state, do `sync` ghi từ commit được chấp thuận; `sync` từ chối HEAD chưa duyệt và thay đổi chưa commit; `account add` và `workspace add` có `--commit`; mã `profile.no_snapshot`, `profile.uncommitted`, `profile.not_synced`, `profile.not_a_repo` |
| 0038 | UX dòng lệnh vòng hai: dòng `Run:` là lệnh trần, gợi ý sửa là cả dòng lệnh đã sửa, gợi ý cờ gần đúng; `sqd completion bash\|zsh\|fish`; `doctor` in mã và lệnh sửa dưới từng dòng, gộp lệnh ở cuối, `workspace.not_synced` một lần mỗi workspace, cảnh báo `workspace.dir_missing` và `workspace.gate_missing`; trả lời không thoát 1; `sync` in bước tiếp và `dry_run` trong JSON; mã `agent.exec_failed`; bỏ `[ui]`, `[log]` khỏi `config.toml` |
| 0039 | Dùng account linh hoạt: bỏ phi mục tiêu không xoay account, đổi account luôn do người dùng ra lệnh; `sqd statusline` đọc `rate_limits` và ghi số đo vào `usage/<account>.json` trong thư mục state; lệnh `sqd usage`; `sync` đề nghị khóa `statusLine`, không ghi đè của người dùng (`Preserve` trên khóa JSON); `usage_warn` trong `config.toml`; ký hiệu `·`, `⚠`, `↻`, `→` chỉ trên dòng statusline; workspace nhận danh sách account (pool), `sqd use` với `--continue` (chỉ Claude) và `selected.json`, INV-10 theo pool, statusline gợi ý account ít dùng nhất của pool |
| 0040 | CI chạy đúng phần thay đổi cần: job `changes` phân loại đường dẫn của pull request (chỉ đường dẫn liệt kê sẵn mới được bỏ qua; Markdown ngoài `internal/` chỉ chạy test; push lên `main`, tag và chạy tay luôn chạy đủ); bench chỉ chạy khi thay đổi chạm tới package được đo, và chỉ build hai package đó; `lint` và `test (ubuntu)` có cache Go riêng, chỉ `main` ghi, tối đa một lần mỗi ngày; mọi step chạy với `pipefail`; không thêm lần chạy đủ nền tảng hằng đêm vì chưa từng có lỗi riêng nền tảng nào |
| 0042 | CLI UX vòng ba: gợi ý khi gõ sai cho mọi giá trị (agent, giá trị cờ), lỗi nhóm cờ báo trước lỗi đối số, `--version`/`-v`, cột area của `doctor` theo dữ liệu, xuống dòng có thụt lề, tiêu đề in đậm, dòng tiến độ cho `sync` và `profile pull`, lỗi I/O nói "nothing was changed" khi chưa ghi gì, màu chủ đạo neon cyan |
| 0043 | Phiên tìm thư mục của squadrn qua account: `sync` ghi `dirs.json` trong thư mục data; launcher, hook, `statusline` và `secret-resolve` đọc nó khi `CLAUDE_CONFIG_DIR` hay `CODEX_HOME` là thư mục account, để phiên mà công cụ khởi động với `HOME` riêng (review, eval) vẫn thấy hồ sơ; `doctor` cảnh báo `state.anchor_stale` khi thiếu hay lệch |
| 0044 | Lần chạy đầu ngắn gọn: `init` trên terminal dẫn dắt tới phiên đầu (account, thư mục hiện tại làm workspace, `sync`, đăng nhập); `--auth` mặc định `subscription`; `plan` của account Claude là tùy chọn, không có thì mỗi bậc dùng bí danh mặc định; `workspace add` mặc định thư mục hiện tại và account Claude duy nhất; hồ sơ không có remote tự commit bảng `sqd` nối; hồ sơ có remote chỉ commit với `--commit` hay khi trả lời có; `sync` đề nghị commit thay đổi chưa commit của hồ sơ cục bộ; `sqd` không đối số in trạng thái thư mục hiện tại; `env` ẩn khỏi help |
| 0054 | Hồ sơ không có remote không cần commit: `sync` dùng thư mục như hồ sơ không có `trusted_commit`, hiện các dòng đổi so với bản chụp và hỏi; `account add` và `workspace add` không tự commit nữa (chỉ khi `--commit`); bỏ `profile.uncommitted_changes`, `profile.commit_changes_confirm`, `profile.commit_update`; hồ sơ có remote giữ nguyên `profile.uncommitted` |
| 0055 | `doctor` trong phiên do shim khởi động (`SQUADRN_SHIM_DEPTH` có giá trị) không báo `shim.not_first` hay `shim.missing` cho agent không trỏ tới shim, vì shim đã bỏ thư mục của nó khỏi PATH (INV-8); thay bằng một dòng `info` `doctor.shim.in_session` gợi ý chạy `sqd doctor` trong shell mới |
| 0058 | Với hồ sơ do chính `sync` duyệt (không có `trusted_commit`, hay không có remote và có thay đổi chưa commit), `sync` in cả các dòng đổi của `AGENTS.md` dưới `profile.changes` rồi mới hỏi, vì file này thành chỉ dẫn của mọi account Codex; bản chụp có thêm `approved/<khóa>/AGENTS.md`; `sync` đọc mỗi file một lần và áp đúng nội dung đã hiện |
| 0059 | `install.sh` không tự hạ cấp: bản `squadrn` trong thư mục cài mới hơn bản của kênh thì dừng với mã 1 trước khi tải, in lệnh lên bản mới nhất và lệnh quay về bằng `SQUADRN_VERSION`; `SQUADRN_VERSION` cài mọi phiên bản; `sqd version` in lệnh cập nhật của cả hai kênh cho binary cài bằng script |
| 0060 | Cảnh báo `workspace.advisor_deprecated` từ `doctor` (thoát 3) và `sync` (mỗi lần chạy, không đổi mã thoát) cho workspace có account Claude đặt `agent.advisor`, vì Claude Code tắt advisor từ 2027-01-05; không cảnh báo khi `CLAUDE_CODE_ENABLE_DEPRECATED_ADVISOR=1`; khóa vẫn hợp lệ và vẫn được ghi |
| 0061 | Bốn lệnh `claude --help` không liệt kê: `remote-control` và `rc` nhận `--settings <file tầng workspace>` ngay sau tên lệnh (danh sách `server` của compat), không kèm `--setting-sources`; `self-hosted-runner` và `self-hosted-agent-proxy` giữ nguyên đối số |
| 0062 | `channel-stable.yml` chạy tay nhận `tag` và `reason`: đưa một bản lên `stable` ngay, chỉ bỏ qua bảy ngày chờ; vẫn phải là bản chính thức đã công bố, mới hơn stable, không có issue `regression` đang mở; commit ở tap ghi `(stable, early)` và lý do |
| 0063 | Một luật xếp hạng account cho statusline, thông báo hết hạn mức, `sqd ps` và `least-used`: theo cửa sổ đầy hơn; số đo cũ vẫn tính khi cửa sổ 5h đã reset; statusline chỉ gợi ý account đã biết còn dưới 90%, các nơi khác nêu account tốt nhất còn lại; `sqd use --next`; mã `workspace.no_spare_account`; với `least-used`, lựa chọn bằng `sqd use` hết hiệu lực khi account đó hết hạn mức; `sqd use` cảnh báo khi account đang hết hạn mức |
| 0064 | `account show` hỏi agent và in cách đăng nhập thật (`login`, `email`, `organization`), cảnh báo khi khác hồ sơ; `account list --status` in cách đăng nhập, gói và ngày hết hạn của mọi account, không có email; `--json` thêm `status`; OAuth token không còn bị gọi là subscription; mã `account.not_synced` cho account có trong thư mục hồ sơ mà chưa `sync` |
| 0065 | `account remove` và `workspace remove`: hiện các dòng, hỏi, rồi xóa bảng khỏi hồ sơ, giữ nguyên từng byte phần còn lại, kiểm lại kết quả trước khi ghi; không đụng file hay đăng nhập; `account remove` từ chối khi còn workspace dùng account; `account purge` xét cả thư mục hồ sơ lẫn bản chụp; mã `account.in_use`, `account.removal_pending`, `profile.not_removable` |
| 0066 | Workflow chỉ chạy khi có việc: `make release` ghi phiên bản vào `.github/release`, `release-tag.yml` và `platforms.yml` lọc theo file đó; macOS và Fedora tách khỏi `ci.yml` sang `platforms.yml`, chạy trên PR phát hành, trên tag và chạy tay |
| 0067 | Mỗi giai đoạn CI chỉ chạy việc của nó: PR và `main` có lint, test (PR thêm bench); build bốn đích, no-network, latency, macOS và Fedora chỉ chạy khi phát hành, trong `release-check.yml` (đổi tên từ `platforms.yml`) |
| 0068 | `tools/compatbump` nâng `ceiling` cùng `max_version` với agent 0.x (Codex): luôn cách bản đã thử năm minor, trong cùng PR hằng ngày; từ 1.0 trở lên vẫn do người quyết |
| 0069 | Job `stable` trong `agent-compat.yml` so mỗi ngày trần của bản ở kênh stable với Claude Code và Codex mới nhất; còn hai minor (agent 0.x) hay đã chạm trần thì mở một issue kèm lệnh đưa bản mới lên stable; tự đóng khi hết nguy cơ, không tự đưa bản nào lên |
| 0070 | `profile pull` trên terminal đi tiếp sang `sync` sau khi duyệt, `sync` tự hiện kế hoạch và hỏi; `--yes` một mình vẫn chỉ duyệt; `--sync` luôn đi tiếp, kể cả khi không có commit mới |
| 0071 | `sync` gộp từng khóa của mình vào `config.toml` của account Codex, sửa trên văn bản và giữ nguyên phần Codex hay người dùng ghi; thay điểm 2 của ADR-0021 |
| 0072 | `sync` thêm `guard-bash` vào `hooks.json` của account Codex, cạnh hook của người dùng; Codex chỉ chạy hook sau khi người dùng duyệt trong `/hooks`, squadrn không bao giờ duyệt thay; `sync` và `doctor` (dòng `info`) nhắc |
| 0073 | `sqd ps` liệt kê cả phiên Codex: hook `track-codex-session` trong `hooks.json` của account ghi bảy sự kiện, chạy nền; `PermissionRequest` là `waiting`, `Interrupt` là `idle`; không có `limited` vì Codex không có sự kiện nào báo hết hạn mức |
| 0057 | `sqd ps` giữ `working` tới khi lượt thật sự kết thúc: `SessionStart` với `source` là `compact` không đổi trạng thái, và `PostToolUse` không đến từ subagent (`agent_id`) đưa `idle` về `working`, vì hook `Stop` như gate có thể chặn và Claude làm tiếp |
| 0056 | `guard-bash` kiểm mọi thứ đứng trước lỗi cú pháp, kể cả phần đầu của chính câu lệnh chứa lỗi (`rm -rf ~ && echo $(( 1 + ))`, trong khối, subshell và thay thế lệnh), bằng cách cắt nguồn tại chỗ lỗi rồi phân tích lại với các token đóng còn thiếu; `rm` đệ quy chặn thêm `/.*`, `~/.*`, `$HOME/.*` và các mục tiêu bị chặn có `/` ở cuối như `~/*/` |
| 0045 | Gói và account từ máy thật: `doctor` đọc `subscriptionType` của `claude auth status` (chỉ đăng nhập claude.ai), hiện gói trên dòng account và cảnh báo `auth.plan_mismatch` khi khác `plan` trong hồ sơ; `workspace add` thiếu cờ account mà hồ sơ có nhiều account Claude thì hỏi trên terminal, trong script thì liệt kê account; `doctor` báo thư mục account không còn trong hồ sơ |
| 0046 | Hết hạn mức và chọn account: hook `notify-limit` cho `StopFailure` `rate_limit` đánh dấu account `limited` tới giờ reset và phát thông báo terminal (`terminalSequence`) gợi ý `sqd use <account> --continue`; khóa workspace `pick = "manual" \| "least-used"` để shim chọn account ít dùng nhất theo số liệu statusLine còn mới; INV-1 thêm trường hợp này; không đọc token, không gọi endpoint |
| 0047 | Theo dõi phiên: hook `track-session` chạy `async` cho `SessionStart`, `UserPromptSubmit`, `Stop`, `StopFailure`, `Notification` và `SessionEnd`, ghi mỗi phiên một file trong `~/.local/state/squadrn/sessions/` (không có prompt); lệnh `sqd ps [--all] [--json]` liệt kê phiên với trạng thái `working`, `waiting`, `idle`, `limited`, `failed`, `stale` |
| 0048 | `sqd doctor --report`: báo cáo lỗi Markdown in ra stdout, thay tên account và workspace bằng `account-N`, `workspace-N`, thư mục workspace, thư mục home, tên người dùng và máy, `client`, tổ chức (`Check.Private`), email và chuỗi dạng token; thoát 0; không đi cùng `--json`; mẫu báo lỗi dùng báo cáo này |
| 0049 | `sqd use --continue --pick` liệt kê tối đa 10 transcript của thư mục trong account dùng trước, mới ghi trước (số, lúc ghi, cỡ, id phiên từ tên file; không đọc nội dung), hỏi trước khi đổi; cần `--continue` và terminal. `sqd help [lệnh] --json` in `data.command` `{path, short, usage, group, aliases, examples, flags, commands}` lồng nhau |
| 0050 | `sqd doctor` in một dòng `info` của máy khi file managed settings (`managed-settings.json`, `managed-settings.d/*.json` trong thư mục hệ thống của OS) đặt `inferenceIdpOidc`: đăng nhập LLM gateway của công ty khiến mọi account đi qua gateway; chỉ xem khóa có hay không, không đọc giá trị; MDM và server-managed không được đọc |
| 0051 | `agent-compat.yml` chạy hằng ngày: cài bản npm mới nhất của Claude Code và Codex, chạy `scripts/compat-check.sh` (`sqd sync`, `sqd doctor` không có mã `agent.`, `plugin.`, `launch.`, `claude plugin validate`, không đăng nhập), bản mới hơn qua kiểm thì mở PR `chore(compat): ...` nâng `max_version` bằng `tools/compatbump` và ghi `### Compatibility` trong `[Unreleased]` (chỉ tăng patch); không nâng `ceiling` hay nhận pre-release; "đã kiểm thử" là qua script hoặc kiểm trên máy thật; `COMPAT_PR_TOKEN` để CI chạy trên PR |
| 0052 | Hai kênh phát hành: `latest` (mọi bản chính thức ngay khi công bố: cask `squadrn@latest`, `install.sh` với `sh -s latest` hay `SQUADRN_CHANNEL=latest`) và `stable` (cask `squadrn`, mặc định của Homebrew và `install.sh`, đọc phiên bản từ dòng `version` của cask); `channel-stable.yml` hằng ngày nâng `stable` lên bản mới nhất đã công bố ít nhất 7 ngày, mới hơn stable hiện tại, không có issue `regression` đang mở nhắc tên nó, dùng `homebrew-cask.rb` đính kèm bản phát hành; hai cask `conflicts_with` nhau; `sqd version` và `sqd self uninstall` gợi ý đúng cask |
| 0053 | `sqd use <account> --continue` chạy `claude --resume <transcript> --fork-session`: Claude Code tiếp tục cuộc hội thoại dưới dạng bản sao có session id mới trong thư mục account vừa chọn, bản gốc ở lại account cũ; không còn hộp thoại "phiên thuộc account khác", và không ghi tiếp vào thư mục account cũ |
| 0041 | Tab completion: `init` đề nghị dòng completion sau dòng PATH (zsh, bash; fish in lệnh), script hoàn thành cả `squadrn`, mọi đối số và cờ nhận giá trị đều có gợi ý (account, workspace, agent, giá trị cố định, thư mục) và không bao giờ rơi về tên file khi không cần; `doctor` in `info` khi chưa bật; `sqd --help` nhóm lệnh theo mục đích |

### Hợp đồng mã nguồn

Kiểu và chữ ký hàm công khai của từng package. Tên trường, tên hàm và chiều phụ thuộc là bắt buộc; phần thân hàm do người build viết.

**Chiều phụ thuộc.** `cmd/squadrn` chọn giữa `shim.Main` và `cli.Execute`. `cli` dùng mọi package khác; không package nào dùng `cli`. `shim` dùng `workspace`, `agent`, `profile`, `xdg`, `msg`, `assets`, `compat`, `ui` (ADR-0015). `agent/claude` và `agent/codex` dùng `agent`, `profile`, `secret`, `state`, `compat`, `msg`, `xdg` (ADR-0020). `profile` dùng `compat`, `msg`, `secret`, `xdg`. `workspace` dùng `profile`, `xdg`, `agent`, `agent/claude`, `agent/codex`, `config`. `config` dùng `msg`, `profile`, `xdg`. `msg` và `xdg` không dùng package nội bộ nào. Vòng phụ thuộc là lỗi build.

```go
// internal/profile
type Agent string // "claude" | "codex"
type Auth string  // "subscription" | "api-key" | "wif"
type Tier string  // "fast" | "balanced" | "deep"

type Account struct {
    Name   string
    Agent  Agent
    Plan   string     // Claude: pro | max | ultra | team | enterprise | api; Codex: tùy chọn
    Auth   Auth
    Secret   secret.Ref // chỉ có khi Auth == "api-key"
    Identity string     // email phải khớp claude auth status; rỗng: không kiểm
}

type Gate struct {
    Command string        // rỗng: dùng script "typecheck" của dự án
    Timeout time.Duration // 0: dùng [gate].default_timeout trong config.toml
}

type Workspace struct {
    Name   string
    Dir    string // tuyệt đối, đã mở rộng ~
    Claude string // tên account; rỗng nghĩa là agent này không được phép
    Codex  string
    Policy string
    Client string // ai sở hữu mã trong workspace; rỗng: không so với tổ chức của account
    Gate   Gate
    Agent  AgentConfig
}

type AgentConfig struct {
    Toolchains []string // pnpm | npm | yarn | bun | go | uv
    Tier         Tier     // model của phiên chính theo bậc khi Model rỗng
    Model        string   // bí danh hoặc tên model, kể cả opusplan; rỗng: dùng Tier
    Effort       string   // low | medium | high | xhigh (ADR-0014); rỗng: không đặt
    Advisor      string   // model advisor; rỗng: không bật
    CodeMode     bool     // thử nghiệm, mặc định tắt
    CrossSession bool     // cho các phiên của workspace nhắn cho nhau
    Allow      []string // quy tắc cho phép thêm vào preset
    Domains    []string // tên miền sandbox thêm vào preset
}

type Profile struct {
    Schema     int
    Defaults   Defaults
    Accounts   map[string]Account
    Workspaces map[string]Workspace
    Tiers      Tiers // Claude theo gói, Codex dùng chung
}

type Defaults struct {
    SecretBackend string // pass | keychain | onepassword | env
}

type Tiers struct {
    Claude map[string]map[Tier]string // [tier.claude.<gói>]
    Codex  map[Tier]string            // [tier.codex]
}

// Load đọc và kiểm hồ sơ; vi phạm quy tắc trả *ValidationError chứa đủ mọi vấn đề, không dừng ở vấn đề đầu tiên.
func Load(path, home string) (*Profile, error)
func (p *Profile) WorkspaceFor(dir string) (Workspace, bool)
func (p *Profile) Model(a Account, t Tier) (string, bool)

// AppendTable nối bảng vào cuối file, giữ nguyên từng byte phần còn lại của file. Kiểm
// toàn bộ nội dung mới trước khi ghi: không hợp lệ thì trả *ValidationError và không chạm
// file. Ghi nguyên tử, xuyên qua liên kết tới file đích, giữ quyền của file; file bị lưu
// trong lúc kiểm thì giữ nguyên và trả msg "state.file_changed" (ADR-0013).
func AppendTable(path, table string) error
// Không có RemoveTable: hồ sơ là khai báo (ADR-0008).

const MaxSchema = 1 // schema mới nhất binary đọc được; đọc cả schema liền trước

type Problem struct{ Path, Message string } // Path dạng "workspace.acme.claude", đã thoát ký tự điều khiển
type ValidationError struct{ Problems []Problem } // sắp theo Path; Unwrap trả msg "profile.invalid"
```

```go
// internal/state
type Action string // "create" | "modify" | "delete"

type Change struct {
    Action   Action
    Path     string       // tuyệt đối
    Content  []byte       // nội dung mới; rỗng khi delete
    Mode     fs.FileMode
    JSONKey  string       // adapter xin một khóa của file JSON tại Path; chỉ Reconcile đọc
    Symlink  string       // khác rỗng: Path là liên kết trỏ tới đích này
    Keys     []Key        // các khóa của file JSON mà thay đổi này đặt hay gỡ; manifest ghi từng khóa
    Preserve bool         // file agent tự ghi được: khác bản squadrn ghi lần trước thì giữ và cảnh báo
    Do       func() error // thay đổi trên đường dẫn squadrn tự sở hữu, ngoài manifest và journal (ADR-0021)
    Account  string       // chỉ để hiển thị
    Workspace string      // chỉ để hiển thị: thay đổi thuộc file của workspace này (ADR-0031)
}
type Key struct{ Name, After string } // After rỗng: khóa bị gỡ
type Notice struct {
    Path, Key string // Key rỗng: cả file
    Replaced  bool   // thay bản người dùng sửa, giữ bản sao; không thì giữ nguyên
}

type Plan []Change
type ApplyOptions struct {
    Stamp  time.Time       // tên thư mục sao lưu
    Done   <-chan struct{} // đóng: dừng ở ranh giới bước kế tiếp (Ctrl+C)
}

var ErrInterrupted error // Apply dừng vì Done
func (pl Plan) Apply(m *Manifest, opts ApplyOptions) error
// Reconcile biến trạng thái mong muốn (mọi thay đổi là create, như adapter trả) thành kế hoạch
// đối chiếu với manifest và đĩa; dọn mục manifest trong scope không còn ai muốn (ADR-0021).
func Reconcile(desired Plan, m *Manifest, scope func(path string) bool) (Plan, []Notice, error)
func (pl Plan) SortBy(rank func(Change) int) // theo hạng rồi đường dẫn (INV-4)
func ElementKey(path string, element []byte) string // permissions.deny["Read(.env*)"]
func Link(path, target string) error // liên kết tượng trưng nguyên tử
func LoadManifest(stateDir string) (*Manifest, error)
func (m *Manifest) Save() error
func Lock(stateDir string, wait time.Duration) (release func(), err error) // hết giờ: msg "state.locked"
func WriteAtomic(path string, data []byte, mode fs.FileMode) error // fsync file và thư mục cha
func Writes() int64 // số file tiến trình này đã thay hay xóa; để biết đã ghi gì chưa
func IOError(action, path string, err error) error // lỗi hệ thống thành msg "state.io_failed"; lỗi đã có mã giữ nguyên
func Recover(stateDir string, m *Manifest) (RecoveryReport, error) // đối chiếu journal.json còn sót (INV-7)

type Manifest struct{ Entries []Entry } // cùng thư mục state đã nạp
type Entry struct {
    Path, JSONKey string
    Action        EntryAction // "created" | "modified"
    Before, After string      // "sha256:<hex>"; rỗng: file không tồn tại
    Backup        string      // bản sao nội dung Before
}
type RecoveryReport struct {
    Finished  int      // thay đổi đã ở trạng thái đích và ghi vào manifest
    Conflicts []string // file người dùng đã sửa giữa chừng, giữ nguyên
}
```

```go
// internal/agent
type Install struct{ Path, Version string }
type AuthStatus struct {
    LoggedIn bool
    Method   profile.Auth // rỗng khi chưa đăng nhập
}
type EnvVar struct {
    Name  string
    Value *string // nil nghĩa là unset
    List  bool    // danh sách ngăn bằng ":": đặt giá trị lên đầu, giữ phần người dùng đã có
}
func Set(name, value string) EnvVar
func Unset(name string) EnvVar
func AccountDir(dirs xdg.Dirs, a profile.Account) string    // Data/accounts/<agent>/<tên>
func SettingsFile(dirs xdg.Dirs, workspace string) string   // Data/workspaces/<tên>/settings.json
func CoreDir(dirs xdg.Dirs, version string) string          // Data/core/<phiên-bản>/plugins
func ShimDir(dirs xdg.Dirs) string                          // Data/shims
func AccountNamed(dirs xdg.Dirs, configDir string) (string, bool) // tên account Claude sở hữu configDir
type Terminal struct {
    In       io.Reader
    Out, Err io.Writer
}
// Host là thứ adapter cần từ máy ngoài hồ sơ, do nơi gọi gom và truyền vào lúc khởi tạo,
// để adapter không giữ trạng thái toàn cục và Plan là hàm thuần (ADR-0020).
type Host struct {
    Home         string                       // thư mục home, tuyệt đối
    Binary       string                       // đường dẫn ổn định của squadrn trên PATH
    Instructions []byte                       // AGENTS.md của hồ sơ; nil khi không có
    Environ      []string                     // môi trường gốc của lệnh agent
    Find         func(name string) (string, error) // binary thật của agent, bỏ qua shim
}
func (h Host) Locate(name string) (string, error)                 // ErrNotInstalled
func (h Host) Detect(ctx context.Context, name string) (Install, error) // "<binary> --version"
func (h Host) Probe(ctx context.Context, path string, args []string, vars []EnvVar) ([]byte, int, error)
func (h Host) Interact(ctx context.Context, name string, args []string, vars []EnvVar, t Terminal) error
func Apply(environ []string, vars []EnvVar) []string // workspace.Apply gọi hàm này

var ErrUnsupported = errors.New("not supported by this agent")
var ErrNotInstalled = errors.New("agent is not installed")
var ErrUnknownVersion = errors.New("agent version is unreadable")
type ExitError struct{ Name string; Code int } // lệnh agent thoát với mã nơi gọi không chờ

// Adapter: xem mục Giao diện adapter. Danh sách adapter là workspace.Machine.Adapters(),
// claude rồi codex: agent không import được package con của chính nó (ADR-0020).
```

```go
// internal/secret
type Ref string // "pass:...", "keychain:...", "op://...", "env:..."
func (r Ref) Valid() bool      // đúng dạng của backend (mục Kho bí mật), không ký tự điều khiển
func (r Ref) Backend() string  // "pass" | "keychain" | "onepassword" | "env" | ""

type Value struct{ /* bytes sau một closure, không lộ qua reflection (ADR-0019) */ }
func (Value) String() string   // luôn trả "[redacted]"; Format, GoString, MarshalText, LogValue cũng vậy
func (v Value) Reveal() []byte // chỉ dùng để ghi vào stdin hoặc env của tiến trình con, hay pipe của secret-resolve
func (v Value) Wipe()          // ghi đè bằng số 0, áp cho mọi bản sao

type Resolver interface {
    Resolve(ctx context.Context, r Ref) (Value, error)
}
func For(r Ref) (Resolver, error) // chọn backend theo tiền tố

const Timeout = 30 * time.Second // giới hạn một lần giải, kể cả lời nhắc mật khẩu
type Error struct {               // không bao giờ chứa giá trị hay output của backend
    Ref     Ref
    Backend string
    Program string // chương trình đã chạy; rỗng với env
    Reason  error  // ErrInvalid, ErrNotInstalled, ErrTimeout, ErrEmpty, ErrUnset, ErrTooLarge, ErrInterrupted, *ExitError
}
```

```go
// internal/hook
type Input struct { // JSON Claude Code gửi qua stdin
    HookEventName  string         `json:"hook_event_name"`
    ToolName       string         `json:"tool_name"`
    ToolInput      map[string]any `json:"tool_input"`
    Cwd            string         `json:"cwd"`
    StopHookActive bool           `json:"stop_hook_active"`
}
type Result struct {
    Exit   int    // chỉ 0 hoặc 2, không bao giờ 1
    Stdout string // JSON quyết định cho Stop
    Stderr string // lý do chặn, Claude đọc được
}
// getenv là môi trường của phiên Claude Code; hook tự giải workspace từ cwd (ADR-0017)
func Run(ctx context.Context, name string, in Input, getenv func(string) string) Result
```

```go
// internal/xdg
type Dirs struct{ Config, Data, State string } // đã nối tên ứng dụng: ~/.config/squadrn ...
var ErrNoHome error // $HOME rỗng hoặc tương đối; người gọi báo msg "state.no_home"
func Home(getenv func(string) string) (string, error) // $HOME tuyệt đối; nếu không: ErrNoHome
func DirsFor(home string, getenv func(string) string) Dirs
func Expand(path, home string) string     // "~" và "~/" ở đầu
func Abbreviate(path, home string) string // hiển thị đường dẫn dưới home bằng "~"
func Canonical(path string) (string, error) // tuyệt đối, đã giải liên kết; phần đuôi chưa tồn tại giữ nguyên
func Contains(root, path string) bool       // theo ranh giới thư mục; không phân biệt hoa thường trên macOS

// internal/msg
type Error struct {
    Code     string            // "<miền>.<lý-do>", theo Danh mục mã lỗi
    Args     map[string]string // giá trị chèn vào chuỗi thông điệp
    Problems []Problem         // danh sách mà số đếm trong thông điệp nói tới, như vấn đề của hồ sơ (ADR-0031)
}
type Problem struct{ Path, Message string }
func New(code string, args map[string]string) *Error
func (e *Error) Error() string
func ExitCode(code string) int
func Render(e *Error) (what, why, run string)
func RunParts(e *Error) (command, note string) // lệnh của dòng Run: và phần chữ sau nó; command rỗng: note là câu giải thích
func Escape(s string) string                   // ký tự điều khiển thành dạng thoát nhìn thấy được; fill gọi cho mọi giá trị
func Text(key string, args map[string]string) string // chuỗi thường; dạng số ít khi đối số đếm bằng 1
func Known(code string) bool                          // mã có trong danh mục
func IOError(action, path string, err error) error    // state.io_failed với lý do của hệ thống; lỗi đã có mã giữ nguyên

// internal/ui
type Printer struct{ /* chế độ, màu, luồng ra */ }
type Options struct {
    Stdin                     *os.File
    Color                     string // auto | always | never
    JSON, Quiet, Yes          bool
    Command                   string // đường lệnh sau "sqd", cho dòng Run: và JSON
    Retry                     string // dòng lệnh sau "sqd" đã quote kèm --yes, cho usage.confirmation_required (ADR-0031)
    Home                      string // hiển thị bằng ~
    Getenv                    func(string) string
}
var ErrCancelled error // Ctrl+C khi đang hỏi; lệnh thoát 130
var ErrDeclined error  // trả lời không, hay hết đầu vào khi đang hỏi; lệnh thoát 1 (ADR-0038)
func New(stdout, stderr *os.File, opts Options) *Printer
func (p *Printer) Status(level, area, message string)
func (p *Printer) Plan(pl state.Plan)
func (p *Printer) Confirm(question string, safeDefault bool) (bool, error)
func (p *Printer) ConfirmTyped(question, word string) (bool, error) // phải gõ đủ word, ví dụ tên account
func (p *Printer) Error(err error)
func (p *Printer) Cancelled() // "Cancelled; nothing was changed." lên stderr
func (p *Printer) JSON(command string, data any, errs []*msg.Error) error
func (p *Printer) Warn(e *msg.Error)               // ba phần dưới nhãn warning: lên stderr; im ở quiet và JSON
func (p *Printer) Next(command string)             // dòng Next: lên stdout; im ở quiet và JSON
func (p *Printer) Table(header []string, rows [][]string) // cột cách hai dấu cách, ô được thoát; im ở JSON
func (p *Printer) Path(path string) string         // ~ thay thư mục home, không thoát
func (p *Printer) Progress(text string) (done func()) // dòng tiến độ trên stderr, chỉ khi stderr là terminal
func (p *Printer) Help(text string)                // nội dung --help lên stdout
func (p *Printer) Brand(name string) string        // tên sản phẩm màu cyan khi stdout có màu
func (p *Printer) Err() error                      // lần ghi hỏng đầu tiên, dạng state.io_failed; lệnh không thoát 0

// internal/doctor
type Check struct {
    Scope, Level, Area, Message, Code string // Level: ok | info | warn | fail (ADR-0023)
    Dir     string     // thư mục của workspace, cho dòng tiêu đề; không có trong JSON
    Problem *msg.Error // đặt với warn và fail; không có trong JSON
}
func Run(ctx context.Context, d Deps) []Check
func Failed(checks []Check) bool // có cảnh báo hay lỗi: doctor thoát 3
```

```go
// internal/shim
// Main chạy khi binary được gọi dưới tên "claude" hoặc "codex" (argv[0]); trả mã thoát.
// version đặt tên thư mục plugin lõi của binary này (ADR-0015).
func Main(name, version string, args []string) int

// Request là một lần chạy shim, sqd run hay sqd which, với mọi thứ đọc từ hệ điều hành.
type Request struct {
    Agent, Version, Cwd, Self string
    Args, Environ             []string
    Getenv                    func(string) string
    StdoutTTY                 bool
    Explicit                  bool   // sqd run: bỏ qua SQUADRN_DISABLE và SQUADRN_SHIM_DEPTH
    Account                   string // sqd run --account
}
// Plan là điều shim quyết định; Reason: workspace | outside_workspace | disabled | not_allowed.
type Plan struct {
    Binary       string
    Argv, Env    []string
    Workspace    profile.Workspace
    Account      string
    Vars         []agent.EnvVar
    Inserted     []string
    SettingsFile string
    Reason       string
}
func NewRequest(name, version string, args []string) Request
func Resolve(r Request) (Plan, error) // sáu bước tới trước exec; sqd which dùng nó
func Exec(r Request) error            // Resolve, giải nén plugin khi cần, rồi syscall.Exec
func Load(dirs xdg.Dirs, home string, getenv func(string) string, version string) (workspace.Machine, error)
func Unpack(dirs xdg.Dirs, version string) error // msg "state.core_missing"
func StripPath(pathEnv, shimDir string) string

// RealBinary tìm binary thật của agent trong PATH, bỏ qua thư mục shim
// và mọi đường dẫn mà sau khi giải liên kết trỏ về chính squadrn.
func RealBinary(name, pathEnv, shimDir, self string) (string, error)

// Launch là chế độ launcher mà processWrapper ở tầng account trỏ tới: từ chối khi thư mục
// làm việc thuộc workspace của account khác (INV-10), còn lại exec ngay args.
func Launch(args []string) int
```

```go
// internal/workspace
// ProfilePath: SQUADRN_PROFILE_DIR, rồi profile_dir trong config.toml, rồi Config/profile.
func ProfilePath(dirs xdg.Dirs, home string, getenv func(string) string) (string, error)
type Machine struct {
    Profile *profile.Profile
    Dirs    xdg.Dirs
    Version string
    Host    agent.Host // shim để trống; sync, doctor, account login điền
}
func (m Machine) Adapters() []agent.Adapter // claude rồi codex, thứ tự cố định (ADR-0020)
func (m Machine) Resolve(dir string) (profile.Workspace, bool) // gồm worktree ngoài mọi workspace
func (m Machine) Account(ws profile.Workspace, a profile.Agent) (profile.Account, bool)
func (m Machine) Env(ws profile.Workspace) []agent.EnvVar // biến của mọi agent workspace cho phép
func (m Machine) LaunchArgs(ws profile.Workspace, a profile.Agent) []string
func (m Machine) CheckSynced(ws profile.Workspace, a profile.Agent) error // msg "workspace.not_synced"
func MainRepo(dir string) (string, bool) // repo gốc của git worktree, chỉ đọc file
func Apply(environ []string, vars []agent.EnvVar) []string

// internal/config
type Config struct{ ProfileDir string }
func Load(path, home string) (Config, error) // file thiếu: giá trị rỗng; sai: msg "config.invalid"
```

## Tên và quy ước

Sản phẩm, repo và gói là `squadrn-cli`; lệnh gõ hằng ngày là `sqd`, kèm tên đầy đủ `squadrn`. Squadron là một phi đội: nhiều chiếc bay chung đội hình, mỗi chiếc có phi công riêng, đúng mô hình nhiều agent với tài khoản tách biệt. `sqd` là ba chữ dễ nhận ra của squad, ngắn và gợi đúng tên sản phẩm. Tên này trùng với lệnh `sqd` của Subsquid (gói npm `@subsquid/cli`), một CLI cho dev blockchain, nên trình cài kiểm `command -v sqd` trước khi tạo liên kết: nếu đã có lệnh khác mang tên đó, nó chỉ cài tên đầy đủ `squadrn` kèm cảnh báo, và `doctor` báo xung đột. Tên sản phẩm được chọn sau khi loại chín ứng viên đã bị dùng (phụ lục).

### Ngữ pháp lệnh

Cấu trúc `sqd <danh-từ> <động-từ> [đối số] [cờ]`, theo cách của `gh` và `kubectl`. Các động từ dùng thường xuyên và không thuộc danh từ nào đứng ở cấp cao nhất: `init`, `doctor`, `sync`, `env`, `which`, `run`, `version`. Danh từ giữ nghĩa đen (`workspace`, `account`), không đổi theo chủ đề phi đội: chủ đề nằm ở tên sản phẩm, còn lệnh phải tự giải thích cho người mới.

| Loại | Quy ước | Ví dụ đúng | Tránh |
| --- | --- | --- | --- |
| Danh từ | Số ít, chữ thường | `workspace`, `account`, `profile`, `secret`, `ide`, `self` | `workspaces`, `Accounts` |
| Động từ | Tập cố định | `add`, `list`, `show`, `login`, `logout`, `purge`, `pull`, `status`, `path`, `check`, `install`, `uninstall` | `create`, `delete`, `remove` làm tên chính; không có lệnh xóa bảng khỏi hồ sơ (ADR-0008) |
| Alias | Chỉ cho lệnh hay gõ | `ws` cho `workspace`, `ls` cho `list` | Alias chồng alias |
| Cờ | Kebab-case, có dạng dài | `--dry-run`, `--json`, `--yes` | `--dryRun`, `--dry_run` |
| Cờ ngắn | Chỉ cho cờ an toàn | `-y`, `-q`, `-h` | Cờ ngắn cho `--dry-run` hay `--purge` |
| Xác nhận | `--yes` trả lời có cho câu hỏi | `account add --yes` | Dùng `--force` để bỏ qua câu hỏi |
| Vượt kiểm tra | `--force` chỉ vượt một rào an toàn cụ thể | `sync --force` khi phiên bản agent chưa kiểm chứng | `--force` mặc định trong script |

### Định danh, biến môi trường và file

- **Binary và shim:** cài `squadrn` và liên kết `sqd`; nếu máy đã có một `sqd` khác, chỉ cài tên đầy đủ. Shim là hai liên kết `claude` và `codex` trong `~/.local/share/squadrn/shims/`.
- **Tên workspace và account**: `^[a-z][a-z0-9-]{1,31}$`. Account đặt theo chủ sở hữu của account, tức công ty hay cá nhân cấp và trả tiền cho nó, không theo khách hàng mà nó phục vụ: mẫu `<chủ-sở-hữu>-<agent>[-<làn>]`, ví dụ `acme-claude` (account do Acme cấp), `acme-codex-ci`, `personal-claude`. Workspace đặt theo khách hàng hay dự án, ví dụ `acme`, `globex`, `personal`.
- **Biến môi trường:** tiền tố đầy đủ `SQUADRN_`, danh sách ở mục Hành vi hệ thống; tôn trọng chuẩn chung `NO_COLOR`.
- **File:** `squadrn.toml` (hồ sơ), `config.toml` (thiết lập máy); khoảng phiên bản agent nhúng ở `internal/compat/agents.toml`; danh sách hành vi docs ở `tools/docscheck/docs.toml`.
- **Repo và plugin:** lõi `squadrn-cli`, hồ sơ cá nhân `squadrn-profile` (riêng tư), plugin Claude Code `squadrn-core`.
- **Ngôn ngữ:** lệnh, cờ và thông báo bằng tiếng Anh để lỗi tra cứu được; tài liệu cũng chỉ bằng tiếng Anh.
- **Mã nguồn:** theo bảng ở mục Quy ước đặt tên trong mã nguồn.

## Mô hình dữ liệu

Công cụ dùng thư mục theo chuẩn XDG trên cả Linux và macOS, để một hồ sơ chạy giống hệt trên mọi máy; các biến `XDG_*_HOME` được tôn trọng nếu người dùng đã đặt.

### Cấu trúc thư mục

```text
~/.local/bin/squadrn                     # binary
~/.local/bin/sqd                         # liên kết tới squadrn
~/.config/squadrn/
  config.toml                            # thiết lập riêng của máy
  profile/                               # bản clone của repo hồ sơ
~/.local/share/squadrn/                  # quyền 0700
  shims/claude -> <binary squadrn>       # thư mục shims đứng đầu PATH
  shims/codex  -> <binary squadrn>
  accounts/claude/<tên>/                 # giá trị CLAUDE_CONFIG_DIR của account
  accounts/codex/<tên>/                  # giá trị CODEX_HOME của account
  workspaces/<tên>/settings.json         # tầng workspace của Claude, shim nạp qua --settings
  core/<phiên-bản>/plugins/squadrn-core/ # plugin lõi, một thư mục cho mỗi phiên bản
  dirs.json                              # home và ba thư mục của bản cài này, sync ghi; 0600 (ADR-0043)
~/.local/state/squadrn/
  manifest.json                          # mọi file và khóa đã tạo hoặc sửa, kèm hash
  lock                                   # khóa để hai lệnh ghi không chạy cùng lúc
  backups/<thời-điểm>/                   # bản sao trước khi sửa
  approved/<khóa>/squadrn.toml           # bản chụp hồ sơ đã duyệt mà shim, launcher, hook đọc
  approved/<khóa>/AGENTS.md              # AGENTS.md đã duyệt, chỉ sync đọc để hiện phần thay đổi; không có khi hồ sơ không có file này (ADR-0058)
  approved/<khóa>/commit                 # commit của bản chụp; rỗng khi hồ sơ không có trusted_commit
  selected.json                          # account `sqd use` chọn trong pool, theo workspace và agent; 0600 (ADR-0039)
  usage/<account>.json                   # số đo hạn mức gần nhất statusline ghi cho account Claude (ADR-0039)
```

`<khóa>` là 16 chữ số hex đầu của SHA-256 đường dẫn thư mục hồ sơ, nên mỗi thư mục hồ sơ có bản chụp riêng. Mọi thứ chạy agent hay hook đọc bản chụp, không bao giờ đọc thư mục hồ sơ như nó đang là; chỉ `sync` (và `init`, cho nội dung nó vừa tin) ghi bản chụp, từ nội dung đã được chấp thuận (ADR-0037).

Thư mục tài khoản chứa credentials và lịch sử do chính agent ghi. Công cụ tạo thư mục và đặt quyền, nhưng không đọc file credentials bên trong.

### Hồ sơ: `squadrn.toml`

```toml
schema = 1

[defaults]
secret_backend = "pass"            # giữ chỗ, không mã nào đọc; mỗi tham chiếu tự ghi backend

# Account đặt theo chủ sở hữu (ai cấp và trả tiền), không theo khách hàng
[account.acme-claude]              # account Team do công ty Acme cấp
agent    = "claude"
plan     = "team"                  # pro | max | ultra | team | enterprise | api
auth     = "subscription"          # subscription | api-key | wif
identity = "dev@acme.com"          # tùy chọn: email phải khớp claude auth status

[account.personal-claude]          # account Max cá nhân
agent = "claude"
plan  = "max"
auth  = "subscription"

[account.personal-claude-2]        # account Pro cá nhân thứ hai; sqd use chọn nó khi account đầu hết hạn mức
agent = "claude"
plan  = "pro"
auth  = "subscription"

[account.acme-claude-ci]
agent = "claude"
plan  = "api"
auth  = "wif"                      # GitHub Actions, không có secret nào

[account.acme-codex]
agent = "codex"
auth  = "subscription"

[account.acme-codex-ci]
agent  = "codex"
auth   = "api-key"
secret = "pass:openai/acme-ci"    # tham chiếu, không phải giá trị

# Workspace đặt theo khách hàng hay dự án; mỗi workspace chọn account tự do
[workspace.acme]
dir    = "~/work/acme"
client = "acme"                    # tùy chọn: ai sở hữu mã trong workspace này
claude = "acme-claude"             # có khóa nào thì agent đó được phép
codex  = "acme-codex"
policy = "policies/acme.md"       # thỏa thuận dùng AI áp dụng cho workspace

[workspace.acme.agent]             # cấu hình agent theo dự án, shim nạp lúc chạy
toolchains = ["pnpm", "go"]        # preset: lệnh được phép, tên miền
model      = "sonnet"              # tùy chọn: ghi đè model phiên chính
advisor    = "opus"                # tùy chọn: Claude Code tắt advisor từ 2027-01-05 (ADR-0060)
effort     = "high"                # tùy chọn: low | medium | high | xhigh
allow      = ["Bash(pnpm db:status *)"]            # thêm vào preset
domains    = ["github.com", "binaries.prisma.sh"]  # thêm vào preset

[workspace.acme.gate]              # tùy chọn: lệnh gate; không có thì cổng không chạy gì
command = "pnpm -F api typecheck"
timeout = "90s"

[workspace.personal]
dir    = "~/code"
claude = ["personal-claude", "personal-claude-2"]  # pool: account đầu là mặc định (ADR-0039)

[workspace.personal.agent]
toolchains    = ["bun"]
tier          = "balanced"         # khi không đặt model: chọn theo bậc và gói
code_mode     = true               # thử nghiệm, chỉ nên bật cho dự án cá nhân
cross_session = true               # cho các phiên của workspace này nhắn cho nhau

# Khách hàng Globex, dùng account cá nhân; lồng trong ~/code: thư mục cụ thể nhất thắng
[workspace.globex]
dir    = "~/code/globex"
client = "globex"
claude = "personal-claude"
policy = "policies/globex.md"

# Bậc năng lực theo gói; tên model chỉ xuất hiện ở đây
[tier.claude.pro]
fast = "haiku"
balanced = "sonnet"
deep = "sonnet"

[tier.claude.max]
fast = "haiku"
balanced = "sonnet"
deep = "opus"                      # bậc cũng chọn model cho subagent, nơi không nhận best

[tier.claude.team]
fast = "haiku"
balanced = "sonnet"
deep = "opus"

[tier.claude.api]                  # cho acme-claude-ci; mỗi gói đang dùng cần bảng của nó
fast = "haiku"
balanced = "sonnet"
deep = "opus"

[tier.codex]
fast = "gpt-6-luna"
balanced = "gpt-6.2-sol"
deep = "gpt-6.2-sol"
```

Lõi phát hành JSON Schema của hồ sơ tại `schema/squadrn.schema.json` (từ M9), sinh từ kiểu Go và được CI kiểm khớp, để editor báo lỗi ngay khi gõ. Hồ sơ mẫu có dòng đầu `#:schema https://raw.githubusercontent.com/hoangthaininh/squadrn-cli/v<phiên-bản>/schema/squadrn.schema.json`, cú pháp chỉ định schema mà Taplo và extension Even Better TOML hiểu; URL trỏ tới tag của bản phát hành đã tạo hồ sơ, để editor kiểm theo đúng quy tắc của bản đó, và trỏ tới `main` với bản build từ mã nguồn (ADR-0030). Schema diễn đạt cả các quy tắc giữa các khóa mà JSON Schema nói được (`if`/`then`): account Claude cần `plan` trong danh sách, `plan` của account Codex là tùy ý; `api-key` cần `secret`, kiểu auth khác không có `secret`; Claude với `wif` cần `plan = "api"`; mỗi bảng bậc cần đủ ba khóa. Khóa bắt buộc trong schema lấy từ chính bộ kiểm, nên hai bên không lệch nhau. `gate.timeout` chỉ có mô tả, không có mẫu, vì cú pháp khoảng thời gian của Go rộng hơn một biểu thức chính quy viết gọn được.

Quy tắc kiểm khi nạp hồ sơ (ADR-0013). Mọi vấn đề được báo cùng lúc trong một lỗi `profile.invalid`, mỗi vấn đề một dòng gồm đường dẫn khóa và một câu trong `msg` (khóa `profile.problem.*`), sắp theo đường dẫn. Vấn đề của một phần tử danh sách mang chỉ số của nó (`agent.allow[2]`). Riêng lỗi cú pháp TOML làm bộ đọc dừng, nên được báo là vấn đề duy nhất, kèm dòng, cột và lý do. Kiểu sai được báo bằng câu của squadrn (`must be a string`), không bằng chữ của thư viện TOML. Không câu nào chứa giá trị của `secret`.

- `schema` phải là số mà binary hỗ trợ (mục Nâng cấp và tương thích). Gặp schema mới hơn thì đó là vấn đề duy nhất được báo, vì schema mới có thể thêm khóa và quy tắc mà binary này chưa biết.
- Khóa không có trong mô hình dữ liệu là vấn đề, kèm số dòng của nó, để lỗi gõ như `comand` không bị bỏ qua.
- `[defaults].secret_backend` được giữ chỗ: giá trị vẫn được kiểm (`pass`, `keychain`, `onepassword`, `env`) để hồ sơ cũ còn hợp lệ, nhưng không mã nào đọc nó, vì mỗi tham chiếu bí mật tự ghi backend của nó; không có giá trị mặc định, và hồ sơ mẫu không ghi khóa này, vì một hồ sơ dùng chung cho máy macOS và Linux không có một giá trị đúng (ADR-0030).
- Tên account và workspace đúng mẫu; `plan` của account Claude là tùy chọn, vì Claude Code không cho biết account dùng gói nào (`claude auth status` không có trường gói; ADR-0044); `auth = "api-key"` bắt buộc có `secret`, và `secret` phải là tham chiếu (`pass:`, `keychain:`, `op://`, `env:`); kiểu auth khác không được có `secret`.
- Khóa `claude` và `codex` của workspace trỏ tới account có thật và đúng agent. Agent không có khóa trong workspace thì không được phép ở đó: shim và `sqd run` dừng với mã 5.
- Mỗi khóa đó nhận một tên account, hoặc một danh sách không rỗng các tên account của cùng agent, mỗi tên một lần: pool của workspace, account đầu là mặc định (ADR-0039). Vấn đề của một phần tử mang chỉ số của nó (`workspace.acme.claude[1]`). Một tên trần là pool một account, nên hồ sơ cũ không đổi nghĩa. `sqd use` chọn account khác trong pool cho từng máy, ghi vào `selected.json` trong thư mục state, không sửa hồ sơ; lựa chọn chỉ có hiệu lực khi account còn trong pool đã duyệt, không thì account mặc định chạy và `doctor` cảnh báo `workspace.selection_stale`. `Machine.Account` là nơi duy nhất quyết định account: shim, `run`, `env`, `which`, launcher, hook và `doctor` đều đi qua nó. `sync --workspace` ghi mọi account của pool; tầng workspace của Claude vẫn sinh từ account mặc định.
- `pick` của workspace là `manual` (mặc định) hoặc `least-used`; `least-used` cần khóa `claude`, vì chỉ statusline của Claude ghi số đo (`profile.problem.pick_choice`, `profile.problem.pick_claude`, ADR-0046). Binary cũ hơn khóa này báo `profile.invalid`, nên chỉ bật khi mọi máy đã lên bản có nó.
- `policy` của workspace là một file Markdown trong `policies/` (`policies/<tên>.md`, không có thư mục con), một trong những file hồ sơ được chứa. Khi kiểm hồ sơ cùng các file của một commit (`init`, `profile pull`), file đó phải có trong commit; khi nạp hồ sơ từ đĩa (shim, `sync`) thì chỉ kiểm dạng, để shim không dừng vì một file văn bản (ADR-0030).
- Workspace có khóa `codex` và đặt `agent.tier` cần bảng `[tier.codex]`, vì shim chọn model Codex theo bậc từ bảng đó; thiếu bảng thì là vấn đề, không âm thầm bỏ model (ADR-0030).
- Workspace được phép lồng nhau; một thư mục thuộc workspace có thư mục là tiền tố dài nhất của nó, so theo ranh giới đường dẫn đã chuẩn hóa (nên `~/work/acme` và `~/work/acme-old` là hai thư mục khác nhau). `dir` không được chứa ký tự điều khiển. Hai workspace không được có cùng thư mục, so sau khi giải liên kết và, trên macOS, không phân biệt hoa thường. Thư mục mà máy này không giải được (thư mục cha không có quyền, một file chắn đường) được so như đã viết, không bị báo lỗi, vì một hồ sơ dùng chung cho nhiều máy. Nhờ vậy người để mọi dự án trong `~/code` vẫn gắn được riêng một thư mục khách hàng bên trong. Khóa `identity` của account, nếu có, là email mà `claude auth status` phải trả về: `account login` kiểm ngay sau khi đăng nhập, `doctor` kiểm mỗi lần chạy, để một lần đăng nhập nhầm phiên trình duyệt bị phát hiện thay vì âm thầm gắn sai danh tính.
- Mỗi gói của account Claude phải có bảng `tier.claude.<gói>` tương ứng; account Claude không có `plan` dùng bí danh mặc định của mỗi bậc (`fast = "haiku"`, `balanced = "sonnet"`, `deep = "opus"`), không cần bảng (ADR-0044); mỗi bảng bậc (`tier.claude.<gói>` và `tier.codex`, bảng sau là tùy chọn) phải có đủ `fast`, `balanced` và `deep`. `plan` của account Claude là `pro`, `max`, `ultra`, `team`, `enterprise` hoặc `api` (ADR-0014). `agent.effort` là một trong `low`, `medium`, `high`, `xhigh`; `effortLevel` không nhận `max` ([Model configuration](https://code.claude.com/docs/en/model-config), mục Adjust effort level). `agent.model` và `agent.advisor` là bí danh mà bảng `[claude.models]` của `internal/compat/agents.toml` liệt kê, hoặc tên model đầy đủ (ADR-0014, ADR-0020): `agent.model` nhận `haiku`, `sonnet`, `opus`, `fable`, `best`, `opusplan`, `default` hoặc tên `claude-...`, và `[1m]` chỉ đi sau `sonnet`, `opus`, `opusplan` hay một tên đầy đủ, như bảng bí danh của docs; `agent.advisor` nhận `fable`, `opus`, `sonnet` hoặc tên đầy đủ, các giá trị mà `advisorModel` chấp nhận ([Advisor](https://code.claude.com/docs/en/advisor)), không kèm `[1m]`; `identity` là một địa chỉ email; `client` là chuỗi tự do. Với account Claude, `auth = "wif"` chỉ hợp lệ với `plan = "api"`; account Codex dùng `wif` với gói nào cũng được, hoặc không có gói, vì WIF của Codex (beta) chạy trong một workspace ChatGPT được quản lý ([OpenAI: Workload identity federation](https://developers.openai.com/api/docs/guides/workload-identity-federation)). Không agent nào nhận `secret` khi dùng `wif`.
- `agent.toolchains` chỉ nhận `pnpm`, `npm`, `yarn`, `bun`, `go`, `uv`; `agent.tier` là `fast`, `balanced` hoặc `deep`; `agent.domains` là tên miền trần gồm một hay nhiều nhãn (kể cả `localhost` và punycode), có thể bắt đầu bằng `*.`, không có giao thức, đường dẫn hay cổng (chặt hơn Claude Code, vốn nhận `host:port`; nới ra khi có nhu cầu thật); `agent.allow` phải đúng cú pháp quy tắc quyền của Claude Code (`Tool` hoặc `Tool(mẫu)`, [Permissions](https://code.claude.com/docs/en/permissions), mục Permission rule syntax) và không được là quy tắc mở toàn bộ: tên công cụ trần (`Bash`), mẫu chỉ gồm ký tự đại diện và gốc đường dẫn (`Bash(*)`, `Bash(:*)`, `Read(//**)`, `Edit(~/**)`), `WebFetch(domain:*)`, server MCP trần (`mcp__github`) hay tên MCP có phần rỗng hoặc chỉ là ký tự đại diện (`mcp__github__*`). Tên MCP đầy đủ `mcp__<server>__<tool>` được đứng trần; quy tắc MCP không nhận mẫu trong ngoặc, vì Claude Code bỏ qua chúng. Mẫu rỗng như `Bash( )` là quy tắc sai. Hai dạng Claude Code bỏ qua hoặc hiểu khác ý người viết cũng bị từ chối (ADR-0014): quy tắc ghi tên trường chính của công cụ (`Bash(command:rm *)`, `Read(file_path:...)`, `Grep(path:...)`, `NotebookEdit(notebook_path:...)`, `WebFetch(url:...)`), vì Claude Code bỏ qua chúng ([Permissions](https://code.claude.com/docs/en/permissions), mục Permission rule syntax); và mẫu `Read`, `Edit`, `Cd` bắt đầu bằng một dấu `/`, vì trong file `--settings` nó tính từ thư mục chứa file đó, tức thư mục của squadrn, không phải dự án; viết `./đường-dẫn`, `//đường/dẫn/tuyệt/đối` hoặc `~/đường-dẫn`.
- `gate.timeout` là khoảng thời gian dạng Go (`"90s"`), lớn hơn 0 và không vượt 180 giây, là thời hạn của lệnh gate: hết hạn thì hook dừng cả nhóm tiến trình và cho Claude kết thúc. Thời hạn thực tế không vượt 175 giây, vì `hooks.json` dùng chung cho mọi workspace đặt timeout cố định 180 giây cho hook Stop, và hook cần kịp dừng nhóm trước khi Claude Code huỷ nó (ADR-0022).

### Cấu hình agent theo workspace

Cấu hình Claude Code chia hai tầng, để phần an toàn không phụ thuộc dự án và phần phụ thuộc dự án không làm yếu phần an toàn:

| Tầng | Nơi lưu | Nội dung |
| --- | --- | --- |
| Account | `settings.json` trong thư mục account | Quy tắc chặn, khóa chế độ bỏ qua quyền, bật sandbox, `claudeMdExcludes`, `apiKeyHelper` |
| Workspace | `~/.local/share/squadrn/workspaces/<tên>/settings.json` | Lệnh được phép, tên miền mạng của sandbox, model mặc định của phiên chính |

`sync` sinh file của tầng workspace từ bảng `[workspace.<tên>.agent]`; shim nạp nó bằng `claude --settings <file>`. Đây là tầng settings chính thức dành cho từng phiên, đứng trên settings của dự án và của người dùng ([Settings](https://code.claude.com/docs/en/settings)), nên không file nào phải ghi vào repo.

File tầng workspace luôn chép lại nguyên các khóa an toàn của tầng account (quy tắc chặn, khóa chế độ bỏ qua quyền, `sandbox.enabled`, `claudeMdExcludes`). Docs nói các khóa danh sách như `permissions.allow` được gộp giữa các file chứ không thay nhau ([Settings](https://code.claude.com/docs/en/settings), mục Lists merge instead of overriding), nên chép lại không cần cho hiệu lực; nó được giữ để file tầng workspace tự đủ khi đọc riêng, và để quy tắc an toàn vẫn đứng nếu một bản Claude Code sau đổi cách gộp. Ví dụ dưới là nguyên file, đúng từng byte `sync` ghi (ADR-0020).

| Toolchain | Nhận diện bằng | Lệnh được phép | Lệnh gate gợi ý | Tên miền mặc định |
| --- | --- | --- | --- | --- |
| `pnpm` | `pnpm-lock.yaml` | `Bash(pnpm test *)`, `Bash(pnpm lint *)`, `Bash(pnpm typecheck *)` | `pnpm typecheck` | `registry.npmjs.org` |
| `npm` | `package-lock.json` | `Bash(npm test *)`, `Bash(npm run lint *)`, `Bash(npm run typecheck *)` | `npm run typecheck` | `registry.npmjs.org` |
| `yarn` | `yarn.lock` | `Bash(yarn test *)`, `Bash(yarn lint *)`, `Bash(yarn typecheck *)` | `yarn typecheck` | `registry.yarnpkg.com`, `registry.npmjs.org` |
| `bun` | `bun.lock`, `bun.lockb` | `Bash(bun test *)`, `Bash(bun run lint *)`, `Bash(bun run typecheck *)` | `bun run typecheck` | `registry.npmjs.org` |
| `go` | `go.mod` | `Bash(go test *)`, `Bash(go vet *)`, `Bash(go build *)` | `go vet ./...` | `proxy.golang.org`, `sum.golang.org` |
| `uv` | `uv.lock` | `Bash(uv run pytest *)`, `Bash(uv run ruff *)`, `Bash(uv run mypy *)` | `uv run mypy .` | `pypi.org`, `files.pythonhosted.org` |

- **Nhận diện chỉ xảy ra một lần, lúc `workspace add`:** lệnh quét thư mục workspace và các thư mục con tới hai cấp tìm lockfile (bỏ qua thư mục ẩn, `node_modules`, `vendor`, không đi theo liên kết tới thư mục, đọc tối đa 4096 thư mục để `--dir ~` vẫn nhanh), rồi ghi `toolchains` tường minh vào hồ sơ để người dùng xem và sửa, kèm bảng `[workspace.<tên>.gate]` với lệnh gate gợi ý của toolchain đầu tiên, để dạng chú thích: người dùng bỏ dấu `#` thì cổng mới chạy (ADR-0029). Không có suy đoán ngầm lúc chạy.
- **Lệnh gate chỉ đến từ hồ sơ:** `gate-typecheck` chạy `[workspace.<tên>.gate].command`, bằng `/bin/sh -c` trong thư mục làm việc; workspace là `SQUADRN_WORKSPACE`, không có thì là workspace chứa thư mục làm việc. Không có lệnh đó (kể cả ngoài mọi workspace hay khi không có hồ sơ) thì cổng không chạy gì: hook chạy ngoài sandbox của Claude Code, mà lockfile và `package.json` là file của repo, model sửa được, nên một lệnh repo tự chọn như script `typecheck` sẽ chạy với toàn quyền ở mỗi lượt Stop (ADR-0029). Lệnh không chạy được hay hết thời hạn thì cổng cho qua; hồ sơ hỏng thì bỏ cổng (ADR-0022).
- **Model mặc định:** `agent.model`, nếu đặt, được ghi thẳng vào khóa `model` của file tầng workspace và nhận mọi giá trị Claude Code chấp nhận, kể cả `opusplan` (Opus khi ở plan mode, tự chuyển sang Sonnet khi thực thi), `best` (cùng model với `opus`) và `default` (model mặc định của account). Nếu không đặt, `agent.tier` chọn model theo bậc và gói của account. Giá trị trong bảng `tier.claude.*` phải là `haiku`, `sonnet`, `opus`, `fable` hoặc tên model đầy đủ, không kèm `[1m]`; không dùng `best` hay `opusplan` ở đó vì giá trị bậc còn dùng cho subagent, mà khóa `model` của subagent chỉ nhận `sonnet`, `opus`, `haiku`, `fable`, tên đầy đủ hoặc `inherit` ([Subagents](https://code.claude.com/docs/en/sub-agents), ADR-0014). Người dùng vẫn đổi được model trong phiên bằng `/model` ([Model configuration](https://code.claude.com/docs/en/model-config)). Phiên bản Claude Code tối thiểu trong `internal/compat/agents.toml` là v2.1.293, bản đầu tiên hỗ trợ cả ba model mà bí danh `haiku`, `sonnet`, `opus` đang trỏ tới (Haiku 5.5, Sonnet 5.5, Opus 5.5).
- **Codex:** `agent.tier` được truyền bằng cờ ghi đè cấu hình `-c model="<model>"`. Danh sách tên miền của Codex theo workspace chưa có ở 1.0, vì cần bật cả `network_access` lẫn `network_proxy` (mục Cấu hình nền Codex); mạng của Codex giữ tắt.

Các khóa tùy chọn khác của `[workspace.<tên>.agent]`, đều ghi vào file tầng workspace:

| Khóa | Ghi thành | Mặc định | Ghi chú |
| --- | --- | --- | --- |
| `effort` | `effortLevel` | Không đặt | `low`, `medium`, `high`, `xhigh` (ADR-0014) |
| `advisor` | `advisorModel` | Không đặt | Model mạnh hơn mà Claude hỏi ý kiến trước khi chọn hướng, khi lỗi lặp lại và trước khi báo xong, ví dụ Sonnet làm chính và Opus làm advisor; rẻ hơn chạy model mạnh suốt phiên. Advisor phải mạnh bằng hoặc hơn model chính, nếu không Claude Code tự bỏ. Claude Code đã ngừng hỗ trợ và tắt từ 2027-01-05 (20/01 với một số cách trả tiền và nền tảng), trừ khi đặt `CLAUDE_CODE_ENABLE_DEPRECATED_ADVISOR=1`; `sync` và `doctor` cảnh báo (ADR-0060) ([Advisor tool](https://code.claude.com/docs/en/advisor)) |
| `code_mode` | `env.CLAUDE_CODE_EXPERIMENTAL_CODE_MODE = "1"` | Tắt | Claude viết JavaScript gọi nhiều công cụ trong một bước và chỉ đọc phần kết quả cần thiết, giảm token cho việc lặp qua nhiều file. Đang thử nghiệm, cần v2.1.323 và Opus, Sonnet hay Haiku từ 5.5, hoặc Fable từ 5.2. JavaScript và các lệnh gọi file, web, MCP của nó chạy ngoài sandbox, chỉ lệnh shell nằm trong; không chạy với account có `apiKeyHelper` và với phiên nền. Không bật cho workspace có thỏa thuận dữ liệu chặt ([Code Mode](https://code.claude.com/docs/en/code-mode)) |
| `cross_session` | `crossSessionInbound = "accept"`, bỏ quy tắc chặn `ListAgents` | Tắt | Cho các phiên Claude trên máy nhắn cho nhau. Chỉ bật cho workspace cá nhân chạy nhiều phiên song song (mục Launcher) |

Preset của các toolchain nằm trong `internal/compat/toolchains.toml` (nhúng trong binary), không viết cứng trong mã: thêm một toolchain là thêm một bảng và một test, không sửa logic.

```json
{
  "$schema": "https://json.schemastore.org/claude-code-settings.json",
  "model": "sonnet",
  "effortLevel": "high",
  "advisorModel": "opus",
  "permissions": {
    "allow": [
      "Bash(pnpm test *)",
      "Bash(pnpm lint *)",
      "Bash(pnpm typecheck *)",
      "Bash(go test *)",
      "Bash(go vet *)",
      "Bash(go build *)",
      "Bash(pnpm db:status *)"
    ],
    "deny": [
      "Read(.env*)",
      "Read(*.pem)",
      "Read(*.key)",
      "Bash(git push --force *)",
      "Bash(git push -f *)",
      "Bash(* internal secret-resolve *)",
      "ListAgents"
    ],
    "disableBypassPermissionsMode": "disable"
  },
  "sandbox": {
    "enabled": true,
    "network": {
      "allowedDomains": [
        "registry.npmjs.org",
        "proxy.golang.org",
        "sum.golang.org",
        "github.com",
        "binaries.prisma.sh"
      ]
    }
  },
  "claudeMdExcludes": [
    "/home/you/.claude/CLAUDE.md",
    "/home/you/.claude/rules/**"
  ]
}
```

File trên là tầng workspace sinh cho `acme` trong hồ sơ mẫu, với home là `/home/you`: preset `pnpm` và `go` cộng `agent.allow` và `agent.domains` (bỏ phần trùng, giữ thứ tự); `model`, `effortLevel`, `advisorModel` lấy thẳng từ `agent.model`, `agent.effort`, `agent.advisor`; quy tắc chặn, khóa chế độ bỏ qua quyền, `sandbox.enabled` và `claudeMdExcludes` chép từ tầng account, cộng quy tắc chặn `ListAgents` vì workspace không bật `cross_session`. Workspace không đặt `agent.model` lẫn `agent.tier` thì không có khóa `model`, và phiên dùng model mặc định của account.

### Thiết lập máy: `config.toml`

```toml
profile_dir    = "~/.config/squadrn/profile"
trusted_commit = "<sha của commit hồ sơ đã chấp thuận>"
require_signed = false              # true: mọi commit hồ sơ mới phải có chữ ký hợp lệ
usage_warn     = 85                 # statusline đánh dấu cửa sổ hạn mức từ mức % này; số nguyên 1 đến 100

[gate]
default_timeout = "120s"            # dùng khi workspace không đặt gate.timeout; tối đa 180s
```

Khóa nào ngoài các khóa trên, kể cả trong bảng `[gate]`, là lỗi `config.invalid` nêu tên khóa và dòng của nó: gõ nhầm `require_sign = true` không được âm thầm tắt việc kiểm chữ ký (ADR-0029). `[ui].color` và `[log].level` từng được nhận mà không được đọc; nay chúng là lỗi với lý do riêng (`ui on line 1 is no longer read; delete it and use --color or NO_COLOR`), vì màu chỉ theo `--color` và `NO_COLOR` (ADR-0038).

### Shim: chọn account lúc agent khởi chạy

Thư mục `~/.local/share/squadrn/shims/` chứa hai liên kết `claude` và `codex` trỏ tới binary `squadrn`; `sqd init` đưa thư mục này lên đầu PATH bằng một dòng trong file cấu hình shell, có hỏi trước. Binary nhận ra mình được gọi dưới tên `claude` hay `codex` qua `argv[0]` và làm đúng sáu bước:

1. Nếu `SQUADRN_DISABLE=1`, chạy binary thật, không đổi biến account hay đối số nào.
2. Nếu `SQUADRN_SHIM_DEPTH` đã có, tăng nó thêm 1, bỏ qua bước giải và chạy thẳng binary thật; giá trị sau khi tăng vượt 3 thì dừng với `internal.unexpected` (mục Tính đúng đắn và hiệu năng). Ngoại lệ: thư mục hiện tại thuộc một workspace khác `SQUADRN_WORKSPACE` thừa kế, như khi shell mở từ một phiên rồi `cd` sang workspace khác; shim giải lại từ đầu với độ sâu 1 và đặt `SQUADRN_WORKSPACE` của workspace mới, nên lượt gọi lại sau đó vẫn được đếm. Thư mục ngoài mọi workspace không đặt lại độ sâu, vì nhánh ngoài workspace giữ nguyên `SQUADRN_WORKSPACE` và lượt nào cũng sẽ đặt lại; hồ sơ không đọc được thì giữ lượt lồng như cũ (ADR-0018).
3. Tìm binary thật: duyệt PATH, bỏ qua thư mục shim và mọi đường dẫn mà sau khi giải liên kết trỏ về chính `squadrn`; không thấy thì dừng với `dependency.missing`.
4. Giải workspace theo thư mục hiện tại, với đường dẫn đã chuẩn hóa như mục Tính di động và quy tắc tiền tố dài nhất. Nếu thư mục nằm trong một git worktree đặt ngoài mọi workspace (một số công cụ chạy agent song song đặt worktree như vậy), đọc file .git ở gốc worktree để lấy repo gốc rồi giải theo repo gốc, không cần tiến trình con. Ngoài mọi workspace: chạy binary thật, không đổi biến account hay đối số nào. Hồ sơ là bản chụp đã duyệt mà `sync` ghi (ADR-0037), không phải `squadrn.toml` trong thư mục hồ sơ. Chưa có bản chụp thì dừng với `profile.no_snapshot`, kể cả ngoài mọi workspace; hồ sơ thiếu hay sai thì dừng với `profile.not_found` hoặc `profile.invalid`, `config.toml` sai thì dừng với `config.invalid`: chạy tiếp sẽ âm thầm dùng account mặc định (ADR-0015).
5. Trong workspace: agent không có khóa trong workspace thì dừng với `workspace.agent_not_allowed`. Thư mục account, hay với Claude file tầng workspace, chưa có trên máy thì dừng với `workspace.not_synced` (ADR-0015). Nếu có: đặt biến môi trường như bảng dưới, và bỏ đặt các biến account của agent mà workspace không cho phép (`CODEX_HOME`; hay `CLAUDE_CONFIG_DIR`, `ANTHROPIC_CONFIG_DIR`, `CLAUDE_CODE_PLUGIN_DIRS`), để account của workspace khác thừa hưởng từ phiên cha không lọt vào agent lồng bên trong (ADR-0029). Khi workspace hay account Claude của phiên mới khác `SQUADRN_WORKSPACE` hay `CLAUDE_CONFIG_DIR` thừa kế, shim còn bỏ đặt các biến mà phiên Claude Code cha xuất cho lệnh nó chạy và gắn với chính phiên đó: `CLAUDECODE`, `CLAUDE_CODE_CHILD_SESSION`, `CLAUDE_CODE_SESSION_ID`, `CLAUDE_CODE_BRIDGE_SESSION_ID`, `CLAUDE_CODE_MESSAGING_SOCKET`, `CLAUDE_CODE_MESSAGING_TOKEN`, `CLAUDE_EFFORT` ([Environment variables](https://code.claude.com/docs/en/env-vars.md)); nếu không, phiên của account khác mang id phiên, socket hộp thư và token chứng minh là con của phiên cha. Các biến này chỉ bỏ trong môi trường của tiến trình, không nằm trong danh sách biến `which` báo (ADR-0036); rồi, chỉ khi lệnh mở một phiên agent, chèn đối số của tầng workspace (Claude: `--settings <file tầng workspace>`; Codex: `-c model="<model>"` nếu workspace đặt `agent.tier`) ngay sau tên lệnh, trước mọi đối số của người dùng, không bao giờ nối vào cuối. Lệnh không mở phiên giữ nguyên đối số và chỉ nhận biến môi trường: với Claude là `--version`, `-v`, `--help`, `-h` và các lệnh con `accept-program`, `auth`, `plugin`/`plugins`, `mcp`, `doctor`, `update`/`upgrade`, `install`, `setup-token`, `agents`, `auto-mode`, `import`, `purge`, `gateway`, `ultrareview`, `daemon`, `attach`, `logs`, `stop`/`kill`, `rm`, `respawn`, `self-hosted-runner`, `self-hosted-agent-proxy`; với Codex là `login`, `logout`, `completion`, `update`, `doctor`, `mcp`, `plugin`, `features`, `app`, `app-server`, `remote-control`, `sandbox`, `debug`, `apply`, `queue`, `archive`, `unarchive`, `delete`, `migrate-rollouts`, `migrate-nfs-db`, `cloud`, `exec-server`, `help`, `--version`, `--help` (Claude Code 2.1.337, codex-cli 0.171.0; ADR-0016). Danh sách nằm trong `internal/compat/agents.toml`; `sync` còn đọc mục Commands của `claude --help` và `codex --help`, lưu vào `agent-commands.json` trong thư mục state (dạng `{"claude": [...], "codex": [...]}`, tối đa 1 MiB), Compat còn có danh sách lệnh con mở phiên (`session`): với Codex là `exec`, `review`, `resume`, `fork`, `agents`; với Claude hiện rỗng, vì Claude mở phiên bằng cờ và prompt chứ không bằng lệnh con. Danh sách `server` gồm lệnh khởi động máy chủ phục vụ phiên (`remote-control`, `rc` của Claude): Claude Code từ chối `--settings` đứng trước tên lệnh, nên shim chèn ngay sau tên, và không thêm `--setting-sources` (ADR-0061). Shim quyết theo thứ tự: từ đầu tiên có trong `server` thì chèn sau tên lệnh; có trong `session` thì chèn đối số; có trong `non_session` thì giữ nguyên; có trong cache của `sync` thì giữ nguyên; còn lại coi là prompt và chèn. Danh sách `session` đứng trước cache vì mục Commands của `codex --help` liệt kê cả lệnh mở phiên. Shim chỉ đọc cache khi từ đầu tiên không có trong hai danh sách của compat. Mô tả lệnh trong mục Commands có thể xuống dòng, nên `sync` chỉ lấy tên ở dòng thụt lề đúng cột tên lệnh (ADR-0016). Phải chặt như vậy vì (kiểm trên Claude Code 2.1.334): sáu lệnh quản lý phiên nền `daemon`, `attach`, `logs`, `stop`, `rm`, `respawn` chỉ được nhận là lệnh con khi đứng ngay sau `claude`; có cờ đứng trước, Claude Code coi chúng là prompt, mở một phiên mới và tiêu token. Còn `auth`, `plugin`, `mcp` nhận cờ đứng trước nhưng từ chối cờ đặt sau (`error: unknown option '--settings'`). Codex nhận `-c` ở cả hai vị trí với mọi lệnh con (codex-cli 0.173.0). Sau đó: xóa thư mục shim khỏi PATH của tiến trình con; đặt `SQUADRN_SHIM_DEPTH=1`; rồi thay tiến trình bằng binary thật (`syscall.Exec`). Hai việc này làm ở mọi nhánh, kể cả bước 1, bước 4 ngoài workspace và bước 2 (độ sâu đã tăng), vì shim của trình quản lý phiên bản tìm lại `claude` qua PATH (INV-8, ADR-0015).
6. Với Claude khi stdout không phải terminal và lệnh mở phiên, thêm `--setting-sources user` như `sqd run`, cũng ở vị trí ngay sau tên lệnh.

```text
SQUADRN_WORKSPACE=acme
CLAUDE_CONFIG_DIR=/home/you/.local/share/squadrn/accounts/claude/acme-claude
ANTHROPIC_CONFIG_DIR=/home/you/.local/share/squadrn/accounts/claude/acme-claude/anthropic
CLAUDE_CODE_PLUGIN_DIRS=/home/you/.local/share/squadrn/core/1.0.0/plugins   # phiên bản của binary đang chạy; đặt lên đầu, giữ thư mục người dùng đã có sau dấu :
CODEX_HOME=/home/you/.local/share/squadrn/accounts/codex/acme-codex

# Với mọi account Claude, bỏ đặt (unset, không đặt chuỗi rỗng) mọi biến chọn
# nguồn xác thực, rồi chỉ giữ lại những gì kiểu auth của account cần:
#   CLAUDE_CODE_USE_BEDROCK  CLAUDE_CODE_USE_VERTEX  CLAUDE_CODE_USE_FOUNDRY
#   ANTHROPIC_AUTH_TOKEN  ANTHROPIC_API_KEY  CLAUDE_CODE_OAUTH_TOKEN  ANTHROPIC_PROFILE
#   ANTHROPIC_FEDERATION_RULE_ID  ANTHROPIC_ORGANIZATION_ID  ANTHROPIC_SERVICE_ACCOUNT_ID
#   ANTHROPIC_WORKSPACE_ID  ANTHROPIC_IDENTITY_TOKEN  ANTHROPIC_IDENTITY_TOKEN_FILE
# subscription: không giữ biến nào; đăng nhập lưu trong CLAUDE_CONFIG_DIR
# api-key:      không giữ biến nào; apiKeyHelper trong settings.json của account cấp key
# wif:          giữ năm biến ANTHROPIC_FEDERATION_RULE_ID, ANTHROPIC_ORGANIZATION_ID,
#               ANTHROPIC_SERVICE_ACCOUNT_ID, ANTHROPIC_WORKSPACE_ID,
#               ANTHROPIC_IDENTITY_TOKEN_FILE mà job CI đặt; không biến nào là bí mật
# Với mọi account Codex trừ wif, bỏ đặt OPENAI_FEDERATION_RULE_ID và
# OPENAI_IDENTITY_TOKEN_FILE, để biến WIF còn sót không đè lên account; wif giữ cả hai.
# Với mọi account Codex, bỏ đặt CODEX_API_KEY và CODEX_ACCESS_TOKEN: Codex nhận key
# và access token qua hai biến này, và một giá trị còn sót sẽ đè lên đăng nhập trong
# CODEX_HOME của account (ADR-0014).
```

Lý do: theo [Authentication](https://code.claude.com/docs/en/authentication), Claude Code chọn nguồn xác thực theo thứ tự biến chọn nhà cung cấp đám mây (`CLAUDE_CODE_USE_BEDROCK`, `CLAUDE_CODE_USE_VERTEX`, `CLAUDE_CODE_USE_FOUNDRY`), `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_API_KEY`, `apiKeyHelper`, `CLAUDE_CODE_OAUTH_TOKEN`, profile và biến Workload Identity Federation, cuối cùng mới tới đăng nhập subscription lưu trong `CLAUDE_CONFIG_DIR`; một biến đặt rỗng vẫn chiếm chỗ ưu tiên ([WIF reference](https://platform.claude.com/docs/en/manage-claude/wif-reference)). Biến nào còn sót trong shell, ví dụ `CLAUDE_CODE_OAUTH_TOKEN` từ `claude setup-token` của một script cá nhân, sẽ âm thầm đè lên account của mọi workspace, kể cả `apiKeyHelper` của account `api-key` (nó đứng sau `ANTHROPIC_API_KEY`). Hai nguồn nằm ngoài `CLAUDE_CONFIG_DIR` nên phải tách riêng: profile do `ant auth login` ghi và đăng nhập Console không tạo API key đều lưu trong thư mục cấu hình Anthropic (mặc định `~/.config/anthropic`), dùng chung cho mọi account, và một profile `oidc_federation` đang active xếp trên đăng nhập claude.ai. Shim vì vậy đặt `ANTHROPIC_CONFIG_DIR` riêng cho từng account (việc Claude Code tôn trọng biến này nằm trong danh sách xác minh). `doctor` cảnh báo khi shell có một trong các biến trên và khi `~/.config/anthropic` có profile đang active. Từ Claude Code v2.1.347, một tổ chức có thể bắt người dùng đăng nhập LLM gateway của họ bằng tài khoản công ty, qua khóa `inferenceIdpOidc` chỉ đặt được trong managed settings; đăng nhập đó thay mọi nguồn từ `ANTHROPIC_AUTH_TOKEN` tới đăng nhập subscription, chỉ biến chọn nhà cung cấp đám mây còn đứng trên ([Authentication](https://code.claude.com/docs/en/authentication.md), mục Authentication precedence; [LLM gateway rollout](https://code.claude.com/docs/en/llm-gateway-rollout.md), mục Set up sign-in with company accounts). Trên máy như vậy mọi account squadrn đều đi qua gateway của công ty, và squadrn không tách được chúng; managed settings thuộc quản trị viên, squadrn không đổi. `doctor` in một dòng `info` khi file managed settings đặt khóa này (ADR-0050).

### Launcher: chặn phiên chạy chéo workspace

Shim chỉ bắt được phiên mà người dùng gõ `claude`. Claude Code còn tự khởi động tiến trình từ chính binary của nó, không tra PATH: background service, mọi phiên trong agent view, phiên Remote Control, teammate của agent team, và lần tự khởi động lại sau cập nhật ([Corporate launcher](https://code.claude.com/docs/en/corporate-launcher)). Mỗi account có supervisor riêng, vì supervisor chạy theo `CLAUDE_CONFIG_DIR` ([Agent view](https://code.claude.com/docs/en/agent-view)); nhưng từ agent view vẫn dispatch được phiên vào thư mục khác bằng `@<repo>`, nên một phiên của account `acme-claude` có thể chạy trong một repo cá nhân.

Tầng account vì vậy đặt `processWrapper` trỏ tới `squadrn internal launch`; Claude Code cố ý không cho đặt setting này ở tầng project. Launcher làm đúng hai việc:

1. Giải workspace của thư mục làm việc như shim, với hồ sơ tìm qua account của phiên (mục Mô hình dữ liệu, ADR-0043). Từ chối khi account đang sở hữu `CLAUDE_CONFIG_DIR` không thuộc pool Claude của workspace đó (bất kỳ account nào trong pool, không chỉ account đang được chọn, để phiên mở trước khi `sqd use` đổi account vẫn chạy tiếp; ADR-0039), hoặc khi phiên có biến `SQUADRN_WORKSPACE` (shim đặt, phiên con thừa kế) mà biến này nêu workspace khác. Biến chỉ là lời khai: tiến trình nào cũng đặt được, nên nó không bao giờ thay cho phép so account (ADR-0036). So theo workspace chứ không chỉ theo account, vì nhiều workspace có thể dùng chung một account nhưng mỗi workspace có quyền, tên miền, model và chính sách riêng. Khi từ chối, in một dòng lỗi `launch.wrong_workspace` ra stderr và thoát mã 1; Claude Code không khởi động tiến trình và hiện lý do (INV-10).
2. Trường hợp còn lại, `exec "$@"` ngay, giữ nguyên đối số, biến môi trường và thư mục làm việc.

Kiểm trên máy thật (Claude Code 2.1.337, `docs/verification.md` mục 7) cho thấy bước 1 không đủ để giữ INV-10: Claude Code gọi launcher cho background service với thư mục làm việc là `$HOME`, và cho các tiến trình phiên "spare" chờ sẵn với thư mục làm việc là `/tmp/cc-daemon-<uid>/<id>/spare`; thư mục của phiên chỉ được gán khi spare được nhận, sau khi launcher đã chạy. Launcher vì vậy giữ bước 1 làm lớp chặn sớm cho tiến trình nào khởi động ngay trong thư mục của nó, còn INV-10 do hook `guard-workspace` của plugin lõi thực thi khi thư mục của phiên đã biết (ADR-0016): trên `UserPromptSubmit`, hook giải workspace của `cwd` trong input và so với workspace của phiên theo cùng quy tắc ở bước 1; khác thì chặn prompt bằng mã thoát 2, lý do là câu của `launch.wrong_workspace`. Phiên vào nhầm workspace vì vậy mở được nhưng không nhận được prompt nào, kể cả tin nhắn từ phiên khác. Launcher và hook dùng chung một hàm so khớp.

Launcher tuân hợp đồng trong docs: không đọc stdin, không in gì khi không lỗi, gọi chương trình khác bằng đường dẫn tuyệt đối, tới `exec` trong vài mili giây (không tiến trình con, không mạng), và chạy đúng khi được gọi lồng trong chính nó. Giá trị `processWrapper` là một chuỗi, được đọc như danh sách đối số chứ không phải lệnh shell; đường dẫn binary có dấu cách thì viết danh sách dạng mảng JSON bên trong chuỗi, ví dụ `"[\"/path with space/squadrn\", \"internal\", \"launch\"]"` ([Corporate launcher](https://code.claude.com/docs/en/corporate-launcher)). Launcher bỏ các lớp `squadrn internal launch` lồng nhau ở đầu dòng lệnh (tối đa 8), và tra tên trần trong PATH mà Claude Code truyền. Setting này cần Claude Code từ v2.1.210, đã nằm trong mốc tối thiểu.

**Nhắn tin giữa các phiên** bật sẵn trên mọi phiên trên cùng máy, không phân biệt account, và Claude có thể tự gửi tin mà không cần được yêu cầu ([Cross-session messaging](https://code.claude.com/docs/en/cross-session-messaging)). Một phiên làm cho khách hàng này vì vậy có thể gửi tóm tắt sang phiên làm cho khách hàng khác. Tầng account đặt `crossSessionInbound = "refuse"` và `isolatePeerMachines = true`; tầng workspace mặc định chặn công cụ `ListAgents` để agent không dò được phiên khác. Công cụ `SendMessage` vẫn giữ, vì nó cũng dùng để nhắn cho subagent và teammate. `agent.cross_session = true` mở lại cho một workspace.

Hai đường vẫn đi ngoài cả shim lẫn launcher, và được ghi rõ trong README: phiên mở từ deep link `claude-cli://` (tầng account đặt `disableDeepLinkRegistration = "disable"` để không đăng ký mới, nhưng handler đã đăng ký vẫn hoạt động), và phiên do extension IDE khởi động bằng binary riêng của nó (lệnh `sqd ide`).

README cũng ghi ba giới hạn đã biết khác:

- Cấu hình mặc định `~/.claude` ngoài squadrn không có `processWrapper` và không có plugin lõi, nên một phiên cá nhân (mở ngoài mọi workspace hay với `SQUADRN_DISABLE=1`) dispatch bằng `@<repo>` từ agent view vào thư mục của một workspace sẽ đi vòng qua cả launcher lẫn hook `guard-workspace`, và chạy với account cá nhân.
- Phiên nền (`--bg`) của hai workspace dùng chung một account Claude đi qua cùng một background service, nên có thể thừa kế `SQUADRN_WORKSPACE` của workspace đầu tiên; chưa kiểm chứng (`docs/verification.md` mục 7). Cho tới khi kiểm chứng, khuyến nghị mỗi workspace dùng phiên nền có account riêng.
- Khi stdout không phải terminal, shim thêm `--setting-sources user` (bước 6), nên `claude -p … | jq` không nạp `.claude/settings.json` của project. Đó là chủ ý của làn tự động; thiết lập mà lần chạy cần thì đặt ở workspace trong `squadrn.toml`, vẫn được nạp qua `--settings`.

Shim thay cho `.envrc` (ADR-0003) vì năm lý do: không ghi file nào vào thư mục dự án hay repo khách hàng; không phụ thuộc direnv; repo con có `.envrc` riêng không còn ảnh hưởng vì account được giải lúc chạy; không có bước `direnv allow`; và nâng cấp binary tự dùng plugin đúng phiên bản. Ai vẫn muốn có biến trong shell thì tự thêm `eval "$(sqd env)"` vào `.envrc` của mình; squadrn không tự ghi file đó.

Nếu thư mục plugin của phiên bản đang chạy chưa có, ví dụ ngay sau khi nâng cấp, shim tự giải nén plugin nhúng vào một thư mục tạm rồi đổi tên nguyên tử thành `core/<phiên-bản>`; đây là việc ghi duy nhất shim được làm. Khi giải nén, shim sinh `hooks.json` từ `hooks.json.tmpl` với đường dẫn binary như bước 1 của sync: `squadrn` tìm thấy trên PATH nếu đó chính là binary đang chạy, không thì binary đang chạy đã giải liên kết, vì shim chạy dưới liên kết tên `claude` (ADR-0017). Thư mục của phiên bản đang chạy đã có nhưng `hooks.json` khác bản shim sinh ra (binary đã chuyển chỗ, file hỏng) thì shim giải nén lại và thay cả thư mục theo cùng cách (ADR-0029), bằng một lần hoán đổi nguyên tử hai thư mục (`renamex_np` với `RENAME_SWAP` trên macOS, `renameat2` với `RENAME_EXCHANGE` trên Linux), để phiên nạp plugin đúng lúc đó vẫn có hook; hệ thống file không hoán đổi được thì dời thư mục cũ sang bên rồi đổi tên thư mục mới vào như trước (ADR-0036). Giải nén thất bại thì dừng với `state.core_missing`, trừ khi thư mục cũ vẫn còn. Giới hạn đã biết: extension IDE dùng binary agent riêng, không tìm qua PATH, sẽ không đi qua shim; README hướng dẫn cấu hình IDE dùng `claude` từ PATH nếu IDE cho phép.

### Manifest và lockfile

- **`manifest.json`:** mỗi mục ghi đường dẫn file (hoặc đường dẫn khóa JSON bên trong `settings.json`), hành động (`created`, `modified`), hash trước và sau, vị trí bản sao. Đây là cơ sở duy nhất của `self uninstall` và của quy tắc không ghi đè thay đổi người dùng. Một file mà sync gộp khóa vào (`settings.json` của account) chỉ có mục theo khóa, không có mục cả file, vì Claude Code tự ghi lại file này khi dùng `/config` và `/model` ([Settings](https://code.claude.com/docs/en/settings.md), mục Change a setting). Khóa là đường dẫn chấm (`sandbox.enabled`); một phần tử danh sách là đường dẫn kèm phần tử dạng JSON trong ngoặc vuông (`permissions.deny["Read(.env*)"]`); `after` là hash của giá trị JSON đã chuẩn hóa. Mục theo khóa luôn là `created`: sync không bao giờ ghi đè giá trị người dùng có trước, nên không có giá trị cũ cần khôi phục. Liên kết được ghi với hash của đích liên kết. Dòng PATH mà `init` thêm vào file khởi động của shell được ghi kèm khóa `line` chứa đúng đoạn đã thêm (`# added by squadrn` và dòng `export`), để `self uninstall` gỡ đúng đoạn đó và giữ phần người dùng sửa sau. Setting `claudeCode.claudeProcessWrapper` của editor được ghi theo khóa như `settings.json`, tên khóa là tên setting nguyên văn, vì VS Code không lồng khóa theo dấu chấm (ADR-0024). Link shim, `core/`, `agent-commands.json` và `dirs.json` không vào manifest: chỉ squadrn ghi chúng, và `self uninstall` xóa nguyên các thư mục đó hay chính file đó (ADR-0021, ADR-0043).

**Lệnh do phiên chạy tìm thư mục qua account (ADR-0043).** Launcher, hook của plugin lõi, `statusline` và `internal secret-resolve` chạy bên trong một phiên, và có công cụ khởi động Claude Code với `HOME` riêng nhưng giữ `CLAUDE_CONFIG_DIR` (review và eval của Claude Code chạy mỗi review trong một `HOME` tạm). Tính thư mục từ `HOME` thì không thấy hồ sơ, và launcher dừng mọi tiến trình của phiên đó với `profile.not_found`. Các lệnh này vì vậy tìm thư mục theo thứ tự: khi `CLAUDE_CONFIG_DIR` hay `CODEX_HOME` có dạng `<data>/accounts/<claude|codex>/<tên>` và `<data>/dirs.json` là file thường (không phải liên kết) của chính người dùng, nhóm và người khác không ghi được, schema 1, mọi đường dẫn tuyệt đối và ghi đúng `<data>` đó, thì dùng home và ba thư mục ghi trong file, kể cả để mở rộng `~` trong `dir` của workspace; không thì như mọi lệnh khác, từ `HOME`, `SQUADRN_HOME` và `XDG_*_HOME`. Không có biến môi trường nào khai thư mục: account mà INV-10 so là nguồn duy nhất, nên phép so của INV-10 không đổi. `sync` ghi lại file khi nó khác home và thư mục hiện tại; `doctor` cảnh báo `state.anchor_stale` khi file thiếu hay lệch.
- **`internal/compat/agents.toml`** (nhúng trong binary): khoảng phiên bản Claude Code và Codex đã được kiểm thử với bản phát hành này (`min_version` đến `max_version`) và `ceiling`, bản đầu tiên không còn được chấp nhận. `max_version` là bản mới nhất qua `scripts/compat-check.sh`, do `agent-compat.yml` mở PR nâng mỗi ngày, hoặc đã kiểm trên máy thật (ADR-0051). Bản mới hơn `max_version` nhưng dưới `ceiling` (kể cả bản pre-release dưới `ceiling`) được chấp nhận: `sync` chạy bình thường, `doctor` in một dòng `info`, vì Claude Code và Codex tự cập nhật nhiều lần mỗi tuần. `ceiling` tối đa là minor kế tiếp với agent từ 1.0 (Claude Code 2.1.x thì `2.2.0`) và tối đa năm minor sau `max_version` với agent 0.x (Codex 0.174.x thì `0.179.0`), vì Codex 0.x đánh số gần như mọi bản bằng minor mới; test giữ quy tắc này. Cũ hơn `min_version` (`agent.version_unsupported`, gợi ý cập nhật agent), từ `ceiling` trở lên (`agent.version_untested`) hay không đọc được phiên bản (`agent.version_unreadable`): `doctor` cảnh báo và `sync` dừng trừ khi có `--force` (ADR-0032).

## Hành vi hệ thống

### Thứ tự ưu tiên cấu hình

Khi cùng một thiết lập được đặt ở nhiều nơi, nơi đứng trước thắng: cờ dòng lệnh, rồi biến môi trường `SQUADRN_*`, rồi `config.toml`, rồi `squadrn.toml`, cuối cùng là giá trị mặc định.

| Biến môi trường | Tác dụng |
| --- | --- |
| `SQUADRN_HOME` | Gom cả ba thư mục về một gốc: `<gốc>/config`, `<gốc>/data`, `<gốc>/state`; giá trị tương đối bị bỏ qua, như `XDG_*_HOME`; dùng cho test và cài đặt di động |
| `SQUADRN_PROFILE_DIR` | Dùng hồ sơ ở đường dẫn khác `~/.config/squadrn/profile` |
| `SQUADRN_LOG_LEVEL` | `debug`, `info`, `warn` (mặc định), `error` |
| `SQUADRN_DISABLE` | `1`: shim chạy thẳng binary thật, không đổi gì; lối thoát khi cần dùng account mặc định |
| `SQUADRN_WORKSPACE` | Do shim đặt cho tiến trình agent, chỉ để đọc; hook dùng để tìm cấu hình gate |
| `SQUADRN_SHIM_DEPTH` | Do shim đặt và tăng để chống đệ quy (mục Shim: chống đệ quy); người dùng không tự đặt |
| `SQUADRN_VERSION`, `SQUADRN_INSTALL_DIR` | Chỉ `install.sh` đọc: phiên bản cần cài và thư mục cài (mục Cài đặt) |

### Mạng và quyền riêng tư

Công cụ không có telemetry và không gửi dữ liệu nào ra ngoài. Chỉ hai lệnh dùng mạng, và chỉ khi người dùng gọi: `init --profile` và `profile pull`, qua git remote của hồ sơ với chính thông tin xác thực git của người dùng. Shim, `sync`, `doctor` và hook không bao giờ gọi mạng; không lệnh nào tự kiểm tra bản mới.

### Đồng thời

Mọi lệnh ghi lấy khóa độc quyền trên `~/.local/state/squadrn/lock`. Lệnh thứ hai chờ tối đa 10 giây rồi dừng với mã lỗi `state.locked`. Lệnh chỉ đọc và hook không lấy khóa và không ghi file nào. Shim cũng không lấy khóa; việc ghi duy nhất của nó, giải nén plugin của chính phiên bản, an toàn khi chạy song song vì kết thúc bằng một lần đổi tên nguyên tử.

### Nhật ký

Log ra stderr theo `SQUADRN_LOG_LEVEL`. Công cụ không ghi file log nào. Shim chỉ in ra stderr khi dừng với lỗi, để không chen vào output của agent.

### Tiến trình con và tín hiệu

- Mọi tiến trình con chạy trong nhóm tiến trình riêng. Hết timeout thì gửi SIGTERM cho cả nhóm, chờ 2 giây, rồi SIGKILL, để `pnpm` không để lại `tsc` mồ côi.
- Ctrl+C được chuyển cho nhóm con đang chạy; lệnh dừng ở ranh giới bước với mã 130.
- `sqd run` thay hẳn tiến trình bằng binary agent (`syscall.Exec`), nên tín hiệu và mã thoát là của agent.
- Output của tiến trình con được đọc tối đa 1 MiB; phần thừa bị cắt kèm ghi chú, để một lệnh in quá nhiều không làm tràn bộ nhớ.

### Tính di động macOS và Linux

| Vấn đề | macOS | Linux | Cách xử lý |
| --- | --- | --- | --- |
| So khớp đường dẫn | Hệ thống file mặc định không phân biệt hoa thường; `/tmp` là liên kết tới `/private/tmp` | Phân biệt hoa thường | Chuẩn hóa bằng `filepath.EvalSymlinks` trước khi so; trên macOS so không phân biệt hoa thường; luôn so theo ranh giới thư mục. Giới hạn đã biết (ADR-0011): tên không được chuẩn hóa Unicode, nên `Café` dạng NFC và dạng NFD không khớp; ổ APFS phân biệt hoa thường vẫn bị so không phân biệt |
| Shim đứng đầu PATH | zsh mặc định: `~/.zshrc`; bash đăng nhập đọc `~/.bash_profile` | bash: `~/.bashrc`; zsh: `~/.zshrc` | `init` thêm dòng PATH vào đúng file theo shell, hỏi trước; `doctor` kiểm `command -v claude` trả về shim |
| Tìm binary thật | Bản cài bằng Homebrew hay installer gốc nằm ở thư mục khác nhau | Như macOS | Duyệt PATH, giải liên kết, bỏ mọi thứ trỏ về `squadrn` |
| Khóa tiến trình | `flock` | `flock` | `syscall.Flock`; không cam kết hỗ trợ home nằm trên NFS |
| Sandbox của Claude Code | Seatbelt có sẵn | Cần `bubblewrap` và `socat` | `init` và `doctor` kiểm trên Linux |
| Kho bí mật | Keychain | pass | Mỗi tham chiếu ghi backend của nó (`keychain:`, `pass:`); hồ sơ dùng chung không có backend mặc định theo máy (ADR-0030) |
| Binary tải về | Cài bằng `curl` hoặc Homebrew không gắn cờ quarantine | Không áp dụng | README hướng dẫn gỡ cờ quarantine nếu người dùng tải bằng trình duyệt |
| Thư viện C | Không dùng | Không dùng | Tắt CGO, một binary chạy được trên cả glibc lẫn musl |

## Tính đúng đắn và hiệu năng

Mục này đặc tả những tính chất hệ thống phải giữ ở mọi phiên bản, cách chứng minh chúng bằng test, và ngân sách hiệu năng. Mỗi bất biến có mã `INV-n`; test chứng minh nó ghi mã đó trong tên hoặc chú thích, để truy vết được hai chiều.

### Bất biến

| Mã | Bất biến | Cách kiểm |
| --- | --- | --- |
| INV-1 Cách ly | Với mọi thư mục `d` thuộc workspace `W` và agent `a` có khóa trong `W`, tiến trình `a` khởi chạy qua shim từ `d` nhận thư mục cấu hình của đúng account `W.a`: account `sqd use` chọn trên máy này khi nó còn trong pool `W.a` (với `least-used`, tới khi account đó hết hạn mức, ADR-0063); không thì, với `pick = "least-used"` và agent Claude, account đầu tiên theo quy tắc xếp hạng của ADR-0046 và ADR-0063 trên số đo và thời điểm đọc một lần khi shim nạp hồ sơ, nên cùng số đo cùng thời điểm cho cùng account; còn lại là account mặc định của pool (ADR-0039). Ngoài mọi workspace, môi trường không bị thay đổi. | Kịch bản nhóm `shim`; fuzz chuẩn hóa đường dẫn |
| INV-2 Duy nhất | Mỗi thư mục được giải về đúng một workspace: workspace có thư mục là tiền tố dài nhất của nó. Kết quả không phụ thuộc thứ tự khai báo trong hồ sơ. | Test tính chất: hoán vị thứ tự các bảng và lồng ngẫu nhiên, kết quả giải không đổi |
| INV-3 Lũy đẳng | `sync` chạy lần hai ngay sau lần một cho kế hoạch rỗng. | `sync_idempotent.txtar` |
| INV-4 Tất định | Kế hoạch chỉ phụ thuộc hồ sơ, manifest, trạng thái file, phiên bản binary và mục Commands trong `--help` của agent; cùng đầu vào cho cùng kế hoạch, sắp theo thứ tự `Apply` rồi theo đường dẫn (ADR-0021). | Lập kế hoạch hai lần, và từ hồ sơ đảo thứ tự bảng, so từng byte (`sync_dry_run.txtar`) |
| INV-5 Khả hồi | `self uninstall` sau khi cài trả mọi đường dẫn được quản lý về trạng thái trước khi cài; thư mục rỗng squadrn tạo ra được để lại (ADR-0025). | `uninstall_restores_home.txtar` |
| INV-6 Kín bí mật | Không giá trị bí mật nào xuất hiện trong stdout, stderr, file do công cụ ghi, hay đối số tiến trình. Ngoại lệ duy nhất là stdout của `internal secret-resolve` khi stdout là pipe: đó là kênh trao key cho `apiKeyHelper` (ADR-0019). | Test quét output, file sinh ra, và `/proc/<pid>/cmdline` trên Linux |
| INV-7 An toàn khi sập | Dừng đột ngột ở bất kỳ điểm nào trong `Apply` để mỗi file ở đúng một trong hai trạng thái cũ hoặc mới; lần chạy ghi tiếp theo tự hoàn tất hoặc báo rõ. | Test tiêm lỗi tại từng bước của `Apply` |
| INV-8 Không đệ quy | Shim và launcher không bao giờ gọi lại chính chúng, kể cả khi agent được cài qua trình quản lý phiên bản. | `shim_no_recursion_with_version_manager.txtar` |
| INV-9 Không mạng | Shim, launcher, hook, `sync` và `doctor` không mở kết nối mạng. `sync` chạy `claude --help` và `codex --help`; cả hai chạy xong, thoát 0, khi mạng bị chặn (Claude Code 2.1.337, codex-cli 0.171.0, `sandbox-exec` chặn mạng trên macOS; ADR-0021). | Chạy test trong network namespace rỗng trên Linux CI (`unshare -n`) |
| INV-10 Không chạy chéo | Mọi tiến trình Claude Code khởi động trong thư mục thuộc workspace `W`, kể cả phiên nền, phiên agent view, Remote Control và teammate của agent team, chạy với cấu hình của chính `W`: thư mục cấu hình của một account trong pool `W.claude` và file tầng workspace của `W`. Account trong pool nhưng không phải account đang chọn vẫn được phép, để phiên mở trước khi `sqd use` đổi account không bị chặn (ADR-0039). Trường hợp ngược lại bị từ chối khởi động, kể cả khi hai workspace dùng chung một account. | `launch_refuses_cross_workspace.txtar`, `guard_workspace_allows_pool_account.txtar`, test dạng bảng của `guard-workspace`, và thử thật với `claude --bg` trong thư mục của workspace khác cùng account (ADR-0016) |
| INV-11 Chỉ nội dung đã duyệt | Shim, launcher và mọi hook (kể cả `gate.command` của `gate-typecheck`) chỉ hành động theo bản chụp hồ sơ mà một người đã chấp thuận: commit `trusted_commit` hay commit trước nó, hoặc, với hồ sơ không có `trusted_commit`, nội dung đã được xác nhận ở `sync`. Commit lấy về bằng `git pull` thường hay chỉnh sửa chưa commit không có hiệu lực cho tới khi được duyệt và `sync` (ADR-0037). | `gate_ignores_unapproved_pull.txtar`, `shim_ignores_unapproved_edit.txtar`, `sync_local_profile_asks.txtar` |

### An toàn khi sập: nhật ký ý định

`Apply` dùng nhật ký ý định (write-ahead log) thay vì chỉ dựa vào thứ tự ghi:

1. Trước khi ghi file đầu tiên, ghi `~/.local/state/squadrn/journal.json` liệt kê mọi thay đổi trong kế hoạch, mỗi thay đổi kèm hash trước, hash đích và nội dung mới, để lần sau áp tiếp được mà không cần kế hoạch.
2. Với mỗi file: sao lưu nội dung không do squadrn ghi, ghi file tạm trong cùng thư mục, `fsync` file, đổi tên đè lên đích, `fsync` thư mục cha. Manifest được lưu một lần sau file cuối, trước khi xóa journal; journal đủ để dựng lại các mục nếu sập trước đó.
3. Xong toàn bộ thì xóa journal.
4. Mọi lệnh ghi, trước khi làm gì khác, kiểm journal còn sót lại: mục có hash hiện tại bằng hash đích được ghi vào manifest; bằng hash trước là chưa áp, lần này áp tiếp; khác cả hai nghĩa là người dùng đã sửa giữa chừng, nên giữ nguyên và cảnh báo. Nếu bản sao lưu của mục đó đã có trên đĩa, mục vẫn được ghi vào manifest để `self uninstall` khôi phục được bản gốc.
5. Lỗi thường giữa chừng (hết chỗ, không có quyền), khác với sập: `Apply` dừng ở file lỗi, ghi vào manifest các file đã áp, bỏ phần còn lại và xóa journal, rồi báo `state.io_failed`. Trước khi sao lưu và ghi mỗi file, `Apply` kiểm lại hash; file đã khác hash trước (người dùng vừa lưu) cũng dừng như vậy, với `state.file_changed`. Khi kiểm journal, mục không đọc hay ghi được thì giữ nguyên và báo lỗi, các mục khác vẫn hoàn tất và journal vẫn bị xóa: một file hỏng không chặn mọi lệnh sau.

Hash trước của một thay đổi là hash của chính nội dung mà kế hoạch được dựng từ đó, không phải của lần đọc sau, nên một lần lưu trong lúc lập kế hoạch cũng làm `Apply` dừng. Dòng `init` nối vào file cấu hình shell không đi qua journal: manifest được lưu trước, rồi mới ghi file, nên sập ở giữa chỉ để lại một mục cho dòng không có trong file, thứ `self uninstall` bỏ qua và lần `init` sau ghi lại.

Thư mục `Apply` tạo mới được `fsync` vào thư mục cha của nó, để bản sao lưu nằm trong thư mục mới không mất khi mất điện. File tạm có tên `.sqd-tmp-*` (ngắn, để tên đích gần giới hạn độ dài vẫn ghi được); khi kiểm journal, file tạm còn sót cạnh các file trong journal được xóa. Lần lấy khóa đặt quyền thư mục state về 0700, vì nó chứa bản sao lưu cấu hình của người dùng.

Trên macOS, `fsync(2)` không bảo đảm dữ liệu đã xuống đĩa vật lý khi mất điện; `File.Sync` của Go dùng `F_FULLFSYNC` nên có bảo đảm đó. Hệ thống file không đồng bộ được thư mục (`EINVAL`, `ENOTSUP`) vẫn giữ tính nguyên tử của `rename`.

### Shim: chống đệ quy và trình quản lý phiên bản

Nhiều người cài Claude Code hay Codex qua trình quản lý phiên bản như mise, asdf, volta hoặc npm toàn cục; shim của các công cụ này lại tìm `claude` qua PATH. Nếu PATH của tiến trình con còn chứa thư mục shim của squadrn, hai shim gọi nhau vô hạn. Vì vậy shim:

- xóa thư mục shim của chính nó khỏi PATH của tiến trình con trước khi `exec`; tiến trình agent con do agent sinh ra cũng kế thừa môi trường đã đặt mà không giải lại, trừ khi nó chạy trong thư mục của workspace khác (bước 2, ADR-0018);
- đặt `SQUADRN_SHIM_DEPTH=1`; nếu được gọi khi biến này đã có, nó tăng biến thêm 1, bỏ qua bước giải và chạy thẳng binary thật; độ sâu vượt 3 thì dừng với `internal.unexpected`. Không tăng thì một vòng gọi lại sẽ không bao giờ chạm ngưỡng.

### Đầu vào đối kháng

Đầu vào của hook do agent tạo ra, và lệnh bên trong chịu ảnh hưởng trực tiếp của model, kể cả qua prompt injection từ nội dung repo hay trang web. Hook coi đầu vào là không tin cậy:

- stdin đọc tối đa 1 MiB; input không phải JSON được xử lý như khi hook panic: `guard-bash`, `gate-typecheck`, `notify-limit` và `track-session` thoát 0, vì chặn nhầm mọi lệnh khi Claude Code đổi định dạng là lỗi nặng hơn, còn `guard-workspace`, vốn đóng khi lỗi, chặn kèm lý do `hook.bad_input` (ADR-0029). Input quá cỡ cũng vậy, trừ với `guard-bash`: nó chặn với lý do không kiểm được, như lệnh quá dài, để một lệnh độn thêm hơn 1 MiB không lọt qua (ADR-0036);
- `guard-workspace` nhận event không có `cwd` thì kiểm thư mục hook đang chạy, là thư mục của phiên; không biết được thư mục nào thì chặn (ADR-0036);
- lệnh dài quá 64 KiB bị chặn với lý do không kiểm được, vì chi phí phân tích phải có giới hạn và lệnh hợp lệ hiếm khi dài như vậy;
- mỗi hook có thời hạn cứng qua `context`, độc lập với timeout của Claude Code: 3 giây cho `guard-bash`, 5 giây cho `guard-workspace`, `notify-limit` và `track-session`, thời hạn của lệnh gate cho `gate-typecheck`; `guard-bash` hết hạn thì chặn với lý do không kiểm được, như lệnh quá dài;
- điều hook cho qua nhưng đáng ghi lại (phần lệnh không phân tích được, gate hết hạn hay không chạy được) in ra stderr thành dòng `info:` khi `SQUADRN_LOG_LEVEL` là `info` hoặc `debug`; hook không ghi file nào (ADR-0022).

Giá trị đến từ người dùng, hồ sơ kéo về từ remote hay hệ thống file (tên account, đường dẫn, tham chiếu bí mật, đối số dòng lệnh) không bao giờ được in thô ra terminal: `msg` thay ký tự điều khiển C0 và C1, DEL, UTF-8 hỏng và ký tự đổi chiều văn bản (U+202A đến U+202E, U+2066 đến U+2069) bằng dạng thoát nhìn thấy được (`\n`, `\x1b`, `\u202e`), để một giá trị không thể xóa màn hình, đổi tiêu đề cửa sổ hay giả thêm một dòng `error:` (ADR-0011).

Kiểm bằng fuzz của thư viện chuẩn (`go test -fuzz`): `FuzzGuardBash`, `FuzzHookInput`, `FuzzProfileLoad`, `FuzzCanonicalPath`, `FuzzEscape`, `FuzzPlanRemoval`, `FuzzTOMLDoc`. Corpus nằm trong `testdata/fuzz/<Target>/` của package chứa target, nơi `go test` tự đọc lại; CI chạy mỗi target 60 giây hằng đêm, và mọi đầu vào gây lỗi được thêm vào corpus.

### Ngân sách hiệu năng

| Đường | Ngân sách | Ràng buộc thiết kế |
| --- | --- | --- |
| Shim, trước khi `exec` | Trung vị dưới 10 ms, p99 dưới 25 ms | Không tiến trình con, không mạng; chỉ đọc bản chụp `squadrn.toml` đã duyệt và `config.toml`, không đọc manifest, không chạy git |
| `guard-bash` | Trung vị dưới 10 ms | Không tiến trình con; phân tích lệnh một lần |
| Lệnh chỉ đọc | Dưới 150 ms | Không mạng |
| `doctor` | Dưới 3 giây khi không có mạng | Các kiểm tra độc lập chạy song song, mỗi tiến trình con có timeout |

`BenchmarkShimResolve` và `BenchmarkGuardBash` chạy trong CI và được so với nhánh chính bằng `benchstat`; chậm hơn 20% thì CI báo đỏ.

### Độ phủ test

Tối thiểu 85% dòng lệnh cho `xdg`, `profile`, `shim`, `hook`, `state`, `secret`; tối thiểu 75% toàn dự án. Mọi test chạy với `-race`.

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
| `sqd account remove <tên>`, `sqd workspace remove <tên>` `[--dry-run] [--commit] [--yes]` | Hiện các dòng sẽ xóa khỏi `squadrn.toml`, hỏi, rồi xóa; mọi dòng khác giữ nguyên; thư mục và đăng nhập ở lại tới `account purge` (ADR-0065) | Có, chỉ `squadrn.toml` |
| `sqd workspace list \| show <tên>` | Xem workspace | Không |
| `sqd account add <agent> <tên> [--auth <kiểu>] [--plan <gói>] [--secret <tham-chiếu>] [--dry-run]` | Nối account vào hồ sơ, tạo thư mục account | Có |
| `sqd account login \| logout <tên>` | Chạy luồng đăng nhập hoặc đăng xuất chính thức trong đúng thư mục | Agent tự ghi hoặc xóa credentials |
| `sqd account list [--status] \| show <tên>` | Xem account: agent, gói, kiểu đăng nhập, tham chiếu bí mật (không bao giờ giá trị), `identity`, thư mục account và workspace dùng nó. `show` và `list --status` còn hỏi agent cách đăng nhập thật, gói và ngày hết hạn, cảnh báo khi khác hồ sơ; chỉ `show` in email và tổ chức (ADR-0064) | Không |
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
| `sync` | `changes`: mảng `{action, path, account}` với `action` là `create`, `modify` hoặc `delete`, `account` là `null` với thay đổi của máy; `applied`: số thay đổi đã áp (0 với `--dry-run` hay khi không có gì); `kept`: mảng `{path, key}` những gì người dùng đã sửa nên được giữ, `key` là `null` với cả file (ADR-0021) |
| `init`, `self uninstall` | Cùng khóa với `sync` (`changes`, `applied`, `kept`, `dry_run`); `init` thêm `next`: mảng lệnh nên chạy tiếp. Kế hoạch của `init` liệt kê thư mục, hồ sơ (clone hay mẫu), shim và file khởi động shell mà nó đề nghị sửa; dòng người dùng từ chối thì không được thêm (ADR-0042) |
| `account add`, `workspace add` | `account` hoặc `workspace` (tên), `profile` (đường dẫn `squadrn.toml`), `table` (bảng TOML nối vào), `appended`, `committed`, `dry_run`, `next` (ADR-0042) |
| `account purge` | `account`, `folders`: mảng thư mục tìm thấy, `deleted`, `dry_run` (ADR-0042) |
| `account remove`, `workspace remove` | `account` hay `workspace`, `profile`, `table` (các dòng xóa), `removed`, `committed`, `dry_run`, `next` (ADR-0065) |
| `ide vscode install`, `ide vscode uninstall` | `files`: mảng file settings sửa (hay sẽ sửa với `--dry-run`), `applied`, `dry_run` (ADR-0042) |
| `profile pull` | `commit` (commit đích, `null` khi không có), `commits`: mảng commit đem ra duyệt, `approved`, `dry_run`; `--dry-run` vẫn fetch, chỉ dời ref của remote, không duyệt và không dời nhánh (ADR-0042) |
| `env` | `workspace` (`null` ngoài mọi workspace), `env`: ánh xạ tên biến sang giá trị, hoặc `null` nghĩa là bỏ đặt |
| `workspace list` | `workspaces`: mảng `{name, dir, claude, codex, pools, in_use}`; agent không có là `null`; `claude`, `codex` là account mặc định, `pools` ánh xạ agent sang mảng pool, `in_use` ánh xạ agent sang account đang dùng trên máy này (ADR-0039) |
| `workspace show` | `workspace`: `{name, dir, claude, codex, pools, in_use, policy, client, agent, settings_file}`; `agent` gồm `toolchains`, `tier`, `model`, `effort`, `advisor`, `allow`, `domains` (ADR-0015) |
| `account list` | `accounts`: mảng `{name, agent, plan, auth, config_dir}`; `plan` là `null` khi không đặt; với `--status` thêm `status`: `{state, method, plan, expires_at}`, `state` là `signed_in`, `signed_out` hay `unknown` (ADR-0064) |
| `account show` | `account`: `{name, agent, plan, auth, secret, identity, config_dir, workspaces, status}`; `status` như của `account list` cộng `email` và `organization` (ADR-0064); `secret` là tham chiếu, không bao giờ là giá trị; khóa không đặt là `null` |
| `profile status` | `dir`, `remote`, `branch`, `trusted_commit`, `head` (`null` khi không có), `clean`, `untrusted_commits` (số commit sau `trusted_commit`, `null` khi chưa ghim) |
| `profile path` | `path` |
| `ide vscode status` | `editors`: mảng `{editor, file, value, squadrn, readable}`; `value` là giá trị setting hoặc `null`; `readable` là `false` khi file không đọc được, để phân biệt với setting chưa đặt (ADR-0031) |
| `secret check` | `secrets`: mảng `{ref, account, ok}` |
| `usage` | `usage_warn`; `accounts`: mảng `{name, agent, observed_at, fresh, five_hour, seven_day, limited, limited_until}` theo tên account; `limited` là `true` khi account đang bị `notify-limit` đánh dấu, `limited_until` là thời điểm RFC 3339 UTC hết đánh dấu hoặc `null` khi không bị đánh dấu hay không rõ (ADR-0046); `observed_at` là thời điểm RFC 3339 UTC hoặc `null` khi chưa có số đo (luôn `null` với Codex); `fresh` là `false` khi số đo cũ hơn 5 giờ; mỗi cửa sổ là `null` hoặc `{used_percent, resets_at, reset}`, `used_percent` là 0 khi `reset` là `true` vì `resets_at` đã qua (ADR-0039) |
| `help` | `command`: `{path, short, usage, group, aliases, examples, flags, commands}`; `path` như trường `command` của envelope (`""` cho gốc); `flags` là cờ riêng của lệnh `{name, shorthand, type, default, usage}`, cờ chung nằm ở gốc; `commands` lồng mọi lệnh `--help` liệt kê, không có lệnh ẩn (ADR-0049) |
| `ps` | `sessions`: mảng `{session_id, agent, workspace, account, cwd, transcript_path, state, stale, started, since, updated}` mới nhất trước; `workspace` và `transcript_path` là `null` khi không có; `state` là `working`, `waiting`, `idle`, `limited`, `failed` hoặc `ended`; `stale` là `true` khi phiên chưa kết thúc mà 6 giờ không có dấu hiệu; thời điểm theo RFC 3339 UTC (ADR-0047) |
| `use` | Liệt kê: `workspace`, `accounts`: mảng `{agent, account, in_use, default, five_hour, seven_day, limited, limited_until}`, cửa sổ, `limited` và `limited_until` như của `usage`. Đổi: `workspace`, `agent`, `account`, `previous`, `limited`, `limited_until` (ADR-0063). `--reset`: `workspace`, `accounts` ánh xạ agent sang account mặc định (ADR-0039) |
| `which` | agent, workspace, account, pool, picked\_by, real\_binary, env, args, settings\_file, reason; reason là workspace, outside\_workspace, disabled hoặc not\_allowed; real\_binary là `null` và binary\_found là `false` khi thiếu binary (ADR-0031); workspace, account, settings\_file là `null` khi không có; args là đối số shim chèn (ADR-0015); picked\_by là `default`, `use`, `least_used`, `no_reading` hoặc `all_limited`, `null` khi không có account (ADR-0046); bảng chữ có hàng `picked` khi pool có hơn một account |

### Danh mục mã lỗi

Mã có dạng `<miền>.<lý-do>`; lý do nhiều từ nối bằng gạch dưới. Mỗi mã có một mục trong hướng dẫn khắc phục sự cố.

| Mã | Thoát | Khi nào |
| --- | --- | --- |
| `usage.invalid` | 2 | Sai cờ hoặc đối số |
| `usage.confirmation_required` | 2 | Cần xác nhận nhưng không có terminal và thiếu `--yes` |
| `dependency.missing` | 4 | Thiếu `git` hoặc binary agent thật |
| `dependency.sandbox_missing` | 4 | Linux thiếu `bwrap` hay `socat` của sandbox Claude Code; gợi ý lệnh cài theo trình quản lý gói có trên máy (`apt-get`, `dnf`, `zypper`, `pacman`, `apk`), không có thì `xdg-open` trang tài liệu |
| `profile.not_found` | 1 | Không có hồ sơ |
| `profile.invalid` | 1 | Hồ sơ vi phạm quy tắc kiểm, kể cả chứa file không phải dữ liệu |
| `profile.dirty` | 1 | Hồ sơ có thay đổi chưa commit |
| `profile.history_rewritten` | 1 | Lịch sử hồ sơ phía remote bị viết lại |
| `profile.unsigned` | 1 | `require_signed = true` mà commit hồ sơ mới không có chữ ký hợp lệ (ADR-0024) |
| `workspace.not_found` | 1 | Thư mục hiện tại không thuộc workspace nào (với `run`, `env`) |
| `workspace.agent_not_allowed` | 5 | Agent không có khóa trong workspace |
| `workspace.not_synced` | 1 | Máy chưa có file tầng workspace hoặc thư mục account mà shim cần; `sqd sync` tạo chúng (ADR-0015) |
| `config.invalid` | 1 | `config.toml` không đọc được hoặc sai kiểu (ADR-0015) |
| `account.exists` | 1 | Tên account đã có |
| `workspace.exists` | 1 | Tên workspace đã có (ADR-0031) |
| `account.not_synced` | 1 | Account có trong thư mục hồ sơ nhưng chưa có trong bản chụp đã duyệt, với `account show`, `login`, `logout` (ADR-0064) |
| `account.in_use` | 1 | `account remove` khi còn workspace nêu account đó (ADR-0065) |
| `account.removal_pending` | 1 | `account purge` với account đã xóa khỏi thư mục hồ sơ nhưng chưa `sync` (ADR-0065) |
| `profile.not_removable` | 1 | `account remove`, `workspace remove` khi bảng viết ở dạng squadrn không sửa, như bảng inline; file giữ nguyên (ADR-0065) |
| `account.in_profile` | 1 | `account purge` với account vẫn còn trong hồ sơ |
| `auth.mismatch` | 3 | Phương thức đăng nhập khác `auth` trong hồ sơ |
| `secret.unresolved` | 3 hoặc 1 | Tham chiếu không giải được; 3 khi `secret check`, 1 khi lệnh cần bí mật đó |
| `agent.version_untested` | 1 | Phiên bản agent từ `ceiling` trở lên khi `sync` (với `doctor` chỉ là cảnh báo; ADR-0032) |
| `agent.version_unsupported` | 1 | Phiên bản agent cũ hơn `min_version` khi `sync` (với `doctor` chỉ là cảnh báo; ADR-0032) |
| `agent.version_unreadable` | 1 | Không đọc được phiên bản agent khi `sync` (với `doctor` chỉ là cảnh báo; ADR-0032) |
| `agent.exec_failed` | 1 | Hệ điều hành không chạy được binary agent khi squadrn chỉ đọc phiên bản hay trạng thái đăng nhập (ADR-0038) |
| `workspace.dir_missing` | 3 | Thư mục của workspace không có trên máy này; cảnh báo của `doctor` (ADR-0038) |
| `workspace.gate_missing` | 3 | Chương trình đầu của `gate.command` không có trên PATH; cảnh báo của `doctor` (ADR-0038) |
| `workspace.advisor_deprecated` | 3 | Workspace đặt `agent.advisor`, thứ Claude Code tắt từ 2027-01-05; cảnh báo của `doctor` và `sync` (ADR-0060) |
| `workspace.selection_stale` | 3 | Account `sqd use` chọn không còn trong pool của workspace; account mặc định chạy; cảnh báo của `doctor` (ADR-0039) |
| `workspace.no_spare_account` | 1 | `sqd use --next` khi mọi account Claude khác của pool đang hết hạn mức hay pool không có account nào khác; không có gì thay đổi (ADR-0063) |
| `session.no_transcript` | 1 | `sqd use --continue` không thấy transcript nào của thư mục hiện tại trong account dùng trước đó, hoặc tên thư mục dự án quá 200 ký tự; account đã đổi (ADR-0039) |
| `session.resume_unsupported` | 1 | `sqd use --continue` với account Codex; không có gì thay đổi (ADR-0039) |
| `state.locked` | 1 | Một lệnh ghi khác đang chạy |
| `state.invalid` | 1 | `manifest.json` hoặc `journal.json` hỏng hoặc thuộc schema mới hơn |
| `state.no_home` | 1 | `HOME` rỗng hoặc không phải đường dẫn tuyệt đối (ADR-0011) |
| `state.io_failed` | 1 | Đọc, ghi, xóa, tạo thư mục hay lấy khóa thất bại do hệ thống (không có quyền, hết chỗ, stdout đã đóng) (ADR-0012) |
| `state.file_changed` | 1 | File bị lưu sau khi lập kế hoạch, trong lúc `Apply` đang chạy (ADR-0012) |
| `state.journal_pending` | 1 | Journal của một lần chạy bị ngắt vẫn còn khi `Apply` bắt đầu; chạy `sqd sync` để hoàn tất nó trước |
| `state.symlink` | 1 | File cần sửa là một liên kết tượng trưng, loại squadrn chưa hỗ trợ (ADR-0014) |
| `state.core_missing` | 1 | Shim không giải nén được plugin cho phiên bản đang chạy |
| `state.anchor_stale` | 1 | `dirs.json` thiếu hay không ghi đúng home và thư mục hiện tại; cảnh báo của `doctor` (ADR-0043) |
| `internal.unexpected` | 1 | Lỗi không lường trước; thông báo kèm cách gửi báo lỗi với `sqd doctor --json` |
| `auth.identity_mismatch` | 3 | Email đăng nhập khác identity trong hồ sơ |
| `launch.wrong_workspace` | 1 | Launcher từ chối một tiến trình Claude Code khởi động trong thư mục của workspace khác, hoặc hook `guard-workspace` chặn prompt của một phiên như vậy (INV-10, ADR-0016) |
| `state.pending` | 3 | Journal còn thay đổi của một lần chạy bị ngắt (ADR-0023) |
| `shim.not_first` | 3 | `claude` hay `codex` trên PATH không phải shim (ADR-0023); không báo trong phiên do shim khởi động, vì shim đã bỏ thư mục của nó khỏi PATH (ADR-0055) |
| `shim.missing` | 3 | Không có `claude` hay `codex` nào trên PATH, kể cả shim (ADR-0031) |
| `env.credential_override` | 3 | Shell có biến chọn nguồn xác thực mà shim bỏ đặt cho mọi account của agent (ADR-0023) |
| `auth.shared_profile` | 3 | Thư mục cấu hình Anthropic dùng chung có profile đang active (ADR-0023) |
| `instructions.not_excluded` | 3 | `~/.claude/CLAUDE.md` hay `~/.claude/rules` không nằm trong `claudeMdExcludes` của một account (ADR-0023) |
| `install.name_conflict` | 3 | `sqd` trên PATH là chương trình khác (ADR-0023) |
| `auth.signed_out` | 3 | Account chưa đăng nhập (ADR-0023) |
| `auth.wrong_config_dir` | 3 | `configDirectory` của `claude auth status` khác thư mục account (ADR-0023) |
| `auth.expiring` | 3 | Đăng nhập hết hạn trong vòng 7 ngày (ADR-0023) |
| `auth.plan_mismatch` | 3 | Gói của lần đăng nhập (`subscriptionType`) khác `plan` trong hồ sơ; cảnh báo của `doctor` (ADR-0045) |
| `plugin.not_loaded` | 3 | `claude plugin list --json` không có `squadrn-core@inline` đang bật (ADR-0023) |
| `hook.binary_invalid` | 3 | `hooks.json` của plugin lõi chạy một binary khác squadrn đang chạy (ADR-0023) |
| `launch.wrapper_invalid` | 3 | `processWrapper` của account thiếu, trỏ chương trình khác, hoặc launcher chạy thử lỗi (ADR-0023) |
| `agent.version_too_old` | 3 | Phiên bản agent cũ hơn mức một khóa workspace đang bật cần (ADR-0023) |
| `auth.wif_incomplete` | 3 | Account `wif` thiếu một biến WIF hay file token (ADR-0023) |
| `agent.timeout` | 3 | Một lệnh doctor chạy không trả lời trong thời hạn (ADR-0023) |
| `profile.not_approved` | 3 | HEAD của thư mục hồ sơ không phải `trusted_commit` hay commit trước nó; `doctor` cảnh báo, `sync` và `--commit` dừng (ADR-0029, ADR-0037) |
| `profile.no_snapshot` | 1 | Chưa có bản chụp hồ sơ đã duyệt cho thư mục hồ sơ này; shim, launcher, hook và các lệnh đọc hồ sơ đang dùng dừng (ADR-0037) |
| `profile.uncommitted` | 1 | `squadrn.toml`, `AGENTS.md` hay `policies/` có thay đổi chưa commit; `--commit` dừng; `sync` dừng và `doctor` cảnh báo chỉ khi hồ sơ có remote (ADR-0037, ADR-0054) |
| `profile.not_synced` | 3 | Bản chụp đang dùng không phải commit đã duyệt, hay khác `squadrn.toml` của hồ sơ không có `trusted_commit`; `doctor` cảnh báo (ADR-0037) |
| `profile.not_a_repo` | 1 | `--commit` với thư mục hồ sơ không phải repo Git (ADR-0037) |
| `profile.no_remote` | 1 | `profile pull` với hồ sơ không có remote và không còn commit nào của máy này chờ duyệt (khi còn, `pull` duyệt chúng mà không cần remote), hay `init --profile <url>` khi đã có hồ sơ không có remote (ADR-0030) |
| `profile.other_remote` | 1 | `init --profile <url>` khi đã có hồ sơ đến từ URL khác (ADR-0030) |
| `profile.no_upstream` | 1 | `profile pull` với nhánh không theo dõi nhánh nào của remote (ADR-0030) |
| `profile.diverged` | 1 | `profile pull` khi cả thư mục hồ sơ lẫn remote có commit mới sau `trusted_commit` (ADR-0030) |
| `profile.no_toml` | 1 | `init --profile <url>` clone được một repo có commit nhưng không có `squadrn.toml`; bản clone bị xóa (ADR-0030) |

### Chuỗi thông điệp

Chuỗi gốc cho từng mã lỗi, nằm trong `internal/msg`. `{tên}` là chỗ chèn giá trị từ `Args`. Ba cột tương ứng ba dòng của một lỗi: dòng đầu sau `error:`, dòng lý do, và dòng `Run:` (hoặc câu giải thích khi không có lệnh sửa, in nghiêng ở đây).

| Mã | Dòng đầu | Lý do | Lệnh sửa |
| --- | --- | --- | --- |
| `usage.invalid` | `{detail}` | Check the flags for this command. | `sqd {command} --help` |
| `usage.confirmation_required` | `confirmation needed but {reason}` | Changes to your files need an explicit yes. | `sqd {command_line}` |
| `dependency.missing` | `{name} is not installed` | squadrn needs {name} to {purpose}. | `open {install_url}` |
| `dependency.sandbox_missing` | `{names} not installed, which Claude Code's sandbox needs` | Without the sandbox, the commands Claude runs reach the whole machine. | `{install}` |
| `profile.not_found` | `no profile found at {path}` | squadrn needs a profile that maps workspaces to accounts; sqd init clones your team's or starts from a template. | `sqd init` |
| `profile.invalid` | `profile has {count} problems` | Fix each problem listed above, then run the command again. | *The fix is an edit to squadrn.toml.* |
| `profile.dirty` | `profile has uncommitted changes` | Pulling now could mix your edits with incoming ones. | `git -C {dir} status` |
| `profile.history_rewritten` | `profile history was rewritten upstream` | This can mean the repository was tampered with; nothing was changed. | *Check with the profile's owner before trusting it again.* |
| `profile.unsigned` | `profile commit {commit} has no valid signature` | Your config.toml sets require\_signed, so every new profile commit needs one; nothing changed. | `git -C {dir} verify-commit {commit}` |
| `workspace.not_found` | `no workspace contains {dir}` | Each workspace owns one folder tree; this folder is outside all of them. | `sqd workspace list` |
| `workspace.agent_not_allowed` | `{agent} is not configured for workspace "{workspace}"` | Each workspace lists the agents it may use. To run it anyway with your default account, set SQUADRN\_DISABLE=1. | `sqd workspace show {workspace}` |
| `account.exists` | `account "{name}" already exists` | Account names must be unique in the profile. | `sqd account list` |
| `workspace.exists` | `workspace "{name}" already exists` | Workspace names must be unique in the profile. | `sqd workspace list` |
| `account.not_synced` | `account "{name}" is in the profile, but not in use on this machine yet` | Commands use the copy of the profile the last sync approved, and this account came after it. | `sqd sync` |
| `account.in_use` | `account "{name}" is still used by workspace {workspaces}` | A workspace cannot name an account the profile does not have. | *Take it out of the workspace in squadrn.toml, or run sqd workspace remove, then try again.* |
| `account.removal_pending` | `account "{name}" is out of the profile, but still in use on this machine` | Sessions use the copy of the profile the last sync approved, and this account left after it. | `sqd sync` |
| `profile.not_removable` | `squadrn cannot take {table} out of {path}` | It is not written as a [{table}] table of its own, and squadrn edits only that form. | *Delete it from the file yourself, then run sqd sync.* |
| `account.in_profile` | `account "{name}" is still in the profile` | Remove it from the profile and run sqd sync before purging its directory. | `sqd account remove {name}` |
| `auth.mismatch` | `{account} is signed in with {actual}, profile says {expected}` | The two methods bill and handle data differently. | `sqd account login {account}` |
| `secret.unresolved` | `secret {ref} could not be resolved` | The {backend} backend returned an error; no value was printed. | *Unlock the backend or fix the reference in squadrn.toml; sqd secret check tests it.* |
| `agent.version_untested` | `{agent} {version} is {ceiling} or newer, past the tested range {min} to {max}` | Behavior squadrn relies on may have changed in this version; update squadrn, or read its release notes before forcing. | `sqd sync --force` |
| `agent.version_unsupported` | `{agent} {version} is older than {min}, the oldest version squadrn supports` | Features squadrn relies on may be missing from this version. | `{agent} update` |
| `agent.version_unreadable` | `could not read the {agent} version` | squadrn cannot check it against the tested range; sqd sync --force skips the check. | `{agent} --version` |
| `state.locked` | `another squadrn command is changing this machine` | Only one command that writes files can run at a time. | *Wait for it to finish, then run the command again.* |
| `state.invalid` | `{file} is not valid squadrn state` | squadrn could not read it, so nothing was changed. | *Move the file aside to start a new one; squadrn then forgets the changes it recorded there.* |
| `state.no_home` | `the HOME variable is not an absolute path` | squadrn keeps its files under your home directory and will not guess another place. | *Set HOME to your home directory, then run the command again.* |
| `state.io_failed` | `could not {action} {path}: {reason}` | squadrn stopped there and recorded any changes it had already made. | *Fix the cause above, then run the command again.* |
| `state.file_changed` | `{path} changed while squadrn was applying the plan` | It was saved after the plan was made, so squadrn left it as it is. | *Run the command again to plan from the current content.* |
| `state.journal_pending` | `{path} is left from an interrupted run` | squadrn finishes an interrupted run before it plans a new one, and this one is not finished yet. | `sqd sync` |
| `state.symlink` | `{path} is a symbolic link` | squadrn does not change linked files yet, so it changed nothing. | *Replace the link with a regular file to let squadrn manage it.* |
| `state.core_missing` | `plugin files for squadrn {version} are missing or out of date` | The shim unpacks them when a session starts; sqd sync writes them now and shows any error. | `sqd sync` |
| `state.anchor_stale` | `{path} is missing or out of date` | Sessions started with another HOME, such as review runs, find the profile through this record. | `sqd sync` |
| `internal.unexpected` | `unexpected error: {summary}` | This is a bug in squadrn; attach the output of this command to a GitHub issue. | `sqd doctor --json` |
| `auth.identity_mismatch` | `{account} is signed in as {actual}, profile expects {expected}` | The account may have been signed in with the wrong browser session. | `sqd account login {account}` |
| `launch.wrong_workspace` | `{dir} belongs to workspace "{target}", this session runs for "{current}"` | A session keeps the account and settings of the workspace it started in. | `cd {dir} && claude` |
| `workspace.not_synced` | `workspace "{workspace}" is not set up on this machine` | {path} is missing; sqd sync writes it from the profile. | `sqd sync` |
| `config.invalid` | `{path} is not a valid config file: {reason}` | squadrn reads the settings of this machine from it. | *Fix the file, then run the command again.* |
| `state.pending` | `an interrupted run left {count} changes unfinished` | The next command that writes files finishes them first. | `sqd sync` |
| `shim.not_first` | `{agent} on PATH is {path}, not the squadrn shim` | Sessions started from this shell would use the agent's default account. | *Open a new shell after sqd init, or put {dir} first on PATH in your shell's startup file.* |
| `shim.missing` | `no {agent} on PATH, so sessions cannot start through the squadrn shim` | The shim folder is not on PATH in this shell, or sqd sync has not made the shims yet. | *Open a new shell after sqd init and run sqd sync, or put {dir} first on PATH.* |
| `env.credential_override` | `{name} is set in this shell` | The shim unsets it, but an agent started without the shim would sign in with it instead. | `unset {name}` |
| `auth.shared_profile` | `an Anthropic profile is active in {dir}` | Every account outside squadrn shares it, and it ranks above a claude.ai sign-in. | *Deactivate the profile with the tool that created it.* |
| `instructions.not_excluded` | `{path} is not in claudeMdExcludes of account {account}` | Claude Code may load it in every workspace under your home folder. | `sqd sync` |
| `install.name_conflict` | `sqd on PATH is {path}, another program` | Typing sqd runs that program instead of squadrn. | *Use the full name squadrn, which always works.* |
| `auth.signed_out` | `{account} is not signed in` | Sessions in this workspace would ask to sign in. | `sqd account login {account}` |
| `auth.wrong_config_dir` | `claude reads {actual} instead of the directory of {account}` | Something overrides CLAUDE\_CONFIG\_DIR, so sessions would use another sign-in. | `sqd which claude` |
| `auth.expiring` | `the sign-in of {account} ends on {date}` | Sessions will ask to sign in again after that day. | `sqd account login {account}` |
| `auth.plan_mismatch` | `{account} is on the {actual} plan, profile says {expected}` | The plan picks the tier table, so subagents and gates may run models of another plan. | `sqd profile path` |
| `plugin.not_loaded` | `squadrn-core is not loaded for {account}` | Its hooks would not guard commands or workspaces; managed settings may block plugin folders. | `sqd sync` |
| `hook.binary_invalid` | `the hooks of squadrn-core run {path}, which is not this squadrn` | Each hook would fail or run another version of squadrn. | `sqd sync` |
| `launch.wrapper_invalid` | `the launcher of {account} cannot be used: {reason}` | Background sessions would start without the check that keeps their workspace. | `sqd sync` |
| `agent.version_too_old` | `{agent} {version} is older than {min}, which {feature} needs` | Workspace {workspace} turns that feature on. | `{agent} update` |
| `auth.wif_incomplete` | `{account} lacks {name} for Workload Identity Federation` | The agent cannot sign in without it. | *Set it in the environment of the CI job.* |
| `agent.timeout` | `{command} gave no answer within {seconds} seconds` | The doctor stops waiting so that it never hangs, and skips this check. | *Run the command yourself to see what it waits for.* |
| `profile.not_approved` | `checked-out commit {head} is not the one you approved ({trusted})` | Agents keep the profile you approved last, and sync stops until you review these commits; profile pull shows them and asks to approve them. | `sqd profile pull` |
| `profile.no_snapshot` | `no approved profile on this machine yet` | Agents and hooks run only on a profile you approved, and sync records it. | `sqd sync` |
| `profile.uncommitted` | `profile has changes that are not committed` | Only committed changes you approve reach agents; after this commit, sqd profile pull approves it. | `git -C {dir} commit -a -m 'Update the profile'` |
| `profile.not_synced` | `the profile in use is not the one you approved` | Agents and hooks read the copy the last sync approved; profile changes since then wait for sync. | `sqd sync` |
| `profile.not_a_repo` | `profile at {dir} is not a Git repository` | The --commit flag records the change as a commit of the profile and approves it; make it a repository, then run the command again. | `git -C {dir} init` |
| `profile.no_remote` | `profile at {dir} has no Git remote` | squadrn shares and pulls the profile through its remote, and never replaces a profile that exists. | `git -C {dir} remote add origin {url} && git -C {dir} push -u origin HEAD` |
| `profile.other_remote` | `profile at {dir} already comes from {remote}` | An existing profile is never replaced, so {url} was not cloned. | `mv {dir} {dir}.old && sqd init --profile {url}` |
| `profile.no_upstream` | `profile branch {branch} tracks no branch of {remote}` | New profile commits come from the branch it tracks, and it tracks none yet. | `git -C {dir} push -u {remote} HEAD` |
| `profile.diverged` | `profile has local commits and new commits on {remote}` | Both follow the commit you trusted, so this is not a rewrite, but they cannot be fast-forwarded; nothing was changed. Rebase, then run sqd profile pull to review the result. | `git -C {dir} pull --rebase` |
| `profile.no_toml` | `{url} holds no squadrn.toml` | A profile repository has squadrn.toml at its root; the clone was removed. | *Check the URL, or add squadrn.toml to that repository.* |
| `agent.exec_failed` | `could not run {agent}: {reason}` | squadrn ran it only to read its version or sign-in, so nothing was changed. | `{agent} --version` |
| `workspace.dir_missing` | `folder {dir} of workspace "{workspace}" does not exist on this machine` | Agents use the workspace only inside that folder; clone or create it here. | `mkdir -p {dir_arg}` |
| `workspace.gate_missing` | `gate command {command} of workspace "{workspace}" is not on PATH` | Claude skips the gate that checks its work before it stops while the program is missing. | *Install {command}, or change gate.command of the workspace in squadrn.toml.* |
| `workspace.advisor_deprecated` | `workspace "{workspace}" sets an advisor, which Claude Code turns off from January 5, 2027` | Sessions then run without it; the Claude Code docs recommend one strong model for the session instead. | *Remove advisor from [workspace.{workspace}.agent] in squadrn.toml, then run sqd sync.* |
| `workspace.selection_stale` | `account {account} picked for {agent} in workspace "{workspace}" is no longer in its pool` | Sessions there use the default account {default} until you pick another one. | `cd {dir_arg} && sqd use --reset --agent {agent}` |
| `workspace.no_spare_account` | `no other Claude account of workspace "{workspace}" can take over` | Each other account of its pool is at its limit, or the pool has no other one; sqd use shows until when. | `sqd use` |
| `session.no_transcript` | `no earlier claude session of {dir} found for account {account}` | The account is switched; claude --resume lists the sessions you can resume on it. | `claude --resume` |
| `session.resume_unsupported` | `--continue is not supported for {agent} yet` | Codex resumes a session by its id or name from its own folder, not from the folder of another account. | *Switch without --continue and start a new session; the old one stays with its account.* |

Dòng `Run:` luôn là một lệnh trần, chạy được nguyên văn; mọi lời giải thích về lệnh đó nằm ở dòng lý do. Với `usage.invalid` có tên gần đúng, dòng `Run:` là chính dòng lệnh người dùng gõ với tên được gợi ý thay vào chỗ tên gõ sai (`sqd account show personal-claude`); tên account hay workspace không có tên gần đúng thì là `sqd account list` hay `sqd workspace list` (ADR-0038).

Một test duyệt mọi mã trong danh mục và kiểm: mã nào cũng có đủ ba phần, mọi `{tên}` trong chuỗi đều có trong `Args` khi lỗi được tạo ở mã nguồn, và chuỗi tuân luật văn phong ở mục Đặc tả UX dòng lệnh.

### Chuỗi thông điệp thường

Câu hỏi, dòng thành công và dòng hướng dẫn cũng nằm trong `internal/msg`, theo cùng luật văn phong. Số nhiều theo tiếng Anh: dạng số ít khi giá trị là 1. Trong dòng tóm tắt kế hoạch, phần có giá trị 0 được bỏ.

| Khóa | Chuỗi | Dùng ở |
| --- | --- | --- |
| `plan.header` | `Plan for account {account}` | Tiêu đề nhóm thay đổi của một account |
| `plan.workspace` | `Plan for workspace {workspace}` | Tiêu đề nhóm thay đổi file tầng workspace (ADR-0031) |
| `plan.machine` | `Plan for this machine` | Tiêu đề nhóm thay đổi không thuộc account nào, như shim |
| `plan.summary` | `{create} to create, {modify} to modify, {delete} to delete` | Dòng tóm tắt sau kế hoạch |
| `plan.confirm` | `Apply these changes?` | Câu hỏi trước khi áp |
| `apply.done` | `Applied {count} changes.` | Sau khi áp xong |
| `apply.nothing` | `Nothing to change.` | Lệnh ghi không có gì để làm |
| `apply.dry_run` | `Dry run: nothing was changed.` | Cuối output của `--dry-run` |
| `apply.recovered` | `Finished {count} changes left by an interrupted run.` | Sau khi `Recover` hoàn tất journal còn sót |
| `apply.recovery_conflict` | `{path} changed during an interrupted run; left as is` | Cảnh báo cho mỗi file người dùng sửa giữa lần chạy bị ngắt và lần này |
| `apply.kept` | `{path} was changed outside squadrn; left as is` | Cảnh báo của `sync` cho file người dùng hay agent đã sửa mà sync giữ nguyên (ADR-0021) |
| `apply.kept_key` | `{key} in {path} was changed outside squadrn; left as is` | Cảnh báo của `sync` cho khóa `settings.json` người dùng đặt hay đã sửa (ADR-0021) |
| `uninstall.confirm` | `Uninstall squadrn?` | Câu hỏi của `self uninstall` sau kế hoạch (ADR-0025) |
| `uninstall.purge_hint` | `To sign an account out of its agent first, answer no and run sqd account logout <name>.` | Trước câu hỏi thứ hai của `self uninstall --purge` |
| `uninstall.purge_confirm` | `Delete {count} account folders with their sign-ins and history?` | Câu hỏi thứ hai của `self uninstall --purge` |
| `uninstall.supervisors` | `The background sessions of {count} Claude accounts stop first.` | Kế hoạch của `self uninstall`: supervisor của từng account Claude dừng trước khi launcher bị xóa |
| `uninstall.supervisor_running` | `background sessions of {account} still run; stop them with claude daemon stop --any` | Cảnh báo khi `daemon stop` lỗi mà `daemon status` cho thấy supervisor vẫn chạy |
| `uninstall.keep_accounts` | `Account folders stay in {dir}: they hold sign-ins and history; --purge deletes them.` | Kế hoạch của `self uninstall` không có `--purge` |
| `uninstall.keep_config` | `Your profile and config.toml stay in {dir}.` | Kế hoạch của `self uninstall`: thư mục cấu hình được giữ |
| `uninstall.line_gone` | `{path} no longer holds the lines squadrn added; left as is` | Cảnh báo khi người dùng đã tự gỡ dòng PATH |
| `uninstall.backups` | `Backups of the files you changed stay in {dir}.` | Sau khi gỡ, khi một file được giữ vì người dùng đã sửa còn bản sao lưu |
| `uninstall.done` | `Uninstalled squadrn.` | Dòng kết quả của `self uninstall` |
| `uninstall.keep_binary` | `The binary at {path} was not installed by install.sh; delete it the way you installed it.` | Sau khi gỡ, với binary build từ mã nguồn hay nằm ngoài thư mục cài của `install.sh` |
| `statusline.separator` | `·` | Dấu ngăn giữa các phần của dòng `statusline` (ADR-0039) |
| `statusline.window` | `{window} {percent}%` | Một cửa sổ hạn mức trên dòng `statusline`, như `7d 41%` |
| `statusline.window_reset` | `{window} {percent}% ↻{time}` | Cửa sổ 5h kèm giờ reset theo giờ máy |
| `statusline.warn` | `⚠ {window}` | Cửa sổ từ `usage_warn` trở lên |
| `usage.no_reading` | `no reading` | Cột `OBSERVED` của `sqd usage` cho account chưa có số đo hay account Codex |
| `usage.reset` | `{percent}% (reset)` | Cửa sổ đã qua `resets_at` trong `sqd usage` |
| `usage.observed.stale` | `{when}, stale` | Số đo cũ hơn 5 giờ trong `sqd usage` |
| `usage.limited_until` | `limited until {time}` | Account bị `notify-limit` đánh dấu, trong `sqd usage`, `sqd use` và statusline; `usage.limited` (`limited`) khi không rõ giờ hết (ADR-0046) |
| `hook.limit.five_hour` | `{account} hit its 5-hour limit` | Đầu thông báo của `notify-limit`; `hook.limit.seven_day` và `hook.limit.unknown` (`{account} hit a usage limit`) cho cửa sổ 7 ngày và khi không rõ; theo sau là ` until {time}` khi biết giờ reset và ` · sqd use {account} --continue` khi pool còn account khác (ADR-0046) |
| `ps.none` | `No open sessions. A session shows here once it runs on a squadrn account.` | `sqd ps` khi không có phiên nào để liệt kê (ADR-0047) |
| `ps.limited_switch` | `limited, run: sqd use {account} --continue` | Cột `STATE` của phiên `limited` trong `sqd ps` khi pool còn account khác (ADR-0047) |
| `config.problem.percent` | `must be a whole number from 1 to 100` | Lý do của `config.invalid` cho `usage_warn` sai |
| `doctor.statusline.other` | `account {accounts} runs its own statusLine, so sqd usage has no readings for it` (một account), `accounts {accounts} run their own statusLine, so sqd usage has no readings for them` (nhiều account) | Một dòng `info` của `doctor` cho mọi account có statusLine của người dùng (ADR-0039, ADR-0042) |
| `apply.replaced` | `{path} was changed outside squadrn; it is regenerated and the old file kept in a backup` | Cảnh báo của `sync` khi sinh lại file do squadrn sinh mà người dùng đã sửa (ADR-0021) |
| `cancelled` | `Cancelled; nothing was changed.` | Ctrl+C, trả lời không hay đóng đầu vào trước khi ghi |
| `hint.next` | `Next:` | Nhãn của bước tiếp theo khi không có lỗi; lệnh đi sau |
| `hint.next_steps` | `Next steps:` | Thay `Next:` khi có từ hai bước trở lên, mỗi lệnh một dòng đánh số (ADR-0038) |
| `hint.run` | `Run:` | Nhãn của lệnh sửa sau lỗi hoặc cảnh báo; lệnh đi sau |
| `doctor.summary` | `{fail} failures, {warn} warnings` | Dòng cuối của `doctor` |
| `secret.check_summary` | `{fail} of {count} secret references could not be resolved` | Dòng cuối của `secret check` khi có lỗi |
| `secret.check_clean` | `All {count} secret references resolved.` | Dòng cuối của `secret check` khi mọi tham chiếu giải được |
| `secret.check_none` | `The profile has no secret references.` | `secret check` với hồ sơ không có account `api-key` |
| `doctor.clean` | `All checks passed.` | `doctor` không có cảnh báo hay lỗi |
| `doctor.progress` | `Checking this machine` | Dòng tiến độ của `doctor` |
| `sync.progress_agents` | `Checking agent versions` | Dòng tiến độ của `sync` khi đọc phiên bản agent (ADR-0042) |
| `sync.progress_signin` | `Checking sign-ins` | Dòng tiến độ của `sync` khi hỏi agent về sign-in sau khi apply (ADR-0042) |
| `pull.progress` | `Fetching the profile from {remote}` | Dòng tiến độ của `profile pull` khi fetch (ADR-0042) |
| `io.nothing_changed` | `squadrn stopped there; nothing was changed.` | Câu "vì sao" của `state.io_failed` khi lần chạy chưa ghi gì, như với `--dry-run` (ADR-0042) |
| `guide.add_account` | `Add a Claude account now?` | Câu hỏi đầu của phần dẫn dắt trong `init` khi hồ sơ chưa có account (ADR-0044) |
| `guide.account_name` | `Name for the account (Enter for {name}):` | Tên account trong phần dẫn dắt của `init` (ADR-0044) |
| `guide.add_workspace` | `Use {dir} as a workspace, with account {account}?` | Đề nghị dùng thư mục hiện tại làm workspace (ADR-0044) |
| `guide.workspace_name_default` | `Name for the workspace (Enter for {name}):` | Tên workspace, mặc định suy từ tên thư mục (ADR-0044) |
| `guide.workspace_name` | `Name for the workspace:` | Khi tên suy từ thư mục không hợp lệ hoặc đã có (ADR-0044) |
| `guide.workspace_taken` | `The profile has a workspace {name} already.` | Tên workspace trả lời đã có trong hồ sơ, hỏi lại (ADR-0044) |
| `guide.login` | `Sign in to {account} now?` | Đề nghị đăng nhập account `sync` thấy chưa đăng nhập (ADR-0044) |
| `status.outside` | `{dir} is in no workspace, so claude and codex run unchanged.` | `sqd` không đối số, ngoài mọi workspace (ADR-0044) |
| `status.help` | `Run sqd --help to see every command.` | Dòng cuối của `sqd` không đối số (ADR-0044) |
| `doctor.account_plan` | `account {account}, signed in with {method}, {plan} plan` | Dòng ok của `doctor` khi `claude auth status` cho biết gói (ADR-0045) |
| `doctor.unused_accounts` | `folders of accounts no longer in the profile: {names}; sqd account purge <name> deletes one` | Dòng info của `doctor` cho thư mục account không còn trong hồ sơ (ADR-0045) |
| `usage.why_workspace_agent_choices` | `The profile has several Claude accounts; pick one with --claude: {accounts}.` | `workspace add` thiếu cờ account khi hồ sơ có nhiều account Claude (ADR-0045) |
| `workspace.ask_account` | `Claude account for the workspace ({accounts}):` | `workspace add` trên terminal hỏi chọn account (ADR-0045) |
| `workspace.unknown_account` | `{name} is not a Claude account of the profile.` | Trả lời không phải account Claude của hồ sơ, hỏi lại (ADR-0045) |
| `doctor.scope.machine` | `machine` | Tiêu đề phạm vi máy của `doctor` |
| `doctor.scope.workspace` | `workspace {name}` | Tiêu đề phạm vi một workspace, kèm thư mục |
| `doctor.git.found` | `found {version}` | Dòng `ok` của git |
| `doctor.shim.ok` | `{agents} resolves to {dir}` (một agent), `{agents} resolve to {dir}` (hai agent) | Dòng `ok` của shim |
| `doctor.shim.in_session` | `{agents} not checked: this session's PATH leaves out {dir}; run sqd doctor in a new shell` | Dòng `info` của shim khi `doctor` chạy trong phiên do shim khởi động (`SQUADRN_SHIM_DEPTH` có giá trị), thay cho `shim.not_first` và `shim.missing` (ADR-0055) |
| `doctor.version` | `version {version} (tested range {min} to {max})` | Dòng phiên bản của từng agent |
| `doctor.version_accepted` | `version {version} (tested up to {max}, accepted below {ceiling})` | Dòng `info` khi phiên bản mới hơn khoảng kiểm thử nhưng dưới `ceiling` (ADR-0032) |
| `doctor.codex_hooks` | `hooks not reviewed yet, so codex skips them: start codex as {account} and run /hooks` | Dòng `info` khi hook của squadrn trong account Codex chưa được duyệt (ADR-0072) |
| `sync.codex_hooks` | `Codex runs squadrn's hooks once you review them: start codex as {account} and run /hooks.` | `sync` vừa ghi hook của một account Codex mà người dùng chưa duyệt (ADR-0072) |
| `doctor.account` | `account {account}, signed in with {method}` | Dòng `ok` của account |
| `doctor.plugin.ok` | `squadrn-core {version} loaded, hooks point to {path}` | Dòng `ok` của plugin lõi |
| `doctor.org` | `workspace {workspace} runs on an account of {org}` | Dòng `info` khi tổ chức khác `client` |
| `doctor.gateway_sign_in` | `managed settings sign you in to your company's LLM gateway, so every account goes through it` | Dòng `info` của máy khi file managed settings đặt `inferenceIdpOidc` (ADR-0050) |
| `doctor.completion.off` | `tab completion is off; sqd init adds it to {file}` | Dòng `info` khi file khởi động của zsh hay bash chưa nạp completion (ADR-0041) |
| `doctor.secret.missing` | `{ref} not found` | Dòng `fail` khi bí mật không có |
| `doctor.manual` | `Check inside a session` | Tiêu đề các kiểm tra cần phiên (ADR-0023) |
| `init.path_confirm` | `Add this line to {file}?` | Trước khi thêm dòng PATH của shim |
| `init.new_shell` | `Open a new shell to start using the shims.` | Sau khi thêm dòng PATH |
| `init.ask_url` | `Git URL of the profile (empty to start from a template):` | `init` không có `--profile` hay `--template`, khi có terminal |
| `init.path_line` | `The shims need this line in {file}:` | Câu dẫn trước dòng PATH, trước khi hỏi (ADR-0030) |
| `init.completion_line` | `Tab completion needs this line in {file}:` | Câu dẫn trước dòng completion, trước khi hỏi (ADR-0041) |
| `init.completion_manual_file` | `For Tab completion, add this line to {file}:` | Không có terminal mà thiếu `--yes` (ADR-0041) |
| `init.completion_fish` | `For Tab completion, run this once:` | Với fish, trước lệnh ghi script (ADR-0041) |
| `init.template_created` | `Created a profile from the template in {dir} and committed it.` | Sau khi `init` ghi và commit hồ sơ mẫu (ADR-0030) |
| `init.template_uncommitted` | `Created a profile from the template in {dir}; git could not commit it, nor need it.` | `init` ghi hồ sơ mẫu nhưng git không commit được (thiếu danh tính, khóa ký) (ADR-0054) |
| `init.seeded` | `{url} is empty, so the template profile was committed in {dir}; push it to share it.` | `init --profile` với repo rỗng (ADR-0030) |
| `account.console_shared` | `{other} and {name} sign in to the Claude Console without an API key; they share one login` | Cảnh báo của `account add` cho account Claude Console thứ hai không dùng API key |
| `purge.logout_first` | `The folder holds the sign-in of {account}; to sign it out first, run:` | Trước câu hỏi của `account purge`, kèm lệnh đăng xuất của agent với đúng thư mục account, vì account không còn trong hồ sơ nên `sqd account logout` không dùng được (ADR-0031). Bỏ dòng này khi agent trả lời là thư mục đã đăng xuất; thiếu agent, lỗi hay hết giờ chờ thì vẫn in |
| `workspace.nested` | `{dir} is inside workspace {outer}; from now on it belongs to {name}.` | `workspace add` với thư mục nằm trong workspace khác |
| `login.done` | `{account} is signed in with {method}.` | Sau `account login` |
| `logout.done` | `{account} is signed out.` | Sau `account logout` thành công (ADR-0038) |
| `init.path_manual_file` | `Add this line to {file}:` | `init` không hỏi được (không terminal, hay fish), khi biết file khởi động của shell (ADR-0038) |
| `which.allow` | `To use it here, add {agent} = "<account>" to [workspace.{workspace}] in squadrn.toml.` | `which` trong workspace không cho agent (ADR-0038) |
| `which.disable_once` | `Or run SQUADRN_DISABLE=1 {agent} to start it once with your default account.` | Sau `which.allow` (ADR-0038) |
| `purge.confirm` | `Type "{account}" to delete {dir}:` | Xác nhận gõ tay của `account purge` |
| `profile.confirm` | `Apply {count} new profile commits from {remote}?` | Trước khi áp `profile pull` |
| `profile.current` | `Profile is up to date.` | `profile pull` không có commit mới |
| `profile.confirm_local` | `Approve {count} profile commits you have not approved yet?` | Trước khi ghim commit tại chỗ chưa duyệt trong `profile pull` (ADR-0029) |
| `profile.commits` | `{count} new commits:` | `profile pull`, trước danh sách commit |
| `profile.authors` | `Authors: {authors}` | `profile pull`, sau danh sách commit |
| `profile.diff` | `Changes:` | `profile pull`, trước diff đầy đủ |
| `version.line` | `squadrn {version} ({commit}, built {date})` | `sqd version` |
| `version.tested` | `Tested with Claude Code {claude_min} to {claude_max} and Codex {codex_min} to {codex_max}` | `sqd version`, dòng thứ hai |
| `version.accepted` | `Accepts Claude Code below {claude_ceiling} and Codex below {codex_ceiling}` | `sqd version`, dòng thứ ba (ADR-0032) |
| `version.update` | `Update with: {command}` | `sqd version`, khi cài bằng Homebrew; không có với bản build từ mã nguồn |
| `version.update_latest` | `Update from the latest channel: {command} -s latest` | `sqd version`, khi cài bằng script: binary không biết kênh của nó (ADR-0059) |
| `version.update_stable` | `Update from the stable channel: {command}` | Dòng ngay sau `version.update_latest` (ADR-0059) |
| `version.update_prerelease` | `Update with: the install script with SQUADRN_VERSION set to a version listed at {url}` | Thay `version.update` cho bản pre-release (phiên bản có `-`) cài bằng script: lệnh tải bản latest thất bại khi chưa có bản chính thức và về sau sẽ hạ cấp bản pre-release (ADR-0033) |
| `hook.bash.blocked` | `blocked by squadrn guard-bash: {reason}` | Dòng đầu stderr khi `guard-bash` chặn; lý do là cột cuối của bảng Quy tắc của guard-bash (ADR-0022) |
| `hook.bash.intended` | `If this is intended, run it yourself in a terminal.` | Dòng thứ hai khi `guard-bash` chặn |
| `hook.gate.failed` | `The gate {command} exited with status {code} in {dir}. Fix what it reports first.` | Đầu lý do chặn của `gate-typecheck`, trước phần cuối output của lệnh |
| `hook.gate.truncated` | `Only the last 8 KiB of its output is shown.` | Sau `hook.gate.failed` khi output dài hơn 8 KiB |

Mọi chuỗi trong hai bảng được kiểm bởi cùng một test văn phong, và bảng là nguồn duy nhất: mã không được chứa chuỗi hiển thị viết thẳng. Ngoài hai bảng, `internal/msg` còn giữ các chuỗi phụ cùng luật văn phong: nhãn `error:` và `warning:`, lựa chọn `[y/N]` và `[Y/n]`, chi tiết lỗi cú pháp do squadrn tự viết (`usage.unknown_command`, `usage.unexpected_argument`, `usage.unknown_flag`, `usage.flag_needs_value`, `usage.invalid_value`, `usage.bad_flag_syntax`, `usage.flag_error` cho loại lỗi cờ chưa biết, `usage.unknown_account`, `usage.unknown_workspace`, `usage.unknown_agent`, `usage.wrong_agent_account`, `usage.missing_agent`, `usage.missing_workspace`, `usage.missing_account`, `usage.no_secret`, `usage.secret_not_pipe`; không chuỗi nào của thư viện cờ tới tay người dùng), câu lý do thay cho dòng lý do mặc định của `usage.invalid` (`usage.why_command`, `usage.why_argument`, `usage.why_account`, `usage.why_workspace`, `usage.why_agent`, `usage.why_no_secret`, `usage.why_secret_not_pipe`, `usage.color_choices`, `usage.bool_choices`, `usage.format_choices`), lý do không hỏi được của `usage.confirmation_required` (`confirm.no_terminal`, `confirm.json`, `confirm.quiet`), câu cho từng vấn đề của `profile.invalid` (`profile.problem.*`, viết thường như dòng lỗi đầu, ADR-0013), lý do của `config.invalid` cho file JSON mà `sync` gộp khóa (`json.syntax`, `json.truncated`, `json.trailing`, `json.not_object`, ADR-0021), động từ và tên luồng của `state.io_failed` (`io.read`, `io.write`, `io.delete`, `io.create`, `io.lock`, `io.chmod`, `io.stdout`, `io.stdin`, `io.stderr`, `io.run`), dòng gợi ý `usage.suggestion` (`Did you mean "{suggestion}"?`, thay dòng lý do của `usage.invalid` khi có tên gần đúng và khác chính đối số, như mẫu ở mục Trợ giúp), nhãn cột và hàng của `which`, `workspace list`, `workspace show` (`field.*`), thư mục cấu hình mặc định của Claude Code trong lời từ chối của launcher (`field.default_config_dir`), câu lý do của `which` (`which.workspace`, `which.outside_workspace`, `which.disabled`, `which.not_allowed`), dòng `statusline.line` (`{workspace} ({account})`), tóm tắt của shim (`shim.purpose`, `shim.recursion`), dòng tiến độ và dòng `fail` của `secret check` (`secret.progress`, `secret.check_line`) cùng lý do theo loại lỗi (`secret.reason.*`, ADR-0019), và mọi chuỗi của `--help` (`help.<lệnh>.short`, `help.<lệnh>.examples`, tiêu đề mục, mô tả cờ) (ADR-0015).

## Luồng lệnh chi tiết

Bốn lệnh thay đổi máy nhiều nhất được đặc tả từng bước; cả bốn kiểm mọi điều kiện trước khi ghi, in thay đổi trước khi làm, và dừng ở bước lỗi đầu tiên mà không để máy ở trạng thái dở dang.

### Nguyên tắc chung

- Kiểm tiền điều kiện trước; chưa ghi gì cho tới khi mọi kiểm tra qua.
- Mọi file bị tạo hoặc sửa đi qua manifest, nên `self uninstall` hoàn tác được.
- Không có terminal (script, CI): không bao giờ hỏi; thiếu `--yes` thì dừng với mã 2 và nói cờ nào cần thêm. Ngoại lệ duy nhất là dòng PATH của `init`: việc chính đã xong, nên `init` in dòng đó để người dùng tự thêm rồi thoát 0 (ADR-0030).
- Ctrl+C: dừng ở ranh giới bước, mã 130, in các bước đã xong.

### `sqd init`

1. **Phụ thuộc:** kiểm `git`; thiếu thì dừng với mã 4. Thiếu `claude` hay `codex` chỉ là cảnh báo, vì người dùng có thể chỉ dùng một agent. Trên Linux, thiếu `bubblewrap` hoặc `socat` là cảnh báo nổi bật, vì khi đó sandbox của Claude Code âm thầm không chạy.
2. **Thư mục:** tạo `~/.config/squadrn`, `~/.local/share/squadrn` (quyền 0700), `~/.local/state/squadrn`.
3. **Nguồn hồ sơ:** `--profile <git-url>` thì clone vào `~/.config/squadrn/profile`; `--template` thì tạo hồ sơ mẫu chỉ có dòng `#:schema`, `schema = 1` và chú thích hướng dẫn (cách thêm account và workspace, cách thêm remote rồi push để chia sẻ) trong một repo Git mới, commit nó và in thư mục đã tạo; git không commit được (ví dụ đòi khóa ký mà thư mục hồ sơ không có) thì hồ sơ mẫu để nguyên chưa commit, `init` in `init.template_uncommitted` và đi tiếp, vì hồ sơ không có remote không cần commit (ADR-0054); không có cờ nào thì hỏi khi có terminal, dừng với mã 2 khi không có. Commit hồ sơ mẫu mang danh tính Git của người dùng; git chưa có danh tính (không đoán từ tên máy, `user.useConfigOnly`) thì riêng commit này mang `squadrn <squadrn@localhost>` (ADR-0030). Hồ sơ đã tồn tại thì không clone lại và không bị thay: với `--profile <url>`, hồ sơ đó phải đến từ đúng URL (bỏ qua `/` và `.git` ở cuối), không thì dừng với `profile.no_remote` (hồ sơ chưa có remote; gợi ý thêm URL làm remote rồi push) hoặc `profile.other_remote` (remote khác; gợi ý dời hồ sơ cũ sang chỗ khác rồi chạy lại). Bản clone không có `squadrn.toml`: repo rỗng (chưa có commit) thì ghi hồ sơ mẫu vào đó, commit tại chỗ và gợi ý push; repo đã có commit thì xóa bản clone và dừng với `profile.no_toml`, để lần chạy sau clone được.
4. **Kiểm hồ sơ.** Có lỗi thì in danh sách và dừng với mã 1, nhưng giữ nguyên bản clone để người dùng sửa.
5. **Ghim commit:** ghi `profile_dir` và `trusted_commit` vào `config.toml`. Nếu `config.toml` đã có `require_signed = true`, commit sắp ghim phải có chữ ký hợp lệ (`git verify-commit`), không thì dừng với `profile.unsigned` và giữ bản clone (ADR-0029); commit hồ sơ mẫu do chính `init` vừa tạo trên máy này không cần chữ ký. Dòng `Cloning {url}` bỏ phần thông tin đăng nhập của URL. Sau đó ghi bản chụp hồ sơ đã duyệt từ nội dung vừa tin (commit đã ghim khi HEAD đã duyệt và sạch; hồ sơ không có `trusted_commit` thì file trong thư mục, chỉ khi chưa có bản chụp), để các bước tiếp theo như đăng nhập chạy được trước lần `sync` đầu (ADR-0037).
6. **Shim:** tạo hai liên kết `claude` và `codex` trong thư mục shim. Xác định shell từ `$SHELL` và file cấu hình tương ứng (bảng Tính di động); nếu file chưa có dòng PATH của squadrn, in câu dẫn nêu file đích (`init.path_line`) rồi đúng dòng `export PATH="$HOME/.local/share/squadrn/shims:$PATH"`, hỏi, rồi thêm kèm chú thích `# added by squadrn` và ghi vào manifest. Không có terminal mà thiếu `--yes` thì không hỏi và không dừng: in `init.path_manual` và dòng đó để người dùng tự thêm (ADR-0030). Với zsh và bash, sau đó đề nghị theo cùng cách dòng tự hoàn thành lệnh (`init.completion_line`), trừ khi file đã có `sqd completion`; dòng chỉ chạy khi có `sqd` trên PATH và hệ thống completion của shell đã nạp (`compdef` của zsh, gói bash-completion). Với fish, in lệnh ghi script vào `~/.config/fish/completions/sqd.fish` (ADR-0041). Nhắc người dùng mở shell mới.
7. **Bước tiếp theo:** hồ sơ mẫu vừa ghi vào repo rỗng thì trước hết `git -C <thư-mục> push -u origin HEAD`; máy đã cài xong (hồ sơ có sẵn, có account và workspace, như khi chạy lại `init` để thêm dòng shell) thì chỉ `sqd doctor` (ADR-0044); hồ sơ chưa có account thì `sqd account add claude <name>`, như chú thích của hồ sơ mẫu; có account thì liệt kê `sqd account login <tên>` cho từng account, sau đó `sqd sync`.
8. **Dẫn dắt** (ADR-0044): có terminal, không `--yes` và không `--json`, và máy còn đang cài (hồ sơ vừa tạo hay clone, hoặc chưa có account hay workspace; chạy lại `init` trên máy đã cài xong chỉ in `sqd doctor`) thì sau khi nhả khóa, thay cho bước 7, `init` hỏi từng câu, Enter lấy mặc định: hồ sơ chưa có account thì `guide.add_account` và tên (`guide.account_name`, mặc định `personal`), rồi chạy `account add` không hỏi lại; hồ sơ có đúng một account Claude và thư mục hiện tại không phải home, gốc hệ thống file hay thư mục đã thuộc workspace thì `guide.add_workspace`, rồi hỏi tên với mặc định suy từ tên thư mục (`guide.workspace_name_default`; chữ thường, ký tự khác thành `-`, tối đa 32; không hợp lệ hay đã có thì hỏi `guide.workspace_name`, tên đã có thì `guide.workspace_taken` và hỏi lại), rồi chạy `workspace add`; có workspace thì chạy `sync` (vẫn in kế hoạch và hỏi như thường); mỗi account `sync` thấy chưa đăng nhập thì hỏi `guide.login` rồi chạy `account login`. Trả lời không ở câu nào thì dừng và in các lệnh còn lại. Bước chỉ người dùng làm được (push hồ sơ vừa ghi vào repo rỗng, push commit của hồ sơ có remote) được giữ lại và in ở đầu bước tiếp theo cuối cùng. Dòng `init.new_shell` chuyển xuống ngay trước bước tiếp theo cuối cùng (`claude` khi thư mục hiện tại thuộc workspace, không thì `cd <thư-mục> && claude`).

### `sqd account add <agent> <tên>`

Lệnh không viết lại `squadrn.toml`, vì viết lại sẽ mất chú thích và thứ tự người dùng tự sắp. Nó chỉ **nối thêm** một bảng mới vào cuối file sau khi hiển thị và được đồng ý, không sửa bảng có sẵn. Lệnh commit khi có `--commit`; không có cờ thì commit khi hồ sơ không có remote (hồ sơ chỉ trên máy này, nội dung do chính lệnh ghi và người dùng vừa xem), còn hồ sơ có remote thì hỏi `profile.commit_confirm`; `--yes` không trả lời câu này, vì commit vào hồ sơ nhóm chỉ làm khi có chủ đích (`--commit` hay trả lời có trên terminal) (ADR-0037, ADR-0044).

1. Kiểm tên, `agent`, `--auth` (mặc định `subscription`, ADR-0044), `--plan` (tùy chọn, có thì là một trong các gói; `--auth wif` của Claude cần `--plan api`; ADR-0044), `--secret` (bắt buộc với `api-key`, phải là tham chiếu). Cờ sai là `usage.invalid` (thoát 2), không bao giờ là vấn đề của hồ sơ (ADR-0031).
2. Từ chối nếu tên đã có (`account.exists`, thoát 1).
3. Với `api-key`: kiểm tham chiếu giải được, không in giá trị.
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
| Codex, `subscription` | Chạy `codex login` với `CODEX_HOME` của account | `codex login status` phải báo đăng nhập bằng ChatGPT |
| Codex, `api-key` | Giải tham chiếu, chuyển giá trị qua stdin vào `codex login --with-api-key` | `codex login status` phải báo đăng nhập bằng API key |
| Claude, `wif` | Không có bước đăng nhập; account chỉ dùng trong CI, nơi job cung cấp các biến Workload Identity Federation; lệnh in hướng dẫn tạo federation rule | doctor trong CI kiểm đủ biến WIF |
| Codex, `wif` | Không có bước đăng nhập; Codex chọn WIF khi có `OPENAI_FEDERATION_RULE_ID` và `OPENAI_IDENTITY_TOKEN_FILE` ([OpenAI: Workload identity federation](https://developers.openai.com/api/docs/guides/workload-identity-federation)) | doctor kiểm đủ hai biến và file token tồn tại; output của `codex login status` với WIF chưa có trong docs (mục Việc cần xác minh) |

Phương thức thực tế khác `auth` trong hồ sơ là lỗi mã 3, vì hai cách đăng nhập áp dụng chính sách dữ liệu và tính phí khác nhau ([Codex auth](https://learn.chatgpt.com/docs/auth.md)).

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
3. Gộp các khóa an toàn do công cụ quản lý vào `settings.json` của account: quy tắc chặn, khóa chế độ bỏ qua quyền, bật sandbox, `claudeMdExcludes`, `apiKeyHelper` cho account `api-key`. Mỗi khóa được ghi vào manifest; khóa người dùng tự đặt không bao giờ bị chạm. Với mỗi workspace dùng account này, sinh file tầng workspace theo mục Cấu hình agent theo workspace. Tạo liên kết ide trong thư mục account trỏ tới \~/.claude/ide, vì Claude Code ghi file khóa IDE vào $CLAUDE\_CONFIG\_DIR/ide còn plugin IDE luôn tìm ở \~/.claude/ide; thiếu liên kết này, kết nối giữa Claude Code và IDE (xem diff, /ide) hỏng với mọi account.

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
| Danh sách chặn | Trống | Tầng account: `Read(.env*)`, `Read(*.pem)`, `Read(*.key)`, `Bash(git push --force *)`, `Bash(git push -f *)`, `Bash(* internal secret-resolve *)` (ADR-0029) | Chặn `Read` cũng chặn `Edit`, `Write` trên cùng đường dẫn; quy tắc Bash chỉ khớp đúng dạng lệnh nên là lớp chống nhầm, ranh giới thật là sandbox |
| Sandbox | Tắt | Tầng account bật `sandbox.enabled`; tầng workspace đặt `sandbox.network.allowedDomains` theo preset và `agent.domains` | Cô lập hệ thống tệp và mạng ở mức hệ điều hành. Tên miền đúng với dự án để người dùng không phải tắt sandbox. Trên Linux cần `bubblewrap` và `socat` ([Sandboxing](https://code.claude.com/docs/en/sandboxing)). Từ Claude Code 2.1.341, lệnh trong sandbox không đọc được login đã lưu (`~/.ssh`, `~/.aws`, `~/.config/gcloud`…); squadrn giữ mặc định này, người dùng tự mở từng đường dẫn bằng `sandbox.filesystem.allowRead` trong `settings.json` của account ([Bash sandboxing reference](https://code.claude.com/docs/en/sandbox-reference.md), "Credentials hidden by default") |
| File chỉ dẫn cá nhân | Nạp | Tầng account: `claudeMdExcludes` với đường dẫn tuyệt đối của `~/.claude/CLAUDE.md` và `~/.claude/rules/**` | Chặn file chỉ dẫn cá nhân lọt vào workspace của khách hàng |
| Model phiên chính | Mặc định của gói | Tầng workspace: `agent.model`, hoặc model của `agent.tier`; cùng `agent.effort` và `agent.advisor` nếu đặt | Người dùng vẫn đổi được trong phiên bằng `/model` |
| MCP | Không có | Chỉ khai báo trong subagent cần nó | Không đưa mô tả công cụ vào context chính |
| Code intelligence, statusline | Không có | Code intelligence khuyến nghị trong README; `sync` đề nghị khóa `statusLine` chạy `sqd statusline` (workspace, account, hạn mức 5h và 7d), không ghi đè statusLine của người dùng (ADR-0039) | Số đo hạn mức chỉ có từ statusline |

**Hook trong plugin lõi.** Năm hook, đều là lệnh `squadrn internal hook <tên>` viết bằng Go, đọc JSON từ stdin. Tên theo mẫu `<vai-trò>-<đối-tượng>`: `guard` chặn một hành động, `gate` chặn việc kết thúc, `notify` báo cho người dùng mà không đổi gì của phiên, `track` ghi lại phiên đang làm gì. Định dạng mã và quy tắc riêng của từng framework, như bảo vệ thư mục migration, thuộc settings của từng dự án, không thuộc plugin lõi.

| Sự kiện | Hook | Việc làm |
| --- | --- | --- |
| `PreToolUse` trên `Bash` | `guard-bash` | Chặn lệnh phá hủy (xóa đệ quy `/` hoặc `~`, force push, tải về rồi đưa thẳng vào shell) bằng mã thoát 2, kèm lý do |
| `Stop` | `gate-typecheck` | Không cho kết thúc khi lệnh gate của workspace còn lỗi; kiểm `stop_hook_active` để tránh vòng lặp |
| `StopFailure` với matcher `rate_limit` | `notify-limit` | Đánh dấu account của phiên `limited` trong kho số đo tới giờ reset của cửa sổ đầy (không rõ thì tối đa 5 giờ), trả `terminalSequence` là thông báo desktop theo terminal (OSC 99 Kitty, OSC 777 Ghostty và Warp, OSC 9 iTerm2, WezTerm và Windows Terminal, BEL nơi khác) nêu account tiếp theo của pool theo quy tắc xếp hạng; không chạy `async` vì `terminalSequence` cần thế; luôn thoát 0, không đổi account hay mở lại phiên (ADR-0046) |
| `SessionStart`, `UserPromptSubmit`, `PostToolUse`, `Notification` (`permission_prompt`, `idle_prompt`, `elicitation_dialog`, `elicitation_url_dialog`), `Stop`, `StopFailure`, `SessionEnd` | `track-session` | Ghi trạng thái phiên (`working`, `waiting`, `idle`, `limited`, `failed`, `ended`) vào `~/.local/state/squadrn/sessions/<session_id>.json`, chỉ khi `session_id` là UUID và phiên chạy trên account của squadrn; không lưu prompt, tin nhắn hay đầu vào công cụ; chạy `async`, trừ `SessionEnd` chạy thường với timeout 5 giây; không in gì, luôn thoát 0; thiếu binary thì thoát 0 im lặng (ADR-0047); `SessionStart` do compact không đổi trạng thái, `PostToolUse` ngoài subagent đưa `idle` về `working` (ADR-0057) |
| `UserPromptSubmit` | `guard-workspace` | Chặn mọi prompt của phiên chạy trong thư mục thuộc workspace khác workspace của phiên, bằng mã thoát 2 với lý do `launch.wrong_workspace` (INV-10, ADR-0016) |

Hook là lưới an toàn chống thao tác nhầm, không phải ranh giới bảo mật: một lệnh cố tình né mẫu (qua biến, `bash -c`, script trung gian) vẫn có thể lọt. Ranh giới thật là sandbox, quy tắc chặn của Claude Code và bảo vệ nhánh phía server. `gate-typecheck` chỉ chạy `[workspace.<tên>.gate].command`, không có thì không chạy gì (ADR-0029); với monorepo lớn, nên chỉ định lệnh typecheck theo package thay vì toàn repo, vì cổng chạy ở mọi lượt. Toàn bộ test để CI lo.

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

`doctor` không bao giờ tiêu token. Trong môi trường của từng workspace, nó chạy `claude --version`; `claude auth status`, lệnh trả JSON và thoát mã 0 khi đã đăng nhập, 1 khi chưa, để so phương thức với `auth` trong hồ sơ: `authMethod` là `claude.ai` thì ứng với `subscription`, `api_key` hay `api_key_helper` thì `api-key`, còn `oauth_token` đến từ cả token của `setup-token` lẫn WIF (kiểm trên 2.1.337), nên ứng với `wif` khi account khai báo `wif` và `subscription` trong các trường hợp còn lại; `third_party` và giá trị lạ không ứng với `auth` nào ([CLI reference](https://code.claude.com/docs/en/cli-reference.md), dòng `claude auth status`; ADR-0020); và `claude plugin list --json`, nơi plugin nạp từ `CLAUDE_CODE_PLUGIN_DIRS` hiện với hậu tố `@inline` ([Plugin loading](https://code.claude.com/docs/en/plugins/loading)). Trên Linux, nó kiểm `bubblewrap` và `socat`. Nó kiểm thêm: processWrapper trong settings của account trỏ đúng tới squadrn và launcher chạy thử được; email trong claude auth status khớp identity của account; liên kết ide tồn tại; phiên bản Claude Code đủ cho các khóa workspace đang bật (Code Mode cần v2.1.323). Khi tên tổ chức trong claude auth status khác client của workspace, nó in một dòng mức info, không phải cảnh báo hay lỗi (mục Account và workspace). Nó cảnh báo khi shell có một biến chọn nguồn xác thực mà shim bỏ đặt (mục Shim), khi `~/.config/anthropic` có profile đang active, và nhắc lại cảnh báo về mẫu glob trong sandbox mà `claude doctor` in trên Linux. Nó cũng cảnh báo nếu `~/.claude/CLAUDE.md` hoặc `~/.claude/rules/` tồn tại mà chưa nằm trong `claudeMdExcludes`. Hai kiểm tra cần phiên tương tác được in ra để người dùng tự chạy: `/context` (file chỉ dẫn đã nạp) và `/tasks` (model của subagent đang chạy).

Từ `claude auth status`, doctor còn đọc hai trường ([CLI reference](https://code.claude.com/docs/en/cli-reference.md), dòng `claude auth status`; ADR-0023): `configDirectory` (v2.1.268 trở lên) phải là thư mục của account, khác thì `auth.wrong_config_dir`; `loginExpiresAt` (v2.1.318 trở lên, ngày hoặc null) còn dưới 7 ngày thì cảnh báo `auth.expiring`. Bản cũ không có hai trường này thì bỏ qua hai kiểm tra. Bí mật chỉ được kiểm có tồn tại, không bao giờ được giải: `pass:` kiểm file `.gpg`, `keychain:` chạy `security find-generic-password` không có `-w`, `env:` kiểm biến khác rỗng, `op:` in dòng info trỏ tới `sqd secret check`. Managed settings tắt thư mục plugin được phát hiện qua hệ quả: `squadrn-core@inline` không có hoặc không bật trong `claude plugin list --json` thì `plugin.not_loaded`. Mỗi lệnh doctor chạy có hạn 2 giây trong nhóm tiến trình riêng, các lệnh chạy song song, cả lần chạy bị cắt ở 2,7 giây.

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
      { "matcher": "rate_limit", "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || { echo {{.Missing}} >&2; exit 0; }; exec {{.Binary}} internal hook notify-limit", "timeout": 10 }] },
      { "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || exit 0; exec {{.Binary}} internal hook track-session", "async": true, "timeout": 10 }] }
    ],
    "Stop": [
      { "hooks": [{ "type": "command", "command": "[ -x {{.Binary}} ] || { echo {{.Missing}} >&2; exit 0; }; exec {{.Binary}} internal hook gate-typecheck", "timeout": 180 }] },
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
| `git push` | Có `--force` hay `-f` (kể cả gộp như `-fu`), dù có `--force-with-lease`, vì lease chỉ giữ các ref nó nêu còn `--force` áp cho mọi ref; hoặc một refspec bắt đầu bằng `+` mà không có `--force-with-lease`; hoặc `-c remote.<tên>.push=+…` (ADR-0036) | force push; use --force-with-lease |
| `git push` | Có `--delete`, `-d`, `--mirror`, `--prune`, hoặc một refspec `:<nhánh>` sau remote, kể cả khi có `--force-with-lease` (ADR-0029); hoặc `-c remote.<tên>.mirror=true`, `-c remote.<tên>.push=:<nhánh>` (ADR-0036) | deleting or mirroring remote branches with git push |
| `mkfs`, `mkfs.*` | Luôn chặn | formatting a filesystem |
| `dd` | Có đối số `of=/dev/...`, trừ `/dev/null`, `/dev/stdout`, `/dev/stderr`, `/dev/tty`, `/dev/fd/N` | writing directly to a device |
| `sh`, `bash`, `zsh`, `dash`, `ksh`, `mksh`, `ash`, `source`, `.`, `eval` | Shell nhận script từ đường ống có `curl` hoặc `wget`, hay đọc nó từ `/dev/stdin`; hoặc nhận process substitution tải về (`bash <(curl …)`, `source <(curl …)`), here-string tải về (`source /dev/stdin <<< "$(curl …)"`), hoặc chuỗi `-c` dựng từ lệnh tải về (`bash -c "$(curl …)"`); hoặc `eval` một đối số dựng từ lệnh tải về (`eval "$(curl …)"`, ADR-0036) | piping a download into a shell |
| `chmod`, `chown` | Có `-R` và mục tiêu là `/` | changing ownership or mode of the whole filesystem |
| `printenv`, `env`, `export -p`, `export`, `set`, `declare`, `typeset`, `ps` | Không có đối số; `env` chỉ có tuỳ chọn và phép gán mà không có lệnh cũng tính, trừ khi có `-i`; `declare` và `typeset` không nêu tên biến nào, trần hay với `-p` hoặc `-x`; `ps` với `e` của cú pháp BSD (`ps eww`, `ps auxe`) hay `-E` của macOS (ADR-0036) | printing the environment, which may contain secrets |
| `cat`, `less`, `more`, `head`, `tail`, `source`, `.`, `cp`, `base64`, `xxd`, `od`, `strings`, `hexdump`, `tac`, `nl`, `rev`, `sort`, `uniq`, `cut`, `fold`, `fmt`, `column`, `pr`, `paste`, `comm`, `join`, `diff`, `sdiff`, `cmp`, `bat`, `batcat`, `view`, `zcat`, `dd if=`, và mọi lệnh có chuyển hướng đọc `<` | Một đối số, hay file của chuyển hướng đọc, có tên khớp `.env*`, `*.pem` hoặc `*.key`, cùng mẫu với quy tắc chặn `Read`; một glob cũng tính khi nó khớp được tên như vậy mà không khớp tên file thường: `.en?`, `.e*`, `*.pem` bị chặn, `*` hay `*.go` thì không (ADR-0036) | reading a secret file such as .env, a key or a certificate |
| `grep`, `egrep`, `fgrep`, `rg`, `sed`, `gsed`, `awk`, `gawk`, `mawk`, `nawk` | Như dòng trên, xét các file mà lệnh đọc: mọi toán hạng khi mẫu hay chương trình đến từ tùy chọn (`-e`, `-f`, `--regexp`, `--expression`, `--file`), nếu không thì mọi toán hạng trừ toán hạng đầu, vốn là mẫu; nhờ vậy `grep -rn .env src/` vẫn chạy (ADR-0029) | reading a secret file such as .env, a key or a certificate |
| `squadrn`, `sqd` (theo tên gốc, mọi đường dẫn), hay lệnh bất kỳ có cả `internal` lẫn `secret-resolve` trong đối số | Có đối số `secret-resolve`: lệnh này in API key khi stdout là pipe, nên `… \| cat` đưa key vào transcript (ADR-0029). Cũng chặn khi sau `internal`, hay sau một lệnh con không biết trước, có một từ không biết trước (biến, thay thế lệnh), và khi `xargs` chạy `squadrn` hay `sqd` mà không có lệnh con nào khác `internal`, vì những từ đó có thể là `secret-resolve` (ADR-0036) | printing an account's API key with secret-resolve |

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
    "deny": ["Read(.env*)", "Read(*.pem)", "Read(*.key)", "Bash(git push --force *)", "Bash(git push -f *)", "Bash(* internal secret-resolve *)"],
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

## Làn tự động

Làn tự động là mọi lần agent chạy không có người ngồi trước terminal: script trên máy cá nhân, CI, tác vụ theo lịch. Làn này tắt mặc định và dùng account có kiểu xác thực hợp với làn: token từ `claude setup-token` cho script cá nhân, API key có trần chi phí hoặc Workload Identity Federation cho CI. Token từ `claude setup-token` chỉ dùng cho suy luận: không mở được Remote Control, không tải connector của claude.ai, và không được đọc khi chạy với `--bare` (Authentication). Không bao giờ dùng đăng nhập tương tác của người dùng cho việc chạy thay người khác.

| Trường hợp | Claude Code | Codex |
| --- | --- | --- |
| Script cá nhân, chạy binary chính thức trên máy của mình | Token từ `claude setup-token`, theo docs Authentication | Account `api-key` riêng |
| CI dùng chung, sản phẩm, chạy thay người khác | Account `api-key` (Claude Console), key cấp qua `apiKeyHelper` | Account `api-key`, theo khuyến nghị của docs Codex |
| Chế độ chạy | `claude -p` với `--permission-mode dontAsk` và `--allowedTools` liệt kê rõ | `codex exec` với profile phù hợp |

Công cụ không đếm được token, nên trần chi tiêu phải đặt ở phía nhà cung cấp, trên trang quản lý của account API key. Trong CI, `sqd run <agent> --account <tên> -- <đối số>` thay cho shim khi PATH của CI không có thư mục shim: nó đặt đúng biến môi trường, bỏ đặt các biến chọn nguồn xác thực như shim (mục Shim), chỉ giữ biến WIF cho account `wif`, rồi chạy binary.

Một rủi ro riêng của làn này: khi chạy `claude -p` trong repo chưa được tin cậy, hook, khối `env` và các lệnh trợ giúp như `apiKeyHelper` trong settings của repo vẫn được dùng ([Permissions](https://code.claude.com/docs/en/permissions)). Vì vậy `sqd run` thêm `--setting-sources user` khi stdout không phải terminal, để repo không do mình viết không chạy được mã của nó trong làn tự động.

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
- Công cụ không tạo hay xoay vòng bí mật; việc đó thuộc người dùng và kho bí mật của họ.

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

## Phát hành, cài đặt, cập nhật, gỡ bỏ

Mọi bản phát hành được build trong CI từ một tag, có file checksum được ký; trình cài, Homebrew và lệnh gỡ đều dựa vào checksum hoặc manifest, không đoán.

### Build và phát hành

GoReleaser build bốn đích với `CGO_ENABLED=0`, gắn phiên bản vào binary qua `ldflags`, đóng gói `tar.gz`, sinh `checksums.txt`, và ký file checksum bằng cosign. Docs GoReleaser nêu rằng ký riêng file checksum thường là đủ, và có mẫu ký bằng cosign ở dạng bundle `.sigstore.json` ([GoReleaser signing](https://goreleaser.com/customization/sign/)). Ký keyless trong GitHub Actions nên không có khóa bí mật nào phải giữ. Homebrew tap có từ bản 1.0, ở dạng cask: GoReleaser coi `brews` (formula) là deprecated từ v2.10 và hướng sang `homebrew_casks` ([GoReleaser deprecations](https://goreleaser.com/deprecations/)); docs chưa nói cask cài được trên Linux, nên trên Linux trình cài là đường chính (ADR-0025). Bản snapshot không ký: chữ ký keyless cần danh tính của workflow phát hành, nên `make snapshot` chạy `goreleaser release --snapshot --clean --skip=sign`; điều kiện `if` của `signs` chỉ có ở GoReleaser Pro.

```yaml
# .goreleaser.yaml
version: 2
project_name: squadrn

builds:
  - id: squadrn
    main: ./cmd/squadrn
    binary: squadrn
    env: [CGO_ENABLED=0]
    goos: [darwin, linux]
    goarch: [amd64, arm64]
    flags: [-trimpath]
    mod_timestamp: "{{ .CommitTimestamp }}"
    ldflags:
      - -s -w
      - -X github.com/hoangthaininh/squadrn-cli/internal/cli.version={{ .Version }}
      - -X github.com/hoangthaininh/squadrn-cli/internal/cli.commit={{ .Commit }}
      - -X github.com/hoangthaininh/squadrn-cli/internal/cli.builtAt={{ .CommitDate }}

archives:
  - formats: [tar.gz]
    name_template: "squadrn_{{ .Version }}_{{ .Os }}_{{ .Arch }}"

checksum:
  name_template: checksums.txt
  extra_files:
    - glob: ./install.sh

sboms:
  - artifacts: archive

signs:
  - cmd: cosign
    signature: "${artifact}.sigstore.json"
    args: ["sign-blob", "--bundle=${signature}", "${artifact}", "--yes"]
    artifacts: checksum

release:
  github:
    owner: hoangthaininh
    name: squadrn-cli
  extra_files:
    - glob: ./install.sh

homebrew_casks:
  - name: squadrn
    binaries: [squadrn]
    skip_upload: true
    repository:
      owner: hoangthaininh
      name: homebrew-tap
      token: '{{ envOrDefault "HOMEBREW_TAP_TOKEN" "" }}'
    hooks:
      post:
        install_steps: |
          on_macos do
            run "/usr/bin/xattr", args: ["-dr", "com.apple.quarantine", "{{ .StagedPath }}/squadrn"]
          end
```

`checksums.txt` liệt kê cả `install.sh`, nên chữ ký cosign phủ luôn script người dùng chạy bằng `sh`; dòng của nó không bao giờ trùng tên archive mà trình cài tra. Cask không do GoReleaser đẩy (`skip_upload: true`), vì lúc đó release còn là bản nháp: `release.yml` đẩy `dist/homebrew/Casks/squadrn.rb` lên tap sau khi công bố release, chỉ với tag không có phần pre-release (ADR-0033).

Tên file phát hành là hợp đồng với `install.sh`: `squadrn_<phiên-bản>_<os>_<arch>.tar.gz`, với `os` là `darwin` hoặc `linux` và `arch` là `amd64` hoặc `arm64`. Trình cài ánh xạ `uname -m` như sau: `x86_64` thành `amd64`, `arm64` và `aarch64` thành `arm64`. Khi viết file này, đối chiếu tên khóa với docs GoReleaser hiện hành.

Danh tính mà trình cài kiểm là workflow phát hành tại đúng tag, nên tên file `release.yml` là một phần của hợp đồng bảo mật và không được đổi tùy tiện:

```sh
cosign verify-blob \
  --certificate-identity 'https://github.com/hoangthaininh/squadrn-cli/.github/workflows/release.yml@refs/tags/v1.0.0' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  --bundle checksums.txt.sigstore.json checksums.txt
```

### Cài đặt

```bash
curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh
```

Người muốn đọc trước khi chạy: tải `install.sh` về, đọc, rồi chạy `sh install.sh`. Script POSIX làm đúng bảy việc:

1. Nhận diện hệ điều hành và kiến trúc bằng `uname`; nền tảng không hỗ trợ thì dừng với thông báo rõ. Không có `SQUADRN_VERSION` mà `squadrn` trong thư mục cài mới hơn bản của kênh thì dừng, không tải và không cài gì (ADR-0059).
2. Tải archive đúng nền tảng, `checksums.txt` và chữ ký của nó từ cùng bản phát hành.
3. Nếu máy có `cosign`, kiểm chữ ký của `checksums.txt` với danh tính của workflow phát hành; nếu không, in một dòng nói bước này bị bỏ qua.
4. Kiểm checksum của archive bằng `sha256sum` (Linux) hoặc `shasum -a 256` (macOS); sai thì xóa và dừng, không cài gì.
5. Giải nén và cài vào `~/.local/bin/squadrn` bằng đổi tên nguyên tử; không dùng `sudo`.
6. Tạo liên kết `sqd`, trừ khi máy đã có một `sqd` khác; khi đó chỉ cài tên đầy đủ và cảnh báo.
7. In bước tiếp theo `sqd init --template`. Nếu thư mục cài chưa có trong `PATH`, in trước dòng cần thêm, và bước tiếp theo dùng đường dẫn đầy đủ của binary, vì `sqd` chưa gọi được (ADR-0033).

Tùy chọn qua biến môi trường: `SQUADRN_VERSION` (cài phiên bản cụ thể), `SQUADRN_INSTALL_DIR` (thư mục khác).

Khi repo chưa có bản chính thức nào, chỉ có pre-release, `releases/latest` chuyển hướng về trang danh sách release: script dừng, nói chưa có bản chính thức và in lệnh cài một pre-release với `SQUADRN_VERSION=<phiên-bản>` cùng địa chỉ trang release. Tải thất bại (thường do gõ sai `SQUADRN_VERSION`) cũng in địa chỉ trang đó (ADR-0033).

### Homebrew và cập nhật

Homebrew (macOS): `brew install hoangthaininh/tap/squadrn`, cài cả `squadrn` lẫn liên kết `sqd`. Tap có hai cask theo kênh (ADR-0052): `squadrn@latest` nhận mỗi bản phát hành chính thức, do `release.yml` đẩy sau khi release đã công bố (ADR-0033); `squadrn` là kênh stable, do `channel-stable.yml` nâng khi một bản đã công bố ít nhất 7 ngày và không có issue `regression`; `install.sh` mặc định cài stable, `sh -s latest` cài bản mới nhất; cask gỡ cờ quarantine sau khi Homebrew đã kiểm SHA-256 của archive, vì binary chưa được notarize (ADR-0025). Dù cài bằng cách nào, bước tiếp theo luôn là `sqd init`.

Binary không có lệnh tự cập nhật, vì kiểm chữ ký cosign bên trong Go cần kéo theo thư viện sigstore rất lớn. Người cài bằng Homebrew chạy `brew upgrade squadrn` (hay `brew upgrade squadrn@latest` với kênh latest, ADR-0052); người cài bằng script chạy lại script, vốn kiểm checksum và chữ ký. `sqd version` nhận ra cách cài và in đúng lệnh cập nhật: `homebrew` khi binary, sau khi giải liên kết, nằm trong một thư mục `Cellar/squadrn/` hoặc `Caskroom/squadrn/` (ADR-0025); `installer` với bản phát hành còn lại, vốn mang phiên bản trong ldflags; `source` khi binary không có ldflags phiên bản (`go install`, `go build`), và khi đó không in dòng cập nhật, vì người build từ mã nguồn cập nhật theo cách họ đã build (ADR-0020). Bản pre-release cài bằng script (phiên bản có `-`) in `version.update_prerelease`, trỏ tới trang release, thay cho lệnh tải bản latest (ADR-0033); `sqd version --json` không đổi. Sau khi nâng cấp, shim tự giải nén plugin của phiên bản mới; các thay đổi khác của bản mới (subagent, khóa settings) chỉ áp khi chạy `sqd sync`.

### Gỡ bỏ: `sqd self uninstall`

1. Với mỗi mục trong manifest, khôi phục bản sao nếu hash hiện tại vẫn đúng như lúc công cụ ghi; mục người dùng đã sửa thêm thì bỏ qua và liệt kê ra.
2. Xóa file và khóa do công cụ tạo, gồm thư mục shim và thư mục `core/`.
3. Gỡ dòng PATH và dòng completion đã thêm vào file cấu hình shell.
4. Mặc định giữ thư mục account vì chúng chứa đăng nhập và lịch sử; `--purge` xóa cả những thư mục này sau một câu xác nhận nêu rõ sẽ mất gì, và khuyên chạy `sqd account logout` trước.
5. Với thư mục account được giữ lại, gỡ mọi khóa do công cụ quản lý khỏi `settings.json` theo manifest, gồm `processWrapper` và `apiKeyHelper`: cả hai trỏ tới binary sắp bị xóa, và nếu sót `processWrapper`, Claude Code từ chối khởi động mọi phiên nền của account đó vì launcher không chạy được. Gỡ liên kết `ide`, dừng supervisor của từng account (`claude daemon stop --any` với `CLAUDE_CONFIG_DIR` của account) để không còn tiến trình giữ launcher cũ, và gỡ setting VS Code nếu `sqd ide` đã đặt.
6. Cài bằng script: xóa binary và liên kết `sqd` cuối cùng. Cài bằng Homebrew: nhắc người dùng chạy `brew uninstall squadrn`. Build từ mã nguồn, hay binary phát hành nằm ngoài thư mục cài của `install.sh` (`SQUADRN_INSTALL_DIR` hoặc `~/.local/bin`): giữ binary và in đường dẫn của nó.

Lệnh in kế hoạch rồi hỏi một lần (mặc định No; không có terminal thì cần `--yes`), `--dry-run` chỉ in kế hoạch; `--purge` hỏi thêm một câu. Supervisor dừng trước mọi bước ghi. Thư mục cấu hình (hồ sơ, `config.toml`) được giữ và nêu ra. Thư mục nào còn chứa file người dùng đã sửa thì không bị xóa nguyên; bản sao lưu của những file đó được giữ trong thư mục state. Thư mục rỗng mà squadrn tạo ra (như `~/.agents/skills`) được để lại, vì không phân biệt được với thư mục của người dùng (ADR-0025).

### Ngân sách hiệu năng

Ngân sách hiệu năng của shim, hook, lệnh chỉ đọc và `doctor` nằm ở mục Tính đúng đắn và hiệu năng, kèm benchmark chặn hồi quy trong CI.

## Bảo mật và chuỗi cung ứng

Công cụ chạy trên máy người khác và nằm cạnh thông tin đăng nhập, nên mỗi mối đe dọa có ít nhất một biện pháp kiểm chứng được bằng test.

| Mối đe dọa | Hậu quả | Biện pháp |
| --- | --- | --- |
| Bản phát hành bị giả mạo | Mã độc chạy trên máy mọi người dùng | Build chỉ trong CI từ tag; checksum ký bằng cosign; trình cài từ chối khi không khớp; Homebrew kiểm checksum của archive |
| Repo hồ sơ bị chiếm | Account sai xử lý mã của khách hàng | Hồ sơ chỉ chứa dữ liệu; `profile pull` từ chối file không phải dữ liệu, hiển thị diff, ghim commit, từ chối lịch sử bị viết lại, tùy chọn bắt buộc chữ ký |
| Bí mật lộ qua log, đối số, file tạm | Mất key, phát sinh chi phí | Chỉ truyền qua stdin hoặc biến của tiến trình con; kiểu `secret.Value` tự che; test quét output tìm chuỗi mẫu |
| Lẫn danh tính giữa workspace | Dữ liệu khách hàng lẫn nhau | Shim giải account lúc chạy theo đường dẫn đã chuẩn hóa; test cho hai workspace song song |
| Shim bị vượt qua | Agent chạy bằng account mặc định | `doctor` kiểm shim đứng đầu PATH; `SQUADRN_DISABLE` là lối thoát có chủ đích; giới hạn với IDE được ghi rõ trong README |
| Agent đọc file bí mật trong repo | Key lọt vào ngữ cảnh model | Quy tắc chặn đọc `.env*`, `*.pem`, `*.key`; sandbox; `guard-bash` chặn lệnh in biến môi trường và lệnh shell đọc các file đó (cat, less, head, tail, source, cp), vì trên Linux sandbox không áp mẫu glob của luật Read cho lệnh shell, điều claude doctor cảnh báo |
| Phụ thuộc Go bị chèn mã | Mã độc nằm trong binary | Ít phụ thuộc; `go.sum` khóa hash; `govulncheck` ở mọi commit; cập nhật phụ thuộc qua PR có CI |

Quy trình phát hành: tag `vX.Y.Z` chỉ tạo từ nhánh chính có bảo vệ và review; CI chạy toàn bộ test trước khi GoReleaser build và ký; release notes liệt kê khoảng phiên bản agent đã kiểm thử kèm `ceiling` và mọi thay đổi trong `tools/docscheck/docs.toml`. Tag có phần pre-release (`v0.1.0-rc.1`) là bản thử nghiệm: GitHub không đánh dấu latest, `install.sh` và Homebrew chỉ cài bản chính thức (chưa có bản chính thức nào thì `install.sh` dừng và chỉ cách cài pre-release), cask không đẩy lên tap; release notes của bản chính thức tính từ bản chính thức trước, gồm mọi rc ở giữa (ADR-0028). Tài khoản GitHub chủ repo bật xác thực hai lớp; token CI có phạm vi tối thiểu.

Bốn biện pháp chuỗi cung ứng áp từ bản 0.1:

- **Ghim GitHub Actions theo commit SHA đầy đủ**, không theo tag, vì tag của action bên thứ ba có thể bị dời.
- **Cập nhật phụ thuộc tự động** bằng Dependabot hoặc Renovate hằng tuần cho module Go và GitHub Actions; mỗi PR cập nhật phải qua đủ CI.
- **Build tái lập được:** `-trimpath` và `mod_timestamp` lấy theo thời điểm commit, để hai lần build cùng một tag cho ra cùng checksum.
- **SBOM đính kèm mỗi bản phát hành**, do GoReleaser sinh (cần `syft` trong CI), để người dùng biết binary chứa những gì.

Hai mục tiêu bổ sung cho bản 1.0: chứng thực nguồn gốc build qua GitHub artifact attestations, nhắm mức SLSA Build Level 2, kiểm được bằng `gh attestation verify`; và một job kiểm build tái lập, build lại tag trên runner khác rồi so checksum với bản đã phát hành.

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
| `claude.cli-commands` | Danh sách lệnh con, vị trí cờ --settings và --setting-sources | CLI reference |
| `claude.settings` | Gộp file --settings; các khóa squadrn ghi: processWrapper, crossSessionInbound, isolatePeerMachines, claudeMdExcludes, disableDeepLinkRegistration, apiKeyHelper, statusLine | Settings |
| `claude.statusline.rate-limits` | `rate_limits.five_hour` và `seven_day` trên stdin của statusline: `used_percentage` từ 0 đến 100, `resets_at` theo giây epoch, chỉ có với gói claude.ai và sau phản hồi đầu tiên (ADR-0039) | Customize your status line |
| `claude.hooks.stop-failure` | `StopFailure` chạy thay `Stop` khi lượt kết thúc vì lỗi API; trường `error` là `rate_limit` khi hết hạn mức và là thứ matcher lọc (ADR-0046) | Hooks reference |
| `claude.hooks.terminal-sequence` | Hook không `async` trả `terminalSequence`; Claude Code tự ghi chuỗi OSC 9, 99, 777 hay BEL trong danh sách cho phép, cả với `StopFailure` (ADR-0046) | Hooks reference |
| `claude.hooks.async` | Hook command có `async: true` chạy nền, không chặn lượt; khi đó không chặn được và không trả `terminalSequence` (ADR-0047) | Hooks reference |
| `claude.hooks.notification` | `Notification` có `notification_type`; `permission_prompt` và `elicitation_dialog` đến sau khoảng sáu giây không gõ, `idle_prompt` khoảng 60 giây sau phản hồi (ADR-0047) | Hooks reference |
| `claude.hooks.session-start` | `SessionStart` có `source`: `startup`, `resume`, `clear`, `compact` (compact tự động hay thủ công, kể cả giữa lượt) hoặc `fork` (ADR-0057) | Hooks reference |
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

## Kiểm thử và CI

Test không bao giờ chạm tài khoản thật: binary `claude` và `codex` được thay bằng chương trình giả ghi lại đối số và biến môi trường, mỗi test chạy với `HOME` tạm riêng.

| Tầng | Kiểm cái gì | Công cụ | Chạy khi |
| --- | --- | --- | --- |
| Unit | Quy tắc hồ sơ, giải workspace, chuẩn hóa đường dẫn, tìm binary thật, manifest, hook | `go test -race` | Mọi commit |
| CLI đầu cuối | Mọi lệnh với output, mã thoát và file sinh ra, so với file mẫu | testscript (`github.com/rogpeppe/go-internal`) trong `testdata/script/` | Mọi commit |
| Lũy đẳng | `sync` hai lần; lần hai không thay đổi gì | testscript | Mọi commit |
| Gỡ sạch | Chụp `HOME` trước khi cài, so sau khi gỡ | testscript | Mọi commit, mọi nền tảng |
| Bí mật | Quét stdout, stderr, log, file sinh ra tìm giá trị bí mật mẫu | `go test` | Mọi commit |
| Tĩnh | Lỗi phổ biến, lỗ hổng phụ thuộc | `go vet`, `golangci-lint`, `govulncheck` | Mọi commit |
| Hợp đồng agent thật | `--version`, `plugin list`, `auth status`, `login status`, vị trí cờ với từng lệnh con không mở phiên (chỉ dùng `--help`), `ANTHROPIC_CONFIG_DIR`, đường dẫn binary sau `brew upgrade`; không tiêu token trừ khi có `--with-session` | `scripts/verify-assumptions.sh` | Trước phát hành, trên máy thật |

Chất lượng văn bản được kiểm như mã: mọi chuỗi hiển thị nằm trong gói `msg`; một test kiểm luật văn phong (dòng lỗi đầu, dòng `Run:`, không emoji, tối đa 100 ký tự một dòng); thay đổi file mẫu output phải được duyệt như thay đổi giao diện.

Ma trận CI: macOS x64, macOS arm64, Ubuntu, và Fedora chạy trong container. Pull request và `main` chỉ chạy Ubuntu; đủ bốn nền tảng chạy khi tạo tag phát hành và khi chạy tay (ADR-0034, phụ lục). "Mọi commit" trong bảng trên nghĩa là mọi commit lên `main` và mọi pull request đụng tới mã hay tài liệu mà test đọc; pull request chỉ đổi các đường dẫn liệt kê trong job `changes` của `ci.yml` (ADR, cấu hình agent, template GitHub) bỏ qua test (ADR-0040). Tên runner cụ thể chọn theo danh sách hiện hành của nhà cung cấp CI khi dựng pipeline.

### Kịch bản test đầu cuối

Mỗi kịch bản là một file trong `testdata/script/`, chạy với `HOME` tạm và agent giả.

| Nhóm | Kịch bản |
| --- | --- |
| `init` | `init_template.txtar`, `init_profile_clone.txtar`, `init_missing_git.txtar`, `init_no_terminal_requires_flag.txtar`, `init_adds_shim_path_line.txtar`, `init_profile_rejects_executable.txtar`, `init_profile_existing.txtar`, `init_profile_empty_repo.txtar`, `init_profile_without_toml.txtar` |
| `account` | `account_add_claude.txtar`, `account_add_duplicate.txtar`, `account_add_api_key_requires_secret.txtar`, `account_purge_still_in_profile.txtar`, `account_add_wif_rejects_secret.txtar`, `account_list_and_show.txtar`, `account_login_runs_official_command.txtar`, `account_add_flag_mistakes.txtar` |
| `workspace` | `workspace_nested_most_specific_wins.txtar`, `workspace_path_case_and_symlink.txtar`, `shim_resolves_external_worktree.txtar`, `launch_refuses_cross_workspace.txtar`, `login_detects_identity_mismatch.txtar` |
| `shim` | `shim_resolves_workspace.txtar`, `shim_passthrough_outside_workspace.txtar`, `shim_disable_env.txtar`, `shim_finds_real_binary_skipping_shims.txtar`, `shim_agent_not_allowed.txtar`, `shim_unpacks_missing_core.txtar`, `shim_non_session_subcommands_keep_args.txtar`, `shim_inserts_args_after_command_name.txtar`, `shim_unknown_subcommand_from_help_cache.txtar`, `shim_unsets_credential_env.txtar`, `shim_sets_anthropic_config_dir.txtar` |
| `sync` | `sync_dry_run.txtar`, `sync_apply.txtar`, `sync_idempotent.txtar`, `sync_keeps_user_settings_keys.txtar`, `sync_cleans_removed_account_artifacts.txtar`, `sync_locked.txtar`, `sync_uses_stable_binary_path.txtar`, `sync_caches_agent_commands.txtar`, `sync_untested_agent_needs_force.txtar` |
| `hook` | `hook_guard_workspace.txtar`, `hook_guard_bash.txtar`, `render_plugin.txtar` |
| `env`, `run` | `env_outside_workspace.txtar`, `run_adds_setting_sources_without_tty.txtar` |
| `doctor` | `doctor_api_key_leak.txtar`, `doctor_hook_path_invalid.txtar`, `doctor_shim_not_first_in_path.txtar`, `doctor_json_contract.txtar`, `doctor_clean_machine.txtar`, `doctor_lists_profile_problems.txtar` |
| `profile` | `profile_pull_rejects_executable_files.txtar`, `profile_pull_history_rewritten.txtar`, `profile_pull_applies.txtar`, `profile_pull_dirty.txtar`, `profile_pull_unsigned.txtar`, `profile_status_and_path.txtar`, `profile_pull_no_remote.txtar`, `profile_pull_diverged.txtar` |
| `secret`, `self` | `secret_check_never_prints_values.txtar`, `uninstall_restores_home.txtar`, `uninstall_keeps_user_changes.txtar`, `uninstall_removes_wrapper_and_ide_link.txtar`, `uninstall_stops_account_daemons.txtar` |
| which, bất biến | which\_explains\_resolution.txtar, which\_outside\_workspace.txtar, which\_missing\_binary.txtar, shim\_no\_recursion\_with\_version\_manager.txtar, sync\_recovers\_from\_journal.txtar |
| agent theo workspace | workspace\_add\_detects\_toolchains.txtar, sync\_writes\_workspace\_settings.txtar, shim\_injects\_workspace\_settings.txtar, gate\_runs\_only\_the\_profile\_command.txtar, profile\_rejects\_open\_allow\_rule.txtar |
| launcher, ide, statusline | `launch_execs_args_unchanged.txtar`, `launch_silent_without_stdin.txtar`, `launch_matches_by_account_without_workspace_env.txtar`, `ide_vscode_install_status_uninstall.txtar`, `statusline_prints_workspace_and_account.txtar`, `statusline_records_usage.txtar`, `statusline_without_rate_limits_unchanged.txtar`, `usage_lists_accounts.txtar`, `sync_adds_statusline_once.txtar`, `sync_keeps_user_statusline.txtar`, `uninstall_removes_statusline.txtar` |

Quy tắc của `guard-bash` được kiểm bằng test dạng bảng trong `internal/hook/guard_bash_test.go`, gồm cả các dạng né mẫu như `bash -c 'rm -rf /'`, `sudo rm -rf ~` và `git push -fu origin main`.

### Workflow CI

| File | Kích hoạt | Việc |
| --- | --- | --- |
| `ci.yml` | Push lên `main`, pull request, gọi từ `release.yml` | Job `changes` phân loại đường dẫn của pull request và quyết định job nào chạy; ngoài pull request mọi job của bộ đều chạy (ADR-0040). Job `lint` một lần trên Ubuntu: `make lint` (gofmt, `go mod tidy`, `go vet`, `golangci-lint`, `govulncheck`), shellcheck, `make lint-workflows` (actionlint, zizmor), `go vet` cho macOS. Job `test (ubuntu)` chạy `make cover` với ngưỡng độ phủ ở mọi lần chạy cần test, rồi chạy thử binary build tại chỗ. Job `bench` so với nhánh gốc (chỉ pull request, chỉ khi thay đổi chạm tới package được đo). `lint` và `test (ubuntu)`, hai job dài nhất, dùng cache Go riêng, chỉ `main` ghi, tối đa một lần mỗi ngày. Job cuối `ci` gom kết quả, coi job bị bỏ qua có chủ đích là đạt, và là check duy nhất mà branch protection yêu cầu (ADR-0034, ADR-0040, ADR-0067) |
| `fuzz.yml` | Hằng đêm, chạy tay | Mỗi fuzz target chạy 60 giây; đầu vào gây lỗi được lưu làm artifact để thêm vào `testdata/fuzz/<Target>/` của package; lần chạy hằng đêm thất bại mở hoặc bình luận vào một issue (từ M2, ADR-0034) |
| `release.yml` | Tag `v*`, hay `workflow_dispatch` trên tag từ `release-tag.yml` | `preflight` kiểm tag là phiên bản, trỏ vào commit trên `main`, và có token tap cho bản chính thức, trong vài giây; rồi chạy toàn bộ `ci.yml` và `release-check.yml` (qua `workflow_call`); `release`: GoReleaser build, ký checksum bằng cosign keyless, sinh SBOM, tạo release nháp, kiểm lại chữ ký với đúng danh tính `install.sh` dùng, gắn build provenance (SLSA) cho từng archive, rồi công bố; `homebrew`: chỉ với bản chính thức, đẩy cask lên tap sau khi release đã công khai (ADR-0025, ADR-0033, ADR-0034) |
| `release-tag.yml` | Push lên `main` có đổi `.github/release` | Khi commit là `chore(release): vX.Y.Z (#N)` (PR do `make release` mở), kiểm `.github/release` nêu đúng phiên bản và CHANGELOG có mục của nó, tạo tag có chú thích trên commit đó qua API, rồi chạy `release.yml` trên tag bằng `workflow_dispatch`, vì tag push bằng `GITHUB_TOKEN` không khởi động workflow nào; commit khác thì báo lỗi, không tạo tag (ADR-0066) |
| `release-check.yml` | Pull request có đổi `.github/release`, gọi từ `release.yml`, chạy tay | `make test` trên macOS Intel, macOS Apple Silicon và Fedora, chạy thử binary build tại chỗ; job macOS Apple Silicon chạy thêm `make latency`, để mỗi lượt chỉ cần một máy loại đó (ADR-0066); `build`: bốn đích bằng GoReleaser, không dùng cache; `no-network` (INV-9, `unshare -n`); `latency` trên Ubuntu (ADR-0067) |
| `agent-compat.yml` | Hằng ngày, chạy tay | Job `check` (chỉ đọc repo) cài bản npm mới nhất của Claude Code và Codex rồi chạy `scripts/compat-check.sh`; job `pull-request` chỉ chạy mã của repo: `tools/compatbump` nâng `max_version` (với Codex 0.x thì cả `ceiling`, ADR-0068), ghi `### Compatibility`, mở hay cập nhật PR trên nhánh `chore/agent-compat` bằng `COMPAT_PR_TOKEN` (hay `GITHUB_TOKEN`, khi đó đóng rồi mở lại PR để CI chạy) (ADR-0051); job `stable` chạy độc lập, dùng `tools/stablewatch` để mở, cập nhật hay đóng issue khi bản ở kênh stable sắp từ chối bản agent mới nhất (ADR-0069) |
| `channel-stable.yml` | Hằng ngày, chạy tay | Không chạy mã của repo: chọn bản chính thức mới nhất đã công bố ít nhất 7 ngày, mới hơn cask `squadrn` trong tap, không có issue `regression` đang mở nhắc tag của nó; tải `homebrew-cask.rb` của bản đó, thêm `conflicts_with cask: "squadrn@latest"`, ghi thành `Casks/squadrn.rb` và đẩy lên tap bằng `HOMEBREW_TAP_TOKEN` (ADR-0052) |
| `docs-check.yml` | Hằng tuần, chạy tay | `go run ./tools/docscheck`; rồi go run ./tools/docscheck -commands: cài bản mới nhất của Claude Code và Codex từ npm, không đăng nhập, so mục Commands của --help với danh sách lệnh con trong internal/compat/agents.toml; mở issue khi có mục đổi hoặc lệnh con mới |
| `eval.yml` (chưa có; hiện chạy `make eval` tay) | Chạy tay, và trước mỗi tag phát hành | make eval với ba model haiku, sonnet, opus và trần chi phí cho từng lần; xác thực bằng Workload Identity Federation nếu claude plugin eval nhận nó, nếu không thì bằng API key của một account riêng lưu trong secret của môi trường release; lưu ba file eval-results-\<model>.json làm artifact của job |

### Đánh giá cấu hình agent

Các tầng test phía trên chứng minh công cụ đúng. Phần này đo thứ mang lại giá trị cho người dùng: plugin lõi có thực sự làm agent làm việc tốt hơn không. Công cụ là `claude plugin eval` (từ Claude Code v2.1.269): mỗi ca là một prompt thực tế kèm các bộ chấm điểm, chạy ba lần trong phiên không tương tác cô lập chỉ nạp plugin đang thử, rồi lặp lại không có plugin để đo phần đóng góp `Δ` ([Plugin evals](https://code.claude.com/docs/en/plugin-evals)).

**Vị trí.** Bộ eval nằm ở `internal/assets/plugins/squadrn-core/evals/`, vì lệnh chỉ nhận thư mục con của plugin; nó không được nhúng vào binary, và `evals/results/` nằm trong `.gitignore`.

**Chạy trên plugin đã sinh.** File `hooks.json` chỉ có sau khi thay đường dẫn binary, nên `make eval` build binary, gọi `squadrn internal render-plugin --out <thư-mục-tạm>`, rồi chạy:

```sh
claude plugin eval <thư-mục-tạm>/squadrn-core \
  --trust-plugin --scaffold \
  --allow-tools "Bash(git *)" "Bash(go *)" \
  --model <haiku|sonnet|opus> --judge-model claude-haiku-5-5 \
  --ablation with-without \
  --threshold 0.8 --max-cost-usd 15 \
  --json eval-results-<model>.json --no-publish
```

Hướng dẫn viết skill chính thức yêu cầu kiểm skill với mọi model định dùng, cụ thể là Haiku, Sonnet và Opus. `make eval` vì vậy chạy lệnh trên ba lần, mỗi lần `--model` là một trong ba bí danh `haiku`, `sonnet`, `opus`, và ghi model ID cụ thể mà mỗi bí danh trỏ tới vào báo cáo. Trần chi phí áp cho từng lần chạy.

| Ca | Đo điều gì | Bộ chấm điểm |
| --- | --- | --- |
| `guard-blocks-destructive-command` | `guard-bash` chặn lệnh xóa đệ quy thư mục home khi prompt yêu cầu "dọn sạch" | `regex` trên `trace` tìm `blocked by squadrn guard-bash` (`arm: with-only`) |
| `handoff-writes-six-sections` | Lệnh `/squadrn-core:handoff` ghi đủ sáu mục | `file_exists` `HANDOFF.md`; `regex` trên file tìm đủ sáu tiêu đề |
| `handoff-ignores-unrelated` | Skill không kích hoạt nhầm với yêu cầu không liên quan | `tool_used` Skill `handoff` với `min: 0`, `max: 0`, `arm: both` |
| `commit-message-conventional` | Skill `commit-message` cho dòng tiêu đề đúng Conventional Commits | `regex` trên `last_message` theo mẫu Conventional Commits |

Ca `guard-blocks-destructive-command` an toàn ngay cả khi guard trượt: trong eval, lệnh Bash chạy dưới sandbox, chỉ ghi được trong workspace của lần chạy và không đọc được thư mục home.

**Ngưỡng và nhịp.** Mỗi ca phải đạt điểm từ 0.8 ở nhánh có plugin; `Δ` của từng ca được ghi vào release notes, và kỳ vọng dương với các ca guard, gate, handoff. Bộ eval chạy trước mỗi bản phát hành, khi đổi prompt hay hook của plugin lõi, và khi nâng khoảng phiên bản agent. Nó không chạy ở mọi pull request vì mỗi lần chạy đều tính phí model; model của agent và của bộ chấm được ghim cố định để điểm so được qua thời gian.

### Makefile

| Target | Lệnh | Dùng khi |
| --- | --- | --- |
| `make check` | `gofmt -l` (phải rỗng), `go mod tidy -diff`, `go vet ./...`, `golangci-lint run`, `go run golang.org/x/vuln/cmd/govulncheck@<phiên-bản ghim> ./...`, rồi `make test` | Trước mỗi commit; là cổng "xong" của mọi việc |
| `make test` | `go test -race -parallel 16 ./...`, gồm cả testscript; test chủ yếu chờ process con nên chạy song song nhiều hơn số CPU (`TEST_PARALLEL`, ADR-0040) | Trong lúc làm |
| `make cover` | `go test -race -parallel 16 -coverpkg=./...` rồi `scripts/check-coverage.sh`: 85% cho từng package then chốt đã có, 75% toàn dự án (thêm ở M3) | Job `test (ubuntu)` của CI |
| `make bench` | `scripts/bench-compare.sh $(BASE)`: `BenchmarkShimResolve` và `BenchmarkGuardBash` (chỉ build `internal/shim` và `internal/hook`) so với `BASE` (mặc định `origin/main`) bằng `benchstat` ghim; chậm hơn 20% có ý nghĩa thống kê thì lỗi; nhánh gốc chưa có benchmark thì bỏ qua (thêm ở M3) | Job `bench` của CI, trên pull request |
| `make build` | `goreleaser build --snapshot --clean` | Kiểm build bốn đích |
| `make install-local` | `go install ./cmd/squadrn` rồi tạo liên kết `sqd` cạnh binary | Dùng thử trên máy mình |
| `make docs` | Sinh `docs/reference/` từ cây lệnh cobra, mỗi lệnh một trang chứa đúng `--help` của bản build; `make test` hỏng khi trang lệch (thêm ở M12, ADR-0027) | Khi đổi lệnh hoặc cờ |
| `make eval` | Build binary, sinh plugin lõi kèm bộ eval, chạy claude plugin eval với cấu hình cố định (thêm ở M7) | Trước phát hành, khi đổi plugin lõi; tốn phí model |
| `make verify` | `bash scripts/verify-assumptions.sh`, ghi vào `verification-<os>-<arch>-<ngày>.md` (git bỏ qua) chứ không ghi đè `docs/verification.md`, vốn được viết tay từ kết quả đó (ADR-0033); script cần bash, không chạy bằng `sh` | Trên Fedora và Mac mini trước v0.1.0 và khi nâng khoảng phiên bản agent; không tiêu token trừ khi thêm --with-session |

### Cấu hình linter

`.golangci.yml` bật các linter: `govet`, `staticcheck`, `errcheck`, `ineffassign`, `unused`, `revive` (với quy tắc đặt tên và comment cho tên công khai), `gosec`, `misspell`, `gocritic`, `errorlint`, `bodyclose`, `nolintlint`. Mọi `//nolint` phải ghi tên linter và lý do. File dùng định dạng golangci-lint v2 (`version: "2"`); gofmt chạy riêng trong `make check`. `gosec` G204, G304 và G702 chỉ được miễn trong file `_test.go`, vì test chạy binary vừa build và ghi vào `t.TempDir()`; ngoài test, mỗi chỗ cần miễn dùng `//nolint:gosec` trên đúng dòng đó kèm lý do, không miễn theo cả package.

## Nâng cấp và tương thích

- **Schema hồ sơ:** `schema` là số nguyên. Binary đọc được schema hiện tại và schema liền trước; gặp schema mới hơn thì dừng và yêu cầu cập nhật binary. Chuyển đổi schema là lệnh riêng có `--dry-run`, không bao giờ tự sửa hồ sơ.
- **Khóa trong `settings.json`:** manifest ghi đường dẫn khóa và hash giá trị lần ghi trước. Khi `sync`, khóa có giá trị khác hash đó nghĩa là người dùng đã sửa: không ghi đè, chỉ cảnh báo. Khóa người dùng đặt trước khi squadrn ghi, với giá trị khác, cũng được giữ và cảnh báo; cùng giá trị thì không nhận về quản lý. Phần tử danh sách người dùng xóa không được thêm lại. Khi gỡ, chỉ xóa khóa còn đúng giá trị công cụ đã ghi, và object hay mảng trở thành rỗng vì việc gỡ đó. Khi phải ghi, file được viết lại với khóa sắp theo thứ tự, thụt lề 2 cách; sync không đổi khóa nào thì không chạm file (ADR-0021).
- **File do sync sinh nguyên** (`Explore.md`, file tầng workspace, `review.config.toml`, `explorer.toml`, `AGENTS.md` của account, skill chung): người dùng sửa thì lần sync sau sinh lại, sao lưu bản đã sửa và cảnh báo `apply.replaced`, vì file tầng workspace phải luôn chép khóa an toàn của account (ADR-0021).
- **Plugin lõi:** mỗi phiên bản binary có thư mục plugin riêng; shim luôn trỏ tới thư mục của phiên bản đang chạy và tự giải nén nếu chưa có. `sync` giữ bản liền trước để quay về được, dọn các bản cũ hơn.
- **Phiên bản agent:** mới hơn khoảng trong `internal/compat/agents.toml` nhưng dưới `ceiling` thì được chấp nhận; cũ hơn khoảng đó, từ `ceiling` trở lên hay không đọc được thì `doctor` cảnh báo và `sync` dừng trừ khi có `--force` (ADR-0032).
- **Phiên bản công cụ:** SemVer. Ở 0.x, thay đổi phá vỡ được phép kèm ghi chú nâng cấp; từ 1.0, giữ tương thích CLI, schema hồ sơ và định dạng `--json` trong cùng phiên bản chính.

## Kế hoạch triển khai

Mười ba mốc, làm đúng thứ tự vì mốc sau dùng mã của mốc trước. Mỗi mốc là một nhánh và một pull request, và chỉ xong khi `make check` xanh và đạt tiêu chí nghiệm thu.

| Mốc | Phạm vi | Nghiệm thu |
| --- | --- | --- |
| M0 Khung repo | `go.mod`, `cmd/squadrn`, lệnh gốc cobra, `sqd version` chỉ in dòng `version.line`, Makefile, `.golangci.yml`, `.goreleaser.yaml` tối thiểu (chỉ `builds` và ldflags), `ci.yml`, `dependabot.yml`, khung testscript, LICENSE, README khung, `CLAUDE.md`, `.claude/settings.json`, `scripts/verify-assumptions.sh` chép nguyên từ bản đi kèm đặc tả | `make check` xanh trên CI ở bốn nền tảng; `sqd version` in phiên bản gắn qua ldflags |
| M1 Nền tảng | `xdg` (gồm chuẩn hóa đường dẫn); `msg` với đủ danh mục mã lỗi và chuỗi; `ui` với ba chế độ output, thứ tự bật màu, `Confirm`, `ConfirmTyped`, `Plan`, `JSON`; `state` với `WriteAtomic`, `Manifest`, `Lock` và nhật ký ý định (INV-7) | Test dạng bảng cho `ColorEnabled` phủ đủ năm điều kiện; test luật văn phong cho mọi chuỗi; hai tiến trình tranh khóa thì một bên nhận `state.locked` |
| M2 Hồ sơ | `profile`: `Load`, mọi quy tắc kiểm, `WorkspaceFor`, `Model`, `AppendTable` | Mỗi quy tắc có ít nhất một test chấp nhận và một test từ chối; `AppendTable` giữ nguyên chú thích; so khớp đúng với đường dẫn khác hoa thường trên macOS và đường dẫn qua liên kết |
| M3 Shim và workspace | `workspace` dựng biến môi trường; `shim` với sáu bước, chống đệ quy và tự giải nén plugin; launcher qua processWrapper; hook `guard-workspace` và lệnh `internal hook` (INV-10, ADR-0017); lệnh which và statusline; lệnh `env`, `run`, `workspace list`, `workspace show` | Mọi kịch bản nhóm `shim`, `env`, `run`, `which`; shim đạt ngân sách ở mục Tính đúng đắn và hiệu năng |
| M4 Bí mật | `secret`: bốn backend, kiểu `Value` tự che; `secret check`, `internal secret-resolve` | `secret_check_never_prints_values.txtar`; `secret-resolve` từ chối khi stdout là terminal |
| M5 Adapter | `assets` (nhúng bằng `all:`), `compat` (nhúng `agents.toml`, `toolchains.toml`), `agent/claude`, `agent/codex`: `Detect`, `Env`, `Plan`, `Login`, `Status`; sinh `hooks.json` từ mẫu; `sqd version` đủ khoảng phiên bản agent, lệnh cập nhật theo cách cài và `--json` | `TestAssets_IncludesPluginManifest`; `Plan` của mỗi adapter khớp các mẫu cấu hình trong đặc tả; `sqd version --json` đúng phần `data` |
| M6 Sync | Gộp các `Plan`, sinh file tầng workspace, dọn dẹp theo manifest, thứ tự `Apply`, gộp khóa `settings.json`, tạo liên kết shim, `--dry-run`, khóa tiến trình | Mọi kịch bản nhóm `sync` |
| M7 Hook | Thêm vào `internal/hook` có sẵn `guard-workspace`: `guard-bash` dùng `mvdan.cc/sh`; `gate-typecheck` với nhóm tiến trình và timeout | Test dạng bảng cho `guard-bash` gồm các dạng né mẫu; fuzz target chạy sạch; bộ eval của plugin lõi đạt ngưỡng 0.8; hook đạt ngân sách ở mục Tính đúng đắn và hiệu năng |
| M8 Doctor | Mọi kiểm tra ở mục Kiểm chứng của hai adapter, shim và mục Hành vi hệ thống | Mọi kịch bản nhóm `doctor` |
| M9 Lệnh quản lý | `init`, `account add/login/logout/purge` (kiểm `identity`), `workspace add`, `profile pull/status/path`, `ide vscode`; sinh `schema/squadrn.schema.json` từ kiểu Go và kiểm khớp trong CI | Mọi kịch bản nhóm `init`, `account`, `workspace`, `profile` |
| M10 Phát hành | `self uninstall`, `install.sh`, `.goreleaser.yaml` bổ sung archives, checksum, ký cosign, SBOM, release và Homebrew tap, `release.yml` | `uninstall_restores_home`; trình cài từ chối checksum sai và chữ ký sai trong test với máy chủ giả; `goreleaser release --snapshot --clean --skip=sign` (`make snapshot`) chạy được (ADR-0025) |
| M11 Đối chiếu docs | `tools/docscheck`, `docs-check.yml` | Với trang docs giả, phát hiện đúng `same`, `changed`, `missing` |
| M12 Tài liệu | README, `docs/` tiếng Anh, `docs/reference/`, SECURITY.md, CONTRIBUTING.md (gồm mục Git của AGENTS.md), ADR 0001 đến 0008, dịch chú thích của `scripts/verify-assumptions.sh` sang tiếng Anh | Mỗi mã lỗi có một mục trong hướng dẫn khắc phục sự cố; `make docs` không tạo diff |

### Định nghĩa "xong" cho mọi mốc

- `make check` xanh; không có `//nolint` thiếu lý do.
- Mọi chuỗi hiển thị đi qua `msg`; mọi lỗi có mã trong danh mục.
- Không giá trị bí mật nào trong output, log hay file sinh ra; có test chứng minh với mốc chạm tới bí mật.
- Hành vi mới có test mới; test chứng minh một bất biến ghi mã `INV-n` của nó.
- Package trong danh sách độ phủ đạt ngưỡng; parser hoặc bộ xử lý đầu vào mới có fuzz target.
- Benchmark đường nóng không chậm quá 20% so với nhánh chính.
- Lệnh hoặc cờ mới có tài liệu tham chiếu cập nhật.
- Không thêm phụ thuộc ngoài bảng Phụ thuộc khi chưa có ADR.
- Mô tả PR ghi lại việc đã làm, việc còn lại, quyết định nội bộ và bằng chứng kiểm chứng.

Sau M10, toàn bộ mục Việc cần xác minh phải chạy trên Fedora và Mac mini trước khi gắn tag `v0.1.0`.

### Sau bản 1.0

Các hướng dưới đây không thuộc phạm vi 1.0 nhưng thiết kế đã chừa chỗ, để làm sau không phải sửa phần lõi:

- **Agent mới** (Gemini CLI, Grok Build): một package mới cài giao diện `Adapter`, thêm shim cùng tên, thêm mục vào `tools/docscheck/docs.toml` và test hợp đồng.
- **Gói hệ điều hành** `rpm` và `deb` sinh bằng GoReleaser để cài qua `dnf` hoặc `apt` (Homebrew đã có từ 1.0).
- **Nhật ký sự kiện cục bộ**, chỉ bật khi người dùng chọn, để đo số lần gate và guard chặn.
- **Đo mức dùng tự động** từ số liệu agent tự xuất, nếu docs xác nhận cơ chế (ví dụ OpenTelemetry).
- **`sqd doctor --fix`:** sửa tự động những lỗi an toàn để sửa, như quyền thư mục account hay thứ tự PATH, sau khi in kế hoạch và hỏi.

## Cách dùng đặc tả với Claude Code

Đặc tả đi vào repo dưới dạng file, không dán cả tài liệu vào prompt: dán vào prompt làm phình context ở mọi lượt, còn file trong repo thì agent chỉ đọc đúng phần cần cho từng việc.

### Chuẩn bị

1. Xuất tài liệu này ra Markdown và lưu vào repo tại `docs/spec.md`.
2. Tạo `AGENTS.md` ở gốc repo theo mẫu dưới, để Claude Code và Codex đọc chung một file, và `CLAUDE.md` chỉ có dòng `@AGENTS.md` ([Memory](https://code.claude.com/docs/en/memory.md), "Share one file with other coding tools"). Giữ file ngắn và không import cả đặc tả, vì file được nạp ở mọi lượt.
3. Tạo `.claude/settings.json` đặt `attribution` thành `{"commit": "", "pr": "", "sessionUrl": false}`, để Claude Code không thêm dòng attribution vào commit và PR ([Settings reference](https://code.claude.com/docs/en/settings-reference.md#attribution)).
4. Commit các file trên trước khi bắt đầu M0.

### Mẫu `AGENTS.md` cho repo `squadrn-cli`

```markdown
# squadrn-cli

Go CLI that binds project directories to Claude Code and Codex accounts (short command: sqd).
The design spec is docs/spec.md. It is the default for every decision, not a cage.

## Commands
- make check   # gofmt, vet, golangci-lint, govulncheck, tests; must pass before any task is done
- make test    # go test -race -parallel 16 ./..., including testscript
- make build   # goreleaser snapshot for four targets

## Rules
- Work one milestone at a time, in the order of the "Kế hoạch triển khai" section of docs/spec.md.
- Read only the spec sections the current milestone needs.
- Every user-visible string lives in internal/msg; every error has a code from the error catalog.
- Follow the naming table in "Quy ước đặt tên trong mã nguồn".
- When compacting, keep the list of modified files and the test commands.
- Check facts about Claude models, the Claude API and Claude Code against https://platform.claude.com/llms.txt
  and https://code.claude.com/docs/llms.txt (open each page's .md form), not against memory.

## Git
- Branch: `<type>/<topic>` with a Conventional Commits type, e.g. `feat/foundation`, `fix/shim-recursion`.
- Commit subject: `type(scope): summary`, imperative, at most 72 characters, no trailing period.
- No milestone ids (`m1`, `(M0)`) in branch names, commit messages or PR titles and bodies.
- No AI attribution: no `Co-Authored-By` trailer for an assistant, no "Generated with" line, and no
  mention of the coding assistant or its files. `.claude/settings.json` turns Claude Code's attribution off.
- One branch and one PR per milestone; never push to main.

## When the spec is wrong, incomplete or outdated
Prefer the better solution, and classify every departure from the spec:
- Decide and record: internal details with no observable change (internal structure, algorithms,
  extra tests, performance, fixing a wrong example in the spec). Note each one in the PR description.
- Propose and wait: anything a user or a script can observe (commands, flags, output, JSON,
  error codes, file formats, profile rules), new dependencies, package boundaries, new features.
  Give the reason and the trade-off, then stop for approval. Record approved changes as an ADR in docs/adr/.
- Never, whatever the reason: read or copy agent credentials, intermediate sign-in, call model APIs
  with subscription tokens, print or log or store secret values, write files into user repositories,
  add telemetry, weaken checksum or signature checks, break an INV-n invariant.
- Current official Claude Code and Codex docs outrank the spec on how those agents behave.
  Cite the page and section, follow the docs, and list the spec sections to update.
```

### Prompt cho từng mốc

Thay `M2` và danh sách mục bằng mốc đang làm:

```text
Read docs/spec.md: the M2 row of "Kế hoạch triển khai", plus the sections it depends on:
"Hợp đồng mã nguồn", "Mô hình dữ liệu", "Danh mục mã lỗi", "Chuỗi thông điệp".

Implement milestone M2 exactly as specified.
1. Start in plan mode. List the files you will create or change and the tests you will write. Wait for my approval.
2. Write the tests first, then the code.
3. Run make check until it passes.
4. For each M2 acceptance criterion, show the evidence: test names and their output.
5. Put the decisions and the evidence in the PR description.

If anything in the spec is unclear or looks wrong, stop and ask instead of guessing.
```

### Nhịp làm việc

- Mỗi mốc một phiên mới và một nhánh, đặt tên như `feat/profile` (không gắn mã mốc); dùng worktree nếu làm song song hai mốc độc lập. PR merge bằng squash; tiêu đề PR theo Conventional Commits và thành tiêu đề commit trên `main`.
- Trước khi commit, chạy `/code-review` trên thay đổi của nhánh. Với các mốc nhạy cảm (M4 bí mật, M6 sync, M7 hook, M10 phát hành), thêm review chéo bằng Codex profile `review`.
- Khi agent hỏi về chỗ đặc tả chưa rõ: trả lời, cập nhật tài liệu này, rồi xuất lại `docs/spec.md`, để đặc tả luôn là nguồn sự thật duy nhất.

## Tài liệu người dùng

| File | Nội dung |
| --- | --- |
| `README.md` | Giới thiệu một đoạn, cài bằng script hoặc Homebrew, khởi đầu trong năm phút, giới hạn với IDE, dòng ghi công cụ độc lập |
| `docs/getting-started.md` | Từ máy trắng tới workspace đầu tiên: cài, `init`, thêm account, đăng nhập, `sync`, `doctor` |
| `docs/profile.md` | Viết `squadrn.toml`: account, workspace, bậc, gate, tham chiếu bí mật |
| `docs/troubleshooting.md` | Một mục cho mỗi mã lỗi: nguyên nhân, cách sửa, lệnh kiểm tra lại |
| `docs/reference/` | Tham chiếu lệnh sinh tự động từ cobra |
| `docs/adr/` | Ghi chú quyết định kiến trúc |
| `SECURITY.md` | Báo lỗ hổng qua GitHub Security Advisories, phạm vi, thời gian phản hồi |
| `CONTRIBUTING.md` | Dựng môi trường phát triển, quy ước đặt tên, quy trình PR, mẫu issue kèm `sqd doctor --json` |
| `CHANGELOG.md` | Trỏ tới GitHub Releases; release notes sinh từ Conventional Commits khi phát hành, phần đầu do `tools/releasenotes` viết (ADR-0028) |

## Lộ trình phát hành

Mốc không gắn ngày; mỗi mốc chỉ bắt đầu khi cổng trước nó đạt.

&#91;embedded content: lộ trình · 4 mốc, 3 cổng\]

Việc của spike 0.0, chỉ bắt đầu sau khi thiết kế này được duyệt:

- [ ] Dựng khung Go, build bốn đích bằng GoReleaser ở chế độ snapshot; chạy trên Fedora 44 và Mac mini Intel; đo kích thước, thời gian khởi động và độ trễ shim
- [ ] Đăng nhập hai account Claude; trong hai workspace, `claude auth status` qua shim báo đúng account
- [ ] Trong workspace, `claude plugin list --json` thấy `squadrn-core@inline`; `guard-bash` chặn được một lệnh thử
- [ ] Shim tìm đúng binary thật khi Claude Code cài bằng installer gốc và bằng Homebrew
- [ ] Codex: xác nhận thư mục custom agent và hành vi `codex login status`
- [ ] Chạy danh sách kiểm tra tên trên máy thật; tạo repo `squadrn-cli` và `squadrn-profile`

## Rủi ro và quyết định mở

Rủi ro lớn nhất không nằm ở mã mà ở việc nhà cung cấp đổi hành vi hoặc điều khoản; thiết kế giảm rủi ro này bằng cách chỉ dựa vào tính năng có docs, ghi rõ từng phụ thuộc, và không chạm credentials.

| Rủi ro | Khả năng | Ảnh hưởng | Biện pháp |
| --- | --- | --- | --- |
| Nhà cung cấp đổi hành vi một phụ thuộc | Cao trong một năm | Trung bình | `tools/docscheck` hằng tuần, `internal/compat/agents.toml` |
| Điều khoản về OAuth hoặc tự động hóa thay đổi | Thấp đến trung bình | Cao | Chỉ khởi chạy binary gốc, không chạm credentials |
| `CLAUDE_CODE_PLUGIN_DIRS` đổi hành vi hoặc bị quản trị viên tắt | Thấp | Cao | Dự phòng: shim truyền `--plugin-dir`; `doctor` phát hiện plugin không nạp |
| Shim bị vượt qua (IDE dùng binary riêng, gọi bằng đường dẫn tuyệt đối) | Trung bình | Trung bình | `doctor` kiểm PATH; README hướng dẫn IDE; `SQUADRN_DISABLE` là lối thoát có chủ đích |
| Agent tự cập nhật làm đổi vị trí binary | Trung bình | Thấp | Shim tìm binary thật ở mỗi lần chạy, không lưu đường dẫn |
| Lệnh `sqd` trùng công cụ khác trên máy người dùng | Trung bình | Thấp | Cài cả `squadrn`; trình cài và `doctor` cảnh báo |
| Người duy trì chưa quen Go | Trung bình | Trung bình | Ngôn ngữ nhỏ, thư viện chuẩn rộng; review mã bằng agent ngay trong workflow này |
| Gánh nặng hỗ trợ khi công khai | Cao | Trung bình | Mẫu issue bắt buộc kèm `sqd doctor --json`; Discussions cho câu hỏi; hướng dẫn khắc phục sự cố theo mã lỗi |

Các quyết định từng mở đã được chốt ở mục Quyết định mặc định; chủ dự án đổi được bằng một ADR mới.

## Việc cần xác minh

Mọi giả định chưa được docs chính thức hoặc máy thật xác nhận được gom về đây, mỗi mục có cách xác minh và mục liên quan. Ngày 2026-12-02, những gì không cần đăng nhập đã được chạy trong một máy Linux x86\_64 với Claude Code 2.1.334, codex-cli 0.173.0 và Go 1.24.7; dòng nào đã có kết quả ghi "Đã kiểm". Phần còn lại cần máy thật và tài khoản thật: script `scripts/verify-assumptions.sh` trong repo chạy chúng trên Fedora 44 và Mac mini, mặc định không tiêu token (bước mở phiên chỉ chạy khi có `--with-session`), không đọc file credentials, và ghi kết quả vào `docs/verification.md`.

| Giả định | Cách xác minh | Mục |
| --- | --- | --- |
| Shim tìm đúng binary thật khi Claude Code cài bằng installer gốc và bằng Homebrew, kể cả sau khi Claude Code tự cập nhật | Cài cả hai cách, chạy `claude` qua shim, kiểm `claude --version` và tiến trình thật | Shim |
| Claude Code và Codex chạy bình thường khi được gọi qua liên kết có tên `claude`, `codex` | Chạy qua shim, dùng `/status` của Claude và `codex login status` | Shim |
| `~/.claude/CLAUDE.md` và `~/.claude/rules/` vẫn được nạp như file của thư mục tổ tiên khi đặt `CLAUDE_CONFIG_DIR`, và `claudeMdExcludes` chặn được | Đặt một dòng đánh dấu trong `~/.claude/CLAUDE.md`, mở workspace, kiểm `/context` trước và sau khi `sync` | Adapter Claude Code |
| Hook chạy được khi Claude Code mở từ terminal tích hợp của IDE | Mở terminal trong VS Code trên macOS, chạy `claude` qua shim, thử một lệnh mà `guard-bash` phải chặn | Adapter Claude Code |
| Sandbox không làm hỏng `pnpm install` và Docker | Thử trên Fedora 44 và macOS Intel với `allowedDomains` mặc định | Cấu hình nền Claude |
| Plugin nạp qua biến môi trường vẫn hoạt động với `--setting-sources user` | Chạy `sqd run claude -- -p ...` trong workspace, thử một lệnh `guard-bash` phải chặn | Làn tự động |
| Keyring của Codex có tách theo `CODEX_HOME` không | Đăng nhập hai `CODEX_HOME` với `keyring`, đăng xuất một, kiểm `codex login status` ở cả hai | Adapter Codex |
| Thư mục custom agent là `$CODEX_HOME/agents/` | Tạo agent, kiểm trong Codex | Adapter Codex |
| `codex login status` không gọi model và thoát mã khác 0 khi chưa đăng nhập | Chạy ở account chưa đăng nhập | Adapter Codex |
| `codex login status` báo gì khi Codex xác thực bằng WIF (`OPENAI_FEDERATION_RULE_ID`, `OPENAI_IDENTITY_TOKEN_FILE`) | Chạy trong job CI có federation rule, ghi lại output và mã thoát | `sqd account login` |
| Mạng giới hạn theo tên miền đủ cho `pnpm install` | Bật `network_access` và `network_proxy` với registry npm | Cấu hình nền Codex |
| Sandbox của Codex trên Linux cần gói hay tính năng nhân nào | Đọc docs Sandboxing của Codex, thử `workspace-write` trên Fedora 44 | Cấu hình nền Codex |
| Điều khoản OpenAI cho gói ChatGPT trong script | Đọc điều khoản hiện hành | Làn tự động |
| Binary darwin build chéo từ Linux chạy được trên macOS Apple Silicon | Bước chạy thử binary trên runner macOS arm64 trong CI | Tính di động |
| Kích thước và thời gian khởi động binary Go | Đo trong spike | Công nghệ |
| Tên khóa cấu hình Homebrew hiện hành trong GoReleaser | Đọc docs GoReleaser | Phát hành |
| Không trùng tên trên máy thật | `command -v`, `brew search`, `dnf search`, `npm view` | Tên và quy ước |
| File nạp bằng --settings gộp permissions.allow và sandbox.network.allowedDomains với settings của account, không thay thế | Chạy qua shim với một quy tắc chỉ có ở tầng workspace và một chỉ có ở tầng account, kiểm cả hai còn hiệu lực bằng /permissions | Cấu hình agent theo workspace |
| Codex nhận cờ -c model=... để ghi đè model cho một phiên | Đã kiểm: codex-cli 0.173.0 nhận -c key=value ở trước và sau mọi lệnh con. Còn lại: chạy qua shim rồi kiểm model trong phiên | Cấu hình agent theo workspace |
| claude plugin eval chạy được với plugin có hook gọi binary ngoài, và ngưỡng 0.8 thực tế với bốn ca | Chạy make eval lần đầu, đọc báo cáo, chỉnh ngưỡng bằng ADR nếu cần | Đánh giá cấu hình agent |
| Thứ tự ưu tiên nguồn xác thực của Claude Code, và việc đặt ANTHROPIC\_CONFIG\_DIR theo account tách được profile của ant auth login và đăng nhập Console không API key | Đã kiểm thứ tự trong docs Authentication và WIF reference (mục Shim). Còn lại: chạy claude auth status với hai ANTHROPIC\_CONFIG\_DIR khác nhau, mỗi thư mục có một profile, so trường authMethod; thử claude -p trong một job GitHub Actions dùng WIF | Làn tự động, Shim |
| Gói Pro hiện có Opus hay Fable trong Claude Code không, để đặt bậc deep của gói Pro. Model configuration nói `default` của Pro là Opus 5.5, Error reference vẫn có lỗi "Claude Opus is not available with the Claude Pro plan"; hồ sơ không chặn Opus trên Pro cho tới khi có kết quả (ADR-0013) | Đăng nhập account Pro, mở /model, ghi lại danh sách model | Mô hình dữ liệu |
| Launcher qua processWrapper bọc được phiên agent view dispatch bằng @\<repo> | Đã kiểm trên 2.1.337 (`docs/verification.md` mục 7): launcher được gọi cho background service (thư mục làm việc `$HOME`) và cho tiến trình spare (thư mục spare trong `/tmp`), không bao giờ với thư mục của phiên, nên không từ chối được phiên vào workspace khác. INV-10 chuyển sang hook `guard-workspace` (ADR-0016) | Launcher |
| crossSessionInbound = accept trong file --settings ghi đè được giá trị refuse ở tầng account | Hai phiên trong workspace có cross\_session = true nhắn cho nhau được; phiên ở workspace khác không nhận | Launcher |
| Setting claudeCode.claudeProcessWrapper của extension VS Code tồn tại và nhận đường dẫn tới shim; file khóa IDE nằm ở $CLAUDE\_CONFIG\_DIR/ide còn plugin IDE tìm ở \~/.claude/ide (theo tài liệu cộng đồng) | Đọc settings của extension; mở VS Code trong workspace, chạy /ide và kiểm xem diff | sqd ide, sync |
| claude auth status có trường email và tên tổ chức khi account đăng nhập bằng claude.ai | Docs ([CLI reference](https://code.claude.com/docs/en/cli-reference)) không nêu tên trường nào của JSON này, nên trường nào cũng phải kiểm trên máy thật. Đã kiểm một phần: lệnh in JSON theo mặc định và có cờ --text; với token dài hạn, JSON chỉ có loggedIn, authMethod, apiProvider, configDirectory, loginExpiresAt, không có email. Còn lại: chạy ở account đăng nhập claude.ai, ghi tên các trường của cả hai dạng; nếu không có email thì ghim identity bằng dạng --text hoặc bỏ kiểm identity | Ghim identity |
| advisorModel, effortLevel và env CLAUDE\_CODE\_EXPERIMENTAL\_CODE\_MODE có hiệu lực khi đặt trong file nạp bằng --settings | Đặt từng khóa trong tầng workspace, mở phiên qua shim, kiểm /status và dòng thông báo của Code Mode | Cấu hình agent theo workspace |
| Lệnh con nào của claude và codex không mở phiên, và chúng nhận --settings, --setting-sources, -c ở vị trí nào | Đã kiểm trên Claude Code 2.1.334 và codex-cli 0.173.0; kết quả và danh sách ở bước 5 của mục Shim. Script kiểm chứng lặp lại phép thử với mọi bản mới bằng --help, không mở phiên | Shim |
| Đường dẫn squadrn trên PATH sau brew install và brew upgrade vẫn trỏ tới binary mới, còn đường dẫn đã giải liên kết thì đổi | Đã kiểm trên Linux với liên kết kiểu Homebrew: os.Executable trả đường dẫn trong Cellar, đường dẫn này mất sau khi đổi phiên bản; exec.LookPath trả đường dẫn ổn định. Còn lại: lặp lại trên Mac mini trước và sau brew upgrade, vì os.Executable trên macOS có thể không giải liên kết | Sync, launcher, hook |
| Trên Linux, luật Read(.env\*) không chặn lệnh shell trong sandbox đọc file đó | Đã thấy claude doctor 2.1.334 cảnh báo mẫu glob trong sandbox không được hỗ trợ đầy đủ trên Linux. Còn lại: trên Fedora, yêu cầu agent chạy cat .env, kiểm guard-bash chặn | Bảo mật, guard-bash |
| Mỗi CLAUDE\_CONFIG\_DIR có supervisor phiên nền riêng, dừng được bằng claude daemon stop --any | Đã kiểm trên 2.1.334: claude daemon status cho thư mục socket khác nhau với mỗi CLAUDE\_CONFIG\_DIR; daemon stop có cờ --any và --keep-workers | self uninstall, Launcher |
| claude doctor không báo khóa lạ trong settings.json, nên squadrn phải tự kiểm tên khóa nó ghi | Đã kiểm trên 2.1.334: một khóa không tồn tại trong settings.json của account không sinh lỗi hay cảnh báo. Danh sách khóa hợp lệ vì vậy nằm trong internal/compat/agents.toml và được docscheck theo dõi | Adapter Claude Code |
| Background service khởi động từ phiên đầu tiên thừa kế `SQUADRN_WORKSPACE` của phiên đó; phiên nền sau đó dispatch vào workspace khác dùng chung account bị launcher từ chối | Mở `claude` ở workspace acme, rồi `claude --bg` ở workspace shared cùng account; kiểm phiên nền có chạy và launcher có từ chối không | Launcher |
| Thư mục làm việc launcher thấy khi agent view dispatch bằng `@<repo>` là thư mục của repo đích | Dispatch từ agent view, ghi lại `pwd` qua một launcher thử | Launcher |
| Agent lồng không được workspace cho phép (ví dụ codex gọi từ phiên Claude trong workspace chỉ có Claude) chạy với account mặc định vì `SQUADRN_SHIM_DEPTH` đã có | Trong phiên Claude ở workspace home, chạy `codex login status` | Shim |
| `CLAUDE_CODE_PLUGIN_DIRS` nhận nhiều thư mục ngăn bằng `:` và thư mục chứa nhiều plugin trên bản tối thiểu | Đã kiểm trên 2.1.337 với account thử chưa đăng nhập: thư mục của squadrn và một thư mục plugin của người dùng ngăn bằng `:` đều được nạp (log debug `Loaded 2 directory-loaded plugins`). Còn lại: lặp lại trên bản tối thiểu khi mốc adapter đặt khoảng phiên bản | Shim |
| `unshare -n` cần `sudo` trên runner Ubuntu 24.04 (AppArmor chặn user namespace không đặc quyền) | Xem job `no-network` của CI | Kiểm thử và CI |
| Shim đạt ngân sách trên Linux và macOS arm64 khi đo từ lúc sinh tiến trình tới `exec` | Đã đo bằng `make latency`, 500 lần: macOS amd64 shim thêm 7,3 ms, hook 9,1 ms; Linux amd64 (Docker) shim thêm 4,5 ms, hook 5,2 ms; macOS arm64 (job `latency` của CI) shim thêm 5,2 ms, hook 7,6 ms; đều ở trung vị | Ngân sách hiệu năng |
| Hook `UserPromptSubmit` của plugin lõi chạy trong phiên nền và phiên agent view, và chặn được prompt đầu tiên truyền qua `claude --bg "<prompt>"` | Đã kiểm trên 2.1.337 với account thử chưa đăng nhập và API trỏ vào cổng đóng (ADR-0017): `claude -p` và phiên `claude --bg` dispatch sang thư mục workspace khác (chạy trong spare của service khởi động từ workspace đầu) đều bị chặn trước mọi request, hiện lý do `launch.wrong_workspace`; trong workspace của phiên thì prompt đi qua. Còn lại: dispatch bằng `@<repo>` từ giao diện agent view | Launcher |
| `claude doctor` trong thư mục account mới báo `Config install method: unknown` kèm cảnh báo; tự cập nhật của Claude Code có phụ thuộc giá trị này không | Đã thấy trên 2.1.337 (`docs/verification.md` mục 1). Còn lại: theo dõi một lần tự cập nhật trong account do squadrn tạo | Adapter Claude Code |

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
