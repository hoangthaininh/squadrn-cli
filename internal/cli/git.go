package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// gitSafe keeps git from running code a profile repository brings: no hooks, no
// filesystem monitor, no ext:: transport. Diffs also pass --no-ext-diff --no-textconv.
var gitSafe = []string{
	"-c", "core.hooksPath=/dev/null",
	"-c", "core.fsmonitor=false",
	"-c", "protocol.ext.allow=never",
}

// gitMissing is the error when git is not on PATH; init and profile pull need it.
func gitMissing() error {
	return msg.New("dependency.missing", map[string]string{
		"name": "git", "purpose": msg.Text("init.git_purpose", nil), "install_url": "https://git-scm.com/downloads",
	})
}

// gitCmd is git in dir with gitSafe, in the C locale so its output can be read.
func gitCmd(ctx context.Context, dir string, args ...string) (*exec.Cmd, error) {
	path, err := exec.LookPath("git")
	if err != nil {
		return nil, gitMissing()
	}
	full := append([]string{}, gitSafe...)
	if dir != "" {
		full = append(full, "-C", dir)
	}
	cmd := exec.CommandContext(ctx, path, append(full, args...)...) //nolint:gosec // git with fixed subcommands
	// The system config stays: it holds credential helpers such as osxkeychain.
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd, nil
}

// gitOut runs git and returns its stdout; a failure carries git's last line of stderr.
func gitOut(ctx context.Context, dir string, args ...string) (string, error) {
	cmd, err := gitCmd(ctx, dir, args...)
	if err != nil {
		return "", err
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", gitErr(subcommand(args), err, stderr.String())
	}
	return stdout.String(), nil
}

// subcommand is the git subcommand in args, after any -c name=value.
func subcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" {
			i++
			continue
		}
		return args[i]
	}
	return ""
}

// gitTerm runs git with the user's terminal on stdin and stderr, for a clone or a fetch
// that may ask for a password; its stdout goes to stderr too, as it is progress.
func (a *app) gitTerm(ctx context.Context, dir string, args ...string) error {
	cmd, err := gitCmd(ctx, dir, args...)
	if err != nil {
		return err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = a.stdin, a.stderr, a.stderr
	if err := cmd.Run(); err != nil {
		return gitErr(subcommand(args), err, "")
	}
	return nil
}

func gitErr(sub string, err error, stderr string) error {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		err = errors.New(last)
	}
	return msg.IOError(msg.Text("io.run", nil), "git "+sub, err)
}

// gitTree lists the files of a commit for profile.CheckFiles.
func gitTree(ctx context.Context, dir, commit string) ([]profile.TreeEntry, error) {
	out, err := gitOut(ctx, dir, "ls-tree", "-r", "-z", "--full-tree", commit)
	if err != nil {
		return nil, err
	}
	var files []profile.TreeEntry
	for _, rec := range strings.Split(out, "\x00") {
		meta, name, ok := strings.Cut(rec, "\t")
		if !ok {
			continue
		}
		fields := strings.Fields(meta) // mode type object
		if len(fields) == 3 {
			files = append(files, profile.TreeEntry{Mode: fields[0], Path: name})
		}
	}
	return files, nil
}

// gitHead is the commit HEAD names in dir, or "" when the repository has none yet.
func gitHead(ctx context.Context, dir string) string {
	out, err := gitOut(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// redactURL hides the credentials of a URL such as https://user:token@host/repo before it
// is printed: the password becomes ***, and so does a user name alone, which is often a
// token. A URL without credentials, or an scp-like address such as git@host:repo, is left
// as written.
func redactURL(s string) string {
	scheme, rest, ok := strings.Cut(s, "://")
	if !ok {
		return s
	}
	authority := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority = rest[:i]
	}
	at := strings.LastIndex(authority, "@")
	if at < 0 {
		return s
	}
	user, _, hasPassword := strings.Cut(authority[:at], ":")
	if !hasPassword {
		user = "***"
	} else {
		user += ":***"
	}
	return scheme + "://" + user + "@" + rest[at+1:]
}
