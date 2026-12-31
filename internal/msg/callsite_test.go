package msg

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestCallSites_SupplyEveryPlaceholder scans every non-test Go file of the module: each
// msg.New and msg.Text call names a code or key from the catalog with a literal, and its
// literal Args map holds every placeholder of every string that call can render.
func TestCallSites_SupplyEveryPlaceholder(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	calls := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") && path != root) {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		inMsg := file.Name.Name == "msg"
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := calledName(call, inMsg)
			if name != "New" && name != "Text" {
				return true
			}
			calls++
			checkCall(t, fset.Position(call.Pos()).String(), name, call)
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls == 0 {
		t.Fatal("found no msg.New or msg.Text call; the scan is broken")
	}
}

func calledName(call *ast.CallExpr, inMsg bool) string {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		if pkg, ok := fn.X.(*ast.Ident); ok && pkg.Name == "msg" {
			return fn.Sel.Name
		}
	case *ast.Ident:
		if inMsg {
			return fn.Name
		}
	}
	return ""
}

func checkCall(t *testing.T, pos, name string, call *ast.CallExpr) {
	t.Helper()
	if len(call.Args) != 2 {
		return
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok {
		// Inside msg, New and Text pass a variable through; their own tests cover them.
		if !strings.Contains(pos, filepath.Join("internal", "msg")) {
			t.Errorf("%s: %s must take a literal code or key", pos, name)
		}
		return
	}
	key, _ := strconv.Unquote(lit.Value)
	var templates []string
	if name == "New" {
		e, ok := codes[key]
		if !ok {
			t.Errorf("%s: unknown error code %q", pos, key)
			return
		}
		templates = append(e.what.forms(), e.why, e.run, e.note)
	} else {
		tx, ok := texts[key]
		if !ok {
			t.Errorf("%s: unknown text key %q", pos, key)
			return
		}
		for _, p := range tx.parts {
			templates = append(templates, p.forms()...)
		}
	}
	have, ok := literalKeys(call.Args[1])
	if !ok {
		t.Errorf("%s: %s(%q) must take a map literal or nil so placeholders can be checked", pos, name, key)
		return
	}
	have["open"] = true // RunParts supplies it
	for _, tmpl := range templates {
		for _, m := range placeholder.FindAllStringSubmatch(tmpl, -1) {
			if !have[m[1]] {
				t.Errorf("%s: %s(%q) does not supply {%s}", pos, name, key, m[1])
			}
		}
	}
}

func literalKeys(expr ast.Expr) (map[string]bool, bool) {
	keys := map[string]bool{}
	if id, ok := expr.(*ast.Ident); ok && id.Name == "nil" {
		return keys, true
	}
	comp, ok := expr.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	for _, el := range comp.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return nil, false
		}
		k, ok := kv.Key.(*ast.BasicLit)
		if !ok {
			return nil, false
		}
		s, _ := strconv.Unquote(k.Value)
		keys[s] = true
	}
	return keys, true
}
