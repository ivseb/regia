//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"regia/internal/api"
	"regia/internal/devtools/fakeai"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Chiedere all'assistente (o a un client MCP) i rischi aperti dà solo i rischi che la persona vede: chi non
// ha accesso a un rischio riservato non ne riceve né la chiave né il titolo, né dalla ricerca né dalla query.
func TestScenarioAIOpenRisks(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("airisk-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Rischi e AI", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}}); err != nil {
		t.Fatal(err)
	}
	members := map[string]tenant.MemberInput{
		"rm":     {Roles: []string{"risk_manager"}},
		"rm2":    {Roles: []string{"risk_manager"}},
		"viewer": {Roles: []string{"viewer"}},
	}
	for n, in := range members {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, n+"@"+slug+".test", n, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Work: work.Register(eng), Risk: risk.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	t.Cleanup(srv.Close)
	as := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, rm, rm2, viewer := as("admin"), as("rm"), as("rm2"), as("viewer")

	newRisk := func(title string) (key, id string) {
		r := rm.do("POST", "/api/v1/risks", map[string]any{"title": title, "category": "Terze parti", "inherent_likelihood": 3, "inherent_impact": 3}, http.StatusCreated)
		return r["key"].(string), cObj(r["element"])["id"].(string)
	}
	openKey, _ := newRisk("Gateway di pagamento indisponibile")
	secretKey, secretID := newRisk("Rischio riservato gateway")
	admin.do("PUT", "/api/v1/elements/"+secretID+"/confidential", map[string]any{"on": true, "members": []string{}}, http.StatusOK)

	fake := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Finto"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "mcp_enabled": true,
		"deep": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelDeep}, "fast": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelFast}}, http.StatusOK)

	// Assistente: lo strumento di ricerca gira con i permessi di chi chiede.
	ask := func(u *user) string {
		res := u.do("POST", "/api/v1/ai/ask", map[string]any{"question": "cerca gateway"}, http.StatusOK)
		msgs := cList(res["messages"])
		return jsonString(cObj(msgs[len(msgs)-1]))
	}
	for _, c := range []struct {
		who         *user
		open, other bool
	}{{admin, true, true}, {rm, true, true}, {rm2, true, false}, {viewer, false, false}} {
		got := ask(c.who)
		if strings.Contains(got, openKey) != c.open || strings.Contains(got, secretKey) != c.other || (!c.other && strings.Contains(got, "riservato")) {
			t.Fatalf("l'assistente mostra rischi fuori dalla visibilità di %s: %s", c.who.member, got)
		}
	}

	// Client MCP: lo strumento «query» elenca i rischi aperti, sempre con i permessi della persona.
	tool := func(u *user) string {
		tok := u.do("POST", "/api/v1/me/tokens", map[string]any{"name": "mcp"}, http.StatusCreated)["token"].(string)
		c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		s, err := c.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + api.MCPPath,
			HTTPClient: &http.Client{Transport: bearerRT{tok}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		r, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "query", Arguments: map[string]any{"query": "tipo: risk stato: Identificato"}})
		if err != nil || r.IsError {
			t.Fatalf("query dei rischi aperti: %v %+v", err, r)
		}
		return toolText(r)
	}
	if got := tool(rm); !strings.Contains(got, openKey) || !strings.Contains(got, secretKey) {
		t.Fatalf("chi vede tutto riceve entrambi i rischi: %s", got)
	}
	if got := tool(rm2); !strings.Contains(got, openKey) || strings.Contains(got, secretKey) || strings.Contains(got, "riservato") {
		t.Fatalf("la query mostra un rischio riservato a chi non lo vede: %s", got)
	}
	if got := tool(viewer); strings.Contains(got, openKey) || strings.Contains(got, secretKey) {
		t.Fatalf("la query mostra rischi a chi non li vede: %s", got)
	}
}
