# Phát hành và bảo mật

Một phần của [đặc tả squadrn-cli](../spec.md).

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
| Lẫn danh tính giữa workspace | Việc chạy và tính tiền vào sai account | Shim giải account lúc chạy theo đường dẫn đã chuẩn hóa; test cho hai workspace song song |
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

## Nâng cấp và tương thích

- **Schema hồ sơ:** `schema` là số nguyên. Binary đọc được schema hiện tại và schema liền trước; gặp schema mới hơn thì dừng và yêu cầu cập nhật binary. Chuyển đổi schema là lệnh riêng có `--dry-run`, không bao giờ tự sửa hồ sơ.
- **Khóa trong `settings.json`:** manifest ghi đường dẫn khóa và hash giá trị lần ghi trước. Khi `sync`, khóa có giá trị khác hash đó nghĩa là người dùng đã sửa: không ghi đè, chỉ cảnh báo. Khóa người dùng đặt trước khi squadrn ghi, với giá trị khác, cũng được giữ và cảnh báo; cùng giá trị thì không nhận về quản lý. Phần tử danh sách người dùng xóa không được thêm lại. Khi gỡ, chỉ xóa khóa còn đúng giá trị công cụ đã ghi, và object hay mảng trở thành rỗng vì việc gỡ đó. Khi phải ghi, file được viết lại với khóa sắp theo thứ tự, thụt lề 2 cách; sync không đổi khóa nào thì không chạm file (ADR-0021).
- **File do sync sinh nguyên** (`Explore.md`, file tầng workspace, `review.config.toml`, `explorer.toml`, `AGENTS.md` của account, skill chung): người dùng sửa thì lần sync sau sinh lại, sao lưu bản đã sửa và cảnh báo `apply.replaced`, vì file tầng workspace phải luôn chép khóa an toàn của account (ADR-0021).
- **Plugin lõi:** mỗi phiên bản binary có thư mục plugin riêng; shim luôn trỏ tới thư mục của phiên bản đang chạy và tự giải nén nếu chưa có. `sync` giữ bản liền trước để quay về được, dọn các bản cũ hơn.
- **Phiên bản agent:** mới hơn khoảng trong `internal/compat/agents.toml` nhưng dưới `ceiling` thì được chấp nhận; cũ hơn khoảng đó, từ `ceiling` trở lên hay không đọc được thì `doctor` cảnh báo và `sync` dừng trừ khi có `--force` (ADR-0032).
- **Phiên bản công cụ:** SemVer. Ở 0.x, thay đổi phá vỡ được phép kèm ghi chú nâng cấp; từ 1.0, giữ tương thích CLI, schema hồ sơ và định dạng `--json` trong cùng phiên bản chính.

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
