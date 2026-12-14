package cli

import (
	"context"
	"errors"
	"maps"
	"os"
	"slices"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
)

// exitCheckFailed is the exit code of a check that found problems.
const exitCheckFailed = 3

// stdoutIsPipe reports whether f is a pipe or a socket, the only places secret-resolve
// writes to: a terminal shows the key, a file keeps it. Sockets must stay accepted:
// Claude Code 2.1.337 on macOS hands apiKeyHelper a socketpair, not a pipe. Tests replace it.
var stdoutIsPipe = func(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&(os.ModeNamedPipe|os.ModeSocket) != 0
}

// resolve resolves r with its backend; tests replace it.
var resolve = func(ctx context.Context, r secret.Ref) (secret.Value, error) {
	res, err := secret.For(r)
	if err != nil {
		return secret.Value{}, err
	}
	return res.Resolve(ctx, r)
}

func (a *app) newSecretCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "secret",
		Short:   msg.Text("help.secret.short", nil),
		Example: msg.Text("help.secret.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	check := &cobra.Command{
		Use:     "check",
		Short:   msg.Text("help.secret.check.short", nil),
		Example: msg.Text("help.secret.check.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runSecretCheck(cmd.Context())
		},
	}
	a.jsonFlag(check)
	check.Flags().BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	cmd.AddCommand(check)
	return cmd
}

// checkedRef is one row of secret check: the data.secrets entries of its JSON.
type checkedRef struct {
	Ref     secret.Ref `json:"ref"`
	Account string     `json:"account"`
	OK      bool       `json:"ok"`
}

// runSecretCheck resolves every reference of the profile and reports ok or fail for each,
// with the reason of a failure; no value is ever printed. A reference shared by several
// accounts is resolved once, so a password or biometric prompt appears once.
func (a *app) runSecretCheck(ctx context.Context) error {
	m, err := a.machine()
	if err != nil {
		return err
	}
	p := a.printer()
	var rows []checkedRef
	for _, name := range slices.Sorted(maps.Keys(m.Profile.Accounts)) {
		if ref := m.Profile.Accounts[name].Secret; ref != "" {
			rows = append(rows, checkedRef{Ref: ref, Account: name})
		}
	}
	results := map[secret.Ref]error{}
	for _, row := range rows {
		if _, done := results[row.Ref]; done {
			continue
		}
		done := p.Progress(msg.Text("secret.progress", map[string]string{"ref": string(row.Ref)}))
		v, err := resolve(ctx, row.Ref)
		v.Wipe()
		done()
		results[row.Ref] = err
	}
	accounts := make([]string, len(rows))
	for i, row := range rows {
		accounts[i] = row.Account
	}
	p.AlignAreas(accounts) // aligns the references
	for i, row := range rows {
		account := row.Account
		err := results[row.Ref]
		rows[i].OK = err == nil
		if err == nil {
			p.Status("ok", account, string(row.Ref))
			continue
		}
		p.Status("fail", account, msg.Text("secret.check_line", map[string]string{"ref": string(row.Ref), "reason": reason(err)}))
	}
	// The summary and the errors count references, not accounts: a reference two accounts
	// share failed once.
	var errs []*msg.Error
	for _, ref := range slices.Sorted(maps.Keys(results)) {
		if results[ref] != nil {
			errs = append(errs, unresolved(ref))
		}
	}
	failed := len(errs)
	if a.json {
		if rows == nil {
			rows = []checkedRef{}
		}
		if err := p.JSON(a.command, map[string]any{"secrets": rows}, errs); err != nil {
			return err
		}
	}
	count := strconv.Itoa(len(results))
	switch {
	case len(rows) == 0:
		p.Line(msg.Text("secret.check_none", nil))
	case failed == 0:
		p.Line(msg.Text("secret.check_clean", map[string]string{"count": count}))
	default:
		p.Line(msg.Text("secret.check_summary", map[string]string{"fail": strconv.Itoa(failed), "count": count}))
		p.Run(errs[0])
		return exitCode(exitCheckFailed)
	}
	return nil
}

// runSecretResolve writes the secret of an api-key account to stdout for Claude Code's
// apiKeyHelper, which reads it through a pipe. Anything else is refused: a terminal would
// show the key and keep it in the scrollback, a file would keep it on disk.
func (a *app) runSecretResolve(cmd *cobra.Command, name string) error {
	if !stdoutIsPipe(a.stdout) {
		return usageWhy(cmd, msg.Text("usage.secret_not_pipe", nil), msg.Text("usage.why_secret_not_pipe", nil))
	}
	m, err := a.sessionMachine()
	if err != nil {
		return err
	}
	acct, ok := m.Profile.Accounts[name]
	if !ok {
		detail := msg.Text("usage.unknown_account", map[string]string{"name": name})
		return unknownName(cmd, detail, name, slices.Collect(maps.Keys(m.Profile.Accounts)), msg.Text("usage.why_account", nil), "sqd account list")
	}
	if acct.Auth != profile.AuthAPIKey || acct.Secret == "" {
		return usageWhy(cmd, msg.Text("usage.no_secret", map[string]string{"name": name}), msg.Text("usage.why_no_secret", nil))
	}
	v, err := resolve(cmd.Context(), acct.Secret)
	if err != nil {
		return unresolved(acct.Secret)
	}
	defer v.Wipe()
	if _, err := a.stdout.Write(v.Reveal()); err != nil {
		return stdoutErr(err)
	}
	return nil
}

// unresolved is secret.unresolved for r. It names the reference and its backend, never the
// value or anything the backend printed.
func unresolved(r secret.Ref) *msg.Error {
	return msg.New("secret.unresolved", map[string]string{"ref": string(r), "backend": r.Backend()})
}

// reason says why a reference failed, from the kind of error only.
func reason(err error) string {
	var e *secret.Error
	if !errors.As(err, &e) {
		return msg.Text("secret.reason.unknown", nil)
	}
	var exit *secret.ExitError
	switch {
	case errors.As(err, &exit):
		return msg.Text("secret.reason.exit", map[string]string{"program": e.Program, "status": strconv.Itoa(exit.Code)})
	case errors.Is(err, secret.ErrInvalid):
		return msg.Text("secret.reason.invalid", nil)
	case errors.Is(err, secret.ErrNotInstalled):
		return msg.Text("secret.reason.not_installed", map[string]string{"program": e.Program})
	case errors.Is(err, secret.ErrTimeout):
		return msg.Text("secret.reason.timeout", map[string]string{"program": e.Program, "seconds": strconv.Itoa(int(secret.Timeout.Seconds()))})
	case errors.Is(err, secret.ErrEmpty):
		return msg.Text("secret.reason.empty", nil)
	case errors.Is(err, secret.ErrUnset):
		return msg.Text("secret.reason.unset", map[string]string{"name": envName(e.Ref)})
	case errors.Is(err, secret.ErrTooLarge):
		return msg.Text("secret.reason.too_large", map[string]string{"program": e.Program})
	case errors.Is(err, secret.ErrInterrupted), errors.Is(err, context.Canceled):
		return msg.Text("secret.reason.interrupted", nil)
	}
	return msg.Text("secret.reason.failed", map[string]string{"program": e.Program})
}

// envName is the variable an env: reference reads.
func envName(r secret.Ref) string {
	return string(r)[len("env:"):]
}
