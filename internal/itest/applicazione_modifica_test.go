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

// L'applicazione si modifica dalla scheda (verifica di usabilità, B2): team, criticità, funzione
// critica, dati, hosting, RTO/RPO e codice con la PATCH; RTO, RPO e funzione critica anche dal
// responsabile della continuità, che non tocca il resto; i minuti si svuotano; un codice corretto
// non crea doppioni all'import successivo, che riconosce l'applicazione per nome. Fornitori ICT
// dell'applicazione dalla sua scheda (F19).
func TestModificaApplicazione(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("appmod-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Modifica app", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision, grc.Provision}}); err != nil {
		t.Fatal(err)
	}
	for name, role := range map[string]string{"bcm": "continuity_manager", "view": "viewer", "arc": "architect"} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: []string{role}}); err != nil {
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
	bcm, view, arch := login(t, srv.URL, "bcm@"+slug+".test", testPassword), login(t, srv.URL, "view@"+slug+".test", testPassword), login(t, srv.URL, "arc@"+slug+".test", testPassword)
	const base = "/api/v1/architecture/applications"

	team := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Canali"}, http.StatusCreated)
	app := admin.do("POST", base, map[string]any{"name": "Area clienti", "code": "AC-OLD", "criticality": "media"}, http.StatusCreated)
	id := app["id"].(string)

	// --- Chi gestisce l'architettura cambia tutto, codice compreso.
	got := arch.do("PATCH", base+"/"+id, map[string]any{
		"code": "AC", "team_id": team["id"], "criticality": "alta", "supports_critical_function": true,
		"data_classification": "personali, finanziari", "hosting": "cloud UE", "rto_minutes": 240, "rpo_minutes": 60,
	}, http.StatusOK)
	if got["code"] != "AC" || got["team"] != "Canali" || got["criticality"] != "high" || got["supports_critical_function"] != true ||
		got["data_classification"] != "personali, finanziari" || got["hosting"] != "cloud UE" || got["rto_minutes"] != float64(240) || got["rpo_minutes"] != float64(60) {
		t.Fatalf("modifica completa: %s", jsonString(got))
	}
	// La scheda dell'elemento porta i valori nuovi.
	el := admin.do("GET", "/api/v1/elements/"+app["key"].(string), nil, http.StatusOK)
	if a := el["application"].(map[string]any); a["code"] != "AC" || a["data_guided"] != true {
		t.Fatalf("scheda dopo la modifica: %s", jsonString(a))
	}

	// --- Responsabile della continuità: RTO, RPO e funzione critica sì, il resto no.
	got = bcm.do("PATCH", base+"/"+id, map[string]any{"rto_minutes": 120, "supports_critical_function": false}, http.StatusOK)
	if got["rto_minutes"] != float64(120) || got["supports_critical_function"] != false || got["code"] != "AC" {
		t.Fatalf("modifica della continuità: %s", jsonString(got))
	}
	bcm.do("PATCH", base+"/"+id, map[string]any{"rto_minutes": 60, "code": "X"}, http.StatusForbidden)
	bcm.do("PATCH", base+"/"+id, map[string]any{"clear": []string{"hosting"}}, http.StatusForbidden)
	view.do("PATCH", base+"/"+id, map[string]any{"rto_minutes": 60}, http.StatusForbidden)
	// I minuti si svuotano con clear; un campo non svuotabile è un errore.
	got = bcm.do("PATCH", base+"/"+id, map[string]any{"clear": []string{"rpo_minutes"}}, http.StatusOK)
	if got["rpo_minutes"] != nil || got["rto_minutes"] != float64(120) {
		t.Fatalf("RPO svuotato, RTO intatto: %s", jsonString(got))
	}
	arch.do("PATCH", base+"/"+id, map[string]any{"clear": []string{"code"}}, http.StatusUnprocessableEntity)
	bcm.do("PATCH", base+"/"+id, map[string]any{"rto_minutes": -5}, http.StatusUnprocessableEntity)
	// Testo vuoto svuota hosting e criticità.
	got = arch.do("PATCH", base+"/"+id, map[string]any{"hosting": "", "criticality": ""}, http.StatusOK)
	if got["hosting"] != nil || got["criticality"] != nil {
		t.Fatalf("hosting e criticità svuotati: %s", jsonString(got))
	}
	arch.do("PATCH", base+"/"+id, map[string]any{"criticality": "alta"}, http.StatusOK)

	// --- Codice: doppione rifiutato; corretto, l'import con lo stesso nome aggiorna invece di duplicare.
	other := admin.do("POST", base, map[string]any{"name": "Portale fornitori", "code": "PF"}, http.StatusCreated)
	arch.do("PATCH", base+"/"+id, map[string]any{"code": "PF"}, http.StatusUnprocessableEntity)
	csv := "codice;nome;criticita;classificazione_dati\nAC-NEW;Area clienti;critica;personali\n"
	rep := admin.do("POST", base+"/import", map[string]any{"csv": csv}, http.StatusOK)
	if rep["created"] != float64(0) || rep["updated"] != float64(1) {
		t.Fatalf("import con lo stesso nome: aggiorna, non crea: %s", jsonString(rep))
	}
	apps := admin.do("GET", base+"?q=Area", nil, http.StatusOK)
	if items := apps["items"].([]any); len(items) != 1 || items[0].(map[string]any)["code"] != "AC-NEW" || items[0].(map[string]any)["criticality"] != "critical" {
		t.Fatalf("una sola Area clienti, con il codice corretto: %s", jsonString(apps))
	}
	// Due applicazioni con lo stesso nome: l'import chiede il codice.
	admin.do("POST", base, map[string]any{"name": "Portale fornitori", "code": "PF2"}, http.StatusCreated)
	rep = admin.do("POST", base+"/import", map[string]any{"csv": "codice;nome\nPF3;Portale fornitori\n"}, http.StatusOK)
	if rep["errors"] != float64(1) || !strings.Contains(jsonString(rep["rows"]), "indica il codice") {
		t.Fatalf("nome ambiguo: %s", jsonString(rep))
	}
	_ = other

	// --- Fornitori ICT dalla scheda dell'applicazione (F19).
	prov := admin.do("POST", "/api/v1/ict/providers", map[string]any{"name": "Cloud Spa", "legal_name": "Cloud S.p.A."}, http.StatusCreated)
	pv := view.do("GET", "/api/v1/ict/applications/"+id+"/providers", nil, http.StatusOK)
	if len(pv["providers"].([]any)) != 0 || pv["can_edit"] != false {
		t.Fatalf("nessun fornitore, il lettore non collega: %s", jsonString(pv))
	}
	admin.do("POST", "/api/v1/ict/providers/"+prov["key"].(string)+"/applications", map[string]any{"application": id}, http.StatusOK)
	pv = admin.do("GET", "/api/v1/ict/applications/"+app["key"].(string)+"/providers", nil, http.StatusOK)
	if ps := pv["providers"].([]any); len(ps) != 1 || ps[0].(map[string]any)["title"] != "Cloud Spa" || pv["can_edit"] != true {
		t.Fatalf("fornitore collegato: %s", jsonString(pv))
	}
	admin.do("GET", "/api/v1/ict/applications/"+prov["key"].(string)+"/providers", nil, http.StatusNotFound)
}
