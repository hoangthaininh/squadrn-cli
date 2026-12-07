package workspace

import "github.com/hoangthaininh/squadrn-cli/internal/agent"

// Apply returns environ with vars applied; see agent.Apply, which adapters use too.
func Apply(environ []string, vars []agent.EnvVar) []string {
	return agent.Apply(environ, vars)
}
