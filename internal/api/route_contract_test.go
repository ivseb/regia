package api

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	scimhttp "regia/internal/api/scim"
	"regia/internal/api/shared"
)

type routePolicy struct{ module, guard, perimeter string }

// L'elenco è esplicito perché una nuova rotta non erediti una politica per caso.
// Verifichiamo le registrazioni anche dentro cicli, helper e rami condizionali.
func TestRouteContract(t *testing.T) {
	data, err := os.ReadFile("testdata/routes.tsv")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]routePolicy{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			t.Fatalf("invalid policy: %s", line)
		}
		if _, ok := want[fields[0]]; ok {
			t.Fatalf("duplicate policy: %s", line)
		}
		want[fields[0]] = routePolicy{fields[1], fields[2], fields[3]}
	}
	for _, mismatch := range policyDifferences(want, registeredRoutes(t, os.DirFS("."))) {
		t.Errorf("testdata/routes.tsv: %s", mismatch)
	}
}

func policyDifferences(want, routes map[string]routePolicy) []string {
	var mismatches []string
	for pattern, got := range routes {
		if policy, ok := want[pattern]; !ok || policy != got {
			mismatches = append(mismatches, strings.Join([]string{pattern, got.module, got.guard, got.perimeter}, "\t"))
		}
	}
	for pattern := range want {
		if _, ok := routes[pattern]; !ok {
			mismatches = append(mismatches, "unregistered: "+pattern)
		}
	}
	return mismatches
}

func TestRouteWithoutDeclaration(t *testing.T) {
	routes := map[string]routePolicy{"GET /api/v1/example": {"core", "inTenant", "tenant-actor"}}
	if len(policyDifferences(nil, routes)) != 1 {
		t.Fatal("unlisted route accepted")
	}
	for _, bad := range []routePolicy{{"", "inTenant", "tenant-actor"}, {"core", "", "tenant-actor"}, {"core", "inTenant", ""}} {
		if len(policyDifferences(map[string]routePolicy{"GET /api/v1/example": bad}, routes)) != 1 {
			t.Fatal("incomplete policy accepted")
		}
	}
}

const apiRoot = "regia/internal/api"

// Il percorso relativo completo distingue i gestori che hanno lo stesso nome
// in aree diverse. Anche le prove su JSON ed errori usano questo inventario.
type apiSource struct {
	path    string
	file    *ast.File
	imports apiImports
}

type apiImports map[string]string

func apiFiles(t *testing.T, root fs.FS) []apiSource {
	t.Helper()
	var sources []apiSource
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		src, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		imports := apiImports{}
		for _, spec := range file.Imports {
			pkg, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			alias := path.Base(pkg)
			if spec.Name != nil {
				alias = spec.Name.Name
			}
			if alias == "." {
				t.Fatalf("%s: use an explicit import for %s", name, pkg)
			}
			imports[alias] = pkg
		}
		sources = append(sources, apiSource{name, file, imports})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sources
}

// Il nome locale di un import può cambiare senza cambiare il controllo di accesso.
func (imports apiImports) name(expr ast.Expr) string {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return types.ExprString(expr)
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || imports[id.Name] == "" {
		return types.ExprString(expr)
	}
	pkg := imports[id.Name]
	switch pkg {
	case "encoding/json", "net/http", "regia/internal/platform/rbac", "regia/internal/ai/mcpserver", apiRoot + "/shared":
		return path.Base(pkg) + "." + sel.Sel.Name
	default:
		return pkg + "." + sel.Sel.Name
	}
}

// Ogni pacchetto può usare costanti diverse con lo stesso nome. Quelle
// importate sono accessibili soltanto attraverso l'alias effettivo del file.
func routeConstants(files []apiSource) map[string]routeValues {
	packages := map[string]routeValues{}
	for _, src := range files {
		pkg := path.Join(apiRoot, path.Dir(src.path))
		if packages[pkg] == nil {
			packages[pkg] = routeValues{}
		}
		for _, decl := range src.file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				packages[pkg].collect(spec)
			}
		}
	}
	return packages
}

func (src apiSource) routeValues(packages map[string]routeValues) routeValues {
	values := maps.Clone(packages[path.Join(apiRoot, path.Dir(src.path))])
	for alias, pkg := range src.imports {
		for name, val := range packages[pkg] {
			if ast.IsExported(name) {
				values[alias+"."+name] = val
			}
		}
	}
	return values
}

func registeredRoutes(t *testing.T, root fs.FS) map[string]routePolicy {
	routes := map[string]routePolicy{}
	files := apiFiles(t, root)
	packages := routeConstants(files)
	for _, src := range files {
		path, file := src.path, src.file
		valuesByFile := src.routeValues(packages)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			values := maps.Clone(valuesByFile)
			direct := map[*ast.SelectorExpr]bool{}
			for n := range ast.Preorder(fn.Body) {
				if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Handle" || sel.Sel.Name == "HandleFunc") && !direct[sel] {
					t.Fatalf("%s: use direct registration", path)
				}
				values.collect(n)
				call, ok := n.(*ast.CallExpr)
				if !ok {
					continue
				}
				method, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || method.Sel.Name != "Handle" && method.Sel.Name != "HandleFunc" {
					continue
				}
				direct[method] = true
				patterns := values.expand(call.Args[0])
				if len(patterns) == 0 {
					t.Fatalf("%s: unresolved route %s", path, types.ExprString(call.Args[0]))
				}
				for _, pattern := range patterns {
					if _, ok := routes[pattern]; ok {
						t.Fatalf("duplicate route: %s", pattern)
					}
					verb, uri, ok := strings.Cut(pattern, " ")
					if !ok {
						verb, uri = "*", pattern
					}
					guard := src.routeGuard(call.Args[1])
					if guard == "anonymous" {
						switch pattern {
						case "GET /healthz":
							guard = "public"
						case "/api/", scimhttp.ScimPrefix + "/":
							guard = "not-found"
						default:
							t.Fatalf("%s: declare an explicit access guard for %s", path, pattern)
						}
					}
					module := cmp.Or(shared.ModuleForRequest(verb, uri), "core")
					routes[pattern] = routePolicy{module, guard, routePerimeter(uri, guard)}
				}
			}
		}
	}
	return routes
}

type routeValues map[string][]string

func (v routeValues) collect(n ast.Node) {
	switch x := n.(type) {
	case *ast.ValueSpec:
		for i, id := range x.Names {
			if len(x.Values) > i {
				v[id.Name] = v.expand(x.Values[i])
			}
		}
	case *ast.AssignStmt:
		for i, lhs := range x.Lhs {
			if id, ok := lhs.(*ast.Ident); ok && len(x.Rhs) > i {
				v[id.Name] = v.expand(x.Rhs[i])
			}
		}
	case *ast.RangeStmt:
		if id, ok := x.Value.(*ast.Ident); ok {
			v[id.Name] = v.expand(x.X)
		}
	}
}

func (v routeValues) expand(expr ast.Expr) []string {
	var values []string
	switch e := expr.(type) {
	case *ast.Ident:
		return v[e.Name]
	case *ast.SelectorExpr:
		return v[types.ExprString(e)]
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			if val, err := strconv.Unquote(e.Value); err == nil {
				return []string{val}
			}
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			for _, l := range v.expand(e.X) {
				for _, r := range v.expand(e.Y) {
					values = append(values, l+r)
				}
			}
		}
	case *ast.CompositeLit:
		if e.Type != nil && types.ExprString(e.Type) == "[]string" {
			for _, item := range e.Elts {
				part := v.expand(item)
				if len(part) == 0 {
					return nil
				}
				values = append(values, part...)
			}
		}
	}
	return values
}

func (src apiSource) guardName(expr ast.Expr) string {
	name := src.imports.name(expr)
	switch name {
	case "s.SessionOnly":
		return "s.sessionOnly"
	case "s.PlatformAdmin":
		return "s.platformAdmin"
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok && sel.Sel.Name == "Spa" {
		if p, ok := ast.Unparen(sel.X).(*ast.UnaryExpr); ok && p.Op == token.AND {
			if lit, ok := p.X.(*ast.CompositeLit); ok && src.imports.name(lit.Type) == apiRoot+"/spa.Server" {
				return "s.spa"
			}
		}
	}
	local, shared := strings.CutPrefix(name, "shared.")
	if shared || path.Dir(src.path) == "shared" {
		switch local {
		case "InTenant", "SessionTenant", "Authed", "InternalOnly", "Reads", "Can",
			"Personal", "PersonalTenant", "Session", "AdminSession", "AdminOnly", "CanSimulate", "CanInvolve":
			return strings.ToLower(local[:1]) + local[1:]
		}
	}
	return name
}

func (src apiSource) routeGuard(expr ast.Expr) string {
	switch h := expr.(type) {
	case *ast.FuncLit:
		return "anonymous"
	case *ast.CallExpr:
		name := src.guardName(h.Fun)
		switch name {
		case "reads", "can":
			return name + "(" + src.imports.name(h.Args[0]) + ")"
		case "sessionTenant", "inTenant", "authed":
			if inner, ok := h.Args[0].(*ast.CallExpr); ok && src.guardName(inner.Fun) == "internalOnly" {
				return name + "+" + src.guardName(inner.Fun)
			}
		}
		return name
	default:
		return src.guardName(expr)
	}
}

func routePerimeter(path, guard string) string {
	group := func(root string) bool { return path == root || strings.HasPrefix(path, root+"/") }
	switch {
	case guard == "not-found":
		return "none"
	case strings.HasSuffix(guard, "+internalOnly"):
		return "tenant-internal"
	case group(scimhttp.ScimPrefix):
		return "scim"
	case path == shared.MCPPath:
		return "mcp"
	case group("/api/v1/supplier-portal"):
		return "supplier"
	case group("/api/v1/me"), group("/api/v1/notifications"):
		return "account"
	case group("/oauth"):
		return "oauth"
	case strings.HasSuffix(guard, "Webhook"):
		return "integration"
	}
	switch guard {
	case "s.platformAdmin":
		return "platform"
	case "adminSession", "adminOnly", "ad", "can(rbac.TenantAdmin)":
		return "tenant-admin"
	case "personal", "authed", "session":
		return "account"
	case "s.initialSetup":
		return "setup-code"
	case "s.oidcCallback":
		return "oidc-flow"
	case "s.mfaVerify", "s.mfaChallengeSetup", "s.mfaChallengeConfirm":
		return "mfa-challenge"
	case "s.invitationInfo", "s.acceptInvitation", "s.resetInfo", "s.resetPassword":
		return "one-time-token"
	case "s.login":
		return "credentials"
	case "s.readCalendarFeed": // l'indirizzo personale del calendario è esso stesso il segreto
		return "secret-address"
	case "public", "oauthPreflight", "s.spa", "s.health", "s.ready", "s.oidcConfig", "s.oidcStart", "s.oauthResourceMeta", "s.oauthServerMeta":
		return "public"
	default:
		return "tenant-actor"
	}
}

func TestRoutePerimeters(t *testing.T) {
	for _, test := range []struct{ path, guard, scope string }{
		{"/api/v1/supplier-portal", "inTenant", "supplier"},
		{"/api/v1/supplier-portal/work", "inTenant", "supplier"},
		{"/api/v1/supplier-portal-settings", "inTenant", "tenant-actor"},
		{"/api/v1/process-map", "authed+internalOnly", "tenant-internal"},
		{"/api/v1/auth/mfa/setup", "s.mfaChallengeSetup", "mfa-challenge"},
		{"/api/v1/auth/password-reset/{token}", "s.resetInfo", "one-time-token"},
		{"/api/v1/auth/setup", "s.initialSetup", "setup-code"},
	} {
		if got := routePerimeter(test.path, test.guard); got != test.scope {
			t.Errorf("%s: got %s, want %s", test.path, got, test.scope)
		}
	}
}

func TestNestedRouteContract(t *testing.T) {
	files := fstest.MapFS{
		"shared/paths.go": {Data: []byte(`package shared
			const Base = "/api/v1/"`)},
		"sample/area/routes.go": {Data: []byte(`package area
			import (
				access "regia/internal/api/shared"
				perm "regia/internal/platform/rbac"
			)
			func register() {
				mux.HandleFunc("POST "+access.Base+"example", access.Can(perm.TenantAdmin, create))
				mux.HandleFunc("GET "+access.Base+"example", access.InTenant(access.InternalOnly(read)))
			}`)},
		"sample/area/routes_test.go": {Data: []byte("ignored")},
	}
	got := registeredRoutes(t, files)
	want := map[string]routePolicy{
		"POST /api/v1/example": {"core", "can(rbac.TenantAdmin)", "tenant-admin"},
		"GET /api/v1/example":  {"core", "inTenant+internalOnly", "tenant-internal"},
	}
	if diff := policyDifferences(want, got); len(diff) != 0 {
		t.Fatal(diff)
	}
	delete(want, "POST /api/v1/example")
	if diff := policyDifferences(want, got); len(diff) != 1 || !strings.HasPrefix(diff[0], "POST /api/v1/example\t") {
		t.Fatalf("unlisted route accepted: %v", diff)
	}
}
