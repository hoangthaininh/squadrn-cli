// Package assets embeds the squadrn-core plugin. The shim unpacks it for the running
// version; sync renders it into each account.
package assets

import (
	"embed"
	"io/fs"
)

// Patterns name every directory: files and folders starting with a dot need "all:", and
// evals/ is left out on purpose (spec "Đánh giá cấu hình agent").
//
//go:embed all:plugins/squadrn-core/.claude-plugin plugins/squadrn-core/hooks plugins/squadrn-core/skills
var files embed.FS

// Plugins is the folder of plugins, holding squadrn-core/. A file ending in .tmpl is a
// text/template that whoever writes the plugin out renders into the file without the suffix.
func Plugins() fs.FS {
	sub, err := fs.Sub(files, "plugins")
	if err != nil {
		panic("assets: " + err.Error()) // the embed pattern above guarantees the folder
	}
	return sub
}
