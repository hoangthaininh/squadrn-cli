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

## Cách đọc đặc tả này

Đặc tả này là nguồn sự thật duy nhất để build `squadrn-cli`. Người hay agent build đọc theo bốn quy tắc:

- **Mục quy phạm, mặc định phải làm đúng:** Ràng buộc nền tảng, Kiến trúc tổng thể, Công nghệ và cấu trúc mã, Hợp đồng mã nguồn, Tên và quy ước, Mô hình dữ liệu, Hành vi hệ thống, Tính đúng đắn và hiệu năng, Đặc tả CLI, Đặc tả UX dòng lệnh, Luồng lệnh chi tiết, Adapter Claude Code, Nội dung plugin lõi, Adapter Codex, Làn tự động, Kho bí mật, Phát hành, Bảo mật, Theo dõi docs chính thức, Kiểm thử và CI, Nâng cấp và tương thích, Kế hoạch triển khai.
- **Mục tham khảo, giải thích lý do, không tạo yêu cầu mới:** Tóm tắt, Mục tiêu, Vận hành thực chiến, Lộ trình, Rủi ro, Rà soát theo vai trò, Phụ lục.
- **Đặc tả là mặc định, không phải giới hạn:** câu mô tả hành vi là yêu cầu mặc định ("lệnh dừng với mã 2" nghĩa là dừng với mã 2). Khi đặc tả sai, thiếu hoặc đã lỗi thời, người build được làm tốt hơn, theo ba nhóm: *tự quyết và ghi lại* với chi tiết nội bộ không đổi hành vi nhìn thấy được; *đề xuất và chờ duyệt* với mọi thứ người dùng hay script nhìn thấy (lệnh, cờ, output, JSON, mã lỗi, định dạng file, quy tắc hồ sơ), phụ thuộc mới, ranh giới package và tính năng mới, rồi ghi ADR trong `docs/adr/` sau khi được duyệt; *không bao giờ* vi phạm Ràng buộc nền tảng hay một bất biến `INV-n`. Docs chính thức hiện hành của Claude Code và Codex đứng trên đặc tả về hành vi của hai agent: làm theo docs, trích nguồn, và liệt kê mục đặc tả cần sửa.
- **Giả định chưa kiểm trên máy thật** nằm ở mục Việc cần xác minh. Mã dựa vào chúng phải có test hợp đồng và phải báo lỗi rõ khi giả định sai, không được âm thầm bỏ qua.

## Mục lục

Mỗi mục nằm trong đúng một file dưới `docs/spec/`. Mã, ADR và tài liệu trích dẫn một mục bằng tên của nó, nên tìm tên ở cột cuối rồi đọc file bên trái. Một test giữ bảng này khớp với các file.

| File | Nội dung | Mục |
| --- | --- | --- |
| [`spec/foundations.md`](spec/foundations.md) | Mục tiêu, ràng buộc và kiến trúc tổng thể | **Quyết định mặc định**<br>**Mục tiêu và tiêu chí thành công**: Mục tiêu; Account và workspace; Phi mục tiêu (bản 1.0); Tiêu chí thành công đo được<br>**Ràng buộc nền tảng**: Pháp lý và điều khoản; Bảo mật; Official-first và nguồn sự thật<br>**Kiến trúc tổng thể** |
| [`spec/code.md`](spec/code.md) | Cấu trúc package, thư viện, tên và quy ước | **Công nghệ và cấu trúc mã**: Yêu cầu quyết định lựa chọn; So sánh; Phụ thuộc; Cấu trúc mã; Giao diện adapter; Nguyên tắc viết mã; Quy ước đặt tên trong mã nguồn<br>**Tên và quy ước**: Ngữ pháp lệnh; Định danh, biến môi trường và file |
| [`spec/decisions.md`](spec/decisions.md) | Bảng tóm tắt mọi ADR | **Ghi chú quyết định (ADR)** |
| [`spec/contracts.md`](spec/contracts.md) | Kiểu và hàm công khai giữa các package | **Hợp đồng mã nguồn** |
| [`spec/data-model.md`](spec/data-model.md) | Hồ sơ, thư mục, shim, launcher, state | **Mô hình dữ liệu**: Cấu trúc thư mục; Hồ sơ: `squadrn.toml`; Cấu hình agent theo workspace; Thiết lập máy: `config.toml`; Shim: chọn account lúc agent khởi chạy; Launcher: chặn phiên chạy chéo workspace; Manifest và lockfile |
| [`spec/behavior.md`](spec/behavior.md) | Ghi an toàn, đồng thời, bất biến INV-n, hiệu năng | **Hành vi hệ thống**: Thứ tự ưu tiên cấu hình; Mạng và quyền riêng tư; Đồng thời; Nhật ký; Tiến trình con và tín hiệu; Tính di động macOS và Linux<br>**Tính đúng đắn và hiệu năng**: Bất biến; An toàn khi sập: nhật ký ý định; Shim: chống đệ quy và trình quản lý phiên bản; Đầu vào đối kháng; Ngân sách hiệu năng; Độ phủ test |
| [`spec/cli.md`](spec/cli.md) | Cây lệnh, JSON và trình tự của từng lệnh | **Đặc tả CLI**: Cây lệnh; Cờ toàn cục; Mã thoát<br>**Luồng lệnh chi tiết**: Nguyên tắc chung; `sqd init`; `sqd account add <agent> <tên>`; `sqd account login <tên>`; `sqd account token <tên>`; `sqd profile pull`; Các lệnh còn lại; Bảng lỗi của bốn lệnh |
| [`spec/cli-ux.md`](spec/cli-ux.md) | Bố cục output, màu, trợ giúp, câu hỏi | **Đặc tả UX dòng lệnh**: Nguyên tắc; Ba chế độ output; Hệ màu; Ký hiệu và nhãn; Bố cục; Mẫu output; Hỏi và xác nhận; Tiến trình; Trợ giúp; Hợp đồng JSON; Phần `data` theo lệnh |
| [`spec/messages.md`](spec/messages.md) | Danh mục mã lỗi và mọi chuỗi người dùng thấy | **Danh mục mã lỗi**<br>**Chuỗi thông điệp**<br>**Chuỗi thông điệp thường** |
| [`spec/claude.md`](spec/claude.md) | Adapter và nội dung plugin lõi, hook, skill | **Adapter Claude Code**: Cơ chế từ docs chính thức; Việc `sqd sync` làm với một tài khoản Claude; Cấu hình nền; Ma trận khai thác Claude Code; Điểm mở rộng và hợp đồng ổn định; Kiểm chứng<br>**Nội dung plugin lõi**: Mẫu `hooks.json`; Quy tắc của `guard-bash`; Review; Skill; Khóa `settings.json` do `sync` quản lý |
| [`spec/codex.md`](spec/codex.md) | Adapter, cấu hình và hook | **Adapter Codex**: Cơ chế từ docs chính thức; Việc `sqd sync` làm với một tài khoản Codex; Cấu hình nền; Mẫu cấu hình do `sync` sinh; Kiểm chứng |
| [`spec/operations.md`](spec/operations.md) | Làn tự động, bí mật, dùng hằng ngày | **Làn tự động**<br>**Kho bí mật**<br>**Vận hành thực chiến**: Playbook theo loại việc; Thói quen trong phiên; Đo hiệu quả |
| [`spec/release.md`](spec/release.md) | Cài, cập nhật, gỡ, chuỗi cung ứng, tương thích | **Phát hành, cài đặt, cập nhật, gỡ bỏ**: Build và phát hành; Cài đặt; Homebrew và cập nhật; Gỡ bỏ: `sqd self uninstall`; Ngân sách hiệu năng<br>**Bảo mật và chuỗi cung ứng**<br>**Nâng cấp và tương thích**<br>**Lộ trình phát hành** |
| [`spec/agent-docs.md`](spec/agent-docs.md) | Các mục docs chính thức được theo dõi và nguồn | **Theo dõi docs chính thức**<br>**Phụ lục: nguồn đã kiểm chứng** |
| [`spec/testing.md`](spec/testing.md) | Kiểm thử, workflow CI, việc cần xác minh | **Kiểm thử và CI**: Kịch bản test đầu cuối; Workflow CI; Đánh giá cấu hình agent; Makefile; Cấu hình linter<br>**Việc cần xác minh** |
| [`spec/plan.md`](spec/plan.md) | Mốc triển khai, cách build cùng agent, rủi ro | **Kế hoạch triển khai**: Định nghĩa "xong" cho mọi mốc; Sau bản 1.0<br>**Cách dùng đặc tả với Claude Code**: Chuẩn bị; Mẫu `AGENTS.md` cho repo `squadrn-cli`; Prompt cho từng mốc; Nhịp làm việc<br>**Tài liệu người dùng**<br>**Rủi ro và quyết định mở** |
| [`spec/review.md`](spec/review.md) | Rà soát theo vai trò; chỉ để tham khảo | **Rà soát theo vai trò**: Vòng rà soát 2: đặt tên, cấu trúc, logic; Vòng rà soát 3: đối chiếu docs chính thức; Vòng rà soát 4: chạy thật trên macOS và Linux; Vòng rà soát 5: cắt bỏ và chuẩn bị công khai; Vòng rà soát 6: tính đúng đắn, độ bền, hiệu năng, tầm quốc tế; Vòng rà soát 7: sức mạnh của cấu hình agent; Vòng rà soát 8: đối chiếu docs Claude Platform; Vòng rà soát 9: khai thác toàn bộ Claude Code; Vòng rà soát 10: account và workspace; Vòng rà soát 11: trace vòng đời người dùng; Vòng rà soát 12: kiểm trên máy và chốt mặc định |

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
