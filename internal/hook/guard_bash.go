package hook

import (
	"context"
	"path"
	"slices"
	"strings"
	"time"

	"mvdan.cc/sh/v3/syntax"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// GuardBash blocks destructive shell commands before Claude Code runs them (spec "Quy tắc
// của guard-bash"). It is a safety net against mistakes, not a security boundary: the
// sandbox, permission rules and branch protection are.
const GuardBash = "guard-bash"

const (
	maxCommand    = 64 << 10 // longer commands are blocked: checking them would cost too much
	maxDepth      = 8        // levels of sh -c, eval and here-documents fed to a shell
	maxUnwrap     = 16       // wrappers peeled off one command, as in sudo env timeout rm
	guardDeadline = 3 * time.Second
)

// guardBash checks tool_input.command whatever the tool: on PreToolUse the Bash matcher also
// matches Monitor commands (Claude Code docs, Hooks, "Matcher patterns").
func guardBash(ctx context.Context, in Input) Result {
	command, _ := in.ToolInput["command"].(string)
	if command == "" {
		return Result{Exit: ExitAllow}
	}
	if len(command) > maxCommand {
		return blockBash(msg.Text("hook.bash.too_long", nil))
	}
	if ctx.Err() != nil {
		return blockBash(msg.Text("hook.bash.too_slow", nil))
	}
	done := make(chan *checker, 1)
	go func() {
		c := &checker{}
		defer func() {
			if recover() != nil {
				c = &checker{} // a safety net that breaks lets the command through
			}
			done <- c
		}()
		checkCommand(c, command)
	}()
	select {
	case c := <-done:
		if c.reason != "" {
			return blockBash(c.reason)
		}
		if c.unparsed {
			return Result{Exit: ExitAllow, event: msg.Text("hook.log.unparsed", nil)}
		}
		return Result{Exit: ExitAllow}
	case <-ctx.Done():
		return blockBash(msg.Text("hook.bash.too_slow", nil))
	}
}

func blockBash(reason string) Result {
	return Result{Exit: ExitBlock, Stderr: msg.Text("hook.bash.blocked", map[string]string{"reason": reason}) +
		"\n" + msg.Text("hook.bash.intended", nil) + "\n"}
}

// checkCommand runs the check; tests replace it to make it panic.
var checkCommand = (*checker).run

// checker walks one command and keeps the first reason to block it.
type checker struct {
	reason   string // the first rule broken, as text; empty while nothing matched
	unparsed bool   // part of the command was not valid shell and went unchecked
}

func (c *checker) run(command string) { c.script(command, 0) }

func (c *checker) block(reason string) {
	if c.reason == "" {
		c.reason = reason
	}
}

// script checks shell source at a nesting depth. Statements before a syntax error are still
// checked: bash runs the lines before the one it cannot parse.
func (c *checker) script(src string, depth int) {
	if depth > maxDepth {
		c.block(msg.Text("hook.bash.too_deep", nil))
		return
	}
	p := syntax.NewParser(syntax.Variant(syntax.LangBash))
	for stmt, err := range p.StmtsSeq(strings.NewReader(src)) {
		if err != nil {
			c.unparsed = true
			return
		}
		c.walk(stmt, depth)
		if c.reason != "" {
			return
		}
	}
}

func (c *checker) walk(node syntax.Node, depth int) {
	syntax.Walk(node, func(n syntax.Node) bool {
		if c.reason != "" {
			return false
		}
		switch x := n.(type) {
		case *syntax.Stmt:
			c.stmt(x, depth)
		case *syntax.CallExpr:
			c.call(x.Args, depth)
		case *syntax.DeclClause:
			c.decl(x)
		case *syntax.BinaryCmd:
			if (x.Op == syntax.Pipe || x.Op == syntax.PipeAll) && readsScript(x.Y) && downloads(x.X) {
				c.block(msg.Text("hook.bash.pipe_shell", nil))
			}
		}
		return c.reason == ""
	})
}

// stmt checks what a statement's redirections feed it: a secret file read with <, or a
// here-document given to a shell as its script.
func (c *checker) stmt(s *syntax.Stmt, depth int) {
	shell := readsScript(s)
	for _, r := range s.Redirs {
		switch r.Op {
		case syntax.RdrIn, syntax.RdrInOut:
			if r.Word == nil {
				continue
			}
			a := wordArg(r.Word)
			if secretFile(a) {
				c.block(msg.Text("hook.bash.secret_file", nil))
			} else if shell && fedDownload(a) {
				c.block(msg.Text("hook.bash.pipe_shell", nil))
			}
		case syntax.Hdoc, syntax.DashHdoc:
			if shell && r.Hdoc != nil {
				if downloads(r.Hdoc) {
					c.block(msg.Text("hook.bash.pipe_shell", nil))
				}
				c.script(rawText(r.Hdoc), depth+1)
			}
		case syntax.WordHdoc:
			if shell && r.Word != nil {
				if a := wordArg(r.Word); a.known {
					c.script(a.text(), depth+1)
				} else if downloads(r.Word) {
					c.block(msg.Text("hook.bash.pipe_shell", nil))
				}
			}
		}
	}
}

// rawText is a here-document body with expansions left out; the walk checks those itself.
func rawText(w *syntax.Word) string {
	var b strings.Builder
	for _, part := range w.Parts {
		if lit, ok := part.(*syntax.Lit); ok {
			b.WriteString(lit.Value)
		} else {
			b.WriteString(" x ")
		}
	}
	return b.String()
}

func (c *checker) decl(d *syntax.DeclClause) {
	if d.Variant == nil || d.Variant.Value != "export" {
		return
	}
	for _, a := range d.Args {
		if !a.Naked || a.Name != nil || a.Value == nil || wordArg(a.Value).value != "-p" {
			return
		}
	}
	c.block(msg.Text("hook.bash.print_env", nil))
}

// call checks one simple command, after peeling off the wrappers that run another command.
func (c *checker) call(words []*syntax.Word, depth int) {
	cmd := resolve(args(words))
	if cmd.printsEnv {
		c.block(msg.Text("hook.bash.print_env", nil))
		return
	}
	if isShell(cmd.name) {
		if sh := shellScript(cmd.argv[1:]); sh.inline != nil && sh.inline.known {
			cmd.scripts = append(cmd.scripts, sh.inline.text())
		}
	}
	for _, s := range cmd.scripts {
		c.script(s, depth+1)
		if c.reason != "" {
			return
		}
	}
	if len(cmd.argv) > 0 {
		if reason := rule(cmd.name, cmd.argv[1:]); reason != "" {
			c.block(reason)
		}
	}
}

// command is a simple command with its wrappers peeled off.
type command struct {
	name      string // base name of the program, "" when not known
	argv      []arg
	scripts   []string // shell source the wrappers run: env -S, eval
	printsEnv bool
}

func resolve(argv []arg) command {
	var cmd command
	for range maxUnwrap {
		if len(argv) == 0 || !argv[0].known {
			cmd.argv = argv
			return cmd
		}
		name := argv[0].text()
		if name != "" {
			name = path.Base(name)
		}
		rest := argv[1:]
		switch name {
		case "sudo":
			rest = skipOptions(rest, "ughpCDrtUT", []string{"--user", "--group", "--host", "--prompt", "--chdir",
				"--close-from", "--role", "--type", "--other-user", "--command-timeout"})
		case "doas":
			rest = skipOptions(rest, "uC", nil)
		case "command":
			if hasFlag(rest, 'v') || hasFlag(rest, 'V') {
				return cmd // only looks the name up
			}
			rest = skipOptions(rest, "", nil)
		case "nohup":
		case "nice":
			rest = skipOptions(rest, "n", []string{"--adjustment"})
		case "exec":
			rest = skipOptions(rest, "a", nil)
		case "timeout":
			rest = skipOptions(rest, "sk", []string{"--signal", "--kill-after"})
			if len(rest) > 0 {
				rest = rest[1:] // the duration
			}
		case "xargs":
			rest = skipXargs(rest)
		case "env":
			var ok bool
			if rest, ok = skipEnv(rest, &cmd); !ok {
				return cmd
			}
		case "eval":
			if src, ok := joined(rest); ok {
				cmd.scripts = append(cmd.scripts, src)
			}
			return cmd
		default:
			cmd.name, cmd.argv = name, argv
			return cmd
		}
		argv = rest
	}
	cmd.argv = argv
	return cmd
}

// skipEnv peels env's options and assignments. It reports false when env runs nothing:
// then it prints the environment, unless -i emptied it.
func skipEnv(rest []arg, cmd *command) ([]arg, bool) {
	ignore := false
	for len(rest) > 0 {
		s := rest[0].text()
		switch {
		case s == "--":
			rest = rest[1:]
			goto done
		case s == "-i" || s == "-" || s == "--ignore-environment":
			ignore = true
		case s == "-u" || s == "-C" || s == "--unset" || s == "--chdir":
			if len(rest) > 1 {
				rest = rest[1:]
			}
		case s == "-S" || s == "--split-string":
			if len(rest) > 1 && rest[1].known {
				cmd.scripts = append(cmd.scripts, joinArgs(rest[1:]))
			}
			return nil, false
		case strings.HasPrefix(s, "-S"):
			cmd.scripts = append(cmd.scripts, strings.TrimPrefix(s, "-S")+" "+joinArgs(rest[1:]))
			return nil, false
		case strings.HasPrefix(s, "-") && len(s) > 1:
		case strings.Contains(s, "=") && !strings.HasPrefix(s, "="):
		default:
			goto done
		}
		rest = rest[1:]
	}
done:
	if len(rest) == 0 {
		cmd.printsEnv = !ignore && len(cmd.scripts) == 0
		return nil, false
	}
	return rest, true
}

func joinArgs(as []arg) string {
	parts := make([]string, len(as))
	for i, a := range as {
		parts[i] = a.text()
	}
	return strings.Join(parts, " ")
}

// joined is eval's script: its arguments joined by spaces, when all are known.
func joined(as []arg) (string, bool) {
	for _, a := range as {
		if !a.known {
			return "", false
		}
	}
	return joinArgs(as), len(as) > 0
}

// skipOptions drops leading options. withValue lists the short options that take a value,
// written separately or attached; long lists the long ones that do, unless written with =.
func skipOptions(rest []arg, withValue string, long []string) []arg {
	for len(rest) > 0 {
		s := rest[0].text()
		switch {
		case s == "--":
			return rest[1:]
		case strings.HasPrefix(s, "--"):
			if slices.Contains(long, s) && len(rest) > 1 {
				rest = rest[1:]
			}
		case strings.HasPrefix(s, "-") && len(s) > 1:
			if takesValue(s[1:], withValue) && len(rest) > 1 {
				rest = rest[1:]
			}
		default:
			return rest
		}
		rest = rest[1:]
	}
	return rest
}

// takesValue reports whether a cluster of short options ends with one that takes the next
// word as its value: an option with a value attached, as in -n10, takes none.
func takesValue(cluster, withValue string) bool {
	for i := 0; i < len(cluster); i++ {
		if strings.IndexByte(withValue, cluster[i]) >= 0 {
			return i == len(cluster)-1
		}
	}
	return false
}

func skipXargs(rest []arg) []arg {
	for len(rest) > 0 {
		s := rest[0].text()
		switch {
		case s == "--":
			return rest[1:]
		case s == "-I" || s == "-n" || s == "-P" || s == "-L" || s == "-d" || s == "-E" || s == "-s" || s == "-a" ||
			s == "--max-args" || s == "--max-procs" || s == "--delimiter" || s == "--arg-file" ||
			s == "--max-chars" || s == "--process-slot-var":
			if len(rest) > 1 {
				rest = rest[1:]
			}
		case strings.HasPrefix(s, "-") && len(s) > 1:
		default:
			return rest
		}
		rest = rest[1:]
	}
	return rest
}

func hasFlag(as []arg, flag byte) bool {
	for _, a := range as {
		s := a.text()
		if s == "--" || !strings.HasPrefix(s, "-") || strings.HasPrefix(s, "--") {
			return false
		}
		if strings.IndexByte(s[1:], flag) >= 0 {
			return true
		}
	}
	return false
}

// rule returns the reason a command breaks a rule, or "" when it breaks none.
func rule(name string, rest []arg) string {
	switch {
	case name == "rm":
		if recursive(rest, "rR", "--recursive", true) && anyTarget(rest, rootHomeOrStar) {
			return msg.Text("hook.bash.rm_root", nil)
		}
	case name == "git":
		if forcePush(rest) {
			return msg.Text("hook.bash.force_push", nil)
		}
	case name == "mkfs" || strings.HasPrefix(name, "mkfs."):
		return msg.Text("hook.bash.mkfs", nil)
	case name == "dd":
		for _, a := range rest {
			if dev, ok := strings.CutPrefix(a.text(), "of=/dev/"); ok && a.known && !harmlessDevice(dev) {
				return msg.Text("hook.bash.dd_device", nil)
			}
		}
	case name == "chmod" || name == "chown":
		if recursive(rest, "R", "--recursive", false) && anyTarget(rest, isRoot) {
			return msg.Text("hook.bash.chmod_root", nil)
		}
	case name == "printenv":
		if !slices.ContainsFunc(rest, func(a arg) bool { return !strings.HasPrefix(a.text(), "-") }) {
			return msg.Text("hook.bash.print_env", nil)
		}
	case name == "source" || name == ".":
		if len(rest) > 0 && fedDownload(rest[0]) {
			return msg.Text("hook.bash.pipe_shell", nil)
		}
		if anySecret(rest) {
			return msg.Text("hook.bash.secret_file", nil)
		}
	case slices.Contains([]string{"cat", "less", "more", "head", "tail", "cp"}, name):
		if anySecret(rest) {
			return msg.Text("hook.bash.secret_file", nil)
		}
	case isShell(name):
		sh := shellScript(rest)
		if sh.file != nil && fedDownload(*sh.file) || sh.inline != nil && !sh.inline.known && downloads(sh.inline.word) {
			return msg.Text("hook.bash.pipe_shell", nil)
		}
	}
	return ""
}

// fedDownload reports whether a is a process substitution that downloads, as in
// bash <(curl ...).
func fedDownload(a arg) bool {
	if a.known || a.word == nil {
		return false
	}
	for _, part := range a.word.Parts {
		if ps, ok := part.(*syntax.ProcSubst); ok && downloads(ps) {
			return true
		}
	}
	return false
}

func isShell(name string) bool { return name == "sh" || name == "bash" || name == "zsh" }

// shellArgs is how a shell was asked to get its script.
type shellArgs struct {
	inline *arg // the -c string
	file   *arg // the script file
	stdin  bool // reads its script from stdin: no -c and no file, or -s
}

func shellScript(rest []arg) shellArgs {
	var s shellArgs
	wantC, short := false, false
	for i := 0; i < len(rest); i++ {
		t := rest[i].text()
		switch {
		case t == "--" || t == "-":
			if i+1 < len(rest) {
				s.pick(&rest[i+1], wantC)
			}
			s.stdin = s.stdin || !wantC && s.file == nil
			return s
		case t == "-o" || t == "+o" || t == "-O" || t == "+O" || t == "--rcfile" || t == "--init-file":
			i++
		case !short && strings.HasPrefix(t, "--") && longOption(t[2:]):
			// bash reads long options only before the short ones
		case t != "" && t[0] == '-' && letters(t[1:]):
			short = true
			wantC = wantC || strings.ContainsRune(t[1:], 'c')
			s.stdin = s.stdin || strings.ContainsRune(t[1:], 's')
		case t != "" && t[0] == '+' && letters(t[1:]):
		default:
			s.pick(&rest[i], wantC)
			return s
		}
	}
	s.stdin = s.stdin || !wantC
	return s
}

// longOption reports a name such as login or init-file: letters and inner dashes.
func longOption(name string) bool {
	return letters(strings.ReplaceAll(name, "-", "a")) && !strings.HasPrefix(name, "-")
}

// letters reports a cluster of short options: one or more ASCII letters.
func letters(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i] | 0x20; c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

func (s *shellArgs) pick(a *arg, wantC bool) {
	if wantC {
		s.inline = a
		return
	}
	s.file = a
}

// readsScript reports whether a statement is a shell reading its script from stdin, alone
// or inside a subshell or a brace group.
func readsScript(s *syntax.Stmt) bool {
	if s == nil {
		return false
	}
	var stmts []*syntax.Stmt
	switch x := s.Cmd.(type) {
	case *syntax.Subshell:
		stmts = x.Stmts
	case *syntax.Block:
		stmts = x.Stmts
	}
	if stmts != nil {
		return slices.ContainsFunc(stmts, readsScript)
	}
	call, ok := s.Cmd.(*syntax.CallExpr)
	if !ok {
		return false
	}
	cmd := resolve(args(call.Args))
	if !isShell(cmd.name) {
		return false
	}
	sh := shellScript(cmd.argv[1:])
	return sh.stdin && sh.inline == nil
}

// downloads reports whether a node runs curl or wget anywhere inside it.
func downloads(node syntax.Node) bool {
	found := false
	syntax.Walk(node, func(n syntax.Node) bool {
		if call, ok := n.(*syntax.CallExpr); ok {
			if name := resolve(args(call.Args)).name; name == "curl" || name == "wget" {
				found = true
			}
		}
		return !found
	})
	return found
}

// recursive reports whether the options ask for recursion: a short option in letters, alone
// or in a cluster, or the long option or, when abbrev is set, a prefix of it, as GNU allows.
func recursive(rest []arg, letters, long string, abbrev bool) bool {
	for _, a := range rest {
		s := a.text()
		switch {
		case s == "--":
			return false
		case strings.HasPrefix(s, "--"):
			if s == long || abbrev && len(s) >= 3 && strings.HasPrefix(long, s) {
				return true
			}
		case strings.HasPrefix(s, "-") && len(s) > 1:
			if strings.ContainsAny(s[1:], letters) {
				return true
			}
		}
	}
	return false
}

// anyTarget reports whether an operand, an argument that is not an option or comes after
// --, matches.
func anyTarget(rest []arg, match func(arg) bool) bool {
	operands := false
	for _, a := range rest {
		s := a.text()
		if !operands && s == "--" {
			operands = true
			continue
		}
		if !operands && strings.HasPrefix(s, "-") && len(s) > 1 {
			continue
		}
		if match(a) {
			return true
		}
	}
	return false
}

// rootHomeOrStar matches /, ~, $HOME, and a bare *, with any trailing / or /* dropped.
func rootHomeOrStar(a arg) bool {
	if !a.known {
		return false
	}
	if a.value == markStar {
		return true
	}
	return isRoot(a) || trimTail(a.value) == markTilde || trimTail(a.value) == markHome
}

func isRoot(a arg) bool {
	return a.known && strings.HasPrefix(a.value, "/") && trimTail(a.value) == ""
}

func trimTail(s string) string {
	s = strings.TrimSuffix(s, "/"+markStar)
	return strings.TrimRight(s, "/")
}

// forcePush reports a git push with --force, -f or a +refspec and no --force-with-lease.
func forcePush(rest []arg) bool {
	rest = skipOptions(rest, "Cc", []string{"--git-dir", "--work-tree", "--namespace", "--super-prefix", "--config-env", "--exec-path"})
	if len(rest) == 0 || rest[0].text() != "push" {
		return false
	}
	force, lease := false, false
	for _, a := range rest[1:] {
		s := a.text()
		switch {
		case s == "--force":
			force = true
		case s == "--force-with-lease" || strings.HasPrefix(s, "--force-with-lease="):
			lease = true
		case strings.HasPrefix(s, "--"):
		case strings.HasPrefix(s, "-") && len(s) > 1:
			cluster, _, _ := strings.Cut(s[1:], "o") // -o takes the rest as its value
			if strings.ContainsRune(cluster, 'f') {
				force = true
			}
		case strings.HasPrefix(s, "+") && len(s) > 1:
			force = true
		}
	}
	return force && !lease
}

func harmlessDevice(dev string) bool {
	switch dev {
	case "null", "stdout", "stderr", "tty":
		return true
	}
	n, ok := strings.CutPrefix(dev, "fd/")
	return ok && n != "" && strings.Trim(n, "0123456789") == "" // /dev/fd/N only, never a path
}

func anySecret(rest []arg) bool { return slices.ContainsFunc(rest, secretFile) }

// secretFile matches the patterns of the Read deny rules: .env*, *.pem and *.key.
func secretFile(a arg) bool {
	if !a.known {
		return false
	}
	base := path.Base(a.text())
	return strings.HasPrefix(base, ".env") || strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key")
}
