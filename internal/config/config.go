// Package config reads config.toml, the settings that belong to one machine rather than to
// the shared profile.
package config

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// FileName is the name of the machine settings file in squadrn's config directory.
const FileName = "config.toml"

// MaxGateTimeout bounds [gate].default_timeout, as the profile bounds gate.timeout.
const MaxGateTimeout = 180 * time.Second

// DefaultUsageWarn is the usage_warn of a config.toml that does not set it: the percent of
// a rate-limit window at which the status line marks it.
const DefaultUsageWarn = 85

// Config holds the keys of config.toml that this version reads; any other key is an error.
type Config struct {
	ProfileDir    string        // absolute, ~ expanded; empty when the file does not set it
	TrustedCommit string        // the profile commit the user last approved; empty when unset
	RequireSigned bool          // every new profile commit needs a valid signature
	GateTimeout   time.Duration // [gate].default_timeout; 0 when the file does not set it
	UsageWarn     int           // 1 to 100; DefaultUsageWarn when the file does not set it
	// AdoptClaude is [adopt].claude: the Claude account that is the user's own ~/.claude on this
	// machine; empty for none (ADR 0079). Whether the profile has it is not checked here.
	AdoptClaude string
}

// Load reads the file at path; home expands a leading ~. A missing file is the zero Config,
// since every key has a default. A file that cannot be parsed, or a key of the wrong type,
// is msg "config.invalid".
func Load(path, home string) (Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the config path is the user's own configuration
	if errors.Is(err, fs.ErrNotExist) {
		return Config{UsageWarn: DefaultUsageWarn}, nil
	}
	if err != nil {
		return Config{}, msg.IOError(msg.Text("io.read", nil), path, err)
	}
	return parse(data, path, home)
}

// parse is Load for the content of the file at path.
func parse(data []byte, path, home string) (Config, error) {
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		var de *toml.DecodeError
		reason := err.Error()
		if errors.As(err, &de) {
			line, column := de.Position()
			reason = msg.Text("profile.problem.syntax", map[string]string{
				"line": strconv.Itoa(line), "column": strconv.Itoa(column), "reason": de.Error(),
			})
		}
		return Config{}, msg.New("config.invalid", map[string]string{"path": path, "reason": reason})
	}
	c := Config{UsageWarn: DefaultUsageWarn}
	if v, ok := raw["profile_dir"]; ok {
		s, isString := v.(string)
		if !isString {
			return Config{}, invalid(path, "profile_dir "+msg.Text("profile.problem.not_string", nil))
		}
		dir := xdg.Expand(s, home)
		if !filepath.IsAbs(dir) {
			return Config{}, invalid(path, "profile_dir "+msg.Text("profile.problem.relative_dir", nil))
		}
		c.ProfileDir = filepath.Clean(dir)
	}
	if v, ok := raw["trusted_commit"]; ok {
		s, isString := v.(string)
		if !isString {
			return Config{}, invalid(path, "trusted_commit "+msg.Text("profile.problem.not_string", nil))
		}
		c.TrustedCommit = s
	}
	if v, ok := raw["require_signed"]; ok {
		b, isBool := v.(bool)
		if !isBool {
			return Config{}, invalid(path, "require_signed "+msg.Text("profile.problem.not_bool", nil))
		}
		c.RequireSigned = b
	}
	if v, ok := raw["gate"]; ok {
		gate, isTable := v.(map[string]any)
		if !isTable {
			return Config{}, invalid(path, "gate "+msg.Text("profile.problem.not_table", nil))
		}
		if v, ok := gate["default_timeout"]; ok {
			const key = "gate.default_timeout "
			s, isString := v.(string)
			if !isString {
				return Config{}, invalid(path, key+msg.Text("profile.problem.not_string", nil))
			}
			d, err := time.ParseDuration(s)
			switch {
			case err != nil:
				return Config{}, invalid(path, key+msg.Text("profile.problem.duration", nil))
			case d <= 0 || d > MaxGateTimeout:
				return Config{}, invalid(path, key+msg.Text("profile.problem.timeout_range", nil))
			}
			c.GateTimeout = d
		}
	}
	if v, ok := raw["adopt"]; ok {
		adopt, isTable := v.(map[string]any)
		if !isTable {
			return Config{}, invalid(path, "adopt "+msg.Text("profile.problem.not_table", nil))
		}
		if v, ok := adopt["claude"]; ok {
			s, isString := v.(string)
			if !isString {
				return Config{}, invalid(path, "adopt.claude "+msg.Text("profile.problem.not_string", nil))
			}
			c.AdoptClaude = s
		}
	}
	if v, ok := raw["usage_warn"]; ok {
		n, isInt := v.(int64)
		if !isInt || n < 1 || n > 100 {
			return Config{}, invalid(path, "usage_warn "+msg.Text("config.problem.percent", nil))
		}
		c.UsageWarn = int(n)
	}
	if err := unknownKey(data); err != "" {
		return Config{}, invalid(path, err)
	}
	return c, nil
}

// known is every key config.toml may hold; values are not checked here.
type known struct {
	ProfileDir    any `toml:"profile_dir"`
	TrustedCommit any `toml:"trusted_commit"`
	RequireSigned any `toml:"require_signed"`
	UsageWarn     any `toml:"usage_warn"`
	Gate          struct {
		DefaultTimeout any `toml:"default_timeout"`
	} `toml:"gate"`
	Adopt struct {
		Claude any `toml:"claude"`
	} `toml:"adopt"`
}

// unknownKey names the first key config.toml does not know, with its line, or "" when there
// is none: a typo such as require_sign = true must not leave a check silently off. ui.color
// and log.level, reserved by earlier versions and never read, say so (ADR 0038).
func unknownKey(data []byte) string {
	d := toml.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var k known
	var strict *toml.StrictMissingError
	if err := d.Decode(&k); !errors.As(err, &strict) || len(strict.Errors) == 0 {
		return ""
	}
	first := strict.Errors[0]
	line, _ := first.Position()
	key := strings.Join(first.Key(), ".")
	args := map[string]string{"key": msg.Escape(key), "line": strconv.Itoa(line)}
	switch key {
	case "ui", "ui.color":
		return msg.Text("config.removed_color", map[string]string{"key": args["key"], "line": args["line"]})
	case "log", "log.level":
		return msg.Text("config.removed_key", map[string]string{"key": args["key"], "line": args["line"]})
	}
	return args["key"] + " " + msg.Text("profile.problem.unknown_key", map[string]string{"line": args["line"]})
}

func invalid(path, reason string) error {
	return msg.New("config.invalid", map[string]string{"path": path, "reason": reason})
}
