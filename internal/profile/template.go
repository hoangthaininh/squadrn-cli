package profile

// Template is the profile init --template writes: the schema, the secret backend of this
// system and comments that say what to add next. It is file content, kept with the format
// it belongs to, not a message. The first line names the JSON Schema for Taplo and Even
// Better TOML (spec "Hồ sơ").
func Template(secretBackend string) string {
	return `#:schema ` + SchemaURL + `
# squadrn profile: which account handles which workspace on this machine.
# It holds data only. Keep it in Git and share it with the people who use the same accounts.
schema = 1

[defaults]
secret_backend = "` + secretBackend + `"   # pass | keychain | onepassword | env

# Add an account, then a workspace that uses it:
#   sqd account add claude acme-claude --auth subscription --plan max
#   sqd workspace add acme --dir ~/work/acme --claude acme-claude
`
}

// SchemaURL is where editors fetch the JSON Schema of squadrn.toml.
const SchemaURL = "https://raw.githubusercontent.com/hoangthaininh/squadrn-cli/main/schema/squadrn.schema.json"
