//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/regulated"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Correzioni del modello regolato trovate con i dati della demo: spazio dei documenti creato dal modello, documenti a
// una firma, ruoli dei documenti riempiti quando arrivano, correttivo deciso dopo la nascita con la sua sicurezza.
func TestSdlcRegulatedFixes(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("sdlcc-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "SDLC regolato correzioni", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
		_, err := api.ApplyModelFull(ctx, tx, adminID, regulated.ModelKey)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	tid := func() string {
		var id string
		if err := d.Owner.QueryRow(ctx, `select id::text from tenants where slug = $1`, slug).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}()

	// 1. Il modello crea lo spazio dei documenti: senza, il piano non fa nascere niente.
	var spaces int
	if err := d.Owner.QueryRow(ctx, `select count(*) from spaces where tenant_id = $1 and kind = 'knowledge' and key = 'PROG'`, tid).Scan(&spaces); err != nil || spaces != 1 {
		t.Fatalf("spazio dei documenti del modello: %d (%v)", spaces, err)
	}

	// 2. Documenti del piano a una firma: la politica dei documenti controllati ha solo il passo dell'approvatore.
	var raw []byte
	if err := d.Owner.QueryRow(ctx, `select p.rules from approval_policies p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
		where p.tenant_id = $1 and t.key = 'page' and lower(p.stage) = lower('In revisione')`, tid).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var pol approval.Policy
	if err := json.Unmarshal(raw, &pol); err != nil {
		t.Fatal(err)
	}
	for _, r := range pol.Rules {
		if len(r.Steps) != 1 || len(r.Steps[0].Approvers) == 0 || r.Steps[0].Approvers[0].Role != "doc_approver" {
			t.Errorf("politica dei documenti: attesa una firma dell'approvatore, trovati %+v", r.Steps)
		}
	}

	// 3. Un documento nato senza approvatore (il referente di business manca) lo riceve quando la persona arriva.
	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Portale dei fornitori"}, http.StatusCreated)
	admin.do("POST", "/api/v1/projects/"+prj["key"].(string)+"/document-plan/recalc", nil, http.StatusOK)
	approvers := func(row string) int {
		t.Helper()
		var n int
		if err := d.Owner.QueryRow(ctx, `select count(*) from ext_deliverable dl
			join role_assignments sh on sh.tenant_id = dl.tenant_id and sh.element_id = dl.kb_page_id
			join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'doc_approver'
			where dl.tenant_id = $1 and dl.project_id = $2 and dl.plan_row_key = $3`, tid, prj["id"], row).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := approvers("functional_analysis"); n != 0 {
		t.Fatalf("analisi funzionale: %d approvatori prima del referente di business", n)
	}
	owner, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "business@" + slug + ".test", Name: "business", Password: testPassword, Roles: []string{"viewer"}})
	if err != nil {
		t.Fatal(err)
	}
	admin.do("PUT", "/api/v1/elements/"+prj["key"].(string)+"/stakeholders/business_owner", map[string]any{"member_id": owner}, http.StatusOK)
	if n := approvers("functional_analysis"); n != 1 {
		t.Errorf("analisi funzionale: %d approvatori dopo l'arrivo del referente di business, atteso 1", n)
	}

	// 4. Un progetto che diventa correttivo dopo la nascita apre la sua valutazione di sicurezza.
	corr := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Correzione dell'arrotondamento"}, http.StatusCreated)
	el := admin.do("GET", "/api/v1/elements/"+corr["id"].(string), nil, http.StatusOK)
	admin.do("PATCH", "/api/v1/elements/"+corr["id"].(string), map[string]any{"version": obj(el["element"])["version"], "fields": map[string]any{"methodology": "Correttiva"}}, http.StatusOK)
	var kinds []string
	for _, it := range list(admin.do("GET", "/api/v1/elements/"+corr["key"].(string)+"/reviews", nil, http.StatusOK)["items"]) {
		kinds = append(kinds, obj(it)["type_key"].(string))
	}
	if !slices.Contains(kinds, "project_security") {
		t.Errorf("correttivo deciso dopo la nascita: manca la valutazione di sicurezza (aperte: %v)", kinds)
	}
}
