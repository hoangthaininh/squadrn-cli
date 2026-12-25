# Kế hoạch

Một phần của [đặc tả squadrn-cli](../spec.md).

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
