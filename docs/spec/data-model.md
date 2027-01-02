# Mô hình dữ liệu

Một phần của [đặc tả squadrn-cli](../spec.md).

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
  workspaces/<tên>/settings.adopted.json # tầng workspace cho account nhận ~/.claude (ADR-0079)
  core/<phiên-bản>/plugins/squadrn-core/ # plugin lõi, một thư mục cho mỗi phiên bản
  dirs.json                              # home và ba thư mục của bản cài này, sync ghi; 0600 (ADR-0043)
~/.local/state/squadrn/
  manifest.json                          # mọi file và khóa đã tạo hoặc sửa, kèm hash
  lock                                   # khóa để hai lệnh ghi không chạy cùng lúc
  hinted/<agent>                         # shim đã nói một lần rằng agent chạy không qua squadrn (ADR-0081)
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
auth     = "subscription"          # subscription | api-key | oauth-token | wif
identity = "dev@acme.com"          # tùy chọn: email phải khớp claude auth status

[account.personal-claude]          # account Max cá nhân
agent = "claude"
plan  = "max"
auth  = "subscription"
own_setup = true                   # tùy chọn: dùng skill, agent, CLAUDE.md của ~/.claude (ADR-0076)
own_mcp   = true                   # tùy chọn: dùng MCP server đã thêm cho mọi dự án

[account.personal-claude-2]        # account Pro cá nhân thứ hai; sqd use chọn nó khi account đầu hết hạn mức
agent = "claude"
plan  = "pro"
auth  = "subscription"

[account.personal-claude-3]        # đăng nhập bằng token của claude setup-token, dùng được một năm (ADR-0078)
agent  = "claude"
auth   = "oauth-token"
secret = "pass:claude/personal-3"  # pass:, keychain: hay env:, không op://
secret_expires = "2027-12-31"      # tùy chọn: ngày token hết hạn, do người dùng ghi lại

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
sandbox = false                    # tùy chọn: chạy lệnh ngoài hộp bwrap; mặc định true (ADR-0090)

[workspace.personal]
dir    = "~/code"
claude = ["personal-claude", "personal-claude-2"]  # pool: account đầu là mặc định (ADR-0039)

[workspace.personal.agent]
toolchains    = ["bun"]
tier          = "balanced"         # khi không đặt model: chọn theo bậc và gói
code_mode     = true               # thử nghiệm, chỉ nên bật cho dự án cá nhân
cross_session = true               # cho các phiên của workspace này nhắn cho nhau
trust_repos   = true               # claude -p nạp những gì repo ở đây mang theo (ADR-0087)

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

Lõi phát hành JSON Schema của hồ sơ tại `schema/squadrn.schema.json` (từ M9), sinh từ kiểu Go và được CI kiểm khớp, để editor báo lỗi ngay khi gõ. Hồ sơ mẫu có dòng đầu `#:schema https://raw.githubusercontent.com/hoangthaininh/squadrn-cli/v<phiên-bản>/schema/squadrn.schema.json`, cú pháp chỉ định schema mà Taplo và extension Even Better TOML hiểu; URL trỏ tới tag của bản phát hành đã tạo hồ sơ, để editor kiểm theo đúng quy tắc của bản đó, và trỏ tới `main` với bản build từ mã nguồn (ADR-0030). Schema diễn đạt cả các quy tắc giữa các khóa mà JSON Schema nói được (`if`/`then`): account Claude cần `plan` trong danh sách, `plan` của account Codex là tùy ý; `api-key` và `oauth-token` cần `secret`, kiểu auth khác không có `secret`; Claude với `wif` cần `plan = "api"`; mỗi bảng bậc cần đủ ba khóa. Khóa bắt buộc trong schema lấy từ chính bộ kiểm, nên hai bên không lệch nhau. `gate.timeout` chỉ có mô tả, không có mẫu, vì cú pháp khoảng thời gian của Go rộng hơn một biểu thức chính quy viết gọn được.

Quy tắc kiểm khi nạp hồ sơ (ADR-0013). Mọi vấn đề được báo cùng lúc trong một lỗi `profile.invalid`, mỗi vấn đề một dòng gồm đường dẫn khóa và một câu trong `msg` (khóa `profile.problem.*`), sắp theo đường dẫn. Vấn đề của một phần tử danh sách mang chỉ số của nó (`agent.allow[2]`). Riêng lỗi cú pháp TOML làm bộ đọc dừng, nên được báo là vấn đề duy nhất, kèm dòng, cột và lý do. Kiểu sai được báo bằng câu của squadrn (`must be a string`), không bằng chữ của thư viện TOML. Không câu nào chứa giá trị của `secret`.

- `schema` phải là số mà binary hỗ trợ (mục Nâng cấp và tương thích). Gặp schema mới hơn thì đó là vấn đề duy nhất được báo, vì schema mới có thể thêm khóa và quy tắc mà binary này chưa biết.
- Khóa không có trong mô hình dữ liệu là vấn đề, kèm số dòng của nó, để lỗi gõ như `comand` không bị bỏ qua.
- `[defaults].secret_backend` được giữ chỗ: giá trị vẫn được kiểm (`pass`, `keychain`, `onepassword`, `env`) để hồ sơ cũ còn hợp lệ, nhưng không mã nào đọc nó, vì mỗi tham chiếu bí mật tự ghi backend của nó; không có giá trị mặc định, và hồ sơ mẫu không ghi khóa này, vì một hồ sơ dùng chung cho máy macOS và Linux không có một giá trị đúng (ADR-0030).
- Tên account và workspace đúng mẫu; `plan` của account Claude là tùy chọn, vì Claude Code không cho biết account dùng gói nào (`claude auth status` không có trường gói; ADR-0044); `auth = "api-key"` bắt buộc có `secret`, và `secret` phải là tham chiếu (`pass:`, `keychain:`, `op://`, `env:`); `auth = "oauth-token"` chỉ dành cho Claude, bắt buộc có `secret` không phải `op://`, không đi với `plan = "api"`, và là kiểu duy nhất nhận `secret_expires` (ngày dạng `YYYY-MM-DD`; ADR-0078); kiểu auth khác không được có `secret`.
- Khóa `claude` và `codex` của workspace trỏ tới account có thật và đúng agent. Agent không có khóa trong workspace thì không được phép ở đó: shim và `sqd run` dừng với mã 5.
- Mỗi khóa đó nhận một tên account, hoặc một danh sách không rỗng các tên account của cùng agent, mỗi tên một lần: pool của workspace, account đầu là mặc định (ADR-0039). Vấn đề của một phần tử mang chỉ số của nó (`workspace.acme.claude[1]`). Một tên trần là pool một account, nên hồ sơ cũ không đổi nghĩa. `sqd use` chọn account khác trong pool cho từng máy, ghi vào `selected.json` trong thư mục state, không sửa hồ sơ; lựa chọn chỉ có hiệu lực khi account còn trong pool đã duyệt, không thì account mặc định chạy và `doctor` cảnh báo `workspace.selection_stale`. `Machine.Account` là nơi duy nhất quyết định account: shim, `run`, `env`, `which`, launcher, hook và `doctor` đều đi qua nó. `sync --workspace` ghi mọi account của pool; tầng workspace của Claude vẫn sinh từ account mặc định.
- `pick` của workspace là `manual` (mặc định) hoặc `least-used`; `least-used` cần khóa `claude`, vì chỉ statusline của Claude ghi số đo (`profile.problem.pick_choice`, `profile.problem.pick_claude`, ADR-0046). Binary cũ hơn khóa này báo `profile.invalid`, nên chỉ bật khi mọi máy đã lên bản có nó.
- `policy` của workspace là một file Markdown trong `policies/` (`policies/<tên>.md`, không có thư mục con), một trong những file hồ sơ được chứa. Khi kiểm hồ sơ cùng các file của một commit (`init`, `profile pull`), file đó phải có trong commit; khi nạp hồ sơ từ đĩa (shim, `sync`) thì chỉ kiểm dạng, để shim không dừng vì một file văn bản (ADR-0030).
- Workspace có khóa `codex` và đặt `agent.tier` cần bảng `[tier.codex]`, vì shim chọn model Codex theo bậc từ bảng đó; thiếu bảng thì là vấn đề, không âm thầm bỏ model (ADR-0030).
- Workspace được phép lồng nhau; một thư mục thuộc workspace có thư mục là tiền tố dài nhất của nó, so theo ranh giới đường dẫn đã chuẩn hóa (nên `~/work/acme` và `~/work/acme-old` là hai thư mục khác nhau). `dir` không được chứa ký tự điều khiển. Hai workspace không được có cùng thư mục, so sau khi giải liên kết và, trên macOS, không phân biệt hoa thường. Thư mục mà máy này không giải được (thư mục cha không có quyền, một file chắn đường) được so như đã viết, không bị báo lỗi, vì một hồ sơ dùng chung cho nhiều máy. Nhờ vậy người để mọi dự án trong `~/code` vẫn gắn được riêng một thư mục khách hàng bên trong. Khóa `identity` của account, nếu có, là email mà `claude auth status` phải trả về: `account login` kiểm ngay sau khi đăng nhập, `doctor` kiểm mỗi lần chạy, để một lần đăng nhập nhầm phiên trình duyệt bị phát hiện thay vì âm thầm gắn sai danh tính.
- Mỗi gói của account Claude phải có bảng `tier.claude.<gói>` tương ứng; account Claude không có `plan` dùng bí danh mặc định của mỗi bậc (`fast = "haiku"`, `balanced = "sonnet"`, `deep = "opus"`), không cần bảng (ADR-0044); mỗi bảng bậc (`tier.claude.<gói>` và `tier.codex`, bảng sau là tùy chọn) phải có đủ `fast`, `balanced` và `deep`. `plan` của account Claude là `pro`, `max`, `ultra`, `team`, `enterprise` hoặc `api` (ADR-0014). `agent.effort` là một trong `low`, `medium`, `high`, `xhigh`; `effortLevel` không nhận `max` ([Model configuration](https://code.claude.com/docs/en/model-config), mục Adjust effort level). `agent.model` và `agent.advisor` là bí danh mà bảng `[claude.models]` của `internal/compat/agents.toml` liệt kê, hoặc tên model đầy đủ (ADR-0014, ADR-0020): `agent.model` nhận `haiku`, `sonnet`, `opus`, `fable`, `best`, `opusplan`, `default` hoặc tên `claude-...`, và `[1m]` chỉ đi sau `sonnet`, `opus`, `opusplan` hay một tên đầy đủ, như bảng bí danh của docs; `agent.advisor` nhận `fable`, `opus`, `sonnet` hoặc tên đầy đủ, các giá trị mà `advisorModel` chấp nhận ([Advisor](https://code.claude.com/docs/en/advisor)), không kèm `[1m]`; `identity` là một địa chỉ email; `client` là chuỗi tự do. Với account Claude, `auth = "wif"` chỉ hợp lệ với `plan = "api"`; account Codex dùng `wif` với gói nào cũng được, hoặc không có gói, vì WIF của Codex (beta) chạy trong một workspace ChatGPT được quản lý ([OpenAI: Workload identity federation](https://developers.openai.com/api/docs/guides/workload-identity-federation)). Không agent nào nhận `secret` khi dùng `wif`.
- `agent.toolchains` chỉ nhận `pnpm`, `npm`, `yarn`, `bun`, `go`, `uv`; `agent.tier` là `fast`, `balanced` hoặc `deep`; `agent.domains` là tên miền trần gồm một hay nhiều nhãn (kể cả `localhost` và punycode), có thể bắt đầu bằng `*.`, không có giao thức, đường dẫn hay cổng (chặt hơn Claude Code, vốn nhận `host:port`; nới ra khi có nhu cầu thật); `agent.allow` phải đúng cú pháp quy tắc quyền của Claude Code (`Tool` hoặc `Tool(mẫu)`, [Permissions](https://code.claude.com/docs/en/permissions), mục Permission rule syntax) và không được là quy tắc mở toàn bộ: tên công cụ trần (`Bash`), mẫu chỉ gồm ký tự đại diện và gốc đường dẫn (`Bash(*)`, `Bash(:*)`, `Read(//**)`, `Edit(~/**)`), `WebFetch(domain:*)`, server MCP trần (`mcp__github`) hay tên MCP có phần rỗng hoặc chỉ là ký tự đại diện (`mcp__github__*`). Tên MCP đầy đủ `mcp__<server>__<tool>` được đứng trần; quy tắc MCP không nhận mẫu trong ngoặc, vì Claude Code bỏ qua chúng. Mẫu rỗng như `Bash( )` là quy tắc sai. Hai dạng Claude Code bỏ qua hoặc hiểu khác ý người viết cũng bị từ chối (ADR-0014): quy tắc ghi tên trường chính của công cụ (`Bash(command:rm *)`, `Read(file_path:...)`, `Grep(path:...)`, `NotebookEdit(notebook_path:...)`, `WebFetch(url:...)`), vì Claude Code bỏ qua chúng ([Permissions](https://code.claude.com/docs/en/permissions), mục Permission rule syntax); và mẫu `Read`, `Edit`, `Cd` bắt đầu bằng một dấu `/`, vì trong file `--settings` nó tính từ thư mục chứa file đó, tức thư mục của squadrn, không phải dự án; viết `./đường-dẫn`, `//đường/dẫn/tuyệt/đối` hoặc `~/đường-dẫn`.
- `gate.timeout` là khoảng thời gian dạng Go (`"90s"`), lớn hơn 0 và không vượt 180 giây, là thời hạn của lệnh gate: hết hạn thì hook dừng cả nhóm tiến trình và cho Claude kết thúc. Thời hạn thực tế không vượt 175 giây, vì `hooks.json` dùng chung cho mọi workspace đặt timeout cố định 180 giây cho hook Stop, và hook cần kịp dừng nhóm trước khi Claude Code huỷ nó (ADR-0022). `gate.sandbox` là true hoặc false.

### Cấu hình agent theo workspace

Cấu hình Claude Code chia hai tầng, để phần an toàn không phụ thuộc dự án và phần phụ thuộc dự án không làm yếu phần an toàn:

| Tầng | Nơi lưu | Nội dung |
| --- | --- | --- |
| Account | `settings.json` trong thư mục account | Quy tắc chặn, khóa chế độ bỏ qua quyền, bật sandbox, `claudeMdExcludes`, `apiKeyHelper` |
| Workspace | `~/.local/share/squadrn/workspaces/<tên>/settings.json` | Lệnh được phép, tên miền mạng của sandbox, model mặc định của phiên chính |

`sync` sinh file của tầng workspace từ bảng `[workspace.<tên>.agent]`; shim nạp nó bằng `claude --settings <file>`. Đây là tầng settings chính thức dành cho từng phiên, đứng trên settings của dự án và của người dùng ([Settings](https://code.claude.com/docs/en/settings)), nên không file nào phải ghi vào repo.

File tầng workspace luôn mang đủ các khóa an toàn ở mức `safety` của nó (quy tắc chặn, khóa chế độ bỏ qua quyền, `sandbox.enabled`) và `claudeMdExcludes`. `settings.json` của account mang các khóa của mức thấp nhất trong những workspace có account đó trong pool, vì danh sách chặn của các file được cộng lại và tầng workspace không bớt được; khi mức đó dưới `full`, `sync` ghi thêm `outside.json` đủ luật trong thư mục account, truyền bằng `--settings` cho phiên ngoài mọi workspace (ADR-0080). Account nhận `~/.claude` không có `settings.json` do `sync` ghi: `settings.adopted.json` của từng workspace có account đó trong pool, và `outside.json` cho `sqd run --account`, mang thêm các khóa còn lại của tầng account, trừ `processWrapper` (đi bằng `CLAUDE_CODE_PROCESS_WRAPPER`) và `claudeMdExcludes`; `statusLine` chỉ có khi `~/.claude/settings.json` chưa có (ADR-0079). Docs nói các khóa danh sách như `permissions.allow` được gộp giữa các file chứ không thay nhau ([Settings](https://code.claude.com/docs/en/settings), mục Lists merge instead of overriding), nên chép lại không cần cho hiệu lực; nó được giữ để file tầng workspace tự đủ khi đọc riêng, và để quy tắc an toàn vẫn đứng nếu một bản Claude Code sau đổi cách gộp. Ví dụ dưới là nguyên file, đúng từng byte `sync` ghi (ADR-0020).

| Toolchain | Nhận diện bằng | Lệnh được phép | Lệnh gate gợi ý | Tên miền mặc định |
| --- | --- | --- | --- | --- |
| `pnpm` | `pnpm-lock.yaml` | `Bash(pnpm test *)`, `Bash(pnpm lint *)`, `Bash(pnpm typecheck *)` | `pnpm typecheck` | `registry.npmjs.org` |
| `npm` | `package-lock.json` | `Bash(npm test *)`, `Bash(npm run lint *)`, `Bash(npm run typecheck *)` | `npm run typecheck` | `registry.npmjs.org` |
| `yarn` | `yarn.lock` | `Bash(yarn test *)`, `Bash(yarn lint *)`, `Bash(yarn typecheck *)` | `yarn typecheck` | `registry.yarnpkg.com`, `registry.npmjs.org` |
| `bun` | `bun.lock`, `bun.lockb` | `Bash(bun test *)`, `Bash(bun run lint *)`, `Bash(bun run typecheck *)` | `bun run typecheck` | `registry.npmjs.org` |
| `go` | `go.mod` | `Bash(go test *)`, `Bash(go vet *)`, `Bash(go build *)` | `go vet ./...` | `proxy.golang.org`, `sum.golang.org` |
| `uv` | `uv.lock` | `Bash(uv run pytest *)`, `Bash(uv run ruff *)`, `Bash(uv run mypy *)` | `uv run mypy .` | `pypi.org`, `files.pythonhosted.org` |

- **Nhận diện chỉ xảy ra một lần, lúc `workspace add`:** lệnh quét thư mục workspace và các thư mục con tới hai cấp tìm lockfile (bỏ qua thư mục ẩn, `node_modules`, `vendor`, không đi theo liên kết tới thư mục, đọc tối đa 4096 thư mục để `--dir ~` vẫn nhanh), rồi ghi `toolchains` tường minh vào hồ sơ để người dùng xem và sửa, kèm bảng `[workspace.<tên>.gate]` với lệnh gate gợi ý của toolchain đầu tiên, để dạng chú thích: người dùng bỏ dấu `#` thì cổng mới chạy (ADR-0029). Không có suy đoán ngầm lúc chạy.
- **Lệnh gate chỉ đến từ hồ sơ:** `gate-typecheck` chạy `[workspace.<tên>.gate].command`, bằng `/bin/sh -c` trong thư mục làm việc; workspace là `SQUADRN_WORKSPACE`, không có thì là workspace chứa thư mục làm việc. Không có lệnh đó (kể cả ngoài mọi workspace hay khi không có hồ sơ) thì cổng không chạy gì: repo không tự chọn được lệnh (ADR-0029). Lệnh không chạy được hay hết thời hạn thì cổng cho qua và báo người dùng; hồ sơ hỏng thì bỏ cổng (ADR-0022, ADR-0090).
- **Hộp của gate (ADR-0090):** model viết được thứ mà lệnh chạy, nên trên Linux, ở mức `full` và khi `sandbox` không là `false`, lệnh chạy trong `bwrap`: cả máy chỉ đọc, ghi được trong repo (không có repo thì thư mục làm việc; không bao giờ là home hay thư mục chứa home) trừ `.git`, `.claude`, `.mcp.json`, `.vscode`, `.idea`; `.git` và `.claude` chưa có thì được tạo tạm để giữ chỗ rồi xóa; không mạng, không thấy tiến trình, `/run` và `/tmp` của máy; che các nơi chứa đăng nhập mà sandbox của Claude Code che, `~/.claude`, `~/.codex`, thư mục account và socket của agent SSH hay Docker; bỏ biến chứa khóa của account; `XDG_CACHE_HOME` là `<state>/gate-cache/<workspace>`, vì cache của người dùng là nơi chương trình khác chạy mã từ đó. Mức và khóa `sandbox` chỉ được tin khi chắc phiên thuộc workspace đó, như `guard-bash`; nghi ngờ thì dùng hộp. Không dựng được hộp thì lệnh không chạy. macOS chưa có hộp.
- **Model mặc định:** `agent.model`, nếu đặt, được ghi thẳng vào khóa `model` của file tầng workspace và nhận mọi giá trị Claude Code chấp nhận, kể cả `opusplan` (Opus khi ở plan mode, tự chuyển sang Sonnet khi thực thi), `best` (cùng model với `opus`) và `default` (model mặc định của account). Nếu không đặt, `agent.tier` chọn model theo bậc và gói của account. Giá trị trong bảng `tier.claude.*` phải là `haiku`, `sonnet`, `opus`, `fable` hoặc tên model đầy đủ, không kèm `[1m]`; không dùng `best` hay `opusplan` ở đó vì giá trị bậc còn dùng cho subagent, mà khóa `model` của subagent chỉ nhận `sonnet`, `opus`, `haiku`, `fable`, tên đầy đủ hoặc `inherit` ([Subagents](https://code.claude.com/docs/en/sub-agents), ADR-0014). Người dùng vẫn đổi được model trong phiên bằng `/model` ([Model configuration](https://code.claude.com/docs/en/model-config)). Phiên bản Claude Code tối thiểu trong `internal/compat/agents.toml` là v2.1.293, bản đầu tiên hỗ trợ cả ba model mà bí danh `haiku`, `sonnet`, `opus` đang trỏ tới (Haiku 5.5, Sonnet 5.5, Opus 5.5).
- **Codex:** `agent.tier` được truyền bằng cờ ghi đè cấu hình `-c model="<model>"`. Danh sách tên miền của Codex theo workspace chưa có ở 1.0, vì cần bật cả `network_access` lẫn `network_proxy` (mục Cấu hình nền Codex); mạng của Codex giữ tắt.

Các khóa tùy chọn khác của `[workspace.<tên>.agent]`, đều ghi vào file tầng workspace:

| Khóa | Ghi thành | Mặc định | Ghi chú |
| --- | --- | --- | --- |
| `effort` | `effortLevel` | Không đặt | `low`, `medium`, `high`, `xhigh` (ADR-0014) |
| `advisor` | `advisorModel` | Không đặt | Model mạnh hơn mà Claude hỏi ý kiến trước khi chọn hướng, khi lỗi lặp lại và trước khi báo xong, ví dụ Sonnet làm chính và Opus làm advisor; rẻ hơn chạy model mạnh suốt phiên. Advisor phải mạnh bằng hoặc hơn model chính, nếu không Claude Code tự bỏ. Claude Code đã ngừng hỗ trợ và tắt từ 2027-01-05 (20/01 với một số cách trả tiền và nền tảng), trừ khi đặt `CLAUDE_CODE_ENABLE_DEPRECATED_ADVISOR=1`; `sync` và `doctor` cảnh báo (ADR-0060) ([Advisor tool](https://code.claude.com/docs/en/advisor)) |
| `code_mode` | `env.CLAUDE_CODE_EXPERIMENTAL_CODE_MODE = "1"` | Tắt | Claude viết JavaScript gọi nhiều công cụ trong một bước và chỉ đọc phần kết quả cần thiết, giảm token cho việc lặp qua nhiều file. Đang thử nghiệm, cần v2.1.323 và Opus, Sonnet hay Haiku từ 5.5, hoặc Fable từ 5.2. JavaScript và các lệnh gọi file, web, MCP của nó chạy ngoài sandbox, chỉ lệnh shell nằm trong; không chạy với account có `apiKeyHelper` và với phiên nền. Không bật cho workspace có thỏa thuận dữ liệu chặt ([Code Mode](https://code.claude.com/docs/en/code-mode)) |
| `cross_session` | `crossSessionInbound = "accept"`, bỏ quy tắc chặn `ListAgents`, thêm quy tắc cho phép `Bash(sqd ps --peers)` và hook `note-peers` ở `SessionStart` (ADR-0082) | Tắt | Cho các phiên Claude trên máy nhắn cho nhau. Chỉ bật cho workspace cá nhân chạy nhiều phiên song song (mục Launcher) |
| `trust_repos` | Không ghi; shim không thêm `--setting-sources user` | Tắt | `claude -p` và script nạp settings, `CLAUDE.md`, skill, hook và MCP server của repo trong workspace mà không hỏi. Chỉ bật khi mọi repo ở đó là của mình; `profile pull`, `init` và `sync` cảnh báo `profile.repos_trusted` khi vừa bật (ADR-0087) |
| `safety` | Bớt khóa an toàn | `full` | `full`, `basic` hoặc `off` (ADR-0080). `basic`: không ghi `sandbox.enabled`. `off`: thêm không quy tắc chặn nào ngoài `Bash(* internal secret-resolve *)`, không `disableBypassPermissionsMode`, và `guard-bash` chỉ còn chặn `secret-resolve` cùng lệnh nó không kiểm được. squadrn không nói gì chứ không tắt gì: sandbox người dùng tự bật vẫn chạy và vẫn nhận `domains` |

Preset của các toolchain nằm trong `internal/compat/toolchains.toml` (nhúng trong binary), không viết cứng trong mã: thêm một toolchain là thêm một bảng và một test, không sửa logic.

```json
{
  "$schema": "https://json.schemastore.org/claude-code-settings.json",
  "model": "sonnet",
  "effortLevel": "high",
  "advisorModel": "opus",
  "env": {
    "SQUADRN_WORKSPACE": "acme"
  },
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
      "Read(//home/you/.local/share/squadrn/accounts/**/.credentials.json)",
      "Read(//home/you/.local/share/squadrn/accounts/codex/**/auth.json)",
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

[adopt]
claude = "personal"                 # account dùng thẳng ~/.claude; sqd account adopt ghi (ADR-0079)
```

`[adopt]` nằm ở đây chứ không ở hồ sơ, vì hồ sơ dùng chung và máy khác không được lấy đăng nhập cá nhân của người khác. Mục này chỉ có hiệu lực khi hồ sơ có account Claude `subscription` tên đó; không thì `doctor` cảnh báo `account.adoption_stale`, `account add` từ chối tên đó, và `sync` bỏ mục này rồi báo `adopt.dropped`, trừ khi có `SQUADRN_PROFILE_DIR` (ADR-0079).

Khóa nào ngoài các khóa trên, kể cả trong bảng `[gate]`, là lỗi `config.invalid` nêu tên khóa và dòng của nó: gõ nhầm `require_sign = true` không được âm thầm tắt việc kiểm chữ ký (ADR-0029). `[ui].color` và `[log].level` từng được nhận mà không được đọc; nay chúng là lỗi với lý do riêng (`ui on line 1 is no longer read; delete it and use --color or NO_COLOR`), vì màu chỉ theo `--color` và `NO_COLOR` (ADR-0038).

### Shim: chọn account lúc agent khởi chạy

Thư mục `~/.local/share/squadrn/shims/` chứa hai script `claude` và `codex` gọi `squadrn internal shim <agent>`, và khi binary không còn thì dừng với mã 127 kèm lý do: shell nào cũng bỏ qua một liên kết trỏ vào chỗ trống và chạy `claude` kế tiếp trên PATH (ADR-0091); `sqd init` đưa thư mục này lên đầu PATH bằng một dòng trong file cấu hình shell, có hỏi trước. Binary được gọi như vậy, hay dưới tên `claude` hay `codex` qua `argv[0]` (liên kết của bản trước 0.11), và làm đúng sáu bước:

1. Nếu `SQUADRN_DISABLE=1`, chạy binary thật, không đổi biến account hay đối số nào.
2. Nếu `SQUADRN_SHIM_DEPTH` đã có, tăng nó thêm 1, không chọn lại account và chạy binary thật. Với `claude` trong thư mục thuộc workspace, mà `CLAUDE_CONFIG_DIR` thừa kế là của một account trong pool Claude của workspace đó, biến môi trường vẫn được đặt như bước 5 cho chính account ấy (trừ `CLAUDE_CODE_OAUTH_TOKEN` đang có) và đối số như bước 6, nên phiên mở từ trong một phiên cũng có file tầng workspace và plugin của binary đang chạy (ADR-0087); giá trị sau khi tăng vượt 3 thì dừng với `internal.unexpected` (mục Tính đúng đắn và hiệu năng). Ngoại lệ: thư mục hiện tại thuộc một workspace khác `SQUADRN_WORKSPACE` thừa kế, như khi shell mở từ một phiên rồi `cd` sang workspace khác; shim giải lại từ đầu với độ sâu 1 và đặt `SQUADRN_WORKSPACE` của workspace mới, nên lượt gọi lại sau đó vẫn được đếm. Thư mục ngoài mọi workspace không đặt lại độ sâu, vì nhánh ngoài workspace giữ nguyên `SQUADRN_WORKSPACE` và lượt nào cũng sẽ đặt lại; hồ sơ không đọc được thì giữ lượt lồng như cũ (ADR-0018).
3. Tìm binary thật: duyệt PATH, bỏ qua thư mục shim, mọi script shim, và mọi đường dẫn mà sau khi giải liên kết trỏ về chính `squadrn`; không thấy thì dừng với `dependency.missing`, hoặc `agent.not_installed` (thoát 127) khi hồ sơ đã duyệt không có account cho agent đó hay khi `SQUADRN_DISABLE=1`; hồ sơ không đọc được, `sqd run`, `sqd which` và extension của editor vẫn là `dependency.missing` (ADR-0081).
4. Giải workspace theo thư mục hiện tại, với đường dẫn đã chuẩn hóa như mục Tính di động và quy tắc tiền tố dài nhất. Nếu thư mục nằm trong một git worktree đặt ngoài mọi workspace (một số công cụ chạy agent song song đặt worktree như vậy), đọc file .git ở gốc worktree để lấy repo gốc rồi giải theo repo gốc, không cần tiến trình con. Ngoài mọi workspace: chạy binary thật, không đổi biến account hay đối số nào; hồ sơ không có account cho agent đó, lệnh mở phiên, stdout và stderr là terminal thì trước đó in `shim.unmanaged` trên stderr, một lần cho mỗi agent trên máy: tạo `hinted/<agent>` trong thư mục state trước, không tạo được thì không in (ADR-0081). Hồ sơ là bản chụp đã duyệt mà `sync` ghi (ADR-0037), không phải `squadrn.toml` trong thư mục hồ sơ. Chưa có bản chụp thì dừng với `profile.no_snapshot`, kể cả ngoài mọi workspace; hồ sơ thiếu hay sai thì dừng với `profile.not_found` hoặc `profile.invalid`, `config.toml` sai thì dừng với `config.invalid`: chạy tiếp sẽ âm thầm dùng account mặc định (ADR-0015).
5. Trong workspace: agent không có khóa trong workspace thì dừng với `workspace.agent_not_allowed`. Thư mục account, hay với Claude file tầng workspace, chưa có trên máy thì dừng với `workspace.not_synced` (ADR-0015). Nếu có: đặt biến môi trường như bảng dưới, và bỏ đặt các biến account của agent mà workspace không cho phép (`CODEX_HOME`; hay `CLAUDE_CONFIG_DIR`, `ANTHROPIC_CONFIG_DIR`, `CLAUDE_CODE_PLUGIN_DIRS`), để account của workspace khác thừa hưởng từ phiên cha không lọt vào agent lồng bên trong (ADR-0029). Khi workspace hay account Claude của phiên mới khác `SQUADRN_WORKSPACE` hay `CLAUDE_CONFIG_DIR` thừa kế, shim còn bỏ đặt các biến mà phiên Claude Code cha xuất cho lệnh nó chạy và gắn với chính phiên đó: `CLAUDECODE`, `CLAUDE_CODE_CHILD_SESSION`, `CLAUDE_CODE_SESSION_ID`, `CLAUDE_CODE_BRIDGE_SESSION_ID`, `CLAUDE_CODE_MESSAGING_SOCKET`, `CLAUDE_CODE_MESSAGING_TOKEN`, `CLAUDE_EFFORT` ([Environment variables](https://code.claude.com/docs/en/env-vars.md)); nếu không, phiên của account khác mang id phiên, socket hộp thư và token chứng minh là con của phiên cha. Các biến này chỉ bỏ trong môi trường của tiến trình, không nằm trong danh sách biến `which` báo (ADR-0036); rồi, chỉ khi lệnh mở một phiên agent, chèn đối số của tầng workspace (Claude: `--settings <file tầng workspace>`; Codex: `-c model="<model>"` nếu workspace đặt `agent.tier`) ngay sau tên lệnh, trước mọi đối số của người dùng, không bao giờ nối vào cuối. Lệnh không mở phiên giữ nguyên đối số và chỉ nhận biến môi trường: với Claude là `--version`, `-v`, `--help`, `-h` và các lệnh con `accept-program`, `auth`, `plugin`/`plugins`, `mcp`, `doctor`, `update`/`upgrade`, `install`, `setup-token`, `agents`, `auto-mode`, `import`, `purge`, `gateway`, `ultrareview`, `daemon`, `attach`, `logs`, `stop`/`kill`, `rm`, `respawn`, `self-hosted-runner`, `self-hosted-agent-proxy`; với Codex là `login`, `logout`, `completion`, `update`, `doctor`, `mcp`, `plugin`, `features`, `app`, `app-server`, `remote-control`, `sandbox`, `debug`, `apply`, `queue`, `archive`, `unarchive`, `delete`, `migrate-rollouts`, `migrate-nfs-db`, `cloud`, `exec-server`, `help`, `--version`, `--help` (Claude Code 2.1.337, codex-cli 0.171.0; ADR-0016). Danh sách nằm trong `internal/compat/agents.toml`; `sync` còn đọc mục Commands của `claude --help` và `codex --help`, lưu vào `agent-commands.json` trong thư mục state (dạng `{"claude": [...], "codex": [...]}`, tối đa 1 MiB), Compat còn có danh sách lệnh con mở phiên (`session`): với Codex là `exec`, `review`, `resume`, `fork`, `agents`; với Claude hiện rỗng, vì Claude mở phiên bằng cờ và prompt chứ không bằng lệnh con. Danh sách `server` gồm lệnh khởi động máy chủ phục vụ phiên (`remote-control`, `rc` của Claude): Claude Code từ chối `--settings` đứng trước tên lệnh, nên shim chèn ngay sau tên, và không thêm `--setting-sources` (ADR-0061). Shim quyết theo thứ tự: từ đầu tiên có trong `server` thì chèn sau tên lệnh; có trong `session` thì chèn đối số; có trong `non_session` thì giữ nguyên; có trong cache của `sync` thì giữ nguyên; còn lại coi là prompt và chèn. Danh sách `session` đứng trước cache vì mục Commands của `codex --help` liệt kê cả lệnh mở phiên. Shim chỉ đọc cache khi từ đầu tiên không có trong hai danh sách của compat. Mô tả lệnh trong mục Commands có thể xuống dòng, nên `sync` chỉ lấy tên ở dòng thụt lề đúng cột tên lệnh (ADR-0016). Phải chặt như vậy vì (kiểm trên Claude Code 2.1.334): sáu lệnh quản lý phiên nền `daemon`, `attach`, `logs`, `stop`, `rm`, `respawn` chỉ được nhận là lệnh con khi đứng ngay sau `claude`; có cờ đứng trước, Claude Code coi chúng là prompt, mở một phiên mới và tiêu token. Còn `auth`, `plugin`, `mcp` nhận cờ đứng trước nhưng từ chối cờ đặt sau (`error: unknown option '--settings'`). Codex nhận `-c` ở cả hai vị trí với mọi lệnh con (codex-cli 0.173.0). Sau đó: xóa thư mục shim khỏi PATH của tiến trình con; đặt `SQUADRN_SHIM_DEPTH=1`; rồi thay tiến trình bằng binary thật (`syscall.Exec`). Hai việc này làm ở mọi nhánh, kể cả bước 1, bước 4 ngoài workspace và bước 2 (độ sâu đã tăng), vì shim của trình quản lý phiên bản tìm lại `claude` qua PATH (INV-8, ADR-0015).
6. Với lệnh mở phiên, chèn đối số ngay sau tên lệnh; đây là bước chung của mọi cách khởi động (`arguments` trong `internal/shim`, ADR-0087). Claude nhận `--settings <file tầng workspace>`. Người dùng cũng đưa `--settings` thì Claude Code chỉ dùng cái cuối, nên shim gộp hai bên thành một file `~/.local/state/squadrn/launch/<hash>.json` (0600): giá trị của người dùng thắng và danh sách được nối, trừ `sandbox`, `permissions.deny`, `permissions.disableBypassPermissionsMode`, `claudeMdExcludes`, `disableAllHooks`, `processWrapper`, `crossSessionInbound`, `isolatePeerMachines` và `disableDeepLinkRegistration` thì giữ của workspace và báo `launch.rules_kept`; `env` của họ vào môi trường chứ không vào file (INV-6); `apiKeyHelper`, hay `env` nêu biến mà bước 5 đặt hoặc bỏ, là `launch.settings_identity`; không đọc được là `launch.settings_unreadable`. `sync` xóa file không dùng quá 30 ngày. Khi có `-p` hay `--print`, hoặc stdout không phải terminal, thêm `--setting-sources user`, trừ khi workspace có `trust_repos = true`, phiên do extension của editor mở, hay `remote-control`; `--setting-sources` người dùng tự gõ đứng sau nên thắng.

```text
SQUADRN_WORKSPACE=acme
CLAUDE_CONFIG_DIR=/home/you/.local/share/squadrn/accounts/claude/acme-claude
ANTHROPIC_CONFIG_DIR=/home/you/.local/share/squadrn/accounts/claude/acme-claude/anthropic
CLAUDE_CODE_PLUGIN_DIRS=/home/you/.local/share/squadrn/core/1.0.0/plugins   # phiên bản của binary đang chạy; đặt lên đầu, giữ thư mục người dùng đã có sau dấu :
CODEX_HOME=/home/you/.local/share/squadrn/accounts/codex/acme-codex

# Với mọi account Claude, bỏ đặt (unset, không đặt chuỗi rỗng) mọi biến chọn
# nguồn xác thực, rồi chỉ giữ lại những gì kiểu auth của account cần:
#   CLAUDE_CODE_USE_BEDROCK  CLAUDE_CODE_USE_VERTEX  CLAUDE_CODE_USE_FOUNDRY
#   CLAUDE_CODE_USE_ANTHROPIC_AWS  CLAUDE_CODE_USE_MANTLE  CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD
#   CLAUDE_CODE_OAUTH_REFRESH_TOKEN  CLAUDE_CODE_OAUTH_SCOPES  CLAUDE_CODE_PROCESS_WRAPPER (ADR-0087)
#   ANTHROPIC_AUTH_TOKEN  ANTHROPIC_API_KEY  CLAUDE_CODE_OAUTH_TOKEN  ANTHROPIC_PROFILE
#   ANTHROPIC_FEDERATION_RULE_ID  ANTHROPIC_ORGANIZATION_ID  ANTHROPIC_SERVICE_ACCOUNT_ID
#   ANTHROPIC_WORKSPACE_ID  ANTHROPIC_IDENTITY_TOKEN  ANTHROPIC_IDENTITY_TOKEN_FILE
# subscription: không giữ biến nào; đăng nhập lưu trong CLAUDE_CONFIG_DIR. Cũng bỏ ANTHROPIC_BASE_URL
#               và ANTHROPIC_CUSTOM_HEADERS, như oauth-token: chúng đưa token tới máy chủ khác hay thay
#               nó; gateway đặt trong env của settings.json của account (ADR-0087)
# api-key:      không giữ biến nào; apiKeyHelper trong settings.json của account cấp key
# oauth-token:  không giữ biến nào; ngay trước exec, shim đọc token qua tham chiếu của account
#               và đặt CLAUDE_CODE_OAUTH_TOKEN cho riêng claude; which và env không bao giờ
#               thấy giá trị (ADR-0078)
# wif:          giữ năm biến ANTHROPIC_FEDERATION_RULE_ID, ANTHROPIC_ORGANIZATION_ID,
#               ANTHROPIC_SERVICE_ACCOUNT_ID, ANTHROPIC_WORKSPACE_ID,
#               ANTHROPIC_IDENTITY_TOKEN_FILE mà job CI đặt; không biến nào là bí mật
# Với mọi account Codex trừ wif, bỏ đặt OPENAI_FEDERATION_RULE_ID và
# OPENAI_IDENTITY_TOKEN_FILE, để biến WIF còn sót không đè lên account; wif giữ cả hai.
# Với mọi account Codex, bỏ đặt CODEX_API_KEY và CODEX_ACCESS_TOKEN: Codex nhận key
# và access token qua hai biến này, và một giá trị còn sót sẽ đè lên đăng nhập trong
# CODEX_HOME của account (ADR-0014).
```

Account `oauth-token` không có token thì shim dừng với `auth.token_missing`, có mà không đọc được thì `secret.unresolved` (đều thoát 1), không dùng đăng nhập còn lưu trong thư mục account. Các lệnh trong `no_sign_in` của `agents.toml` (`setup-token`, `auth login`, `auth logout`, `daemon stop`, `--version`...) chạy không cần token, để còn làm được token mới. Shim lồng trong một phiên (bước 2) đọc token khi `CLAUDE_CONFIG_DIR` là của account như vậy mà biến thiếu, vì Claude Code không truyền token cho lệnh nó chạy; ngoài mọi workspace thì không thêm gì (INV-1, ADR-0078).

Lý do: theo [Authentication](https://code.claude.com/docs/en/authentication), Claude Code chọn nguồn xác thực theo thứ tự biến chọn nhà cung cấp đám mây (`CLAUDE_CODE_USE_BEDROCK`, `CLAUDE_CODE_USE_VERTEX`, `CLAUDE_CODE_USE_FOUNDRY`), `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_API_KEY`, `apiKeyHelper`, `CLAUDE_CODE_OAUTH_TOKEN`, profile và biến Workload Identity Federation, cuối cùng mới tới đăng nhập subscription lưu trong `CLAUDE_CONFIG_DIR`; một biến đặt rỗng vẫn chiếm chỗ ưu tiên ([WIF reference](https://platform.claude.com/docs/en/manage-claude/wif-reference)). Biến nào còn sót trong shell, ví dụ `CLAUDE_CODE_OAUTH_TOKEN` từ `claude setup-token` của một script cá nhân, sẽ âm thầm đè lên account của mọi workspace, kể cả `apiKeyHelper` của account `api-key` (nó đứng sau `ANTHROPIC_API_KEY`). Hai nguồn nằm ngoài `CLAUDE_CONFIG_DIR` nên phải tách riêng: profile do `ant auth login` ghi và đăng nhập Console không tạo API key đều lưu trong thư mục cấu hình Anthropic (mặc định `~/.config/anthropic`), dùng chung cho mọi account, và một profile `oidc_federation` đang active xếp trên đăng nhập claude.ai. Shim vì vậy đặt `ANTHROPIC_CONFIG_DIR` riêng cho từng account (việc Claude Code tôn trọng biến này nằm trong danh sách xác minh). `doctor` cảnh báo khi shell có một trong các biến trên và khi `~/.config/anthropic` có profile đang active. Từ Claude Code v2.1.347, một tổ chức có thể bắt người dùng đăng nhập LLM gateway của họ bằng tài khoản công ty, qua khóa `inferenceIdpOidc` chỉ đặt được trong managed settings; đăng nhập đó thay mọi nguồn từ `ANTHROPIC_AUTH_TOKEN` tới đăng nhập subscription, chỉ biến chọn nhà cung cấp đám mây còn đứng trên ([Authentication](https://code.claude.com/docs/en/authentication.md), mục Authentication precedence; [LLM gateway rollout](https://code.claude.com/docs/en/llm-gateway-rollout.md), mục Set up sign-in with company accounts). Trên máy như vậy mọi account squadrn đều đi qua gateway của công ty, và squadrn không tách được chúng; managed settings thuộc quản trị viên, squadrn không đổi. `doctor` in một dòng `info` khi file managed settings đặt khóa này (ADR-0050).

### Launcher: chặn phiên chạy chéo workspace

Shim chỉ bắt được phiên mà người dùng gõ `claude`. Claude Code còn tự khởi động tiến trình từ chính binary của nó, không tra PATH: background service, mọi phiên trong agent view, phiên Remote Control, teammate của agent team, và lần tự khởi động lại sau cập nhật ([Corporate launcher](https://code.claude.com/docs/en/corporate-launcher)). Mỗi account có supervisor riêng, vì supervisor chạy theo `CLAUDE_CONFIG_DIR` ([Agent view](https://code.claude.com/docs/en/agent-view)); nhưng từ agent view vẫn dispatch được phiên vào thư mục khác bằng `@<repo>`, nên một phiên của account `acme-claude` có thể chạy trong một repo cá nhân.

Tầng account vì vậy đặt `processWrapper` trỏ tới `squadrn internal launch`; Claude Code cố ý không cho đặt setting này ở tầng project. Launcher làm đúng hai việc:

1. Giải workspace của thư mục làm việc như shim, với hồ sơ tìm qua account của phiên (mục Mô hình dữ liệu, ADR-0043). Từ chối khi account đang sở hữu `CLAUDE_CONFIG_DIR` không thuộc pool Claude của workspace đó (bất kỳ account nào trong pool, không chỉ account đang được chọn, để phiên mở trước khi `sqd use` đổi account vẫn chạy tiếp; ADR-0039), hoặc khi phiên có biến `SQUADRN_WORKSPACE` (shim đặt, phiên con thừa kế) mà biến này nêu workspace khác. Biến chỉ là lời khai: tiến trình nào cũng đặt được, nên nó không bao giờ thay cho phép so account (ADR-0036). So theo workspace chứ không chỉ theo account, vì nhiều workspace có thể dùng chung một account nhưng mỗi workspace có quyền, tên miền, model và chính sách riêng. Khi từ chối, in một dòng lỗi `launch.wrong_workspace` ra stderr và thoát mã 1; Claude Code không khởi động tiến trình và hiện lý do (INV-10).
2. Trường hợp còn lại, `exec "$@"` ngay, giữ nguyên đối số, biến môi trường và thư mục làm việc. Riêng `CLAUDE_CODE_PLUGIN_DIRS` nêu thư mục plugin lõi của một phiên bản mà `sync` đã xóa, như ở phiên mở trước hai lần nâng cấp, thì được trỏ sang phiên bản đang chạy (ADR-0087). Riêng account `oauth-token` mà `CLAUDE_CODE_OAUTH_TOKEN` thiếu, như khi background service được khởi động từ lệnh của một phiên, thì launcher đọc token trước, tối đa 2 giây và không hỏi mật khẩu; không được thì cùng hai lỗi như shim (ADR-0078).

Với account nhận `~/.claude` (ADR-0079), launcher được chỉ định bằng biến `CLAUDE_CODE_PROCESS_WRAPPER` thay cho `processWrapper`, và `~/.claude` chỉ có một background service cho mọi thư mục. Khi `CLAUDE_CONFIG_DIR` không đặt, launcher vì vậy làm khác hai điểm: bỏ `SQUADRN_WORKSPACE`, `SQUADRN_SHIM_DEPTH` và `CLAUDE_CODE_PLUGIN_DIRS` khỏi môi trường của `daemon run`, để phiên của thư mục khác không thừa hưởng workspace của phiên đầu tiên; và khi không có `SQUADRN_WORKSPACE`, hồ sơ không đọc được không chặn tiến trình, vì đó có thể là phiên ngoài mọi workspace của người dùng. Hook thì chặt hơn: thư mục thuộc workspace mà thiếu `SQUADRN_WORKSPACE` là phiên không có file tầng workspace, bị chặn với `launch.no_settings`.

Kiểm trên máy thật (Claude Code 2.1.337, `docs/verification.md` mục 7) cho thấy bước 1 không đủ để giữ INV-10: Claude Code gọi launcher cho background service với thư mục làm việc là `$HOME`, và cho các tiến trình phiên "spare" chờ sẵn với thư mục làm việc là `/tmp/cc-daemon-<uid>/<id>/spare`; thư mục của phiên chỉ được gán khi spare được nhận, sau khi launcher đã chạy. Launcher vì vậy giữ bước 1 làm lớp chặn sớm cho tiến trình nào khởi động ngay trong thư mục của nó, còn INV-10 do hook `guard-workspace` của plugin lõi thực thi khi thư mục của phiên đã biết (ADR-0016): trên `UserPromptSubmit`, hook giải workspace của `cwd` trong input và so với workspace của phiên theo cùng quy tắc ở bước 1; khác thì chặn prompt bằng mã thoát 2, lý do là câu của `launch.wrong_workspace`. Phiên vào nhầm workspace vì vậy mở được nhưng không nhận được prompt nào, kể cả tin nhắn từ phiên khác. Launcher và hook dùng chung một hàm so khớp.

Launcher tuân hợp đồng trong docs: không đọc stdin, không in gì khi không lỗi, gọi chương trình khác bằng đường dẫn tuyệt đối, tới `exec` trong vài mili giây (không tiến trình con trừ lần đọc token vừa nêu, không mạng), và chạy đúng khi được gọi lồng trong chính nó. Giá trị `processWrapper` là một chuỗi, được đọc như danh sách đối số chứ không phải lệnh shell; đường dẫn binary có dấu cách thì viết danh sách dạng mảng JSON bên trong chuỗi, ví dụ `"[\"/path with space/squadrn\", \"internal\", \"launch\"]"` ([Corporate launcher](https://code.claude.com/docs/en/corporate-launcher)). Launcher bỏ các lớp `squadrn internal launch` lồng nhau ở đầu dòng lệnh (tối đa 8), và tra tên trần trong PATH mà Claude Code truyền. Setting này cần Claude Code từ v2.1.210, đã nằm trong mốc tối thiểu.

**Nhắn tin giữa các phiên** bật sẵn trên mọi phiên trên cùng máy, và Claude có thể tự gửi tin mà không cần được yêu cầu ([Cross-session messaging](https://code.claude.com/docs/en/cross-session-messaging)). Một phiên làm cho khách hàng này vì vậy có thể gửi tóm tắt sang phiên làm cho khách hàng khác. Tầng account đặt `crossSessionInbound = "refuse"` và `isolatePeerMachines = true`; tầng workspace mặc định chặn công cụ `ListAgents` để agent không dò được phiên khác. Công cụ `SendMessage` vẫn giữ, vì nó cũng dùng để nhắn cho subagent và teammate. `agent.cross_session = true` mở lại cho một workspace. `ListAgents` và tên phiên chỉ tìm được phiên cùng thư mục cấu hình, tức cùng account; tin nhắn thì tới được phiên của account khác khi gọi bằng địa chỉ `uds:` mà `/status` hiện ở dòng `Peer address` (đã kiểm với Claude Code 2.1.352). `sqd ps --peers` liệt kê các địa chỉ đó, và ở workspace bật `cross_session` hook `note-peers` nhắc Claude dùng nó (ADR-0082).

Hai đường vẫn đi ngoài cả shim lẫn launcher, và được ghi rõ trong README: phiên mở từ deep link `claude-cli://` (tầng account đặt `disableDeepLinkRegistration = "disable"` để không đăng ký mới, nhưng handler đã đăng ký vẫn hoạt động), và phiên do extension IDE khởi động bằng binary riêng của nó (lệnh `sqd ide`).

README cũng ghi ba giới hạn đã biết khác:

- Cấu hình mặc định `~/.claude` ngoài squadrn không có `processWrapper` và không có plugin lõi, nên một phiên cá nhân (mở ngoài mọi workspace hay với `SQUADRN_DISABLE=1`) dispatch bằng `@<repo>` từ agent view vào thư mục của một workspace sẽ đi vòng qua cả launcher lẫn hook `guard-workspace`, và chạy với account cá nhân.
- Phiên nền (`--bg`) của hai workspace dùng chung một account Claude đi qua cùng một background service, nên thừa kế môi trường của phiên đã mở service, kể cả `SQUADRN_WORKSPACE`. Vì vậy file tầng workspace tự nêu `SQUADRN_WORKSPACE` trong `env`, và giá trị đó thắng giá trị thừa kế. Đã kiểm với Claude Code 2.1.352: không có khóa này, `guard-workspace` chặn mọi prompt của phiên nền ở workspace thứ hai.
- Với `-p`, hay khi stdout không phải terminal, shim thêm `--setting-sources user` (bước 6), nên `claude -p` không nạp `.claude/settings.json`, `CLAUDE.md` hay skill của project, trừ khi workspace có `trust_repos` (ADR-0087). Đó là chủ ý của làn tự động; thiết lập mà lần chạy cần thì đặt ở workspace trong `squadrn.toml`, vẫn được nạp qua `--settings`.

Shim thay cho `.envrc` (ADR-0003) vì năm lý do: không ghi file nào vào thư mục dự án hay repo khách hàng; không phụ thuộc direnv; repo con có `.envrc` riêng không còn ảnh hưởng vì account được giải lúc chạy; không có bước `direnv allow`; và nâng cấp binary tự dùng plugin đúng phiên bản. Ai vẫn muốn có biến trong shell thì tự thêm `eval "$(sqd env)"` vào `.envrc` của mình; squadrn không tự ghi file đó.

Nếu thư mục plugin của phiên bản đang chạy chưa có, ví dụ ngay sau khi nâng cấp, shim tự giải nén plugin nhúng vào một thư mục tạm rồi đổi tên nguyên tử thành `core/<phiên-bản>`; đây là việc ghi duy nhất shim được làm. Khi giải nén, shim sinh `hooks.json` từ `hooks.json.tmpl` với đường dẫn binary như bước 1 của sync: `squadrn` tìm thấy trên PATH nếu đó chính là binary đang chạy, không thì binary đang chạy đã giải liên kết, vì shim chạy dưới liên kết tên `claude` (ADR-0017). Thư mục của phiên bản đang chạy đã có nhưng `hooks.json` khác bản shim sinh ra (binary đã chuyển chỗ, file hỏng) thì shim giải nén lại và thay cả thư mục theo cùng cách (ADR-0029), bằng một lần hoán đổi nguyên tử hai thư mục (`renamex_np` với `RENAME_SWAP` trên macOS, `renameat2` với `RENAME_EXCHANGE` trên Linux), để phiên nạp plugin đúng lúc đó vẫn có hook; hệ thống file không hoán đổi được thì dời thư mục cũ sang bên rồi đổi tên thư mục mới vào như trước (ADR-0036). Giải nén thất bại thì dừng với `state.core_missing`, trừ khi thư mục cũ vẫn còn. Giới hạn đã biết: extension IDE dùng binary agent riêng, không tìm qua PATH, sẽ không đi qua shim; README hướng dẫn cấu hình IDE dùng `claude` từ PATH nếu IDE cho phép.

### Manifest và lockfile

- **`manifest.json`:** mỗi mục ghi đường dẫn file (hoặc đường dẫn khóa JSON bên trong `settings.json`), hành động (`created`, `modified`), hash trước và sau, vị trí bản sao. Đây là cơ sở duy nhất của `self uninstall` và của quy tắc không ghi đè thay đổi người dùng. Một file mà sync gộp khóa vào (`settings.json` của account) chỉ có mục theo khóa, không có mục cả file, vì Claude Code tự ghi lại file này khi dùng `/config` và `/model` ([Settings](https://code.claude.com/docs/en/settings.md), mục Change a setting). Khóa là đường dẫn chấm (`sandbox.enabled`); một phần tử danh sách là đường dẫn kèm phần tử dạng JSON trong ngoặc vuông (`permissions.deny["Read(.env*)"]`); `after` là hash của giá trị JSON đã chuẩn hóa. Mục theo khóa luôn là `created`: sync không bao giờ ghi đè giá trị người dùng có trước, nên không có giá trị cũ cần khôi phục. Liên kết được ghi với hash của đích liên kết. Dòng PATH mà `init` thêm vào file khởi động của shell được ghi kèm khóa `line` chứa đúng đoạn đã thêm (`# added by squadrn` và dòng `export`), để `self uninstall` gỡ đúng đoạn đó và giữ phần người dùng sửa sau. Setting `claudeCode.claudeProcessWrapper` của editor được ghi theo khóa như `settings.json`, tên khóa là tên setting nguyên văn, vì VS Code không lồng khóa theo dấu chấm (ADR-0024). Link shim, `core/`, `agent-commands.json` và `dirs.json` không vào manifest: chỉ squadrn ghi chúng, và `self uninstall` xóa nguyên các thư mục đó hay chính file đó (ADR-0021, ADR-0043).

**Lệnh do phiên chạy tìm thư mục qua account (ADR-0043).** Launcher, hook của plugin lõi, `statusline` và `internal secret-resolve` chạy bên trong một phiên, và có công cụ khởi động Claude Code với `HOME` riêng nhưng giữ `CLAUDE_CONFIG_DIR` (review và eval của Claude Code chạy mỗi review trong một `HOME` tạm). Tính thư mục từ `HOME` thì không thấy hồ sơ, và launcher dừng mọi tiến trình của phiên đó với `profile.not_found`. Các lệnh này vì vậy tìm thư mục theo thứ tự: khi `CLAUDE_CONFIG_DIR` hay `CODEX_HOME` có dạng `<data>/accounts/<claude|codex>/<tên>` và `<data>/dirs.json` là file thường (không phải liên kết) của chính người dùng, nhóm và người khác không ghi được, schema 1, mọi đường dẫn tuyệt đối và ghi đúng `<data>` đó, thì dùng home và ba thư mục ghi trong file, kể cả để mở rộng `~` trong `dir` của workspace; không thì như mọi lệnh khác, từ `HOME`, `SQUADRN_HOME` và `XDG_*_HOME`. Không có biến môi trường nào khai thư mục: account mà INV-10 so là nguồn duy nhất, nên phép so của INV-10 không đổi. `sync` ghi lại file khi nó khác home và thư mục hiện tại; `doctor` cảnh báo `state.anchor_stale` khi file thiếu hay lệch.
- **`internal/compat/agents.toml`** (nhúng trong binary): khoảng phiên bản Claude Code và Codex đã được kiểm thử với bản phát hành này (`min_version` đến `max_version`) và `ceiling`, bản đầu tiên không còn được chấp nhận. `max_version` là bản mới nhất qua `scripts/compat-check.sh`, do `agent-compat.yml` mở PR nâng mỗi ngày, hoặc đã kiểm trên máy thật (ADR-0051). Bản mới hơn `max_version` nhưng dưới `ceiling` (kể cả bản pre-release dưới `ceiling`) được chấp nhận: `sync` chạy bình thường, `doctor` in một dòng `info`, vì Claude Code và Codex tự cập nhật nhiều lần mỗi tuần. `ceiling` tối đa là minor kế tiếp với agent từ 1.0 (Claude Code 2.1.x thì `2.2.0`) và tối đa năm minor sau `max_version` với agent 0.x (Codex 0.174.x thì `0.179.0`), vì Codex 0.x đánh số gần như mọi bản bằng minor mới; test giữ quy tắc này. Cũ hơn `min_version` (`agent.version_unsupported`, gợi ý cập nhật agent), từ `ceiling` trở lên (`agent.version_untested`) hay không đọc được phiên bản (`agent.version_unreadable`): `doctor` cảnh báo và `sync` dừng trừ khi có `--force` (ADR-0032).
