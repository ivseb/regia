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
)

// Violazioni di dati personali solo se classificate: un incidente su un'applicazione con dati personali
// è «da valutare» (nessun orologio, nessuna scadenza, nessuna voce in «Da fare»); solo dopo
// «È una violazione» corre l'orologio delle 72 ore; «Non è una violazione» lo toglie dall'elenco e la
// valutazione resta registrata (compare solo con «tutti gli incidenti»).
func TestViolazioniSoloSeClassificate(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("valut-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Valutazione", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision, grc.Provision}}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "dpo@" + slug + ".test", Name: "Persona dpo", Password: testPassword, Roles: []string{"dpo"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng), Risk: risk.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	admin, dpo := login(t, srv.URL, "admin@"+slug+".test", testPassword), login(t, srv.URL, "dpo@"+slug+".test", testPassword)
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	items := func(all bool) []any {
		path := "/api/v1/privacy/breaches"
		if all {
			path += "?all=1"
		}
		l, _ := dpo.do("GET", path, nil, http.StatusOK)["items"].([]any)
		return l
	}
	counts := func() map[string]any { return obj(dpo.do("GET", "/api/v1/privacy/home", nil, http.StatusOK)["counts"]) }
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;classificazione_dati\nORD;Gestione ordini;personali\n"}, http.StatusOK)
	mk := func(title string) string {
		inc := admin.do("POST", "/api/v1/incidents", map[string]any{"title": title, "impacted": []string{"ORD"},
			"detected_at": time.Now().Add(-80 * time.Hour).UTC().Format(time.RFC3339)}, http.StatusCreated)
		return obj(inc["element"])["id"].(string)
	}
	a, b := mk("Esposizione ordini"), mk("Accessi anomali")

	// Da valutare: nessun orologio, nessuna violazione aperta.
	if l := items(false); len(l) != 2 {
		t.Fatalf("due incidenti da valutare: %d", len(l))
	}
	for _, it := range items(false) {
		if m := obj(it); m["status"] != "to_assess" || m["personal"] != false || m["to_assess"] != true {
			t.Fatalf("da valutare, non violazione: %v", m)
		}
	}
	if c := counts(); c["open_breaches"] != float64(0) || c["breaches_to_assess"] != float64(2) {
		t.Fatalf("conteggi iniziali: %v", c)
	}
	if todo := jsonString(dpo.do("GET", "/api/v1/todo", nil, http.StatusOK)["deadlines"]); strings.Contains(todo, `"breach"`) {
		t.Fatalf("niente scadenza per gli incidenti da valutare: %s", todo)
	}

	// «Non è una violazione»: esce dall'elenco, la valutazione resta (si vede con «tutti»).
	dpo.do("PUT", "/api/v1/privacy/breaches/"+b, map[string]any{"personal": false, "note": "", "treatment_ids": []string{}}, http.StatusOK)
	if l := items(false); len(l) != 1 || obj(l[0])["id"] != a {
		t.Fatalf("resta solo il primo da valutare: %d", len(l))
	}
	var seen map[string]any
	for _, it := range items(true) {
		if obj(it)["id"] == b {
			seen = obj(it)
		}
	}
	if seen == nil || seen["source"] != "manual" || seen["personal"] != false || seen["to_assess"] != false {
		t.Fatalf("la valutazione «non è una violazione» resta registrata: %v", seen)
	}

	// «È una violazione»: ora corre l'orologio, ed essendo rilevato 80 ore fa è scaduta.
	dpo.do("PUT", "/api/v1/privacy/breaches/"+a, map[string]any{"personal": true, "note": "", "treatment_ids": []string{}}, http.StatusOK)
	l := items(false)
	if len(l) != 1 || obj(l[0])["status"] != "overdue" || obj(l[0])["personal"] != true {
		t.Fatalf("violazione scaduta: %v", l)
	}
	if c := counts(); c["open_breaches"] != float64(1) || c["breaches_to_assess"] != float64(0) {
		t.Fatalf("conteggi finali: %v", c)
	}
}
