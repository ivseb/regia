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

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/grc"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
	"regia/migrations"
)

// «Dati» dell'applicazione come scelta guidata: l'import e la PATCH
// accettano solo i tipi previsti (con sinonimi) e li salvano in forma fissa; i valori di prima si
// leggono per parole chiave e la migrazione 0175 li traduce; la privacy riconosce i dati personali
// anche da «Anagrafica clienti», «PII», «biometrici» o «giudiziari».
func TestGuidedApplicationData(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("dati-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Dati guidati", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision, grc.Provision}}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "dpo@" + slug + ".test", Name: "dpo", Password: testPassword, Roles: []string{"dpo"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rk := risk.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Risk: rk,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	admin, dpo := login(t, srv.URL, "admin@"+slug+".test", testPassword), login(t, srv.URL, "dpo@"+slug+".test", testPassword)
	const base = "/api/v1/architecture/applications"
	app := func(code string) map[string]any {
		t.Helper()
		items := admin.do("GET", base+"?q="+code, nil, http.StatusOK)["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("applicazione %s: %s", code, jsonString(items))
		}
		return items[0].(map[string]any)
	}

	// --- Import: sinonimi e più tipi in una cella; valori fuori elenco e «nessuno» con altri sono errori.
	csv := "codice;nome;classificazione_dati\n" +
		"CRM;Anagrafiche;PII|biometrici\n" +
		"BLG;Blog;pubblici\n" +
		"GIU;Contenzioso;giudiziari, finanziari\n" +
		"BAD;Sbagliata;boh\n" +
		"MIX;Mista;nessuno|personali\n"
	rep := admin.do("POST", base+"/import", map[string]any{"csv": csv}, http.StatusOK)
	if rep["created"] != float64(3) || rep["errors"] != float64(2) {
		t.Fatalf("import: 3 create e 2 errori: %s", jsonString(rep))
	}
	for code, want := range map[string]string{"CRM": "personal, special", "BLG": "none", "GIU": "judicial, financial"} {
		if a := app(code); a["data_classification"] != want || a["data_guided"] != true {
			t.Fatalf("%s: atteso %q: %s", code, want, jsonString(a))
		}
	}
	// --- PATCH: stessa regola.
	crm := app("CRM")["id"].(string)
	admin.do("PATCH", base+"/"+crm, map[string]any{"data_classification": "Anagrafica clienti"}, http.StatusUnprocessableEntity)
	if got := admin.do("PATCH", base+"/"+crm, map[string]any{"data_classification": "credentials, personal"}, http.StatusOK); got["data_classification"] != "personal, credentials" {
		t.Fatalf("PATCH normalizzata: %s", jsonString(got))
	}

	// --- Valori di prima (testo libero): si leggono per parole chiave, da rivedere; la migrazione li traduce.
	legacy := map[string]string{"L1": "Anagrafica clienti", "L2": "dati riservati interni", "L3": "Nessun dato personale", "L4": "Pagamenti con carta"}
	for code := range legacy {
		admin.do("POST", base, map[string]any{"name": "Vecchia " + code, "code": code}, http.StatusCreated)
	}
	for code, v := range legacy {
		if _, err := d.Owner.Exec(ctx, `update ext_application a set data_classification = $2 from tenants t
			where t.id = a.tenant_id and t.slug = $3 and a.code = $1`, code, v, slug); err != nil {
			t.Fatal(err)
		}
	}
	if a := app("L1"); a["data_guided"] != false || jsonString(a["data_kinds"]) != `["personal"]` {
		t.Fatalf("«Anagrafica clienti» si legge come dati personali, da rivedere: %s", jsonString(a))
	}
	// Un incidente sull'applicazione con «Anagrafica clienti» è una violazione per il DPO.
	inc := admin.do("POST", "/api/v1/incidents", map[string]any{"title": "Esposizione anagrafiche", "impacted": []string{"L1"}}, http.StatusCreated)
	if b := dpo.do("GET", "/api/v1/privacy/breaches", nil, http.StatusOK)["items"].([]any); len(b) != 1 || b[0].(map[string]any)["key"] != inc["key"] {
		t.Fatalf("violazione riconosciuta dal testo di prima: %s", jsonString(b))
	}
	sql, err := migrations.FS.ReadFile("0175_dati_applicazione_guidati.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, string(sql)); err != nil { // la migrazione si può ripetere
		t.Fatal(err)
	}
	// La 0175 scrive le chiavi italiane di prima: lette così sono valide ma da salvare di nuovo; la
	// migrazione dei codici inglesi le traduce (e si può ripetere).
	if a := app("L1"); a["data_classification"] != "personali" || a["data_guided"] != false {
		t.Fatalf("chiave italiana prima della traduzione: %s", jsonString(a))
	}
	english, err := migrations.FS.ReadFile("0466_english_codes_architecture.sql")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := d.Owner.Exec(ctx, string(english)); err != nil {
			t.Fatal(err)
		}
	}
	for code, want := range map[string]any{"L1": "personal", "L2": "dati riservati interni", "L3": "none", "L4": "financial", "CRM": "personal, credentials"} {
		a := app(code)
		if a["data_classification"] != want || (a["data_guided"] == true) != (code != "L2") {
			t.Fatalf("%s dopo la migrazione: atteso %v: %s", code, want, jsonString(a))
		}
	}
}
