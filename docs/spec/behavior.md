# Hành vi hệ thống

Một phần của [đặc tả squadrn-cli](../spec.md).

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
| INV-1 Cách ly | Với mọi thư mục `d` thuộc workspace `W` và agent `a` có khóa trong `W`, tiến trình `a` khởi chạy qua shim từ `d` nhận thư mục cấu hình của đúng account `W.a`: account `sqd use` chọn trên máy này khi nó còn trong pool `W.a` (với `least-used`, tới khi account đó hết hạn mức, ADR-0063); không thì, với `pick = "least-used"` và agent Claude, account đầu tiên theo quy tắc xếp hạng của ADR-0046 và ADR-0063 trên số đo và thời điểm đọc một lần khi shim nạp hồ sơ, nên cùng số đo cùng thời điểm cho cùng account; còn lại là account mặc định của pool (ADR-0039). Ngoài mọi workspace, môi trường không bị thay đổi, trừ một ngoại lệ: trên máy có account nhận `~/.claude` (ADR-0079), `claude agents` khi `CLAUDE_CONFIG_DIR` không đặt được thêm `CLAUDE_CODE_PLUGIN_DIRS`. Với account đó, "đúng thư mục cấu hình" là `CLAUDE_CONFIG_DIR` không đặt. | Kịch bản nhóm `shim`; fuzz chuẩn hóa đường dẫn |
| INV-2 Duy nhất | Mỗi thư mục được giải về đúng một workspace: workspace có thư mục là tiền tố dài nhất của nó. Kết quả không phụ thuộc thứ tự khai báo trong hồ sơ. | Test tính chất: hoán vị thứ tự các bảng và lồng ngẫu nhiên, kết quả giải không đổi |
| INV-3 Lũy đẳng | `sync` chạy lần hai ngay sau lần một cho kế hoạch rỗng. | `sync_idempotent.txtar` |
| INV-4 Tất định | Kế hoạch chỉ phụ thuộc hồ sơ, manifest, trạng thái file, phiên bản binary và mục Commands trong `--help` của agent; cùng đầu vào cho cùng kế hoạch, sắp theo thứ tự `Apply` rồi theo đường dẫn (ADR-0021). | Lập kế hoạch hai lần, và từ hồ sơ đảo thứ tự bảng, so từng byte (`sync_dry_run.txtar`) |
| INV-5 Khả hồi | `self uninstall` sau khi cài trả mọi đường dẫn được quản lý về trạng thái trước khi cài; thư mục rỗng squadrn tạo ra được để lại (ADR-0025). | `uninstall_restores_home.txtar` |
| INV-6 Kín bí mật | Không giá trị bí mật nào xuất hiện trong stdout, stderr, file do công cụ ghi, hay đối số tiến trình. Ngoại lệ duy nhất là stdout của `internal secret-resolve` khi stdout là pipe: đó là kênh trao key cho `apiKeyHelper` (ADR-0019). | Test quét output, file sinh ra, và `/proc/<pid>/cmdline` trên Linux |
| INV-7 An toàn khi sập | Dừng đột ngột ở bất kỳ điểm nào trong `Apply` để mỗi file ở đúng một trong hai trạng thái cũ hoặc mới; lần chạy ghi tiếp theo tự hoàn tất hoặc báo rõ. | Test tiêm lỗi tại từng bước của `Apply` |
| INV-8 Không đệ quy | Shim và launcher không bao giờ gọi lại chính chúng, kể cả khi agent được cài qua trình quản lý phiên bản. | `shim_no_recursion_with_version_manager.txtar` |
| INV-9 Không mạng | Shim, launcher, hook, `sync` và `doctor` không mở kết nối mạng. `sync` chạy `claude --help` và `codex --help`; cả hai chạy xong, thoát 0, khi mạng bị chặn (Claude Code 2.1.337, codex-cli 0.171.0, `sandbox-exec` chặn mạng trên macOS; ADR-0021). | Chạy test trong network namespace rỗng trên Linux CI (`unshare -n`) |
| INV-10 Không chạy chéo | Mọi tiến trình Claude Code khởi động trong thư mục thuộc workspace `W`, kể cả phiên nền, phiên agent view, Remote Control và teammate của agent team, chạy với cấu hình của chính `W`: thư mục cấu hình của một account trong pool `W.claude` và file tầng workspace của `W`. Account trong pool nhưng không phải account đang chọn vẫn được phép, để phiên mở trước khi `sqd use` đổi account không bị chặn (ADR-0039). Trường hợp ngược lại bị từ chối khởi động, kể cả khi hai workspace dùng chung một account. Phiên của account nhận `~/.claude` trong `W` mà không nêu `SQUADRN_WORKSPACE` là phiên không có file tầng workspace: `guard-workspace` chặn prompt với `launch.no_settings` (ADR-0079). | `launch_refuses_cross_workspace.txtar`, `guard_workspace_allows_pool_account.txtar`, test dạng bảng của `guard-workspace`, và thử thật với `claude --bg` trong thư mục của workspace khác cùng account (ADR-0016) |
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

- stdin đọc tối đa 1 MiB; input không phải JSON được xử lý như khi hook panic: `guard-bash`, `gate-typecheck`, `notify-limit`, `track-session` và `note-peers` thoát 0, vì chặn nhầm mọi lệnh khi Claude Code đổi định dạng là lỗi nặng hơn, còn `guard-workspace`, vốn đóng khi lỗi, chặn kèm lý do `hook.bad_input` (ADR-0029). Input quá cỡ cũng vậy, trừ với `guard-bash`: nó chặn với lý do không kiểm được, như lệnh quá dài, để một lệnh độn thêm hơn 1 MiB không lọt qua (ADR-0036);
- `guard-workspace` nhận event không có `cwd` thì kiểm thư mục hook đang chạy, là thư mục của phiên; không biết được thư mục nào thì chặn (ADR-0036);
- lệnh dài quá 64 KiB bị chặn với lý do không kiểm được, vì chi phí phân tích phải có giới hạn và lệnh hợp lệ hiếm khi dài như vậy;
- mỗi hook có thời hạn cứng qua `context`, độc lập với timeout của Claude Code: 3 giây cho `guard-bash`, 5 giây cho `guard-workspace`, `notify-limit`, `track-session` và `note-peers`, thời hạn của lệnh gate cho `gate-typecheck`; `guard-bash` hết hạn thì chặn với lý do không kiểm được, như lệnh quá dài;
- điều hook cho qua nhưng đáng ghi lại (phần lệnh không phân tích được, gate hết hạn hay không chạy được) in ra stderr thành dòng `info:` khi `SQUADRN_LOG_LEVEL` là `info` hoặc `debug`; hook không ghi file nào (ADR-0022).

Giá trị đến từ người dùng, hồ sơ kéo về từ remote hay hệ thống file (tên account, đường dẫn, tham chiếu bí mật, đối số dòng lệnh) không bao giờ được in thô ra terminal: `msg` thay ký tự điều khiển C0 và C1, DEL, UTF-8 hỏng và ký tự đổi chiều văn bản (U+202A đến U+202E, U+2066 đến U+2069) bằng dạng thoát nhìn thấy được (`\n`, `\x1b`, `\u202e`), để một giá trị không thể xóa màn hình, đổi tiêu đề cửa sổ hay giả thêm một dòng `error:` (ADR-0011).

Kiểm bằng fuzz của thư viện chuẩn (`go test -fuzz`): `FuzzGuardBash`, `FuzzHookInput`, `FuzzProfileLoad`, `FuzzCanonicalPath`, `FuzzEscape`, `FuzzPlanRemoval`, `FuzzTOMLDoc`. Corpus nằm trong `testdata/fuzz/<Target>/` của package chứa target, nơi `go test` tự đọc lại; CI chạy mỗi target 60 giây hằng đêm, và mọi đầu vào gây lỗi được thêm vào corpus.

### Ngân sách hiệu năng

| Đường | Ngân sách | Ràng buộc thiết kế |
| --- | --- | --- |
| Shim, trước khi `exec` | Trung vị dưới 10 ms, p99 dưới 25 ms | Không tiến trình con, không mạng; chỉ đọc bản chụp `squadrn.toml` đã duyệt và `config.toml`, không đọc manifest, không chạy git. Không áp dụng cho account `oauth-token`, vì shim chạy thêm backend bí mật (ADR-0078) |
| `guard-bash` | Trung vị dưới 10 ms | Không tiến trình con; phân tích lệnh một lần |
| Lệnh chỉ đọc | Dưới 150 ms | Không mạng |
| `doctor` | Dưới 3 giây khi không có mạng | Các kiểm tra độc lập chạy song song, mỗi tiến trình con có timeout |

`BenchmarkShimResolve` và `BenchmarkGuardBash` chạy trong CI và được so với nhánh chính bằng `benchstat`; chậm hơn 20% thì CI báo đỏ.

### Độ phủ test

Tối thiểu 85% dòng lệnh cho `xdg`, `profile`, `shim`, `hook`, `state`, `secret`; tối thiểu 75% toàn dự án. Mọi test chạy với `-race`.
