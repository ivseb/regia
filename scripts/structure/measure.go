package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// La chiave indica il punto in cui intervenire. Un miglioramento in un
// pacchetto non compensa un nuovo uso di SQL o di mappe in un altro.
type limits map[string]map[string]int

func (l limits) add(group, key string, count int) {
	if count <= 0 {
		return
	}
	if l[group] == nil {
		l[group] = map[string]int{}
	}
	l[group][key] += count
}

type size struct{ Files, Lines int }
type report struct {
	api                                                 inventory
	sqlCalls                                            []sqlCall
	moduleUses                                          map[string]bool
	sqlConsts                                           map[string]map[string]sqlConst
	GeneratedQueries                                    int
	Packages                                            map[string]size
	Limits                                              limits
	Functions, Over200, PhysicalOver80, PhysicalOver200 int
}

func newReport() *report {
	return &report{Packages: map[string]size{}, Limits: limits{}}
}

func measure(root string) (*report, error) {
	r := newReport()
	for _, dir := range []string{"cmd", "internal", "migrations"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			name, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return r.inspect(filepath.ToSlash(name), src)
		})
		if err != nil {
			return nil, err
		}
	}
	for _, s := range r.Packages {
		r.Limits.recordMax("packageSize", "files", s.Files)
		r.Limits.recordMax("packageSize", "lines", s.Lines)
	}
	return r, nil
}

func (l limits) recordMax(group, key string, n int) {
	l.add(group, key, n-l[group][key])
}

func (r *report) inspect(path string, src []byte) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	pkg := filepath.ToSlash(filepath.Dir(path))
	r.imports(pkg, path, file)
	r.Limits.suppressions(path, file)
	// Anche le prove devono rispettare i confini. Non entrano nelle
	// dimensioni del prodotto né nel controllo di lunghezza di funlen.
	if strings.HasSuffix(path, "_test.go") {
		return nil
	}
	lines := fset.File(file.Pos()).LineCount()
	s := r.Packages[pkg]
	s.Files++
	s.Lines += lines
	r.Packages[pkg] = s
	if lines > 600 {
		r.Limits.add("longFiles", path, lines)
	}
	// Il confronto con la rigenerazione integrale in CI garantisce che questi
	// pacchetti contengano esclusivamente il codice prodotto dalle query.
	if generatedQueries(pkg, src) {
		r.GeneratedQueries += sqlCalls(file)
		return nil
	}
	r.Limits.add("sql", pkg, r.handwrittenSQL(file, path, pkg, src))
	r.Limits.add("maps", pkg, mapCount(file))
	r.api.collect(path, file)
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			name := functionName(d)
			if d.Name.IsExported() && d.Doc == nil {
				r.Limits.add("undocumented", pkg+"."+name, 1)
			}
			if d.Body != nil {
				r.length(fset, file, path, name, d)
			}
		case *ast.GenDecl:
			r.Limits.exports(pkg, d)
		}
	}
	return nil
}

// Si contano le mappe dove nascono o si conservano (letterali, variabili, campi,
// tipi), non dove passano: il parametro o il risultato di un passo estratto da
// una funzione più lunga non è una mappa in più.
func mapCount(node ast.Node) int {
	count := 0
	ast.Inspect(node, func(n ast.Node) bool {
		switch m := n.(type) {
		case *ast.FuncType:
			return false
		case *ast.MapType:
			if isIdent(m.Key, "string") && isIdent(m.Value, "any") {
				count++
			}
		}
		return true
	})
	return count
}

// mentionsMap vede anche le firme: una facciata che dichiara una mappa non è
// una semplice delega.
func mentionsMap(node ast.Node) bool {
	for n := range ast.Preorder(node) {
		if m, ok := n.(*ast.MapType); ok && isIdent(m.Key, "string") && isIdent(m.Value, "any") {
			return true
		}
	}
	return false
}

func isIdent(expr ast.Expr, name string) bool {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	return ok && id.Name == name
}

func functionName(d *ast.FuncDecl) string {
	if d.Recv == nil {
		return d.Name.Name
	}
	recv := ast.Unparen(d.Recv.List[0].Type)
	if ptr, ok := recv.(*ast.StarExpr); ok {
		recv = ast.Unparen(ptr.X)
	}
	return strings.Split(types.ExprString(recv), "[")[0] + "." + d.Name.Name
}

func (l limits) exports(pkg string, d *ast.GenDecl) {
	if d.Doc != nil {
		return
	}
	for _, spec := range d.Specs {
		var names []*ast.Ident
		switch s := spec.(type) {
		case *ast.TypeSpec:
			if s.Doc == nil {
				names = []*ast.Ident{s.Name}
			}
		case *ast.ValueSpec:
			if s.Doc == nil {
				names = s.Names
			}
		}
		for _, id := range names {
			if id.IsExported() {
				l.add("undocumented", pkg+"."+id.Name, 1)
			}
		}
	}
}

// Come funlen con ignore-comments, si escludono gli estremi e si sottrae
// una unità per commento nei gruppi interni, anche se il commento è a blocchi.
func (r *report) length(set *token.FileSet, file *ast.File, path, name string, d *ast.FuncDecl) {
	start, end := set.Position(d.Pos()).Line, set.Position(d.End()).Line
	r.Functions++
	if end-start+1 > 200 {
		r.PhysicalOver200++
	}
	if end-start+1 > 80 {
		r.PhysicalOver80++
	}
	lines := end - start - 1
	if lines <= 80 {
		return
	}
	for _, g := range file.Comments {
		if set.Position(g.Pos()).Line > start && set.Position(g.End()).Line < end {
			lines -= len(g.List)
		}
	}
	if lines > 80 {
		r.Limits.recordMax("longFunctions", path+":"+name, lines)
	}
	if lines > 200 {
		r.Over200++
	}
}

func (l limits) suppressions(path string, file *ast.File) {
	for _, g := range file.Comments {
		for _, c := range g.List {
			tag := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			if tag == "nolint" || strings.HasPrefix(tag, "nolint ") {
				l.add("nolint", path+":all", 1)
			}
			if names, ok := strings.CutPrefix(tag, "nolint:"); ok && len(strings.Fields(names)) > 0 {
				for _, name := range strings.Split(strings.Fields(names)[0], ",") {
					l.add("nolint", path+":"+name, 1)
				}
			}
		}
	}
}

func area(pkg string) string {
	if rest, ok := strings.CutPrefix(pkg, "internal/modules/"); ok {
		name, _, _ := strings.Cut(rest, "/")
		return name
	}
	return ""
}

// Di una dipendenza fra aree si contano le funzioni, le costanti e le variabili
// diverse che si usano, non i file che la importano né i tipi: dividere un file
// o dare un nome al tipo di un valore già ricevuto, come fa un passo estratto,
// non la allarga; chiamare qualcosa di nuovo dell'altra area sì.
func (r *report) imports(pkg, path string, file *ast.File) {
	l, from := r.Limits, area(pkg)
	for _, imp := range file.Imports {
		literal, err := strconv.Unquote(imp.Path.Value)
		if err != nil || !strings.HasPrefix(literal, "regia/") {
			continue
		}
		dest := strings.TrimPrefix(literal, "regia/")
		to := area(dest)
		if from != "" && to != "" && from != to {
			for _, symbol := range importedSymbols(file, imp, dest) {
				if use := pkg + " -> " + dest + " " + symbol; !r.moduleUses[use] {
					if r.moduleUses == nil {
						r.moduleUses = map[string]bool{}
					}
					r.moduleUses[use] = true
					l.add("moduleImports", pkg+" -> "+dest, 1)
				}
			}
			if !strings.HasSuffix(path, "_test.go") {
				l.recordMax("areaDependencies", from+" -> "+to, 1)
			}
		}
		if layer(dest) > layer(pkg) && layer(pkg) > 0 {
			l.add("reverseImports", path+" -> "+dest, 1)
		}
	}
}

// Il nome locale è l'alias o l'ultimo tratto del percorso. Il simbolo vuoto
// sta per la dipendenza in sé: conta uno anche quando si usano solo tipi.
func importedSymbols(file *ast.File, imp *ast.ImportSpec, dest string) []string {
	local := dest[strings.LastIndex(dest, "/")+1:]
	if imp.Name != nil {
		local = imp.Name.Name
	}
	types := typePositions(file)
	symbols := []string{""}
	for n := range ast.Preorder(file) {
		if sel, ok := n.(*ast.SelectorExpr); ok && isIdent(sel.X, local) && !types[sel] {
			symbols = append(symbols, sel.Sel.Name)
		}
	}
	return symbols
}

// typePositions riconosce dalla sintassi i selettori scritti dove va un tipo.
// Una conversione ha la forma di una chiamata e resta contata come uso.
func typePositions(file *ast.File) map[*ast.SelectorExpr]bool {
	found := map[*ast.SelectorExpr]bool{}
	var mark func(ast.Expr)
	mark = func(e ast.Expr) {
		switch x := e.(type) {
		case *ast.SelectorExpr:
			found[x] = true
		case *ast.StarExpr:
			mark(x.X)
		case *ast.ParenExpr:
			mark(x.X)
		case *ast.ArrayType:
			mark(x.Elt)
		case *ast.Ellipsis:
			mark(x.Elt)
		case *ast.ChanType:
			mark(x.Value)
		case *ast.MapType:
			mark(x.Key)
			mark(x.Value)
		case *ast.IndexExpr:
			mark(x.X)
			mark(x.Index)
		}
	}
	for n := range ast.Preorder(file) {
		switch x := n.(type) {
		case *ast.Field:
			mark(x.Type)
		case *ast.ValueSpec:
			mark(x.Type)
		case *ast.TypeSpec:
			mark(x.Type)
		case *ast.CompositeLit:
			mark(x.Type)
		case *ast.TypeAssertExpr:
			mark(x.Type)
		case *ast.CallExpr:
			if (isIdent(x.Fun, "make") || isIdent(x.Fun, "new")) && len(x.Args) > 0 {
				mark(x.Args[0])
			}
		}
	}
	return found
}

// Si controllano anche import con alias o percorsi scritti con escape.
// Le eccezioni ai confini valgono solo per il file in cui sono state motivate.
func layer(pkg string) int {
	for i, prefix := range []string{"internal/platform", "internal/engine", "internal/modules", "internal/api", "cmd"} {
		if pkg == prefix || strings.HasPrefix(pkg, prefix+"/") {
			return i + 1
		}
	}
	return 0
}

func generatedQueries(pkg string, src []byte) bool {
	switch pkg {
	case "internal/engine/internal/visibilitysql",
		"internal/modules/projects/internal/projectsql",
		"internal/modules/projects/internal/itemssql",
		"internal/modules/projects/internal/suppliersql",
		"internal/modules/projects/internal/changesql",
		"internal/modules/finance/internal/structuresql",
		"internal/modules/finance/internal/allocsql",
		"internal/modules/finance/internal/budgetsql",
		"internal/engine/approval/internal/approvalsql",
		"internal/engine/internal/processsql",
		"internal/engine/internal/controlsql",
		"internal/engine/approval/internal/policysql",
		"internal/modules/regulated/internal/regulatedsql",
		"internal/modules/processmap/internal/processmapsql",
		"internal/modules/responsibilities/internal/responsibilitiessql",
		"internal/modules/deadlines/internal/deadlinessql",
		"internal/modules/planning/internal/planboardsql",
		"internal/modules/collab/internal/collabsql",
		"internal/modules/handover/internal/handoversql",
		"internal/modules/sendback/internal/sendbacksql",
		"internal/modules/views/internal/viewssql",
		"internal/modules/demandproject/internal/demandprojectsql",
		"internal/modules/guided/internal/guidedsql",
		"internal/modules/assignments/internal/assignmentssql",
		"internal/modules/identityrules/internal/identityrulessql",
		"internal/modules/todo/internal/todosql",
		"internal/modules/access/internal/accesssql",
		"internal/modules/docplan/internal/docplansql",
		"internal/modules/continuity/internal/continuitysql",
		"internal/modules/sectest/internal/sectestsql",
		"internal/modules/suppliers/internal/vendorsql",
		"internal/modules/privacy/internal/privacysql",
		"internal/modules/portfolio/internal/portfoliosql",
		"internal/modules/setup/internal/setupsql",
		"internal/modules/programs/internal/programsql",
		"internal/modules/reorg/internal/reorgsql",
		"internal/modules/discovery/internal/discoverysql",
		"internal/modules/change/internal/changemgmtsql",
		"internal/modules/changemodel/internal/changemodelsql",
		"internal/modules/emergency/internal/emergencysql",
		"internal/modules/problems/internal/problemsql",
		"internal/ai/wiki/internal/wikisql",
		"internal/ai/internal/aisql",
		"internal/platform/tenant/internal/tenantsql",
		"internal/platform/audit/internal/auditsql",
		"internal/platform/calendar/internal/calendarsql",
		"internal/platform/separation/internal/separationsql",
		"internal/platform/rbac/internal/rbacsql",
		"internal/platform/i18n/internal/i18nsql",
		"internal/platform/auth/internal/authsql",
		"internal/platform/admin/internal/membersql",
		"internal/platform/admin/internal/rolesql",
		"internal/platform/admin/internal/idpsql",
		"internal/modules/reviews/internal/reviewsql",
		"internal/modules/architecture/internal/archsql",
		"internal/modules/requirements/internal/reqsql",
		"internal/modules/governance/internal/govsql",
		"internal/modules/testmgmt/internal/testsql",
		"internal/modules/sandbox/internal/sandboxsql",
		"internal/modules/importer/internal/importsql",
		"internal/modules/knowledge/internal/knowledgesql",
		"internal/modules/grc/internal/grcsql",
		"internal/engine/internal/elementsql",
		"internal/modules/report/internal/portalsql",
		"internal/modules/risk/internal/incidentsql",
		"internal/modules/risk/internal/risksql",
		"internal/modules/work/internal/boardsql",
		"internal/modules/report/internal/reportsql",
		"internal/modules/work/internal/timesql",
		"internal/engine/internal/fieldsql",
		"internal/engine/webhooks/internal/webhooksql",
		"internal/engine/notify/internal/notifysql",
		"internal/modules/demand/internal/requestsql",
		"internal/modules/demand/internal/campaignsql",
		"internal/modules/demand/internal/planningsql":
		return bytes.HasPrefix(src, []byte("// Code generated by sqlc. DO NOT EDIT.\n"))
	}
	return false
}
