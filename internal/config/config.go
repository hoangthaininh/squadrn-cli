// Package config reads config.toml, the settings that belong to one machine rather than to
// the shared profile.
package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// FileName is the name of the machine settings file in squadrn's config directory.
const FileName = "config.toml"

// MaxGateTimeout bounds [gate].default_timeout, as the profile bounds gate.timeout.
const MaxGateTimeout = 180 * time.Second

// Config holds the keys of config.toml that this version reads. Keys of later milestones
// (ui, log) are accepted and ignored until their milestone.
type Config struct {
	ProfileDir    string        // absolute, ~ expanded; empty when the file does not set it
	TrustedCommit string        // the profile commit the user last approved; empty when unset
	RequireSigned bool          // every new profile commit needs a valid signature
	GateTimeout   time.Duration // [gate].default_timeout; 0 when the file does not set it
}

// Load reads the file at path; home expands a leading ~. A missing file is the zero Config,
// since every key has a default. A file that cannot be parsed, or a key of the wrong type,
// is msg "config.invalid".
func Load(path, home string) (Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the config path is the user's own configuration
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, msg.IOError(msg.Text("io.read", nil), path, err)
	}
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
	var c Config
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
	return c, nil
}

func invalid(path, reason string) error {
	return msg.New("config.invalid", map[string]string{"path": path, "reason": reason})
}
