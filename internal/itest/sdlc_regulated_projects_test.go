//go:build devtools

package itest

import (
	"context"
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

// Progetti nel modello regolato: valutazioni aperte, campo calcolato, documenti richiesti, parere di
// conformità (N5) una volta sola per progetto e solo con la funzione critica.
func TestSdlcRegolatoProgetti(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("sdlcp-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "SDLC regolato progetti", AdminEmail: "admin@" + slug + ".test",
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
	reviewTypes := func(ref string) []string {
		var out []string
		for _, it := range list(admin.do("GET", "/api/v1/elements/"+ref+"/reviews", nil, http.StatusOK)["items"]) {
			out = append(out, obj(it)["type_key"].(string))
		}
		slices.Sort(out)
		return out
	}
	setFields := func(prj map[string]any, f map[string]any) {
		t.Helper()
		el := admin.do("GET", "/api/v1/elements/"+prj["id"].(string), nil, http.StatusOK)
		admin.do("PATCH", "/api/v1/elements/"+prj["id"].(string), map[string]any{"version": obj(el["element"])["version"], "fields": f}, http.StatusOK)
	}

	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)

	// --- Progetto grande con dati personali, AI e funzione critica -----------------------------------
	big := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Piattaforma clienti"}, http.StatusCreated)
	setFields(big, map[string]any{"dimensione_progetto": "Grande", "tipo_intervento": "Prodotto nuovo", "esposizione_progetto": "Internet",
		"dati_personali": true, "usa_ai": true, "funzione_critica_progetto": true, "coinvolgimento_da": "Coinvolta"})
	got := reviewTypes(big["key"].(string))
	for _, want := range []string{"dimensione_progetto", "coinvolgimento_da", "privacy_progetto", "rischi_ai_progetto", "parere_compliance_progetto"} {
		if !slices.Contains(got, want) {
			t.Errorf("progetto grande: manca la valutazione %s (aperte: %v)", want, got)
		}
	}
	// N5: il parere di conformità è uno solo, anche se il campo si cambia di nuovo.
	setFields(big, map[string]any{"funzione_critica_progetto": false})
	setFields(big, map[string]any{"funzione_critica_progetto": true})
	n := 0
	for _, k := range reviewTypes(big["key"].(string)) {
		if k == "parere_compliance_progetto" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("parere di conformità aperto %d volte sul progetto", n)
	}
	el := admin.do("GET", "/api/v1/elements/"+big["id"].(string), nil, http.StatusOK)
	if cl := obj(obj(el["element"])["fields"])["classe_sicurezza"]; cl != "Critica" {
		t.Errorf("classe di sicurezza del progetto grande: %v (campi %v)", cl, obj(el["element"])["fields"])
	}
	dp := admin.do("POST", "/api/v1/projects/"+big["key"].(string)+"/document-plan/recalc", nil, http.StatusOK)
	req := func(v map[string]any) []string {
		var out []string
		for _, it := range list(v["items"]) {
			if m := obj(it); m["required"] == true && m["status"] != "cancelled" {
				out = append(out, m["row_key"].(string))
			}
		}
		return out
	}
	have := req(dp)
	for _, want := range []string{"requisiti_business", "statement_architetturale", "valutazione_rischio_sicurezza", "valutazione_impatto_privacy", "registro_rischi_ai"} {
		if !slices.Contains(have, want) {
			t.Errorf("progetto grande: documento %s non richiesto (richiesti: %v)", want, have)
		}
	}
	if slices.Contains(have, "autorizzazione_cloud") || slices.Contains(have, "correttivo_analisi") {
		t.Errorf("progetto grande: documenti richiesti di troppo: %v", have)
	}

	// --- Progetto piccolo senza funzione critica: nessun parere di conformità ------------------------
	small := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Sito vetrina"}, http.StatusCreated)
	setFields(small, map[string]any{"dimensione_progetto": "Piccola", "funzione_critica_progetto": false})
	if slices.Contains(reviewTypes(small["key"].(string)), "parere_compliance_progetto") {
		t.Errorf("parere di conformità aperto senza funzione critica")
	}

	// --- Correttivo ---------------------------------------------------------------------------------
	corr := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Correzione del calcolo"}, http.StatusCreated)
	setFields(corr, map[string]any{"metodologia": "Correttiva"})
	el = admin.do("GET", "/api/v1/elements/"+corr["id"].(string), nil, http.StatusOK)
	var procKey string
	if err := d.Owner.QueryRow(ctx, `select p.key from process_versions v join process_definitions p on p.id = v.process_id where v.id::text = $1`,
		obj(el["element"])["process_version_id"]).Scan(&procKey); err != nil {
		t.Fatal(err)
	}
	if procKey != regulated.CorrectiveProcess {
		t.Errorf("il progetto correttivo segue il processo %s", procKey)
	}
	dp = admin.do("POST", "/api/v1/projects/"+corr["key"].(string)+"/document-plan/recalc", nil, http.StatusOK)
	have = req(dp)
	for _, want := range []string{"correttivo_analisi", "correttivo_test", "correttivo_note_rilascio", "correttivo_chiusura"} {
		if !slices.Contains(have, want) {
			t.Errorf("correttivo: documento %s non richiesto (richiesti: %v)", want, have)
		}
	}
	if slices.Contains(have, "requisiti_business") {
		t.Errorf("correttivo: i requisiti di business non servono: %v", have)
	}

	// --- N2: il responsabile dei requisiti del catalogo segue il referente del team della voce ------
	sec, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "sec@" + slug + ".test", Name: "sec", Password: testPassword, Roles: []string{"viewer"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, `update review_teams set lead_id = $2 where key = 'sicurezza' and tenant_id = (select id from tenants where slug = $1)`, slug, sec); err != nil {
		t.Fatal(err)
	}
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": admin.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome,team,criticita\nCRM,CRM clienti,Web,alta\n"}, http.StatusOK)
	var appID, webTeam string
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		appID = obj(a)["id"].(string)
	}
	for _, tm := range list(admin.do("GET", "/api/v1/teams", nil, http.StatusOK)["items"]) {
		if obj(tm)["name"] == "Web" {
			webTeam = obj(tm)["id"].(string)
		}
	}
	ownerOf := func(prjKey, item string) string {
		t.Helper()
		var m string
		err := d.Owner.QueryRow(ctx, `select sh.member_id::text from ext_requirement r
			join elements pe on pe.tenant_id = r.tenant_id and pe.id = r.project_id and pe.ref = $2
			join stakeholders sh on sh.tenant_id = r.tenant_id and sh.element_id = r.element_id
			join stakeholder_roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'requirement_owner'
			where r.catalog_item_key = $3 and r.tenant_id = (select id from tenants where slug = $1) limit 1`, slug, prjKey, item).Scan(&m)
		if err != nil {
			t.Fatalf("responsabile del requisito %s di %s: %v", item, prjKey, err)
		}
		return m
	}
	apply := func(title string) string {
		t.Helper()
		p := admin.do("POST", "/api/v1/projects", map[string]any{"title": title}, http.StatusCreated)
		admin.do("POST", "/api/v1/projects/"+p["key"].(string)+"/items", map[string]any{"kind": "work_package", "title": "WP", "delivery_mode": "agile",
			"team_id": webTeam, "application_id": appID, "estimate_effort_days": 5}, http.StatusCreated)
		admin.do("POST", "/api/v1/elements/"+p["key"].(string)+"/requirements/baseline", map[string]any{"catalog": regulated.CatalogKey}, http.StatusOK)
		return p["key"].(string)
	}
	p1 := apply("Con il team del catalogo")
	if got := ownerOf(p1, "AUT-02"); got != sec {
		t.Errorf("owner_from catalog_team: il responsabile è %s, atteso il referente del team %s", got, sec)
	}
	if _, err := d.Owner.Exec(ctx, `update requirement_settings set owner_from = 'element' where tenant_id = (select id from tenants where slug = $1)`, slug); err != nil {
		t.Fatal(err)
	}
	p2 := apply("Con il responsabile dell'elemento")
	if got := ownerOf(p2, "AUT-02"); got == sec {
		t.Errorf("owner_from element: il responsabile non deve seguire il team del catalogo")
	}
}
