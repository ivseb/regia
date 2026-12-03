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
)

// Incidente con dati personali (verifica di usabilità, G33): chi gestisce l'incidente vede nella
// scheda la scadenza del Garante e se il DPO è stato avvisato, senza accedere alla Vista DPO; il DPO
// riceve l'avviso una volta sola, alla creazione o al collegamento di un'applicazione con dati
// personali; dopo la notifica registrata la fascia lo dice; un incidente senza dati personali non ha fascia.
func TestViolazioneVistaDallIncidente(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("viol-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Violazioni", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision, grc.Provision}}); err != nil {
		t.Fatal(err)
	}
	for name, role := range map[string]string{"dpo": "dpo", "im": "incident_manager"} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: "Persona " + name, Password: testPassword, Roles: []string{role}}); err != nil {
			t.Fatal(err)
		}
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
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	dpo, im := login(t, srv.URL, "dpo@"+slug+".test", testPassword), login(t, srv.URL, "im@"+slug+".test", testPassword)
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	alerts := func() int {
		n := 0
		for _, it := range dpo.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
			if obj(obj(it)["payload"])["event"] == "privacy_breach_possible" || obj(obj(it)["payload"])["event"] == "privacy_breach_to_assess" {
				n++
			}
		}
		return n
	}
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;classificazione_dati\nORD;Gestione ordini;personali\nBLG;Blog;nessuno\n"}, http.StatusOK)

	// --- Incidente sul blog: nessun dato personale, nessuna fascia e nessun avviso.
	blog := im.do("POST", "/api/v1/incidents", map[string]any{"title": "Blog lento", "impacted": []string{"BLG"}}, http.StatusCreated)
	if v := im.do("GET", "/api/v1/incidents/"+blog["key"].(string), nil, http.StatusOK); v["privacy"] != nil {
		t.Fatalf("niente dati personali, niente fascia: %s", jsonString(v["privacy"]))
	}
	if n := alerts(); n != 0 {
		t.Fatalf("nessun avviso al DPO per il blog: %d", n)
	}

	// --- Il collegamento di un'applicazione con dati personali avvisa il DPO e mostra la scadenza.
	im.do("POST", "/api/v1/incidents/"+blog["key"].(string)+"/links", map[string]any{"target": "ORD"}, http.StatusOK)
	v := im.do("GET", "/api/v1/incidents/"+blog["key"].(string), nil, http.StatusOK)
	p := obj(v["privacy"])
	if p["status"] != "to_assess" || p["source"] != "application" || jsonString(p["applications"]) != `["Gestione ordini"]` ||
		jsonString(p["dpos"]) != `["Persona dpo"]` || p["alerted_at"] == nil || p["hours_left"].(float64) < 71 {
		t.Fatalf("fascia della violazione per l'incident manager: %s", jsonString(p))
	}
	if n := alerts(); n != 1 {
		t.Fatalf("un avviso al DPO: %d", n)
	}
	// L'incident manager non entra nella Vista DPO: la scadenza la vede dalla scheda.
	im.do("GET", "/api/v1/privacy/breaches", nil, http.StatusForbidden)

	// --- Nuovo incidente creato già sull'applicazione con dati personali, rilevato 80 ore fa: scaduto.
	late := im.do("POST", "/api/v1/incidents", map[string]any{"title": "Esposizione ordini", "impacted": []string{"ORD"},
		"detected_at": time.Now().Add(-80 * time.Hour).UTC().Format(time.RFC3339)}, http.StatusCreated)
	lk := late["key"].(string)
	if p := obj(late["privacy"]); p["status"] != "to_assess" || p["alerted_at"] == nil {
		t.Fatalf("da valutare, con l'avviso partito alla creazione: %s", jsonString(p))
	}
	if n := alerts(); n != 2 {
		t.Fatalf("avviso per il secondo incidente: %d", n)
	}
	// Un altro collegamento non ripete l'avviso.
	admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "CRM", "code": "CRM", "data_classification": "particolari"}, http.StatusCreated)
	im.do("POST", "/api/v1/incidents/"+lk+"/links", map[string]any{"target": "CRM"}, http.StatusOK)
	if n := alerts(); n != 2 {
		t.Fatalf("l'avviso parte una volta sola: %d", n)
	}

	// --- Il DPO lo segna come violazione: solo ora corre l'orologio, ed è già scaduto.
	dpo.do("PUT", "/api/v1/privacy/breaches/"+obj(late["element"])["id"].(string), map[string]any{"personal": true}, http.StatusOK)
	if p := obj(im.do("GET", "/api/v1/incidents/"+lk, nil, http.StatusOK)["privacy"]); p["status"] != "overdue" {
		t.Fatalf("segnata dal DPO, scaduta: %s", jsonString(p))
	}
	// --- Il DPO registra la notifica: la fascia lo dice a chi gestisce l'incidente.
	dpo.do("POST", "/api/v1/privacy/breaches/"+obj(late["element"])["id"].(string)+"/notification", map[string]any{}, http.StatusOK)
	if p := obj(im.do("GET", "/api/v1/incidents/"+lk, nil, http.StatusOK)["privacy"]); p["status"] != "notified_late" || p["notified_at"] == nil {
		t.Fatalf("notifica registrata in ritardo: %s", jsonString(p))
	}
	// Il DPO esclude la violazione: la fascia sparisce.
	dpo.do("PUT", "/api/v1/privacy/breaches/"+obj(blog["element"])["id"].(string), map[string]any{"personal": false}, http.StatusOK)
	if v := im.do("GET", "/api/v1/incidents/"+blog["key"].(string), nil, http.StatusOK); v["privacy"] != nil {
		t.Fatalf("esclusa dal DPO, niente fascia: %s", jsonString(v["privacy"]))
	}
}
