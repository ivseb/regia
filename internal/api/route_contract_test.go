package api

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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
	for _, mismatch := range policyDifferences(want, registeredRoutes(t)) {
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

func apiFiles(t *testing.T, visit func(string, *ast.File)) {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		visit(path, f)
	}
}

func registeredRoutes(t *testing.T) map[string]routePolicy {
	routes := map[string]routePolicy{}
	apiFiles(t, func(path string, file *ast.File) {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			values := routeValues{"MCPPath": {MCPPath}, "scimPrefix": {scimPrefix},
				"oauthWellKnownResource": {oauthWellKnownResource}, "oauthWellKnownServer": {oauthWellKnownServer},
				"oauthTokenPath": {oauthTokenPath}, "oauthAuthorizePath": {oauthAuthorizePath},
				"oauthRegisterPath": {oauthRegisterPath}, "oauthRevokePath": {oauthRevokePath}}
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
					guard := routeGuard(call.Args[1])
					if guard == "anonymous" {
						switch pattern {
						case "GET /healthz":
							guard = "public"
						case "/api/", scimPrefix + "/":
							guard = "not-found"
						default:
							t.Fatalf("%s: declare an explicit access guard for %s", path, pattern)
						}
					}
					module := cmp.Or(moduleForRequest(verb, uri), "core")
					routes[pattern] = routePolicy{module, guard, routePerimeter(uri, guard)}
				}
			}
		}
	})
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

func routeGuard(expr ast.Expr) string {
	switch h := expr.(type) {
	case *ast.FuncLit:
		return "anonymous"
	case *ast.CallExpr:
		name := types.ExprString(h.Fun)
		switch name {
		case "reads", "can":
			return name + "(" + types.ExprString(h.Args[0]) + ")"
		case "sessionTenant", "inTenant", "authed":
			if inner, ok := h.Args[0].(*ast.CallExpr); ok && types.ExprString(inner.Fun) == "internalOnly" {
				return name + "+" + types.ExprString(inner.Fun)
			}
		}
		return name
	default:
		return types.ExprString(expr)
	}
}

func routePerimeter(path, guard string) string {
	group := func(root string) bool { return path == root || strings.HasPrefix(path, root+"/") }
	switch {
	case guard == "not-found":
		return "none"
	case strings.HasSuffix(guard, "+internalOnly"):
		return "tenant-internal"
	case group(scimPrefix):
		return "scim"
	case path == MCPPath:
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
