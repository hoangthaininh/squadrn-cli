# Mã lỗi và thông điệp

Một phần của [đặc tả squadrn-cli](../spec.md).

### Danh mục mã lỗi

Mã có dạng `<miền>.<lý-do>`; lý do nhiều từ nối bằng gạch dưới. Mỗi mã có một mục trong hướng dẫn khắc phục sự cố.

| Mã | Thoát | Khi nào |
| --- | --- | --- |
| `usage.invalid` | 2 | Sai cờ hoặc đối số |
| `usage.confirmation_required` | 2 | Cần xác nhận nhưng không có terminal và thiếu `--yes` |
| `dependency.missing` | 4 | Thiếu `git` hoặc binary agent thật |
| `agent.not_installed` | 127 | Shim của agent chưa cài mà hồ sơ không có account nào cho nó, hay khi `SQUADRN_DISABLE=1` (ADR-0081) |
| `dependency.sandbox_missing` | 4 | Linux thiếu `bwrap` hay `socat` của sandbox Claude Code; gợi ý lệnh cài theo trình quản lý gói có trên máy (`apt-get`, `dnf`, `zypper`, `pacman`, `apk`), không có thì `xdg-open` trang tài liệu |
| `dependency.sandbox_blocked` | 4 | Linux có `bwrap` nhưng không cho sandbox của Claude Code chạy; `doctor` báo, `init` cảnh báo (ADR-0074) |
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
| `profile.not_editable` | 1 | `account token` khi bảng của account viết ở dạng squadrn không sửa, như bảng inline; file giữ nguyên (ADR-0078) |
| `account.in_profile` | 1 | `account purge` với account vẫn còn trong hồ sơ |
| `account.adopted` | 1 | `account purge`, `remove` hoặc `token` với account đang là `~/.claude` của người dùng (ADR-0079) |
| `account.cannot_adopt` | 1 | `account adopt` khi thiếu một điều kiện: hệ điều hành, loại account, account khác đã nhận, `CLAUDE_CONFIG_DIR` trong shell, chưa đăng nhập claude.ai, khác `identity` (ADR-0079) |
| `account.adoption_stale` | 3 | `[adopt]` trong `config.toml` nêu một account mà hồ sơ không có, hoặc không phải account Claude `subscription`; cảnh báo của `doctor`, lỗi của `account add` với tên đó (ADR-0079) |
| `auth.mismatch` | 3 | Phương thức đăng nhập khác `auth` trong hồ sơ |
| `secret.unresolved` | 3 hoặc 1 | Tham chiếu không giải được; 3 khi `secret check`, 1 khi lệnh cần bí mật đó, kể cả shim và launcher khởi động account `oauth-token` (ADR-0078) |
| `agent.version_untested` | 1 | Phiên bản agent từ `ceiling` trở lên khi `sync` (với `doctor` chỉ là cảnh báo; ADR-0032) |
| `agent.version_unsupported` | 1 | Phiên bản agent cũ hơn `min_version` khi `sync` (với `doctor` chỉ là cảnh báo; ADR-0032) |
| `agent.version_unreadable` | 1 | Không đọc được phiên bản agent khi `sync` (với `doctor` chỉ là cảnh báo; ADR-0032) |
| `agent.exec_failed` | 1 | Hệ điều hành không chạy được binary agent khi squadrn chỉ đọc phiên bản hay trạng thái đăng nhập (ADR-0038) |
| `workspace.dir_missing` | 3 | Thư mục của workspace không có trên máy này; cảnh báo của `doctor` (ADR-0038) |
| `workspace.gate_missing` | 3 | Chương trình đầu của `gate.command` không có trên PATH; cảnh báo của `doctor` (ADR-0038) |
| `workspace.gate_no_sandbox` | 3 | Gate cần hộp mà máy không có `bwrap`; cảnh báo của `doctor` (ADR-0090) |
| `workspace.advisor_deprecated` | 3 | Workspace đặt `agent.advisor`, thứ Claude Code tắt từ 2027-01-05; cảnh báo của `doctor` và `sync` (ADR-0060) |
| `workspace.selection_stale` | 3 | Account `sqd use` chọn không còn trong pool của workspace; account mặc định chạy; cảnh báo của `doctor` (ADR-0039) |
| `workspace.no_spare_account` | 1 | `sqd use --next` khi mọi account Claude khác của pool đang hết hạn mức hay pool không có account nào khác; không có gì thay đổi (ADR-0063) |
| `session.no_transcript` | 1 | `sqd use --continue` không thấy transcript nào của thư mục hiện tại trong account dùng trước đó, hoặc tên thư mục dự án quá 200 ký tự; account đã đổi (ADR-0039) |
| `session.name_open` | 1 | `sqd start <tên>` khi workspace đang có phiên mở mang tên đó (ADR-0083) |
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
| `launch.no_settings` | 1 | Hook `guard-workspace` chặn prompt của phiên thuộc account nhận `~/.claude` chạy trong workspace mà không có `SQUADRN_WORKSPACE`, như phiên do `claude agents` mở ngoài mọi workspace dispatch vào (ADR-0079) |
| `launch.settings_identity` | 2 | Shim dừng vì `--settings` của người dùng đổi danh tính của phiên: `apiKeyHelper`, hay `env` nêu biến mà squadrn đặt hoặc bỏ cho account (ADR-0087) |
| `launch.settings_unreadable` | 2 | Shim dừng vì không đọc được `--settings` của người dùng thành một object JSON; Claude Code thì vẫn mở phiên, không có thiết lập nào (ADR-0087) |
| `state.pending` | 3 | Journal còn thay đổi của một lần chạy bị ngắt (ADR-0023) |
| `shim.not_first` | 3 | `claude` hay `codex` trên PATH không phải shim (ADR-0023); không báo trong phiên do shim khởi động, vì shim đã bỏ thư mục của nó khỏi PATH (ADR-0055) |
| `shim.login_shell` | 3 | Người dùng bash mà file đăng nhập không đưa thư mục shim lên đầu PATH (ADR-0091) |
| `shim.missing` | 3 | Không có `claude` hay `codex` nào trên PATH, kể cả shim (ADR-0031) |
| `env.credential_override` | 3 | Shell có biến chọn nguồn xác thực mà shim bỏ đặt cho mọi account của agent (ADR-0023) |
| `auth.shared_profile` | 3 | Thư mục cấu hình Anthropic dùng chung có profile đang active (ADR-0023) |
| `instructions.not_excluded` | 3 | `~/.claude/CLAUDE.md` hay `~/.claude/rules` không nằm trong `claudeMdExcludes` của một account (ADR-0023) |
| `install.name_conflict` | 3 | `sqd` trên PATH là chương trình khác (ADR-0023) |
| `auth.signed_out` | 3 | Account chưa đăng nhập (ADR-0023) |
| `auth.refused` | 3 | Claude Code từ chối account ở lần dùng cuối, vì gói, seat, thanh toán hay bị giữ (ADR-0086) |
| `auth.sign_in_refused` | 3 | Claude Code từ chối đăng nhập của account ở lần dùng cuối (ADR-0086) |
| `auth.wrong_config_dir` | 3 | `configDirectory` của `claude auth status` khác thư mục account (ADR-0023) |
| `auth.expiring` | 3 | Đăng nhập hết hạn trong vòng 7 ngày (ADR-0023) |
| `auth.stored_login` | 3 | Thư mục của account `oauth-token` còn một đăng nhập claude.ai; cảnh báo của `doctor` (ADR-0078) |
| `auth.token_missing` | 1 | Token của account `oauth-token` không có ở chỗ hồ sơ nêu: `claude` không khởi động; cũng là lỗi của `doctor`, cảnh báo của `sync`, `use`, `account show` (ADR-0078) |
| `auth.token_malformed` | 1 | Thứ cất ở chỗ hồ sơ nêu không thể là token của `claude setup-token`: ngắn hơn 40 ký tự, hay có khoảng trắng hoặc ký tự ngoài ASCII in được. `account token`, `account add` và `account login` dừng, hồ sơ không đổi, giá trị không được in (ADR-0078) |
| `auth.token_expiring` | 3 | `secret_expires` còn dưới 30 ngày; cảnh báo của `doctor`, `sync`, `use` (ADR-0078) |
| `auth.token_ended` | 3 | Đã qua ngày `secret_expires`; cảnh báo của `doctor`, `sync`, `use`, và của shim khi mở phiên (ADR-0078) |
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
| `dependency.missing` | `{name} is not installed` | squadrn needs {name} to {purpose}. | `{open} {install_url}`; `{open}` là `open` trên macOS, `xdg-open` trên Linux (ADR-0081) |
| `agent.not_installed` | `{name} is not installed` | {reason}; squadrn's {name} command is there for when you install it. | `{open} {install_url}` |
| `dependency.sandbox_missing` | `{names} not installed, which Claude Code's sandbox needs` | Without the sandbox, the commands Claude runs reach the whole machine. | `{install}` |
| `dependency.sandbox_blocked` | `this Linux does not let Claude Code's sandbox start` | The shell commands Claude runs then fail, or reach the whole machine. | `xdg-open {help}` |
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
| `profile.not_editable` | `squadrn cannot change {table} in {path}` | It is not written as a [{table}] table with its keys below, and squadrn edits only that form. | *Set auth, secret and secret_expires there yourself, then run sqd sync.* |
| `account.in_profile` | `account "{name}" is still in the profile` | Remove it from the profile and run sqd sync before purging its directory. | `sqd account remove {name}` |
| `account.adopted` | `account "{name}" is your own ~/.claude on this machine` | Undo that first; the folder and its sign-in stay as they are. | `sqd account adopt {name} --undo` |
| `account.cannot_adopt` | `{name} cannot be your own ~/.claude: {reason}` | That takes a Claude Code signed in to claude.ai, and one account at most. | `{command}` |
| `account.adoption_stale` | `config.toml gives ~/.claude to {name}, which is no Claude subscription account here` | No account uses that folder until one does. | `sqd account adopt {name} --undo` |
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
| `launch.no_settings` | `{dir} is in workspace "{workspace}", but this session has none of its settings` | It started in claude agents outside the workspace, for {account}. | `cd {dir} && claude agents` |
| `launch.settings_identity` | `--settings may not set {key} in workspace "{workspace}"` | The workspace's account decides who a session runs as, not its settings. | *Take {key} out of the settings, or change the account with sqd use.* |
| `launch.settings_unreadable` | `--settings {path} cannot be used: {reason}` | Claude Code would start without it, and without the rules of the workspace. | *Give a file with one JSON object, or the JSON itself.* |
| `workspace.not_synced` | `workspace "{workspace}" is not set up on this machine` | {path} is missing; sqd sync writes it from the profile. | `sqd sync` |
| `config.invalid` | `{path} is not a valid config file: {reason}` | squadrn reads the settings of this machine from it. | *Fix the file, then run the command again.* |
| `state.pending` | `an interrupted run left {count} changes unfinished` | The next command that writes files finishes them first. | `sqd sync` |
| `shim.not_first` | `{agent} on PATH is {path}, not the squadrn shim` | Sessions started from this shell would use the agent's default account. | *Open a new shell after sqd init, or put {dir} first on PATH in your shell's startup file.* |
| `shim.login_shell` | `{file} does not put the shims first on PATH` | In tmux and over SSH bash reads it, and would run claude without squadrn. | `sqd init` |
| `shim.missing` | `no {agent} on PATH, so sessions cannot start through the squadrn shim` | The shim folder is not on PATH in this shell, or sqd sync has not made the shims yet. | *Open a new shell after sqd init and run sqd sync, or put {dir} first on PATH.* |
| `env.credential_override` | `{name} is set in this shell` | The shim unsets it, but an agent started without the shim would use it instead. | `unset {name}` |
| `auth.shared_profile` | `an Anthropic profile is active in {dir}` | Every account outside squadrn shares it, and it ranks above a claude.ai sign-in. | *Deactivate the profile with the tool that created it.* |
| `instructions.not_excluded` | `{path} is not in claudeMdExcludes of account {account}` | Claude Code may load it in every workspace under your home folder. | `sqd sync` |
| `install.name_conflict` | `sqd on PATH is {path}, another program` | Typing sqd runs that program instead of squadrn. | *Use the full name squadrn, which always works.* |
| `auth.signed_out` | `{account} is not signed in` | Sessions in this workspace would ask to sign in. | `sqd account login {account}` |
| `auth.refused` | `{account} is refused by Claude Code: {reason}` | Every session on it stops at its first turn, so squadrn no longer offers it. | *Ask whoever pays for the account. A session that works on it clears this.* |
| `auth.sign_in_refused` | `{account} is refused by Claude Code: its sign-in` | Every session on it stops at its first turn, so squadrn no longer offers it. | `{command}` |
| `auth.wrong_config_dir` | `claude reads {actual} instead of the directory of {account}` | Something overrides CLAUDE\_CONFIG\_DIR, so sessions would use another sign-in. | `sqd which claude` |
| `auth.expiring` | `the sign-in of {account} ends on {date}` | Sessions will ask to sign in again after that day. | `sqd account login {account}` |
| `auth.stored_login` | `{account} signs in with a token, and its folder also holds a login` | A claude started without squadrn would use that login without a word. | `sqd account logout {account}` |
| `auth.token_missing` | `{account} has no token at {ref}` | An oauth-token account does not start without its token, and /login would not replace it. | `{command}` |
| `auth.token_malformed` | `what is at {ref} is not a token of claude setup-token` | It is too short, or has a space or another character that no token has. | `{command}` |
| `auth.token_expiring` | `the token of {account} ends on {date}` | After that day its sessions fail; /login helps only the session it runs in. | `sqd account token {account}` |
| `auth.token_ended` | `the token of {account} ended on {date}` | Its sessions fail until it has a new one; /login helps only the session it runs in. | `sqd account token {account}` |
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
| `workspace.gate_no_sandbox` | `the gate of workspace "{workspace}" cannot run without bwrap` | On Linux the gate runs in a sandbox, since Claude can write what it runs. Without one it does not run, and Claude's work is not checked. | *Install bubblewrap, or set sandbox = false in the workspace's gate table in squadrn.toml.* |
| `workspace.advisor_deprecated` | `workspace "{workspace}" sets an advisor, which Claude Code turns off from January 5, 2027` | Sessions then run without it; the Claude Code docs recommend one strong model for the session instead. | *Remove advisor from [workspace.{workspace}.agent] in squadrn.toml, then run sqd sync.* |
| `workspace.selection_stale` | `account {account} picked for {agent} in workspace "{workspace}" is no longer in its pool` | Sessions there use the default account {default} until you pick another one. | `cd {dir_arg} && sqd use --reset --agent {agent}` |
| `workspace.no_spare_account` | `no other Claude account of workspace "{workspace}" can take over` | Each other account of its pool is at its limit or refused, or the pool has no other one; sqd use shows which. | `sqd use` |
| `session.no_transcript` | `no earlier claude session of {dir} found for account {account}` | The account is switched; claude --resume lists the sessions you can resume on it. | `claude --resume` |
| `session.name_open` | `a session named "{name}" is open already` | It runs on {account} in {dir}; other sessions find a session by its name. | `sqd ps` |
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
| `uninstall.own_claude` | `So do those of your own ~/.claude; that folder stays as it is.` | Kế hoạch của `self uninstall` khi có account nhận `~/.claude` (ADR-0079) |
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
| `usage.refused` | `refused: {reason}` | Account bị Claude Code từ chối, ở chỗ của `usage.limited_until`; lý do là `usage.reason.organization` (`plan ended or no seat`), `usage.reason.on_hold` (`account on hold`), `usage.reason.billing` (`billing`), `usage.reason.sign_in` (`sign-in`) (ADR-0086) |
| `use.refused` | `{account} was refused before: {reason}; its next turn shows whether it works again` | Cảnh báo khi `sqd use` đổi sang account bị từ chối (ADR-0086) |
| `hook.limit.busy` | `{account}: the server is busy, and your usage has room; try again` | Thông báo của `notify-limit` khi `rate_limit` không phải hạn mức của account (ADR-0086) |
| `hook.limit.five_hour` | `{account} hit its 5-hour limit` | Đầu thông báo của `notify-limit`; `hook.limit.seven_day` và `hook.limit.unknown` (`{account} hit a usage limit`) cho cửa sổ 7 ngày và khi không rõ; theo sau là ` until {time}` khi biết giờ reset và ` · sqd use {account} --continue` khi pool còn account khác (ADR-0046) |
| `start.ask_name` | `What is this session for? A short name, such as payments-api:` | `sqd start` không có tên (ADR-0083) |
| `start.name_taken` | `An open session has the name {name} already.` | Tên trả lời trùng một phiên đang mở của workspace; hỏi lại |
| `start.ask_account` | `Account (Enter for {name}):` | `sqd start` khi pool có từ hai account và không có `--account`, sau bảng `ACCOUNT`, `5H`, `7D`, `STATE` của pool; cột `STATE` ghi `in use`, `session open` (`start.account_busy`) và hạn mức |
| `start.alone` | `Other sessions cannot message this one: {workspace} has no cross_session = true.` | `sqd start` ở workspace không bật `cross_session`, một lần cho mỗi workspace trên máy |
| `ps.none` | `No open sessions. A session shows here once it runs on a squadrn account.` | `sqd ps` khi không có phiên nào để liệt kê (ADR-0047) |
| `ps.peers_none` | `No other session of {workspace} can be messaged now.` | `sqd ps --peers` khi không có phiên nào; theo sau là `Next: sqd start <name>` (ADR-0082, ADR-0083) |
| `ps.peers_off` | `Sessions of {workspace} cannot message each other; set cross_session = true in the profile.` | `sqd ps --peers` ở workspace không bật `cross_session` (ADR-0082) |
| `hook.peers.scope` | `Your other sessions may run on another account, where ListAgents and names do not find them.` | Dòng đầu hook `note-peers` in cho Claude (ADR-0082) |
| `hook.peers.how` | `To find a session always run sqd ps --peers too, even when ListAgents says none is running.` | Dòng thứ hai của `note-peers`; thiếu vế sau thì Claude tin `ListAgents` và dừng |
| `hook.peers.address` | `Pass its ADDRESS as "to" in SendMessage.` | Dòng thứ ba của `note-peers` |
| `ps.limited_switch` | `limited, run: sqd use {account} --continue` | Cột `STATE` của phiên `limited` trong `sqd ps` khi pool còn account khác (ADR-0047) |
| `config.problem.percent` | `must be a whole number from 1 to 100` | Lý do của `config.invalid` cho `usage_warn` sai |
| `config.problem.by_hand` | `is written in a form squadrn does not change; edit it by hand` | Lý do của `config.invalid` khi `[adopt]` viết ở dạng TOML mà `account adopt` không sửa (ADR-0079) |
| `doctor.statusline.other` | `account {accounts} runs its own statusLine, so sqd usage has no readings for it` (một account), `accounts {accounts} run their own statusLine, so sqd usage has no readings for them` (nhiều account) | Một dòng `info` của `doctor` cho mọi account có statusLine của người dùng (ADR-0039, ADR-0042) |
| `doctor.statusline.adopted` | `{account} hides the statusLine your ~/.claude has now; sqd sync brings it back` | Một dòng `info` của `doctor` khi `~/.claude/settings.json` có `statusLine` sau lần sync cuối (ADR-0079) |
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
| `guide.add_account` | `Add a {agent} account now?` | Câu hỏi đầu của phần dẫn dắt trong `init` khi hồ sơ chưa có account (ADR-0044); `{agent}` là `Claude` hay `Codex`, agent đầu tiên có trên máy (ADR-0081) |
| `init.no_agent` | `No coding agent is installed yet. Install one, then run sqd init again:` | `init` và `sqd agent list` trên máy chưa có agent nào mà hồ sơ chưa có account; tiếp theo là một dòng cho mỗi agent với trang cài đặt (ADR-0081) |
| `shim.reason.unused` | `Nothing in your profile uses it` | `{reason}` của `agent.not_installed` khi hồ sơ không dùng agent đó (ADR-0081) |
| `shim.reason.disabled` | `SQUADRN_DISABLE=1 looks for it past squadrn` | `{reason}` của `agent.not_installed` khi có `SQUADRN_DISABLE=1` (ADR-0081) |
| `shim.unmanaged` | `{agent} runs without squadrn: your profile has no {agent} account. To add one: {command}` | Shim nói một lần trên máy cho mỗi agent, trên stderr, khi mở phiên của agent mà hồ sơ không có account (ADR-0081) |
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
| `usage.why_workspace_agent_choices` | `The profile has several {product} accounts; pick one with --{agent}: {accounts}.` | `workspace add` thiếu cờ account khi hồ sơ có nhiều account của agent mặc định (ADR-0045, ADR-0081) |
| `usage.missing_workspace_account` | `missing --{agent}` | Dòng đầu của lỗi đó khi hồ sơ chỉ có account của một agent |
| `workspace.ask_account` | `{product} account for the workspace ({accounts}):` | `workspace add` trên terminal hỏi chọn account (ADR-0045) |
| `workspace.unknown_account` | `{name} is not a {product} account of the profile.` | Trả lời không phải account của agent đó trong hồ sơ, hỏi lại (ADR-0045) |
| `doctor.scope.machine` | `machine` | Tiêu đề phạm vi máy của `doctor` |
| `doctor.scope.workspace` | `workspace {name}` | Tiêu đề phạm vi một workspace, kèm thư mục |
| `doctor.git.found` | `found {version}` | Dòng `ok` của git |
| `doctor.shim.ok` | `{agents} resolves to {dir}` (một agent), `{agents} resolve to {dir}` (hai agent) | Dòng `ok` của shim |
| `doctor.shim.in_session` | `{agents} not checked: this session's PATH leaves out {dir}; run sqd doctor in a new shell` | Dòng `info` của shim khi `doctor` chạy trong phiên do shim khởi động (`SQUADRN_SHIM_DEPTH` có giá trị), thay cho `shim.not_first` và `shim.missing` (ADR-0055) |
| `doctor.version` | `version {version} (tested range {min} to {max})` | Dòng phiên bản của từng agent |
| `doctor.version_accepted` | `version {version} (tested up to {max}, accepted below {ceiling})` | Dòng `info` khi phiên bản mới hơn khoảng kiểm thử nhưng dưới `ceiling` (ADR-0032) |
| `doctor.safety.basic` | `safety is basic: squadrn does not turn the sandbox on` | Dòng `info` của workspace có `safety = "basic"` (ADR-0080) |
| `doctor.safety.off` | `safety is off: no sandbox, deny rules or guard-bash from squadrn` | Dòng `info` của workspace có `safety = "off"` (ADR-0080) |
| `doctor.codex_hooks` | `hooks not reviewed yet, so codex skips them: start codex as {account} and run /hooks` | Dòng `info` khi hook của squadrn trong account Codex chưa được duyệt (ADR-0072) |
| `sync.codex_hooks` | `Codex runs squadrn's hooks once you review them: start codex as {account} and run /hooks.` | `sync` vừa ghi hook của một account Codex mà người dùng chưa duyệt (ADR-0072) |
| `init.sandbox_blocked` | `this Linux does not let Claude Code's sandbox start, so shell commands may fail; see {help}` | Cảnh báo của `init` khi chạy thử sandbox bị từ chối (ADR-0074) |
| `account.clean_start` | `It starts clean: your {parts} and MCP servers stay out; own_setup and own_mcp bring them in.` | `account add` khi `~/.claude` có thứ mà account mới không thấy (ADR-0076) |
| `guide.own_setup` | `Use your own {parts} from ~/.claude in it (not for a client's account)?` | Câu hỏi của `init` khi thêm account đầu tiên, mặc định là không (ADR-0076) |
| `guide.adopt` | `Use the Claude Code you already have in ~/.claude, with its sign-in and history?` | Câu hỏi của `init` khi hồ sơ chưa có account và `~/.claude` đã đăng nhập claude.ai, mặc định là có (ADR-0079) |
| `guide.adopt_account` | `Use the Claude Code you already have in ~/.claude for account {account}?` | Câu hỏi của `init` khi hồ sơ có đúng một account Claude `subscription`, mặc định là không (ADR-0079) |
| `adopt.about` | `{account} will use your own ~/.claude, with its sign-in, history, plugins and MCP servers.` | Đầu `account adopt` (ADR-0079) |
| `adopt.writes_nothing` | `squadrn writes nothing there; each workspace gives its settings as claude starts.` | Dòng tiếp theo của `account adopt` (ADR-0079) |
| `adopt.instructions` | `Your own instructions and skills then apply in {workspaces}.` | `account adopt` khi có workspace mà pool chứa account (ADR-0079) |
| `adopt.undo` | `{account} gets a folder of its own again, with its own sign-in; ~/.claude stays as it is.` | Đầu `account adopt --undo` (ADR-0079) |
| `adopt.already` | `{account} is your own ~/.claude already.` | `account adopt` chạy lại (ADR-0079) |
| `adopt.none` | `{account} is not your own ~/.claude; there is nothing to undo.` | `account adopt --undo` với account không nhận `~/.claude` (ADR-0079) |
| `adopt.reason.macos` | `nobody has tried that with the macOS Keychain yet` | Lý do của `account.cannot_adopt` (ADR-0079) |
| `adopt.reason.kind` | `it is not a Claude account with a subscription` | Lý do của `account.cannot_adopt` (ADR-0079) |
| `adopt.reason.other` | `{other} is` | Lý do của `account.cannot_adopt`: account khác đã nhận (ADR-0079) |
| `adopt.reason.env` | `this shell sets CLAUDE_CONFIG_DIR` | Lý do của `account.cannot_adopt` (ADR-0079) |
| `adopt.reason.signed_out` | `no claude.ai sign-in is there` | Lý do của `account.cannot_adopt` (ADR-0079) |
| `adopt.reason.identity` | `{actual} is signed in there, the profile says {expected}` | Lý do của `account.cannot_adopt` (ADR-0079) |
| `account.own_dir` | `{dir} (your own)` | Dòng `dir` của `account show` với account nhận `~/.claude` (ADR-0079) |
| `adopt.dropped` | `{account} no longer has your own ~/.claude: the profile has no such Claude subscription account.` | `sync` bỏ `[adopt]` khi hồ sơ không còn account đó (ADR-0079) |
| `workspace.own_claude` | `Sessions there use your own ~/.claude, with your instructions, skills and plugins.` | `workspace add` với account nhận `~/.claude` (ADR-0079) |
| `doctor.account` | `account {account}, signed in with {method}` | Dòng `ok` của account |
| `doctor.account_token` | `account {account}, starts with an OAuth token; whether it still works is not checked` | Dòng `info` của account `oauth-token` (ADR-0078) |
| `account.whose_token` | `Claude Code does not say whose a token is; sqd account token <name> --identity <email> sets it.` | Dưới bảng của `account list` khi có account `oauth-token` thiếu `identity` (ADR-0084, ADR-0085) |
| `token.whose_email` | `Whose Claude account is it (Enter for {email}, - to leave it out)?` | `account token` trên terminal, sau ngày cuối, khi biết `identity` hay login còn trong thư mục (ADR-0085); không biết thì `token.whose_unknown` (`Whose Claude account is it? An email (Enter to leave it out):`) |
| `token.identity_set` | `The profile says that {account} is the account of {email}.` | `account token --identity` khi không đổi token |
| `account.method.hidden` | `cannot be checked from this session` | Cách đăng nhập khi agent nói chưa đăng nhập mà file đăng nhập có ở đó và không đọc được từ đây, như trong sandbox của phiên; `state` trong JSON là `unknown` (ADR-0088) |
| `doctor.status.hidden` | `{account} cannot be checked from this session: its sandbox hides sign-ins` | Dòng `info` của `doctor`, và của `account login`, ở cùng trường hợp |
| `adopt.reason.hidden` | `the sandbox of this session hides its sign-in; run the command in your own terminal` | Lý do của `account.cannot_adopt` ở cùng trường hợp |
| `account.method.oauth_unchecked` | `OAuth token, not checked` | Cách đăng nhập của account `oauth-token` trong `account show` và `list --status` (ADR-0078) |
| `login.token_resolves` | `{ref} resolves; claude gets it as {account} starts.` | `account login` của account `oauth-token` khi tham chiếu giải được (ADR-0078) |
| `login.token_renew` | `When the token ends, sqd account token {account} puts a new one in its place.` | Ngay sau dòng trên (ADR-0078) |
| `token.make` | `In another terminal, run claude setup-token.` | `account token`, `account add` trên terminal, trước khi mở chương trình của kho bí mật (ADR-0078) |
| `token.whose` | `Approve it in a browser signed in as the owner of {account}: squadrn cannot check whose it is.` | Ngay sau dòng trên (ADR-0078) |
| `token.store` | `Then paste the token here. {program} keeps it at {ref}; squadrn does not see it.` | Ngay trước khi `pass` hay `security` hỏi token (ADR-0078) |
| `token.twice` | `{program} asks for it twice and shows nothing as you paste. Copy the token as one line.` | Ngay sau dòng trên: hai lần dán khác nhau thì kho không lưu gì (ADR-0078) |
| `token.set` | `{account} signs in with the token at {ref}.` | `account token` xong (ADR-0078) |
| `statusline.token_ended` | `⚠ token ended: sqd account token {account}` | `statusline` khi đã qua `secret_expires`; trước đó 7 ngày là `⚠ token ends {date}: ...` (ADR-0078) |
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
| `init.files` | `{first} and {second}` | `{file}` khi dòng vào hai file (ADR-0091) |
| `shim.gone`, `shim.gone_why`, `shim.gone_fix` | `error: squadrn is gone from {path}, so {agent} did not start`, `Without it {agent} could run on another account than the one of this folder.`, `Install squadrn again, or run {command} to stop using it.` | Script shim in ra stderr khi binary không còn, rồi thoát 127 (ADR-0091) |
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
| `logout.adopted` | `{account} is your own ~/.claude: sign Claude Code out on this whole machine?` | Câu hỏi của `account logout` với account nhận `~/.claude`, mặc định là không (ADR-0079) |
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
| `launch.rules_kept` | `The rules of workspace {workspace} stay as they are: {keys}.` | Trên stderr là terminal, khi một khóa trong `--settings` của người dùng thua quy tắc của workspace (ADR-0087) |
| `launch.settings_inline`, `launch.settings_not_json`, `launch.settings_not_file`, `launch.settings_too_large` | `with JSON`, `not one JSON object`, `not a regular file`, `larger than 2 MiB` | Chỗ `{path}` khi người dùng đưa thẳng JSON, và lý do, của `launch.settings_unreadable` |
| `profile.grants` | `This lets agents do more:` | Sau diff của `profile pull` và `sync`, và sau khi `init` clone hồ sơ: mỗi thứ hồ sơ mới cho agent làm mà bản đã duyệt không cho là một dòng `  <workspace>  <grant.*>`; không có gì thì không in (ADR-0089) |
| `grant.gate`, `grant.allow`, `grant.domain` | `runs "{value}" when an agent stops, outside the sandbox`, `allows {value} without asking`, `reaches {value} from the sandbox` | Lệnh gate mới hay khác, quy tắc `allow`, tên miền mới |
| `grant.gate_sandboxed` | `runs "{value}" when an agent stops, in a sandbox` | Lệnh gate chạy trong hộp (ADR-0090) |
| `grant.trust_repos`, `grant.cross_session`, `grant.code_mode` | `trusts its repositories: claude -p runs the hooks and MCP servers they bring`, `lets its sessions message your other sessions`, `turns on Code Mode, which runs JavaScript outside the sandbox` | Khóa vừa bật |
| `grant.account` | `runs {agent} on {value} instead of {was}` | Account mặc định của một agent đổi ở workspace đã có |
| `grant.safety` | `goes from {was} to {value} safety` | Mức an toàn bị hạ; workspace mới tính từ `full` (ADR-0080) |
| `init.use_profile` | `Use this profile?` | `init` trên terminal, không có `--yes`, với hồ sơ vừa clone hay hồ sơ có sẵn chưa ai duyệt; mặc định là không (ADR-0089) |
| `init.not_used` | `Nothing uses the profile in {dir}. Look at it there, and run init again to use it.` | Trả lời không ở câu trên; thoát 1, kèm `Next: sqd init` |
| `hook.approves`, `hook.approves.look` | `This approves your squadrn profile: {what}.`, `Look at it with {command}.` | Lý do `guard-bash` trả kèm `ask` khi Claude chạy lệnh duyệt hồ sơ (ADR-0089) |
| `hook.approves.commit`, `hook.approves.pull`, `hook.approves.init`, `hook.approves.change`, `hook.approves.unknown`, `hook.approves.more` | `the change it commits`, `the new commits of its repository`, `all of the one at that address`, `a change that lets agents do nothing more`, `whatever has changed in it`, `; and {count} more` | Chỗ `{what}` khi không nêu được từng `grant.*`, và phần cuối khi có hơn ba |
| `version.line` | `squadrn {version} ({commit}, built {date})` | `sqd version` |
| `version.tested` | `Tested with Claude Code {claude_min} to {claude_max} and Codex {codex_min} to {codex_max}` | `sqd version`, dòng thứ hai |
| `version.accepted` | `Accepts Claude Code below {claude_ceiling} and Codex below {codex_ceiling}` | `sqd version`, dòng thứ ba (ADR-0032) |
| `version.update` | `Update with: {command}` | `sqd version`, khi cài bằng Homebrew; không có với bản build từ mã nguồn |
| `version.update_latest` | `Update from the latest channel: {command} -s latest` | `sqd version`, khi cài bằng script: binary không biết kênh của nó (ADR-0059) |
| `version.update_stable` | `Update from the stable channel: {command}` | Dòng ngay sau `version.update_latest` (ADR-0059) |
| `version.update_prerelease` | `Update with: the install script with SQUADRN_VERSION set to a version listed at {url}` | Thay `version.update` cho bản pre-release (phiên bản có `-`) cài bằng script: lệnh tải bản latest thất bại khi chưa có bản chính thức và về sau sẽ hạ cấp bản pre-release (ADR-0033) |
| `hook.bash.blocked` | `blocked by squadrn guard-bash: {reason}` | Dòng đầu stderr khi `guard-bash` chặn; lý do là cột cuối của bảng Quy tắc của guard-bash (ADR-0022) |
| `hook.bash.leaves_sandbox` | `squadrn allows {command} without asking only in the sandbox. Run it there, or let the user decide.` | Lý do `guard-bash` trả kèm `permissionDecision: "ask"` khi lệnh mà preset của `toolchains` cho phép xin chạy ngoài sandbox, ở mức `full` (ADR-0088) |
| `hook.bash.intended` | `If this is intended, run it yourself in a terminal.` | Dòng thứ hai khi `guard-bash` chặn |
| `hook.gate.failed` | `The gate {command} exited with status {code} in {dir}. Fix what it reports first.` | Đầu lý do chặn của `gate-typecheck`, trước phần cuối output của lệnh |
| `hook.gate.truncated` | `Only the last 8 KiB of its output is shown.` | Sau `hook.gate.failed` khi output dài hơn 8 KiB |
| `hook.gate.still_once`, `hook.gate.still` | `The gate "{command}" still fails after Claude went back once. This work is not checked.`, `The gate "{command}" still fails after Claude went back {count} times. This work is not checked.` | Báo người dùng khi Claude dừng mà gate còn lỗi (ADR-0090) |
| `hook.gate.late`, `hook.gate.not_started` | `The gate "{command}" took longer than {timeout}. This work is not checked.`, `The gate "{command}" could not start. This work is not checked.` | Gate quá giờ, hay shell không chạy được lệnh (ADR-0090) |
| `hook.gate.no_box` | `The gate "{command}" has no sandbox to run in. This work is not checked; see sqd doctor.` | Không dựng được hộp `bwrap` (ADR-0090) |

Mọi chuỗi trong hai bảng được kiểm bởi cùng một test văn phong, và bảng là nguồn duy nhất: mã không được chứa chuỗi hiển thị viết thẳng. Ngoài hai bảng, `internal/msg` còn giữ các chuỗi phụ cùng luật văn phong: nhãn `error:` và `warning:`, lựa chọn `[y/N]` và `[Y/n]`, chi tiết lỗi cú pháp do squadrn tự viết (`usage.unknown_command`, `usage.unexpected_argument`, `usage.unknown_flag`, `usage.flag_needs_value`, `usage.invalid_value`, `usage.bad_flag_syntax`, `usage.flag_error` cho loại lỗi cờ chưa biết, `usage.unknown_account`, `usage.unknown_workspace`, `usage.unknown_agent`, `usage.wrong_agent_account`, `usage.missing_agent`, `usage.missing_workspace`, `usage.missing_account`, `usage.no_secret`, `usage.secret_not_pipe`; không chuỗi nào của thư viện cờ tới tay người dùng), câu lý do thay cho dòng lý do mặc định của `usage.invalid` (`usage.why_command`, `usage.why_argument`, `usage.why_account`, `usage.why_workspace`, `usage.why_agent`, `usage.why_no_secret`, `usage.why_secret_not_pipe`, `usage.color_choices`, `usage.bool_choices`, `usage.format_choices`), lý do không hỏi được của `usage.confirmation_required` (`confirm.no_terminal`, `confirm.json`, `confirm.quiet`), câu cho từng vấn đề của `profile.invalid` (`profile.problem.*`, viết thường như dòng lỗi đầu, ADR-0013), lý do của `config.invalid` cho file JSON mà `sync` gộp khóa (`json.syntax`, `json.truncated`, `json.trailing`, `json.not_object`, ADR-0021), động từ và tên luồng của `state.io_failed` (`io.read`, `io.write`, `io.delete`, `io.create`, `io.lock`, `io.chmod`, `io.stdout`, `io.stdin`, `io.stderr`, `io.run`), dòng gợi ý `usage.suggestion` (`Did you mean "{suggestion}"?`, thay dòng lý do của `usage.invalid` khi có tên gần đúng và khác chính đối số, như mẫu ở mục Trợ giúp), nhãn cột và hàng của `which`, `workspace list`, `workspace show` (`field.*`), thư mục cấu hình mặc định của Claude Code trong lời từ chối của launcher (`field.default_config_dir`), câu lý do của `which` (`which.workspace`, `which.outside_workspace`, `which.disabled`, `which.not_allowed`), dòng `statusline.line` (`{workspace} ({account})`), tóm tắt của shim (`shim.purpose`, `shim.recursion`), dòng tiến độ và dòng `fail` của `secret check` (`secret.progress`, `secret.check_line`) cùng lý do theo loại lỗi (`secret.reason.*`, ADR-0019), và mọi chuỗi của `--help` (`help.<lệnh>.short`, `help.<lệnh>.examples`, tiêu đề mục, mô tả cờ) (ADR-0015).
