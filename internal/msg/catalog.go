package msg

// The tables below copy "Danh mục mã lỗi", "Chuỗi thông điệp" and "Chuỗi thông điệp thường"
// from docs/spec.md; they are the only source of user-visible text. A code's Run: entry is a
// command plus an optional note after it; a code with no command has only the note, an
// explanation printed without the "Run:" label.

type kind int

const (
	kindSentence kind = iota // starts uppercase, ends with a period
	kindPrompt               // a question or prompt, ends with ? or :
	kindLabel                // a heading, summary or hint, no trailing period
	kindDetail               // reads like an error's first line: lowercase, no trailing period
	kindValue                // one token without spaces: a label, a default value, a URL
	kindExamples             // help examples, one "<command>  <description>" per line
)

type code struct {
	exit int
	what phrase
	why  string
	run  string // the command to run next; empty when no command fixes the problem
	note string // prose after the command, or the whole explanation when run is empty
}

var codes = map[string]code{
	"usage.invalid": {2, p("{detail}"),
		"Check the flags for this command.",
		"sqd {command} --help", ""},
	"usage.confirmation_required": {2, p("confirmation needed but {reason}"),
		"Changes to your files need an explicit yes.",
		"sqd {command} --yes", ""},
	"dependency.missing": {4, p("{name} is not installed"),
		"squadrn needs {name} to {purpose}.",
		"open {install_url}", ""},
	"profile.not_found": {1, p("no profile found at {path}"),
		"squadrn needs a profile that maps workspaces to accounts.",
		"sqd init --template", ""},
	"profile.invalid": {1, plural("count", "profile has {count} problem", "profile has {count} problems"),
		"Fix each problem listed above, then run the command again.",
		"", "The fix is an edit to squadrn.toml."},
	"profile.dirty": {1, p("profile has uncommitted changes"),
		"Pulling now could mix your edits with incoming ones.",
		"git -C {dir} status", ""},
	"profile.history_rewritten": {1, p("profile history was rewritten upstream"),
		"This can mean the repository was tampered with; nothing was changed.",
		"", "Check with the profile's owner before trusting it again."},
	"workspace.not_found": {1, p("no workspace contains {dir}"),
		"Each workspace owns one directory tree; this directory is outside all of them.",
		"sqd workspace list", ""},
	"workspace.agent_not_allowed": {5, p(`{agent} is not configured for workspace "{workspace}"`),
		"Each workspace lists the agents it may use. To run it anyway with your default account, set SQUADRN_DISABLE=1.",
		"sqd workspace show {workspace}", ""},
	"account.exists": {1, p(`account "{name}" already exists`),
		"Account names must be unique in the profile.",
		"sqd account list", ""},
	"account.in_profile": {1, p(`account "{name}" is still in the profile`),
		"Remove it from squadrn.toml and run sqd sync before purging its directory.",
		"sqd profile path", ""},
	"auth.mismatch": {3, p("{account} is signed in with {actual}, profile says {expected}"),
		"The two methods bill and handle data differently.",
		"sqd account login {account}", ""},
	// Exit 1 when a command needs the secret; sqd secret check reports problems with exit 3.
	"secret.unresolved": {1, p("secret {ref} could not be resolved"),
		"The {backend} backend returned an error; no value was printed.",
		"{check_command}", ""},
	"agent.version_untested": {1, p("{agent} {version} is outside the tested range {min} to {max}"),
		"Behavior squadrn relies on may have changed in this version.",
		"sqd sync --force", " after reading the squadrn release notes"},
	"state.locked": {1, p("another squadrn command is changing this machine"),
		"Only one command that writes files can run at a time.",
		"", "Wait for it to finish, then run the command again."},
	"state.symlink": {1, p("{path} is a symbolic link"),
		"squadrn does not change linked files yet, so it changed nothing.",
		"", "Replace the link with a regular file to let squadrn manage it."},
	"state.invalid": {1, p("{file} is not valid squadrn state"),
		"squadrn could not read it, so nothing was changed.",
		"sqd doctor", ""},
	"state.no_home": {1, p("the HOME variable is not an absolute path"),
		"squadrn keeps its files under your home directory and will not guess another place.",
		"", "Set HOME to your home directory, then run the command again."},
	"state.io_failed": {1, p("could not {action} {path}: {reason}"),
		"squadrn stopped there and recorded any changes it had already made.",
		"", "Fix the cause above, then run the command again."},
	"state.file_changed": {1, p("{path} changed while squadrn was applying the plan"),
		"It was saved after the plan was made, so squadrn left it as it is.",
		"", "Run the command again to plan from the current content."},
	"state.core_missing": {1, p("plugin files for squadrn {version} could not be written"),
		"The shim tried to unpack them for this version and failed.",
		"sqd sync", ""},
	"internal.unexpected": {1, p("unexpected error: {summary}"),
		"This is a bug in squadrn.",
		"sqd doctor --json", ", then attach the output to a GitHub issue"},
	"auth.identity_mismatch": {3, p("{account} is signed in as {actual}, profile expects {expected}"),
		"The account may have been signed in with the wrong browser session.",
		"sqd account login {account}", ""},
	"launch.wrong_workspace": {1, p(`{dir} belongs to workspace "{target}", this session runs for "{current}"`),
		"A session keeps the account and settings of the workspace it started in.",
		"cd {dir} && claude", ""},
}

type text struct {
	kind     kind
	parts    []phrase // joined with ", "
	dropZero bool     // leave out a part whose count is 0
}

var texts = map[string]text{
	"plan.header":             {kind: kindLabel, parts: ps("Plan for account {account}")},
	"plan.machine":            {kind: kindLabel, parts: ps("Plan for this machine")},
	"plan.summary":            {kind: kindLabel, parts: ps("{create} to create", "{modify} to modify", "{delete} to delete"), dropZero: true},
	"plan.confirm":            {kind: kindPrompt, parts: ps("Apply these changes?")},
	"apply.done":              {kind: kindSentence, parts: []phrase{plural("count", "Applied {count} change.", "Applied {count} changes.")}},
	"apply.nothing":           {kind: kindSentence, parts: ps("Nothing to change.")},
	"apply.dry_run":           {kind: kindSentence, parts: ps("Dry run: nothing was changed.")},
	"apply.recovered":         {kind: kindSentence, parts: []phrase{plural("count", "Finished {count} change left by an interrupted run.", "Finished {count} changes left by an interrupted run.")}},
	"apply.recovery_conflict": {kind: kindDetail, parts: ps("{path} changed during an interrupted run; left as is")},
	"cancelled":               {kind: kindSentence, parts: ps("Cancelled; nothing was changed.")},
	"hint.next":               {kind: kindLabel, parts: ps("Next: {command}")},
	"hint.run":                {kind: kindLabel, parts: ps("Run: {command}")},
	"doctor.summary": {kind: kindLabel, parts: []phrase{
		plural("fail", "{fail} failure", "{fail} failures"),
		plural("warn", "{warn} warning", "{warn} warnings"),
	}},
	"doctor.clean":      {kind: kindSentence, parts: ps("All checks passed.")},
	"init.path_confirm": {kind: kindPrompt, parts: ps("Add this line to {file}?")},
	"init.new_shell":    {kind: kindSentence, parts: ps("Open a new shell to start using the shims.")},
	"login.done":        {kind: kindSentence, parts: ps("{account} is signed in with {method}.")},
	"purge.confirm":     {kind: kindPrompt, parts: ps(`Type "{account}" to delete {dir}:`)},
	"profile.confirm":   {kind: kindPrompt, parts: []phrase{plural("count", "Apply {count} new profile commit from {remote}?", "Apply {count} new profile commits from {remote}?")}},
	"profile.current":   {kind: kindSentence, parts: ps("Profile is up to date.")},
	"version.line":      {kind: kindLabel, parts: ps("squadrn {version} ({commit}, built {date})")},
	"version.update":    {kind: kindLabel, parts: ps("Update with: {command}")},
	"version.dev":       {kind: kindValue, parts: ps("dev")},
	"version.unknown":   {kind: kindValue, parts: ps("unknown")},

	"error.label":         {kind: kindValue, parts: ps("error:")},
	"warning.label":       {kind: kindValue, parts: ps("warning:")},
	"confirm.choices":     {kind: kindValue, parts: ps("[y/N]")},
	"confirm.choices_yes": {kind: kindValue, parts: ps("[Y/n]")},

	"io.read":   {kind: kindValue, parts: ps("read")},
	"io.write":  {kind: kindValue, parts: ps("write")},
	"io.delete": {kind: kindValue, parts: ps("delete")},
	"io.create": {kind: kindValue, parts: ps("create")},
	"io.lock":   {kind: kindValue, parts: ps("lock")},
	"io.chmod":  {kind: kindDetail, parts: ps("change the permissions of")},
	"io.stdout": {kind: kindDetail, parts: ps("standard output")},
	"io.stdin":  {kind: kindDetail, parts: ps("standard input")},
	"io.stderr": {kind: kindDetail, parts: ps("standard error")},

	"confirm.no_terminal": {kind: kindDetail, parts: ps("no terminal is attached")},
	"confirm.json":        {kind: kindDetail, parts: ps("--json never asks")},
	"confirm.quiet":       {kind: kindDetail, parts: ps("--quiet hides what would change")},

	// One problem of profile.invalid each, printed after its key path (ADR 0013).
	"profile.problem.syntax":         {kind: kindDetail, parts: ps("line {line}, column {column}: {reason}")},
	"profile.problem.unknown_key":    {kind: kindDetail, parts: ps("unknown key on line {line}")},
	"profile.problem.required":       {kind: kindDetail, parts: ps("is required")},
	"profile.problem.not_table":      {kind: kindDetail, parts: ps("must be a table")},
	"profile.problem.not_string":     {kind: kindDetail, parts: ps("must be a string")},
	"profile.problem.not_integer":    {kind: kindDetail, parts: ps("must be a whole number")},
	"profile.problem.not_bool":       {kind: kindDetail, parts: ps("must be true or false")},
	"profile.problem.not_list":       {kind: kindDetail, parts: ps("must be a list of strings")},
	"profile.problem.schema_newer":   {kind: kindDetail, parts: ps("schema {schema} needs a newer squadrn; this one reads up to {max}")},
	"profile.problem.schema_old":     {kind: kindDetail, parts: ps("schema {schema} is not supported; this squadrn reads {min} to {max}")},
	"profile.problem.schema_old_one": {kind: kindDetail, parts: ps("schema {schema} is not supported; this squadrn reads schema {max}")},
	"profile.problem.name":           {kind: kindDetail, parts: ps("names start with a letter and use 2 to 32 lowercase letters, digits or hyphens")},
	"profile.problem.backend_choice": {kind: kindDetail, parts: ps("must be pass, keychain, onepassword or env")},
	"profile.problem.agent_choice":   {kind: kindDetail, parts: ps("must be claude or codex")},
	"profile.problem.plan_choice":    {kind: kindDetail, parts: ps("must be pro, max, ultra, team, enterprise or api")},
	"profile.problem.auth_choice":    {kind: kindDetail, parts: ps("must be subscription, api-key or wif")},
	"profile.problem.tier_choice":    {kind: kindDetail, parts: ps("must be fast, balanced or deep")},
	"profile.problem.effort_choice":  {kind: kindDetail, parts: ps("must be low, medium, high or xhigh")},
	"profile.problem.secret_ref":     {kind: kindDetail, parts: ps("must be a reference starting with pass:, keychain:, op:// or env:")},
	"profile.problem.secret_unused":  {kind: kindDetail, parts: ps(`is used only with auth "api-key"`)},
	"profile.problem.wif_plan":       {kind: kindDetail, parts: ps(`auth "wif" needs plan "api" on a Claude account`)},
	"profile.problem.email":          {kind: kindDetail, parts: ps("must be an email address")},
	"profile.problem.no_account":     {kind: kindDetail, parts: ps(`account "{name}" does not exist`)},
	"profile.problem.wrong_agent":    {kind: kindDetail, parts: ps(`account "{name}" is a {agent} account`)},
	"profile.problem.relative_dir":   {kind: kindDetail, parts: ps("must be an absolute path or start with ~/")},
	"profile.problem.dir_control":    {kind: kindDetail, parts: ps("must not contain control characters")},
	"profile.problem.same_dir":       {kind: kindDetail, parts: ps(`same directory as workspace "{name}"`)},
	"profile.problem.no_tier":        {kind: kindDetail, parts: ps(`plan "{plan}" needs a [tier.claude.{plan}] table`)},
	"profile.problem.tier_model":     {kind: kindDetail, parts: ps("must be haiku, sonnet, opus, fable or a full model name")},
	"profile.problem.claude_model":   {kind: kindDetail, parts: ps("must be a Claude model alias or a full model name")},
	"profile.problem.advisor_model":  {kind: kindDetail, parts: ps("must be fable, opus, sonnet or a full model name")},
	"profile.problem.codex_model":    {kind: kindDetail, parts: ps("must be a model name")},
	"profile.problem.toolchain":      {kind: kindDetail, parts: ps(`"{name}" is not a toolchain; use pnpm, npm, yarn, bun, go or uv`)},
	"profile.problem.rule":           {kind: kindDetail, parts: ps(`"{rule}" is not a permission rule like Tool or Tool(pattern)`)},
	"profile.problem.open_rule":      {kind: kindDetail, parts: ps(`"{rule}" allows every use of a tool; name what it may run`)},
	"profile.problem.field_rule":     {kind: kindDetail, parts: ps(`"{rule}" names the tool's main field, which Claude Code ignores; write Tool(pattern)`)},
	"profile.problem.anchored_rule":  {kind: kindDetail, parts: ps(`"{rule}" starts at squadrn's folder, not the project; use ./path, //abs/path or ~/path`)},
	"profile.problem.domain":         {kind: kindDetail, parts: ps(`"{domain}" is not a domain name like example.com or *.example.com`)},
	"profile.problem.duration":       {kind: kindDetail, parts: ps(`must be a duration such as "90s"`)},
	"profile.problem.timeout_range":  {kind: kindDetail, parts: ps("must be more than 0s and at most 180s")},

	"usage.suggestion":          {kind: kindPrompt, parts: ps(`Did you mean "{suggestion}"?`)},
	"usage.unknown_command":     {kind: kindDetail, parts: ps(`unknown command "{name}"`)},
	"usage.unexpected_argument": {kind: kindDetail, parts: ps(`unexpected argument "{name}"`)},
	"usage.unknown_flag":        {kind: kindDetail, parts: ps("unknown flag {flag}")},
	"usage.flag_needs_value":    {kind: kindDetail, parts: ps("flag {flag} needs a value")},
	"usage.invalid_value":       {kind: kindDetail, parts: ps(`invalid value "{value}" for {flag}`)},
	"usage.bad_flag_syntax":     {kind: kindDetail, parts: ps("bad flag syntax {flag}")},
	"usage.flag_error":          {kind: kindDetail, parts: ps("the flags could not be read")},
	"usage.why_command":         {kind: kindSentence, parts: ps("Check the list of commands in the help.")},
	"usage.why_argument":        {kind: kindSentence, parts: ps("Check the arguments this command takes.")},
	"usage.color_choices":       {kind: kindSentence, parts: ps("Use auto, always or never.")},
	"usage.bool_choices":        {kind: kindSentence, parts: ps("Use true or false.")},

	"help.usage":            {kind: kindLabel, parts: ps("Usage:")},
	"help.usage_line":       {kind: kindLabel, parts: ps("{command} <command> [flags]")},
	"help.examples":         {kind: kindLabel, parts: ps("Examples:")},
	"help.commands":         {kind: kindLabel, parts: ps("Commands:")},
	"help.flags":            {kind: kindLabel, parts: ps("Flags:")},
	"help.docs":             {kind: kindLabel, parts: ps("Docs: {url}")},
	"help.docs_url":         {kind: kindValue, parts: ps("https://github.com/hoangthaininh/squadrn-cli")},
	"help.flag.help":        {kind: kindLabel, parts: ps("Show help for this command")},
	"help.flag.color":       {kind: kindLabel, parts: ps("When to use color: auto, always or never")},
	"help.flag.no_color":    {kind: kindLabel, parts: ps("Same as --color never")},
	"help.root.short":       {kind: kindSentence, parts: ps("Bind project directories to Claude Code and Codex accounts.")},
	"help.root.examples":    {kind: kindExamples, parts: ps("sqd version       Print the installed version\nsqd help version  Show help for one command")},
	"help.version.short":    {kind: kindSentence, parts: ps("Print the squadrn version.")},
	"help.version.examples": {kind: kindExamples, parts: ps("sqd version      Print the installed version\nsquadrn version  Same, with the full command name")},
	"help.help.short":       {kind: kindSentence, parts: ps("Show help for a command.")},
	"help.help.examples":    {kind: kindExamples, parts: ps("sqd help          List all commands\nsqd help version  Show help for one command")},
}

func p(s string) phrase { return phrase{other: s} }

func ps(ss ...string) []phrase {
	out := make([]phrase, len(ss))
	for i, s := range ss {
		out[i] = p(s)
	}
	return out
}

func plural(count, one, other string) phrase { return phrase{count: count, one: one, other: other} }
