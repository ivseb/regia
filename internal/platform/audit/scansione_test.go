package audit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Scansione del codice Go alla ricerca delle azioni del registro di audit. Serve ai controlli
// delle etichette (etichette_test.go) e delle aree (area_test.go): chi aggiunge un'azione
// nuova, anche passando da una funzione d'appoggio come `s.audit(ctx, tx, "x.y", ...)`,
// la trova qui senza dover aggiornare un elenco a mano.

var reAzione = regexp.MustCompile(`^[a-z][a-z_0-9]*(\.[a-z_0-9]+)+$`)

// radiceRepo risale dalla cartella del test fino a go.mod.
func radiceRepo(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		p := filepath.Dir(d)
		if p == d {
			t.Fatal("go.mod non trovato")
		}
		d = p
	}
}

type scansione struct {
	azioni   map[string]string // azione -> primo file in cui compare
	prefissi map[string]string // prefisso dinamico («plan.claim.») -> file
}

func strLit(e ast.Expr) (string, bool) {
	b, ok := e.(*ast.BasicLit)
	if !ok || b.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(b.Value)
	return s, err == nil
}

func nomeChiamata(c *ast.CallExpr) string {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

// scandisciAzioni trova le azioni scritte nel codice: quelle di `audit.Event{Action: ...}` e
// quelle passate alle funzioni d'appoggio che girano il parametro in `Action`.
func scandisciAzioni(t *testing.T, root string) *scansione {
	t.Helper()
	fset := token.NewFileSet()
	type file struct {
		path string
		f    *ast.File
	}
	var files []file
	for _, dir := range []string{"internal", "cmd"} {
		_ = filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			f, perr := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
			if perr == nil {
				rel, _ := filepath.Rel(root, p)
				files = append(files, file{rel, f})
			}
			return nil
		})
	}
	sc := &scansione{azioni: map[string]string{}, prefissi: map[string]string{}}
	registra := func(e ast.Expr, path string) {
		if s, ok := strLit(e); ok && reAzione.MatchString(s) {
			if _, dup := sc.azioni[s]; !dup {
				sc.azioni[s] = path
			}
		}
		if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD {
			if s, ok := strLit(b.X); ok && strings.HasSuffix(s, ".") {
				sc.prefissi[s] = path
			}
		}
	}
	// Funzioni d'appoggio: nome -> indici dei parametri che finiscono in Action.
	helpers := map[string]map[int]bool{}
	add := func(name string, i int) bool {
		if helpers[name] == nil {
			helpers[name] = map[int]bool{}
		}
		if helpers[name][i] {
			return false
		}
		helpers[name][i] = true
		return true
	}
	paramIdx := func(fd *ast.FuncDecl) map[string]int {
		m := map[string]int{}
		i := 0
		for _, fl := range fd.Type.Params.List {
			if len(fl.Names) == 0 {
				i++
			}
			for _, n := range fl.Names {
				m[n.Name] = i
				i++
			}
		}
		return m
	}
	for _, fl := range files {
		for _, d := range fl.f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			params := paramIdx(fd)
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				cl, ok := n.(*ast.CompositeLit)
				if !ok {
					return true
				}
				if sel, ok := cl.Type.(*ast.SelectorExpr); !ok || sel.Sel.Name != "Event" {
					return true
				}
				for _, el := range cl.Elts {
					kv, ok := el.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					if k, ok := kv.Key.(*ast.Ident); !ok || k.Name != "Action" {
						continue
					}
					registra(kv.Value, fl.path)
					if id, ok := kv.Value.(*ast.Ident); ok {
						if i, ok := params[id.Name]; ok {
							add(fd.Name.Name, i)
						} else {
							// Variabile locale: `action := "x.y"` e le sue riassegnazioni nella stessa funzione.
							ast.Inspect(fd.Body, func(m ast.Node) bool {
								as, ok := m.(*ast.AssignStmt)
								if !ok {
									return true
								}
								for j, lhs := range as.Lhs {
									if l, ok := lhs.(*ast.Ident); ok && l.Name == id.Name && j < len(as.Rhs) {
										registra(as.Rhs[j], fl.path)
									}
								}
								return true
							})
						}
					}
				}
				return true
			})
		}
	}
	// Chi gira un proprio parametro a una funzione d'appoggio lo è a sua volta.
	for changed := true; changed; {
		changed = false
		for _, fl := range files {
			for _, d := range fl.f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				params := paramIdx(fd)
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					c, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					for i := range helpers[nomeChiamata(c)] {
						if i < len(c.Args) {
							if id, ok := c.Args[i].(*ast.Ident); ok {
								if j, ok := params[id.Name]; ok && add(fd.Name.Name, j) {
									changed = true
								}
							}
						}
					}
					return true
				})
			}
		}
	}
	for _, fl := range files {
		ast.Inspect(fl.f, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				for i := range helpers[nomeChiamata(c)] {
					if i < len(c.Args) {
						registra(c.Args[i], fl.path)
					}
				}
			}
			return true
		})
	}
	return sc
}

func (s *scansione) ordinate() []string {
	out := make([]string, 0, len(s.azioni))
	for a := range s.azioni {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

func TestScansioneElenco(t *testing.T) {
	if os.Getenv("ELENCA_AZIONI") == "" {
		t.Skip("solo per elencare le azioni: ELENCA_AZIONI=1")
	}
	sc := scandisciAzioni(t, radiceRepo(t))
	for _, a := range sc.ordinate() {
		t.Log(a, "  ", sc.azioni[a])
	}
	for p, f := range sc.prefissi {
		t.Log("PREFISSO", p, f)
	}
}
