# Hợp đồng mã nguồn

Một phần của [đặc tả squadrn-cli](../spec.md).

### Hợp đồng mã nguồn

Kiểu và chữ ký hàm công khai của từng package. Tên trường, tên hàm và chiều phụ thuộc là bắt buộc; phần thân hàm do người build viết.

**Chiều phụ thuộc.** `cmd/squadrn` chọn giữa `shim.Main` và `cli.Execute`. `cli` dùng mọi package khác; không package nào dùng `cli`. `shim` dùng `workspace`, `agent`, `profile`, `xdg`, `msg`, `assets`, `compat`, `ui` (ADR-0015). `agent/claude` và `agent/codex` dùng `agent`, `profile`, `secret`, `state`, `compat`, `msg`, `xdg` (ADR-0020). `profile` dùng `compat`, `msg`, `secret`, `xdg`. `workspace` dùng `profile`, `xdg`, `agent`, `agent/claude`, `agent/codex`, `config`. `config` dùng `msg`, `profile`, `xdg`. `msg` và `xdg` không dùng package nội bộ nào. Vòng phụ thuộc là lỗi build.

```go
// internal/profile
type Agent string // "claude" | "codex"
type Auth string  // "subscription" | "api-key" | "oauth-token" | "wif"
type Tier string  // "fast" | "balanced" | "deep"

type Account struct {
    Name   string
    Agent  Agent
    Plan   string     // Claude: pro | max | ultra | team | enterprise | api; Codex: tùy chọn
    Auth   Auth
    Secret   secret.Ref // chỉ có khi Auth là "api-key" hay "oauth-token"
    SecretExpires string // ngày token hết hạn, YYYY-MM-DD; chỉ với "oauth-token" (ADR-0078)
    Identity string     // email phải khớp claude auth status; rỗng: không kiểm
}

type Gate struct {
    Command string        // rỗng: dùng script "typecheck" của dự án
    Timeout time.Duration // 0: dùng [gate].default_timeout trong config.toml
}

type Workspace struct {
    Name   string
    Dir    string // tuyệt đối, đã mở rộng ~
    Pools  map[Agent][]string // account của mỗi agent, mặc định đứng đầu; thiếu agent nghĩa là không được phép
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
    TrustRepos   bool     // claude -p nạp những gì repo mang theo
    Safety       Safety   // full | basic | off (ADR-0080); rỗng: full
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
    Unchecked bool        // agent nhận token mà không kiểm (ADR-0078)
}
type StartSecret struct { // bí mật agent đọc từ biến môi trường lúc khởi động; chỉ giữ tham chiếu
    Var string
    Ref secret.Ref
}
type EnvVar struct {
    Name  string
    Value *string // nil nghĩa là unset
    List  bool    // danh sách ngăn bằng ":": đặt giá trị lên đầu, giữ phần người dùng đã có
}
func Set(name, value string) EnvVar
func Unset(name string) EnvVar
// Homes là nơi duy nhất biết thư mục của account. Lệnh dọn hay xóa chỉ dùng Root và Own.
type Homes struct {
    Dirs    xdg.Dirs
    Home    string // thư mục home, chỉ cần khi Adopted khác rỗng
    Adopted string // account Claude nhận ~/.claude; rỗng: không có (ADR-0079)
}
func (h Homes) Root() string                                // Data/accounts
func (h Homes) Own(a profile.Account) string                // thư mục squadrn tạo: Data/accounts/<agent>/<tên>
func (h Homes) Dir(a profile.Account) string                // thư mục agent dùng: Own, hay ~/.claude với account nhận nó
func (h Homes) Adopts(a profile.Account) bool
func (h Homes) Layer(a profile.Account, workspace string) string // file --settings của workspace cho account
func (h Homes) Outside(a profile.Account) string            // Own/outside.json
func (h Homes) Named(ag profile.Agent, configDir string) (string, bool) // tên account của ag dùng configDir
func SettingsFile(dirs xdg.Dirs, workspace string) string   // Data/workspaces/<tên>/settings.json
func CoreDir(dirs xdg.Dirs, version string) string          // Data/core/<phiên-bản>/plugins
func ShimDir(dirs xdg.Dirs) string                          // Data/shims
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
func (m Machine) Adapters() []agent.Adapter // theo thứ tự của profile.Agents() (ADR-0020)
func (m Machine) Adapter(a profile.Agent) agent.Adapter
func (m Machine) Resolve(dir string) (profile.Workspace, bool) // gồm worktree ngoài mọi workspace
func (m Machine) Account(ws profile.Workspace, a profile.Agent) (profile.Account, bool)
func (m Machine) Env(ws profile.Workspace) []agent.EnvVar // biến của mọi agent workspace cho phép
func (m Machine) LaunchArgs(ws profile.Workspace, a profile.Agent) []string
func (m Machine) CheckSynced(ws profile.Workspace, a profile.Agent) error // msg "workspace.not_synced"
func MainRepo(dir string) (string, bool) // repo gốc của git worktree, chỉ đọc file
func Apply(environ []string, vars []agent.EnvVar) []string

// internal/config
type Config struct{ ProfileDir, AdoptClaude string }
func Load(path, home string) (Config, error) // file thiếu: giá trị rỗng; sai: msg "config.invalid"
```
