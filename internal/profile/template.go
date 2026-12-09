package profile

import (
	"regexp"
	"strings"
)

// Template is the profile init --template writes, and seeds into an empty repository: the
// schema line, the schema number and comments that say how to fill and share it. It is file
// content, kept with the format it belongs to, not a message. The first line names the JSON
// Schema for Taplo and Even Better TOML (spec "Hồ sơ"); schemaURL comes from SchemaURLFor.
// It has no [defaults] table: secret_backend is read by nothing, and a profile shared by a
// Mac and a Linux machine has no single right value for it.
func Template(schemaURL string) string {
	return `#:schema ` + schemaURL + `
# squadrn profile: which account handles which workspace.
# It holds data only. Keep it in Git and share it with the people who use the same accounts.
schema = 1

# sqd account add and sqd workspace add append their tables to the end of this file. Review
# them with git -C "$(sqd profile path)" diff, then commit. For example:
#   sqd account add claude acme-claude --auth subscription --plan max
#   sqd workspace add acme --dir ~/work/acme --claude acme-claude
#
# To share this profile, create an empty Git repository, then push to it:
#   git -C "$(sqd profile path)" remote add origin <git-url>
#   git -C "$(sqd profile path)" push -u origin HEAD
# Other machines then run: sqd init --profile <git-url>
`
}

// SchemaURL is where editors fetch the JSON Schema of squadrn.toml from the main branch; it
// is the schema's $id.
const SchemaURL = schemaBase + "main" + schemaFile

const (
	schemaBase = "https://raw.githubusercontent.com/hoangthaininh/squadrn-cli/"
	schemaFile = "/schema/squadrn.schema.json"
)

// releaseVersion is a version a release is tagged with, without its "v": 1.2.3 or a
// pre-release such as 1.2.3-rc.1. A Go pseudo-version or a build suffix does not match.
var releaseVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)

// SchemaURLFor is the schema URL at the tag of version, so a profile made by a release
// names the schema that release validates; a development build names main.
func SchemaURLFor(version string) string {
	v := strings.TrimPrefix(version, "v")
	if !releaseVersion.MatchString(v) {
		return SchemaURL
	}
	return schemaBase + "v" + v + schemaFile
}

// TierTable is the [tier.claude.<plan>] table account add appends when the profile has none
// for the plan: the models of the spec's sample profile, Sonnet for deep work on Pro and
// Opus on every other plan. The user edits it like any other table.
func TierTable(plan string) string {
	deep := "opus"
	if plan == "pro" {
		deep = "sonnet"
	}
	return "[tier.claude." + plan + "]\n" +
		"fast     = \"haiku\"\n" +
		"balanced = \"sonnet\"\n" +
		"deep     = \"" + deep + "\"\n"
}
