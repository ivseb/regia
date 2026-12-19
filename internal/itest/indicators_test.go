//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Indicatori configurabili e monitoraggio per eccezione: il pacchetto di partenza con le sue misure
// su dati costruiti nel test, soglie e direzione, «nodata» senza parametri o senza misura, idempotenza del
// pacchetto e del ricalcolo, i permessi e il compositore dell'ordine del giorno degli organi di monitoraggio.

type indEnv struct {
	t        *testing.T
	d        *db.DB
	ten      tenant.Created
	srv      *httptest.Server
	slug     string
	admin    *user
	viewer   *user
	tx       func(fn func(ctx context.Context, tx pgx.Tx) error)
	provSlug string
}

func newIndEnv(t *testing.T) *indEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("ind-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Indicatori", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "viewer@" + slug + ".test", Name: "Lettore",
		Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	e := &indEnv{t: t, d: d, ten: ten, srv: srv, slug: slug, provSlug: slug}
	e.admin = login(t, srv.URL, "admin@"+slug+".test", testPassword)
	e.viewer = login(t, srv.URL, "viewer@"+slug+".test", testPassword)
	e.tx = func(fn func(ctx context.Context, tx pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error { return fn(ctx, tx) }); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func (e *indEnv) sql(q string, args ...any) {
	e.t.Helper()
	e.tx(func(ctx context.Context, tx pgx.Tx) error { _, err := tx.Exec(ctx, q, args...); return err })
}

// byKey legge gli indicatori per chiave.
func (e *indEnv) byKey() map[string]map[string]any {
	e.t.Helper()
	out := map[string]map[string]any{}
	for _, it := range e.admin.do("GET", "/api/v1/indicators", nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		out[m["key"].(string)] = m
	}
	return out
}

func curOf(t *testing.T, ind map[string]any) map[string]any {
	t.Helper()
	c, _ := ind["current"].(map[string]any)
	if c == nil {
		t.Fatalf("%v: mai calcolato", ind["key"])
	}
	return c
}

func indNum(v any) float64 {
	f, ok := v.(float64)
	if !ok {
		return math.NaN()
	}
	return f
}

func (e *indEnv) expect(by map[string]map[string]any, key, status string, value float64) map[string]any {
	e.t.Helper()
	c := curOf(e.t, by[key])
	if c["status"] != status {
		e.t.Fatalf("%s: stato %v (%v), atteso %s: %v", key, c["status"], c["note"], status, c)
	}
	if !math.IsNaN(value) && math.Abs(indNum(c["value"])-value) > 0.01 {
		e.t.Fatalf("%s: valore %v, atteso %v: %v", key, c["value"], value, c)
	}
	return c
}

func TestIndicatorsStarterPack(t *testing.T) {
	e := newIndEnv(t)
	ctx := context.Background()

	// Il provisioning ha messo il pacchetto: dieci indicatori, mai calcolati. «Aggiungi il pacchetto» non duplica.
	l := e.admin.do("GET", "/api/v1/indicators", nil, http.StatusOK)
	if got := len(l["items"].([]any)); got != 10 || l["starter_missing"] != 0.0 || l["can_configure"] != true {
		t.Fatalf("pacchetto al provisioning: %d %v", got, l["starter_missing"])
	}
	if err := tenant.Provision(ctx, e.d, e.slug, []tenant.Provisioner{report.ProvisionIndicators}); err != nil {
		t.Fatal(err)
	}
	if got := len(e.admin.do("GET", "/api/v1/indicators", nil, http.StatusOK)["items"].([]any)); got != 10 {
		t.Fatalf("provisioning ripetuto: %d indicatori", got)
	}
	r := e.admin.do("POST", "/api/v1/indicators/starter", nil, http.StatusOK)
	if len(r["added"].([]any)) != 0 || r["skipped"] != 10.0 {
		t.Fatalf("pacchetto già installato: %v", r)
	}
	// Tolto un indicatore, «Aggiungi il pacchetto» lo rimette (e lo calcola); due volte uguale.
	e.admin.do("DELETE", "/api/v1/indicators/critiche_aperte", nil, http.StatusNoContent)
	r = e.admin.do("POST", "/api/v1/indicators/starter", nil, http.StatusOK)
	if a := r["added"].([]any); len(a) != 1 || a[0] != "critiche_aperte" {
		t.Fatalf("pacchetto: %v", r)
	}
	if r = e.admin.do("POST", "/api/v1/indicators/starter", nil, http.StatusOK); len(r["added"].([]any)) != 0 {
		t.Fatalf("pacchetto ripetuto: %v", r)
	}

	// Dati: due team (uno con il referente di sicurezza), due applicazioni, vulnerabilità, rilasci, verifiche, progetti.
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome\nIDP,Identity provider\nCRM,CRM clienti\n"}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range e.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		apps[a.(map[string]any)["code"].(string)] = a.(map[string]any)["id"].(string)
	}
	e.sql(`insert into org_units (tenant_id, name, kind) values (app_tenant(), 'Alfa', 'team'), (app_tenant(), 'Beta', 'team')`)
	e.sql(`insert into unit_members (tenant_id, unit_id, member_id) select app_tenant(), t.id, $1::uuid from org_units t where t.name = 'Alfa'`, e.ten.AdminMemberID)
	e.sql(`update members set job_profile = 'referente_sicurezza' where id = $1::uuid`, e.ten.AdminMemberID)
	e.sql(`insert into findings (tenant_id, fingerprint, source, severity, application_element_id, first_seen) values
		(app_tenant(), 'c1', 't', 'critical', $1, now() - interval '10 days'),
		(app_tenant(), 'h1', 't', 'high', $1, now() - interval '40 days'),
		(app_tenant(), 'h2', 't', 'high', $1, now() - interval '5 days')`, apps["IDP"])
	// Una critica con deroga (stadio «exception») e un falso positivo non contano come aperte.
	e.sql(`insert into findings (tenant_id, fingerprint, source, severity, application_element_id, stage, status) values
		(app_tenant(), 'c2', 't', 'critical', $1, 'exception', 'accepted'),
		(app_tenant(), 'c3', 't', 'critical', $1, 'false_positive', 'false_positive')`, apps["IDP"])
	pa := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Rinnovo identità", "template": "agile", "no_phases": true}, http.StatusCreated)
	pb := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Nuovo CRM", "template": "agile", "no_phases": true}, http.StatusCreated)
	wp := func(p map[string]any, title, app string) map[string]any {
		return e.admin.do("POST", "/api/v1/projects/"+p["key"].(string)+"/items", map[string]any{"kind": "work_package", "title": title, "delivery_mode": "supplier",
			"application_id": apps[app], "start": "2031-03-03", "end": "2031-03-28"}, http.StatusCreated)
	}
	w1, w2, w3 := wp(pa, "IDP: secondo fattore", "IDP"), wp(pa, "IDP: recupero", "IDP"), wp(pb, "CRM: schede", "CRM")
	// Verifiche: la cella (w1, w2) respinta e poi accettata, la cella (w1, w3) accettata subito.
	sig := strings.Repeat("a", 64)
	e.sql(`insert into requirement_verifications (tenant_id, id, requirement_id, impact_id, outcome, verified_at, signature) values
		(app_tenant(), gen_random_uuid(), $1, $2, 'rejected', now() - interval '1 hour', $4),
		(app_tenant(), gen_random_uuid(), $1, $2, 'verified', now(), $4),
		(app_tenant(), gen_random_uuid(), $1, $3, 'verified', now(), $4)`, w1["id"], w2["id"], w3["id"], sig)
	// Rilasci in produzione: quattro, uno con l'incidente collegato, uno con l'incidente «causato dal change».
	e.sql(`insert into environments (tenant_id, name, is_production, ordinal) values (app_tenant(), 'produzione', true, 90)`)
	e.sql(`insert into changes (tenant_id, id, number, request_element_id) values (app_tenant(), '00000000-0000-0000-0000-0000000000c1', 'CHG-1', $1)`, w3["id"])
	e.sql(`insert into relation_types (tenant_id, key, outward_name, inward_name, is_system) values (app_tenant(), 'caused_by_change', 'causato dal change', 'ha causato l''incidente', true) on conflict do nothing`)
	e.sql(`insert into relations (tenant_id, type_id, source_id, target_id) select app_tenant(), rt.id, $1::uuid, $2::uuid from relation_types rt where rt.key = 'caused_by_change'`, w2["id"], w3["id"])
	e.sql(`insert into deployments (tenant_id, application_element_id, environment_id, version, status, started_at, caused_incident_element_id, change_id)
		select app_tenant(), $1::uuid, en.id, v.version, 'succeeded', now() - interval '1 hour', v.inc, v.chg
		from environments en, (values ('1.0', null::uuid, null::uuid), ('1.1', $2::uuid, null::uuid), ('1.2', null::uuid, '00000000-0000-0000-0000-0000000000c1'::uuid), ('1.3', null::uuid, null::uuid))
		  as v(version, inc, chg) where en.name = 'produzione'`, apps["IDP"], w1["id"])

	// «Ricalcola» a mano ogni indicatore: il pacchetto non è stato ancora calcolato dal job.
	for k := range e.byKey() {
		e.admin.do("POST", "/api/v1/indicators/"+k+"/compute", nil, http.StatusOK)
	}
	by := e.byKey()

	// Requisiti rilavorati: 1 cella su 2 → 50%, oltre la soglia di allarme (20).
	c := e.expect(by, "requisiti_rilavorati", "alert", 50)
	if c["numerator"] != 1.0 || c["denominator"] != 2.0 {
		t.Fatalf("requisiti rilavorati: %v", c)
	}
	// Rilasci con incidente: 2 su 4.
	c = e.expect(by, "rilasci_con_incidente", "alert", 50)
	if c["numerator"] != 2.0 || c["denominator"] != 4.0 {
		t.Fatalf("rilasci con incidente: %v", c)
	}
	// Team con il referente: 1 su 2 → 50%, sotto la soglia di allarme (80) di un indicatore «più è meglio».
	e.expect(by, "team_referente_sicurezza", "alert", 50)
	// Vulnerabilità: la critica aperta (la deroga e il falso positivo no), le alte, l'età.
	e.expect(by, "critiche_aperte", "alert", 1)
	e.expect(by, "alte_aperte", "warn", 2)
	c = e.expect(by, "eta_critiche_alte", "warn", 40)
	if d := c["detail"].(map[string]any); math.Abs(indNum(d["avg"])-18.33) > 0.1 || d["count"] != 3.0 {
		t.Fatalf("età delle critiche e alte: %v", d)
	}
	// Progetti fuori tolleranza: quello con la critica aperta sull'applicazione è rosso sulla qualità.
	c = e.expect(by, "progetti_fuori_tolleranza", "alert", 50)
	if c["numerator"] != 1.0 || c["denominator"] != 2.0 {
		t.Fatalf("progetti fuori tolleranza: %v", c)
	}
	// Senza parametri o senza misura lo stato è «nodata», mai verde, e l'indicatore dice cosa manca.
	for _, k := range []string{"prodotti_valutazione_rischio", "difetti_per_fase"} {
		e.expect(by, k, "nodata", math.NaN())
	}
	if m := by["prodotti_valutazione_rischio"]["missing"].([]any); len(m) != 1 || m[0].(map[string]any)["param"] != "review_type" {
		t.Fatalf("da completare: %v", m)
	}
	if curOf(t, by["prodotti_valutazione_rischio"])["note"] != report.NoteIncomplete || curOf(t, by["difetti_per_fase"])["note"] != report.NoteIncomplete {
		t.Fatal("la nota deve dire che il parametro è da completare")
	}
	// Pentest scaduti: la misura viene dai test di sicurezza periodici; nessun test concluso è ancora scaduto.
	if u, _ := by["pentest_scaduti"]["unavailable"].([]any); len(u) != 0 {
		t.Fatalf("pentest: misura assente %v", u)
	}
	if c := curOf(t, by["pentest_scaduti"]); c["numerator"] != 0.0 {
		t.Fatalf("pentest: %v", c)
	}

	// Ricalcolo idempotente: un solo valore per indicatore e periodo.
	var before, after int
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select count(*) from indicator_values`).Scan(&before)
	})
	e.admin.do("POST", "/api/v1/indicators/requisiti_rilavorati/compute", nil, http.StatusOK)
	e.admin.do("POST", "/api/v1/indicators/requisiti_rilavorati/compute", nil, http.StatusOK)
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select count(*) from indicator_values`).Scan(&after)
	})
	if before != after {
		t.Fatalf("il ricalcolo ha duplicato i valori: %d → %d", before, after)
	}

	// Il completamento di un parametro dà il valore: il tipo di valutazione, il campo della fase dei difetti.
	e.admin.do("PATCH", "/api/v1/indicators/prodotti_valutazione_rischio", map[string]any{
		"numerator": map[string]any{"measure": "applications", "params": map[string]any{"with_review": true, "review_type": "security_review", "days": 365}}}, http.StatusOK)
	by = e.byKey()
	if len(by["prodotti_valutazione_rischio"]["missing"].([]any)) != 0 {
		t.Fatalf("parametro completato: %v", by["prodotti_valutazione_rischio"]["missing"])
	}
	c = e.expect(by, "prodotti_valutazione_rischio", "alert", 0)
	if c["denominator"] != 2.0 {
		t.Fatalf("applicazioni attive: %v", c)
	}
	e.admin.do("POST", "/api/v1/fields", map[string]any{"key": "fase_rilevamento", "name": "Fase di rilevamento", "data_type": "string"}, http.StatusCreated)
	e.admin.do("PUT", "/api/v1/fields/fase_rilevamento/types/bug", map[string]any{}, http.StatusOK)
	e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	for i, fase := range []string{"collaudo", "collaudo", "produzione"} {
		e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "bug", "title": "Difetto " + string(rune('A'+i)),
			"fields": map[string]any{"fase_rilevamento": fase}}, http.StatusCreated)
	}
	e.admin.do("PATCH", "/api/v1/indicators/difetti_per_fase", map[string]any{"breakdown": map[string]any{"field": "fase_rilevamento"}}, http.StatusOK)
	d := e.admin.do("GET", "/api/v1/indicators/difetti_per_fase", nil, http.StatusOK)
	curOf(t, d)
	parts := map[string]float64{}
	for _, p := range d["parts"].([]any) {
		parts[p.(map[string]any)["breakdown_value"].(string)] = indNum(p.(map[string]any)["value"])
	}
	if curOf(t, d)["status"] != "ok" || indNum(curOf(t, d)["value"]) != 3 || parts["collaudo"] != 2 || parts["produzione"] != 1 {
		t.Fatalf("difetti per fase: %v %v", curOf(t, d), parts)
	}

	// Registro: le azioni sono nel registro dell'organizzazione.
	for _, a := range []string{"report.indicator.update", "report.indicator.starter", "report.indicator.compute", "report.indicator.delete"} {
		var n int
		if err := e.d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action = $2`, e.ten.TenantID, a).Scan(&n); err != nil || n == 0 {
			t.Fatalf("registro: manca %s (%v)", a, err)
		}
	}
}

func TestIndicatorsConfigAndPermissions(t *testing.T) {
	e := newIndEnv(t)
	// Chi legge vede gli indicatori e il catalogo, ma non configura.
	e.viewer.do("GET", "/api/v1/indicators", nil, http.StatusOK)
	e.viewer.do("GET", "/api/v1/indicators/catalog", nil, http.StatusOK)
	e.viewer.do("POST", "/api/v1/indicators/starter", nil, http.StatusForbidden)
	e.viewer.do("PATCH", "/api/v1/indicators/critiche_aperte", map[string]any{"target": 3}, http.StatusForbidden)
	e.viewer.do("DELETE", "/api/v1/indicators/critiche_aperte", nil, http.StatusForbidden)
	e.viewer.do("POST", "/api/v1/indicators/critiche_aperte/compute", nil, http.StatusForbidden)
	cat := e.admin.do("GET", "/api/v1/indicators/catalog", nil, http.StatusOK)
	names := map[string]bool{}
	for _, m := range cat["measures"].([]any) {
		names[m.(map[string]any)["name"].(string)] = true
	}
	for _, n := range []string{"elements", "requirement_cells", "production_releases", "team", "applications", "open_vulnerabilities", "projects_out_of_tolerance"} {
		if !names[n] {
			t.Fatalf("catalogo senza %s: %v", n, names)
		}
	}
	// La misura dei test di sicurezza periodici viene dal modulo dei test di sicurezza.
	if !names["overdue_security_tests"] {
		t.Fatal("catalogo senza overdue_security_tests")
	}

	// Un indicatore proprio: bug aperti sul totale degli elementi, con soglie; la ricerca si prova al salvataggio.
	body := map[string]any{"key": "bug_aperti", "name": "Bug aperti", "aggregate": "count", "unit": "count", "period": "now", "direction": "lower_better",
		"target": 0, "warn": 2, "alert": 5, "numerator": map[string]any{"measure": "elements", "params": map[string]any{"query": "tipo: bug"}}}
	bad := map[string]any{}
	for k, v := range body {
		bad[k] = v
	}
	bad["numerator"] = map[string]any{"measure": "elements", "params": map[string]any{"query": "campo_che_non_c_e: x"}}
	if pr := e.admin.doRaw("POST", "/api/v1/indicators", bad); pr.status != http.StatusUnprocessableEntity || !strings.Contains(pr.body, "validation.indicators.query_invalid") {
		t.Fatalf("ricerca non valida: %d %s", pr.status, pr.body)
	}
	ind := e.admin.do("POST", "/api/v1/indicators", body, http.StatusCreated)
	if curOf(t, ind)["status"] != "ok" || indNum(curOf(t, ind)["value"]) != 0 {
		t.Fatalf("indicatore creato: %v", ind["current"])
	}
	e.admin.do("POST", "/api/v1/indicators", body, http.StatusUnprocessableEntity) // chiave già usata
	// Un rapporto ha bisogno del denominatore; una misura sconosciuta si rifiuta.
	e.admin.do("PATCH", "/api/v1/indicators/bug_aperti", map[string]any{"aggregate": "ratio"}, http.StatusUnprocessableEntity)
	e.admin.do("PATCH", "/api/v1/indicators/bug_aperti", map[string]any{"numerator": map[string]any{"measure": "inventata"}}, http.StatusUnprocessableEntity)
	// Soglie: cambiate le soglie cambia lo stato al ricalcolo.
	e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "bug", "title": "x"}, http.StatusNotFound)
	e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	for i := 0; i < 3; i++ {
		e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "bug", "title": "Bug " + string(rune('A'+i))}, http.StatusCreated)
	}
	ind = e.admin.do("POST", "/api/v1/indicators/bug_aperti/compute", nil, http.StatusOK)
	if c := curOf(t, ind); c["status"] != "warn" || indNum(c["value"]) != 3 {
		t.Fatalf("3 bug con warn 2 e alert 5: %v", c)
	}
	ind = e.admin.do("PATCH", "/api/v1/indicators/bug_aperti", map[string]any{"alert": 3}, http.StatusOK)
	if c := curOf(t, ind); c["status"] != "ok" && c["status"] != "warn" {
		t.Fatalf("soglia cambiata: %v", c)
	}
	// Con alert 3 e 3 bug, 3 > 3 è falso: resta in attenzione.
	if curOf(t, ind)["status"] != "warn" {
		t.Fatalf("3 bug con alert 3: %v", ind["current"])
	}
	ind = e.admin.do("PATCH", "/api/v1/indicators/bug_aperti", map[string]any{"alert": 2, "warn": 1}, http.StatusOK)
	if curOf(t, ind)["status"] != "alert" {
		t.Fatalf("3 bug con alert 2: %v", ind["current"])
	}
	// La riga del cruscotto conta i fuori soglia.
	sum := e.admin.do("GET", "/api/v1/indicators/summary", nil, http.StatusOK)
	if sum["off_threshold"].(float64) < 1 {
		t.Fatalf("riepilogo: %v", sum)
	}
	// Soglia del semaforo di qualità dei progetti: la cambia chi amministra.
	e.viewer.do("PUT", "/api/v1/indicators/quality-settings", map[string]any{"quality_blockers_max": 2}, http.StatusForbidden)
	e.admin.do("PUT", "/api/v1/indicators/quality-settings", map[string]any{"quality_blockers_max": 2}, http.StatusOK)
	if q := e.viewer.do("GET", "/api/v1/indicators/quality-settings", nil, http.StatusOK); q["quality_blockers_max"] != 2.0 {
		t.Fatalf("soglia di qualità: %v", q)
	}
	e.admin.do("DELETE", "/api/v1/indicators/bug_aperti", nil, http.StatusNoContent)
	e.admin.do("GET", "/api/v1/indicators/bug_aperti", nil, http.StatusUnprocessableEntity)
}

func TestMonitoringByException(t *testing.T) {
	e := newIndEnv(t)
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome\nIDP,Identity provider\nCRM,CRM clienti\n"}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range e.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		apps[a.(map[string]any)["code"].(string)] = a.(map[string]any)["id"].(string)
	}
	pa := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Rinnovo identità", "template": "agile", "no_phases": true}, http.StatusCreated)
	pb := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Nuovo CRM", "template": "agile", "no_phases": true}, http.StatusCreated)
	for p, app := range map[string]string{pa["key"].(string): "IDP", pb["key"].(string): "CRM"} {
		e.admin.do("POST", "/api/v1/projects/"+p+"/items", map[string]any{"kind": "work_package", "title": "Lavoro " + app, "delivery_mode": "supplier",
			"application_id": apps[app], "start": "2031-03-03", "end": "2031-03-28"}, http.StatusCreated)
	}
	// Dentro tolleranza: nessun progetto nell'elenco del monitoraggio, nessun indicatore fuori soglia.
	m := e.viewer.do("GET", "/api/v1/monitoring", nil, http.StatusOK)
	if len(m["projects"].([]any)) != 0 || m["projects_total"] != 2.0 {
		t.Fatalf("monitoraggio a vuoto: %v", m)
	}
	// Una critica aperta sull'applicazione IDP: il progetto diventa rosso sulla qualità.
	e.sql(`insert into findings (tenant_id, fingerprint, source, severity, application_element_id) values (app_tenant(), 'm1', 't', 'critical', $1)`, apps["IDP"])
	m = e.viewer.do("GET", "/api/v1/monitoring", nil, http.StatusOK)
	ps := m["projects"].([]any)
	if len(ps) != 1 {
		t.Fatalf("progetti fuori tolleranza: %v", ps)
	}
	p0 := ps[0].(map[string]any)
	if p0["key"] != pa["key"] || p0["out"].([]any)[0] != "quality" || p0["signals"].(map[string]any)["quality"] != "red" ||
		p0["quality_reasons"].([]any)[0] != "critical_vulns" {
		t.Fatalf("progetto fuori tolleranza: %v", p0)
	}
	// Gli indicatori fuori soglia compaiono in cima, con l'allarme per primo.
	e.admin.do("POST", "/api/v1/indicators/critiche_aperte/compute", nil, http.StatusOK)
	e.admin.do("POST", "/api/v1/indicators/progetti_fuori_tolleranza/compute", nil, http.StatusOK)
	m = e.viewer.do("GET", "/api/v1/monitoring", nil, http.StatusOK)
	if ins := m["indicators"].([]any); len(ins) < 2 || ins[0].(map[string]any)["current"].(map[string]any)["status"] != "alert" {
		t.Fatalf("indicatori fuori soglia: %v", ins)
	}
	// La soglia dei difetti bloccanti non cambia il verde: il rosso viene dalla critica.
	// Un organo di tipo «monitoring» riceve il progetto come punto «informazione», senza duplicati.
	body := e.admin.do("POST", "/api/v1/governance/bodies", map[string]any{"name": "Riunione di avanzamento", "kind": "monitoring", "chair_id": e.ten.AdminMemberID,
		"quorum": 1, "auto_agenda": true, "members": []any{}}, http.StatusCreated)
	at := func(days int) string {
		return time.Now().Add(time.Duration(days) * 24 * time.Hour).UTC().Format(time.RFC3339)
	}
	m1 := e.admin.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": body["id"], "scheduled_at": at(7)}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/governance/meetings/"+m1+"/compose", nil, http.StatusOK)
	mt := e.admin.do("POST", "/api/v1/governance/meetings/"+m1+"/compose", nil, http.StatusOK)
	its := items(mt)
	if len(its) != 1 || its[pa["key"].(string)]["purpose"] != "information" {
		t.Fatalf("ordine del giorno del monitoraggio: %v", its)
	}
	// Una seconda seduta, con il punto ancora aperto nella prima, non lo ripete.
	m2 := e.admin.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": body["id"], "scheduled_at": at(21)}, http.StatusCreated)["id"].(string)
	if its = items(e.admin.do("POST", "/api/v1/governance/meetings/"+m2+"/compose", nil, http.StatusOK)); len(its) != 0 {
		t.Fatalf("punto ripetuto nella seconda seduta: %v", its)
	}
}
