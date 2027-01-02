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
	for pkg, s := range r.Packages {
		if pkg == tableCatalogue {
			continue
		}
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

// tableCatalogue contiene solo il catalogo delle tabelle generato dalle migrazioni: cresce con ogni
// tabella e la CI lo confronta con la rigenerazione integrale. Resta nel resoconto, ma non decide la
// dimensione massima dei pacchetti, che riguarda il codice scritto a mano.
const tableCatalogue = "internal/platform/db/schema"

// queryPackages elenca i pacchetti che contengono solo il codice generato dalle query.
var queryPackages = map[string]bool{
	"internal/devtools/demo/internal/demosql":                                 true,
	"internal/platform/modules/internal/modulesql":                            true,
	"internal/engine/internal/visibilitysql":                                  true,
	"internal/modules/projects/internal/projectsql":                           true,
	"internal/modules/projects/internal/itemssql":                             true,
	"internal/modules/projects/internal/oversightsql":                         true,
	"internal/modules/projects/internal/suppliersql":                          true,
	"internal/modules/projects/internal/changesql":                            true,
	"internal/modules/finance/internal/structuresql":                          true,
	"internal/modules/finance/internal/allocsql":                              true,
	"internal/modules/finance/internal/budgetsql":                             true,
	"internal/modules/finance/asks/internal/asksql":                           true,
	"internal/modules/finance/funds/internal/fundsql":                         true,
	"internal/engine/approval/internal/approvalsql":                           true,
	"internal/engine/internal/processsql":                                     true,
	"internal/engine/internal/controlsql":                                     true,
	"internal/engine/approval/internal/policysql":                             true,
	"internal/modules/devsecops/internal/releasesql":                          true,
	"internal/modules/devsecops/internal/pipelinesql":                         true,
	"internal/modules/devsecops/internal/devboardsql":                         true,
	"internal/modules/devsecops/internal/metricssql":                          true,
	"internal/modules/devsecops/internal/remedysql":                           true,
	"internal/modules/devsecops/internal/posturesql":                          true,
	"internal/modules/devsecops/internal/connectsql":                          true,
	"internal/modules/devsecops/internal/hostingsql":                          true,
	"internal/modules/devsecops/internal/vulnsql":                             true,
	"internal/modules/devsecops/internal/deploysql":                           true,
	"internal/modules/devsecops/internal/coresql":                             true,
	"internal/modules/devsecops/internal/plansql":                             true,
	"internal/modules/devsecops/internal/opssql":                              true,
	"internal/modules/devsecops/internal/gatesql":                             true,
	"internal/modules/devsecops/scenarios/internal/scenariosql":               true,
	"internal/modules/devsecops/connectors/github/internal/githubsql":         true,
	"internal/modules/devsecops/connectors/gitlab/internal/gitlabsql":         true,
	"internal/modules/devsecops/connectors/servicenow/internal/servicenowsql": true,
	"internal/modules/devsecops/connectors/sonar/internal/sonarsql":           true,
	"internal/modules/devsecops/connectors/exploited/internal/exploitedsql":   true,
	"internal/modules/devsecops/connectors/alm/internal/almsql":               true,
	"internal/modules/devsecops/connectors/gitea/internal/giteasql":           true,
	"internal/modules/regulated/internal/regulatedsql":                        true,
	"internal/modules/processmap/internal/processmapsql":                      true,
	"internal/modules/responsibilities/internal/responsibilitiessql":          true,
	"internal/modules/deadlines/internal/deadlinessql":                        true,
	"internal/modules/planning/internal/planboardsql":                         true,
	"internal/modules/collab/internal/collabsql":                              true,
	"internal/modules/handover/internal/handoversql":                          true,
	"internal/modules/sendback/internal/sendbacksql":                          true,
	"internal/modules/views/internal/viewssql":                                true,
	"internal/modules/demandproject/internal/demandprojectsql":                true,
	"internal/modules/guided/internal/guidedsql":                              true,
	"internal/modules/assignments/internal/assignmentssql":                    true,
	"internal/modules/identityrules/internal/identityrulessql":                true,
	"internal/modules/todo/internal/todosql":                                  true,
	"internal/modules/access/internal/accesssql":                              true,
	"internal/modules/docplan/internal/docplansql":                            true,
	"internal/modules/externals/internal/externalsql":                         true,
	"internal/modules/continuity/internal/continuitysql":                      true,
	"internal/modules/sectest/internal/sectestsql":                            true,
	"internal/modules/suppliers/internal/vendorsql":                           true,
	"internal/modules/privacy/internal/privacysql":                            true,
	"internal/modules/portfolio/internal/portfoliosql":                        true,
	"internal/modules/setup/internal/setupsql":                                true,
	"internal/modules/programs/internal/programsql":                           true,
	"internal/modules/reorg/internal/reorgsql":                                true,
	"internal/modules/discovery/internal/discoverysql":                        true,
	"internal/modules/change/internal/changemgmtsql":                          true,
	"internal/modules/changemodel/internal/changemodelsql":                    true,
	"internal/modules/emergency/internal/emergencysql":                        true,
	"internal/modules/problems/internal/problemsql":                           true,
	"internal/ai/wiki/internal/wikisql":                                       true,
	"internal/ai/internal/aisql":                                              true,
	"internal/platform/tenant/internal/tenantsql":                             true,
	"internal/platform/audit/internal/auditsql":                               true,
	"internal/platform/calendar/internal/calendarsql":                         true,
	"internal/platform/separation/internal/separationsql":                     true,
	"internal/platform/rbac/internal/rbacsql":                                 true,
	"internal/platform/i18n/internal/i18nsql":                                 true,
	"internal/platform/auth/internal/authsql":                                 true,
	"internal/platform/admin/internal/membersql":                              true,
	"internal/platform/admin/internal/rolesql":                                true,
	"internal/platform/admin/internal/idpsql":                                 true,
	"internal/modules/reviews/internal/reviewsql":                             true,
	"internal/modules/architecture/internal/archsql":                          true,
	"internal/modules/requirements/internal/reqsql":                           true,
	"internal/modules/governance/internal/govsql":                             true,
	"internal/modules/testmgmt/internal/testsql":                              true,
	"internal/modules/sandbox/internal/sandboxsql":                            true,
	"internal/modules/importer/internal/importsql":                            true,
	"internal/modules/knowledge/internal/knowledgesql":                        true,
	"internal/modules/grc/internal/grcsql":                                    true,
	"internal/engine/internal/elementsql":                                     true,
	"internal/modules/report/internal/portalsql":                              true,
	"internal/modules/risk/internal/incidentsql":                              true,
	"internal/modules/risk/internal/risksql":                                  true,
	"internal/modules/work/internal/boardsql":                                 true,
	"internal/modules/report/internal/reportsql":                              true,
	"internal/modules/work/internal/timesql":                                  true,
	"internal/engine/internal/fieldsql":                                       true,
	"internal/engine/webhooks/internal/webhooksql":                            true,
	"internal/engine/notify/internal/notifysql":                               true,
	"internal/modules/demand/internal/requestsql":                             true,
	"internal/modules/demand/internal/campaignsql":                            true,
	"internal/modules/demand/internal/planningsql":                            true,
}

func generatedQueries(pkg string, src []byte) bool {
	// sqlc antepone il vincolo di compilazione alla propria intestazione.
	src = bytes.TrimPrefix(src, []byte("//go:build devtools\n\n"))
	return queryPackages[pkg] && bytes.HasPrefix(src, []byte("// Code generated by sqlc. DO NOT EDIT.\n"))
}
