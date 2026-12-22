package devsecops

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Il servizio del modulo incorpora quelli dei sottopacchetti, che a loro volta incorporano
// l'interfaccia Upstream. Se un metodo elencato lì perdesse la sua implementazione, il servizio
// continuerebbe a soddisfare l'interfaccia attraverso l'interfaccia stessa e la chiamata
// tornerebbe su di sé senza fine: il compilatore non se ne accorge, questa prova sì.
func TestUpstreamMethodsAreImplemented(t *testing.T) {
	implemented := map[string]bool{}
	asked := map[string][]string{}
	services, err := filepath.Glob("*/service.go")
	if err != nil || len(services) == 0 {
		t.Fatalf("sottopacchetti non trovati: %v", err)
	}
	for _, service := range services {
		dir := filepath.Dir(service)
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if !strings.HasSuffix(file.Name(), ".go") || strings.HasSuffix(file.Name(), "_test.go") {
				continue
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, file.Name()), nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range parsed.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if receiverName(d) == "Service" {
						implemented[d.Name.Name] = true
					}
				case *ast.GenDecl:
					for _, name := range upstreamMethods(d) {
						asked[name] = append(asked[name], dir)
					}
				}
			}
		}
	}
	if len(asked) == 0 {
		t.Fatal("nessuna interfaccia Upstream trovata: la prova non guarda più nel posto giusto")
	}
	for name, dirs := range asked {
		if !implemented[name] {
			t.Errorf("%s è chiesto da %s ma nessun sottopacchetto lo implementa", name, strings.Join(dirs, ", "))
		}
	}
}

func receiverName(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) != 1 {
		return ""
	}
	expr := d.Recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if id, ok := expr.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func upstreamMethods(d *ast.GenDecl) []string {
	var names []string
	for _, spec := range d.Specs {
		ts, ok := spec.(*ast.TypeSpec)
		if !ok || ts.Name.Name != "Upstream" {
			continue
		}
		iface, ok := ts.Type.(*ast.InterfaceType)
		if !ok {
			continue
		}
		for _, method := range iface.Methods.List {
			for _, name := range method.Names {
				names = append(names, name.Name)
			}
		}
	}
	return names
}
