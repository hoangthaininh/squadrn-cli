# Kiểm thử

Một phần của [đặc tả squadrn-cli](../spec.md).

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
| Cấu hình truyền bằng `--settings` và `CLAUDE_CODE_PROCESS_WRAPPER` có hiệu lực với `~/.claude` của người dùng, cả ở phiên nền, mà không ghi gì vào đó | Đã kiểm trên Linux với 2.1.352 bằng `scripts/verify-assumptions.sh --with-background`. Còn lại: Keychain của macOS với account đã đăng nhập, Remote Control, một phiên gọi được model | ADR-0079 (đề xuất) |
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
| Background service khởi động từ phiên đầu tiên thừa kế `SQUADRN_WORKSPACE` của phiên đó; phiên nền sau đó dispatch vào workspace khác dùng chung account bị launcher từ chối | Đã kiểm trên 2.1.352: phiên sau mang `SQUADRN_WORKSPACE` của phiên đầu, và `guard-workspace`, không phải launcher, chặn prompt của nó. File tầng workspace nay tự nêu workspace trong `env`. Lặp lại bằng `scripts/verify-assumptions.sh --with-background` | Launcher |
| Thư mục làm việc launcher thấy khi agent view dispatch bằng `@<repo>` là thư mục của repo đích | Dispatch từ agent view, ghi lại `pwd` qua một launcher thử | Launcher |
| Agent lồng không được workspace cho phép (ví dụ codex gọi từ phiên Claude trong workspace chỉ có Claude) chạy với account mặc định vì `SQUADRN_SHIM_DEPTH` đã có | Trong phiên Claude ở workspace home, chạy `codex login status` | Shim |
| `CLAUDE_CODE_PLUGIN_DIRS` nhận nhiều thư mục ngăn bằng `:` và thư mục chứa nhiều plugin trên bản tối thiểu | Đã kiểm trên 2.1.337 với account thử chưa đăng nhập: thư mục của squadrn và một thư mục plugin của người dùng ngăn bằng `:` đều được nạp (log debug `Loaded 2 directory-loaded plugins`). Còn lại: lặp lại trên bản tối thiểu khi mốc adapter đặt khoảng phiên bản | Shim |
| `unshare -n` cần `sudo` trên runner Ubuntu 24.04 (AppArmor chặn user namespace không đặc quyền) | Xem job `no-network` của CI | Kiểm thử và CI |
| Shim đạt ngân sách trên Linux và macOS arm64 khi đo từ lúc sinh tiến trình tới `exec` | Đã đo bằng `make latency`, 500 lần: macOS amd64 shim thêm 7,3 ms, hook 9,1 ms; Linux amd64 (Docker) shim thêm 4,5 ms, hook 5,2 ms; macOS arm64 (job `latency` của CI) shim thêm 5,2 ms, hook 7,6 ms; đều ở trung vị | Ngân sách hiệu năng |
| Hook `UserPromptSubmit` của plugin lõi chạy trong phiên nền và phiên agent view, và chặn được prompt đầu tiên truyền qua `claude --bg "<prompt>"` | Đã kiểm trên 2.1.337 với account thử chưa đăng nhập và API trỏ vào cổng đóng (ADR-0017): `claude -p` và phiên `claude --bg` dispatch sang thư mục workspace khác (chạy trong spare của service khởi động từ workspace đầu) đều bị chặn trước mọi request, hiện lý do `launch.wrong_workspace`; trong workspace của phiên thì prompt đi qua. Còn lại: dispatch bằng `@<repo>` từ giao diện agent view | Launcher |
| `claude doctor` trong thư mục account mới báo `Config install method: unknown` kèm cảnh báo; tự cập nhật của Claude Code có phụ thuộc giá trị này không | Đã thấy trên 2.1.337 (`docs/verification.md` mục 1). Còn lại: theo dõi một lần tự cập nhật trong account do squadrn tạo | Adapter Claude Code |
