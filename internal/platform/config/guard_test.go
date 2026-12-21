package config

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Anche un alias di os o una funzione passata come valore sono letture da centralizzare.
func TestEnvironmentAccess(t *testing.T) {
	root := "../../.."
	for _, dir := range []string{"cmd", "internal", "migrations"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path == filepath.Join(root, "internal/platform/config") || d.Name() == "testdata" || d.Name() == "dist" {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !bytes.Contains(data, []byte("Getenv")) && !bytes.Contains(data, []byte("LookupEnv")) {
				return nil
			}
			if usesEnvironment(t, path, data) {
				t.Errorf("%s: leggi l’ambiente in internal/platform/config", path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func usesEnvironment(t *testing.T, path string, data []byte) bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, data, 0)
	if err != nil {
		t.Fatal(err)
	}
	aliases := map[string]bool{}
	for _, imp := range f.Imports {
		name := strings.Trim(imp.Path.Value, "\"`")
		if name != "os" && name != "syscall" {
			continue
		}
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = true
	}
	read := func(name string) bool { return name == "Getenv" || name == "LookupEnv" }
	for n := range ast.Preorder(f) {
		switch expr := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := expr.X.(*ast.Ident); ok && aliases[id.Name] && read(expr.Sel.Name) {
				return true
			}
		case *ast.Ident:
			if aliases["."] && read(expr.Name) {
				return true
			}
		}
	}
	return false
}
