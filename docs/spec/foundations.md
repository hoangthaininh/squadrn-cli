# Nền tảng

Một phần của [đặc tả squadrn-cli](../spec.md).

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

- **Đúng account, đúng cấu hình theo thư mục:** mỗi workspace, thường là một dự án hay một nhóm dự án, có bối cảnh riêng: settings, quyền, chỉ dẫn, chính sách. Account là danh tính và người trả tiền, ghép tự do với workspace. squadrn không hứa tách dữ liệu giữa các workspace: agent chạy dưới quyền của người dùng, nên đọc được thư mục và account khác trong giới hạn quyền và sandbox của chính nó.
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
| Cấu hình riêng | Không bắt buộc | Luôn luôn |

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

Hệ quả cho mã: công cụ không đọc `.credentials.json` hay `auth.json`, không sao chép token giữa thư mục, không gọi endpoint model, không vá hay bọc lại binary agent. Ngoại lệ duy nhất là token của account `oauth-token`: người dùng tự tạo bằng `claude setup-token` và tự cất; squadrn đọc nó từ kho bí mật của chính họ và đặt vào môi trường của binary `claude` chính thức lúc khởi động, không tạo, không lưu, không gửi đi đâu (ADR-0078).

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
