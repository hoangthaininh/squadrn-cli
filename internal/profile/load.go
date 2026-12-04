package profile

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

// The file's shape, decoded strictly: a key not listed here is a problem.
type rawProfile struct {
	Schema    *int                    `toml:"schema"`
	Defaults  rawDefaults             `toml:"defaults"`
	Account   map[string]rawAccount   `toml:"account"`
	Workspace map[string]rawWorkspace `toml:"workspace"`
	Tier      rawTiers                `toml:"tier"`
}

type rawDefaults struct {
	SecretBackend string `toml:"secret_backend"`
}

type rawAccount struct {
	Agent    string `toml:"agent"`
	Plan     string `toml:"plan"`
	Auth     string `toml:"auth"`
	Secret   string `toml:"secret"`
	Identity string `toml:"identity"`
}

type rawWorkspace struct {
	Dir    string   `toml:"dir"`
	Client string   `toml:"client"`
	Claude string   `toml:"claude"`
	Codex  string   `toml:"codex"`
	Policy string   `toml:"policy"`
	Agent  rawAgent `toml:"agent"`
	Gate   rawGate  `toml:"gate"`
}

type rawAgent struct {
	Toolchains   []string `toml:"toolchains"`
	Tier         string   `toml:"tier"`
	Model        string   `toml:"model"`
	Advisor      string   `toml:"advisor"`
	Effort       string   `toml:"effort"`
	CodeMode     bool     `toml:"code_mode"`
	CrossSession bool     `toml:"cross_session"`
	Allow        []string `toml:"allow"`
	Domains      []string `toml:"domains"`
}

type rawGate struct {
	Command string `toml:"command"`
	Timeout string `toml:"timeout"`
}

type rawTiers struct {
	Claude map[string]map[string]string `toml:"claude"`
	Codex  map[string]string            `toml:"codex"`
}

// Load reads and validates the profile at path, expanding ~ with home. A missing file is
// profile.not_found; a profile that breaks rules is a *ValidationError listing every problem.
func Load(path, home string) (*Profile, error) {
	b, err := os.ReadFile(path) //nolint:gosec // the profile path comes from squadrn's own config
	if errors.Is(err, fs.ErrNotExist) {
		return nil, msg.New("profile.not_found", map[string]string{"path": path})
	}
	if err != nil {
		return nil, state.IOError(msg.Text("io.read", nil), path, err)
	}
	return parse(b, home)
}

// parse decodes and validates the profile in b.
func parse(b []byte, home string) (*Profile, error) {
	var raw rawProfile
	dec := toml.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var problems []Problem
	if err := dec.Decode(&raw); err != nil {
		var strict *toml.StrictMissingError
		var de *toml.DecodeError
		switch {
		case errors.As(err, &strict): // unknown keys; decoding went on past them
		case errors.As(err, &de):
			// Syntax and type errors stop decoding, so nothing else can be checked.
			return nil, &ValidationError{Problems: []Problem{decodeProblem(de)}}
		default:
			// The library misused or broken: a bug in squadrn, not a problem in the profile.
			return nil, msg.New("internal.unexpected", map[string]string{"summary": err.Error()})
		}
		for _, e := range strict.Errors {
			problems = append(problems, Problem{Path: msg.Escape(strings.Join(e.Key(), ".")), Message: msg.Text("profile.problem.unknown_key", nil)})
		}
	}
	v := &validator{home: home, problems: problems}
	p := v.profile(&raw)
	if len(v.problems) > 0 {
		return nil, v.err()
	}
	return p, nil
}

// decodeProblem turns a syntax or type error into a problem with its position. A type
// error ("cannot decode ...", "cannot store ...") gets squadrn's own sentence, because the
// library's names Go types; TestLoad_TypeErrors guards the library's wording.
func decodeProblem(de *toml.DecodeError) Problem {
	row, col := de.Position()
	line, column := strconv.Itoa(row), strconv.Itoa(col)
	reason := strings.TrimPrefix(de.Error(), "toml: ")
	if strings.HasPrefix(reason, "cannot decode ") || strings.HasPrefix(reason, "cannot store ") {
		return Problem{
			Path:    msg.Escape(strings.Join(de.Key(), ".")),
			Message: msg.Text("profile.problem.type", map[string]string{"line": line, "column": column}),
		}
	}
	return Problem{Message: msg.Text("profile.problem.syntax", map[string]string{"line": line, "column": column, "reason": reason})}
}
