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
	"regia/internal/devtools/fakesonar"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	sonarconn "regia/internal/modules/devsecops/connectors/sonar"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/tenant"
)

// Connettore SonarQube in sola lettura, contro il finto Sonar (fakesonar, http, rete interna,
// con l'organizzazione obbligatoria come su SonarQube Cloud): configurazione con il token
// cifrato e mai restituito, prova di connessione (token sbagliato, organizzazione mancante),
// progetti proposti per chiave (servizio della pipeline) e per nome, sincronizzazione dei soli
// progetti associati, qualità del codice dell'applicazione, fatti nelle condizioni, regola
// «Qualità del codice» del gate, permessi e isolamento tra tenant.

const sonarAPI = "/api/v1/devsecops/sonar"

func TestSonarConnector(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	stamp := strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
	slug, slugB := "sonar-"+stamp, "sonarb-"+stamp
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision}
	for _, sl := range []string{slug, slugB} {
		if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: sl, Name: "Sonar " + sl, AdminEmail: "admin@" + sl + ".test",
			AdminName: "Amministratrice", AdminPassword: testPassword, Provision: provision}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "lettore@" + slug + ".test", Name: "Lettore",
		Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		t.Fatal(err)
	}

	fake := fakesonar.New()
	fake.AddToken("squ_token_di_prova")
	fake.Organization = "acme"
	now := time.Now()
	fakesonar.Demo(fake, now)
	fakeSrv := httptest.NewServer(fake.Handler())
	t.Cleanup(fakeSrv.Close)

	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rq := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	box := secretbox.Random()
	as := auth.NewService(d, time.Hour)
	as.SetSecretBox(box)
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	svc := sonarconn.New(sonarconn.Options{DB: d, Box: box, AllowPrivate: true, Log: log, Timeout: 5 * time.Second})
	srv := api.New(api.Options{DB: d, Auth: as, Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Requirements: rq, Devsecops: dso,
		Log: log, Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, SecretBox: box, Sonar: svc, FilesDir: t.TempDir()})
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.Close)
	t.Cleanup(svc.WaitIdle)
	admin := login(t, hs.URL, "admin@"+slug+".test", testPassword)
	reader := login(t, hs.URL, "lettore@"+slug+".test", testPassword)
	adminB := login(t, hs.URL, "admin@"+slugB+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }

	apps := map[string]string{}
	for code, name := range map[string]string{"CAT": "Catalogo prodotti", "ORDW": "Vendite online", "TOOL": "Portale fornitori"} {
		admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": name, "code": code}, http.StatusCreated)
	}
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		apps[obj(a)["code"].(string)] = obj(a)["id"].(string)
	}
	// Il servizio «ordini-web» della pipeline è di Vendite online: la chiave «acme_ordini-web» lo ritrova.
	ciTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	bearerDo(t, hs.URL, ciTok, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "ordini-web", "application": "ORDW"}, "version": "2.4.0", "environment": "prod",
		"at": now.Add(-time.Hour).UTC().Format(time.RFC3339)}, http.StatusAccepted)

	// --- Configurazione: validazione, token cifrato e mai restituito.
	base := map[string]any{"name": "Sonar collaudo", "base_url": fakeSrv.URL + "/api/", "token": "squ_token_di_prova", "private_network": true}
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for kk, vv := range base {
			m[kk] = vv
		}
		m[k] = v
		return m
	}
	admin.do("POST", sonarAPI+"/integrations", with("token", ""), http.StatusUnprocessableEntity)
	admin.do("POST", sonarAPI+"/integrations", with("project_keys", []any{"chiave con spazi"}), http.StatusUnprocessableEntity)
	admin.do("POST", sonarAPI+"/integrations", with("interval_minutes", 5), http.StatusUnprocessableEntity)
	admin.do("POST", sonarAPI+"/integrations", with("base_url", "https://sonarcloud.io"), http.StatusUnprocessableEntity) // manca l'organizzazione
	reader.do("GET", sonarAPI+"/integrations", nil, http.StatusForbidden)
	id := admin.do("POST", sonarAPI+"/integrations", base, http.StatusCreated)["id"].(string)
	it := admin.do("GET", sonarAPI+"/integrations/"+id, nil, http.StatusOK)
	if it["has_token"] != true || strings.Contains(jsonString(it), "squ_token") || obj(it["config"])["base_url"] != fakeSrv.URL || obj(it["config"])["cloud"] != false {
		t.Fatalf("integrazione salvata: %v", it)
	}
	upd := func(m map[string]any) { admin.do("PATCH", sonarAPI+"/integrations/"+id, m, http.StatusNoContent) }

	// --- Prova di connessione: senza organizzazione l'elenco non si legge, con il token sbagliato nemmeno l'accesso.
	if tr := admin.do("POST", sonarAPI+"/integrations/"+id+"/test", nil, http.StatusOK); tr["ok"] != false || !strings.Contains(tr["message"].(string), "organizzazione") {
		t.Fatalf("prova senza organizzazione: %v", tr)
	}
	base["organization"] = "acme"
	upd(with("token", "sbagliato"))
	if tr := admin.do("POST", sonarAPI+"/integrations/"+id+"/test", nil, http.StatusOK); tr["ok"] != false || !strings.Contains(tr["message"].(string), "token") ||
		strings.Contains(jsonString(tr), "sbagliato") {
		t.Fatalf("prova con il token sbagliato: %v", tr)
	}
	// Il token vuoto lascia quello salvato.
	upd(with("token", "squ_token_di_prova"))
	upd(with("token", ""))
	tr := admin.do("POST", sonarAPI+"/integrations/"+id+"/test", nil, http.StatusOK)
	if tr["ok"] != true || num(tr["visible"]) != 3 || len(list(tr["projects"])) != 3 || tr["version"] != fake.Version {
		t.Fatalf("prova di connessione: %v", tr)
	}

	// --- Prima sincronizzazione: i progetti nascono con le proposte, nessuno si legge ancora.
	sync := func() map[string]any {
		t.Helper()
		admin.do("POST", sonarAPI+"/integrations/"+id+"/sync", nil, http.StatusAccepted)
		svc.WaitIdle()
		return obj(list(admin.do("GET", sonarAPI+"/integrations/"+id+"/runs", nil, http.StatusOK)["items"])[0])
	}
	run := sync()
	if st := obj(run["stats"]); run["status"] != "ok" || num(st["visible"]) != 3 || num(st["new_units"]) != 3 || num(st["read"]) != 0 ||
		!strings.Contains(jsonString(st["warnings"]), "nessun progetto associato") {
		t.Fatalf("prima sincronizzazione: %v", run)
	}
	projects := map[string]map[string]any{}
	for _, p := range list(admin.do("GET", sonarAPI+"/integrations/"+id+"/projects", nil, http.StatusOK)["items"]) {
		projects[obj(p)["key"].(string)] = obj(p)
	}
	cat, ord, tool := projects["acme_catalogo-prodotti"], projects["acme_ordini-web"], projects["acme_strumenti-interni"]
	if cat["status"] != "suggested" || obj(obj(cat["suggestion"])["application"])["id"] != apps["CAT"] ||
		ord["status"] != "suggested" || obj(obj(ord["suggestion"])["application"])["id"] != apps["ORDW"] ||
		!strings.Contains(obj(ord["suggestion"])["reason"].(string), "servizio «ordini-web»") || tool["status"] != "none" {
		t.Fatalf("proposte: %v", projects)
	}
	reader.do("PUT", sonarAPI+"/integrations/"+id+"/projects/"+cat["id"].(string), map[string]any{"status": "confirmed"}, http.StatusForbidden)
	if n := admin.do("POST", sonarAPI+"/integrations/"+id+"/projects/accept", map[string]any{"ids": []string{cat["id"].(string), ord["id"].(string)}}, http.StatusOK); num(n["confirmed"]) != 2 {
		t.Fatalf("conferma delle proposte: %v", n)
	}
	admin.do("PUT", sonarAPI+"/integrations/"+id+"/projects/"+tool["id"].(string), map[string]any{"status": "confirmed", "application_id": apps["TOOL"]}, http.StatusOK)

	// --- Seconda sincronizzazione: i tre progetti associati.
	run = sync()
	if st := obj(run["stats"]); run["status"] != "ok" || num(st["read"]) != 3 || num(st["failing"]) != 1 || num(st["no_analysis"]) != 1 {
		t.Fatalf("seconda sincronizzazione: %v", run)
	}
	if it := admin.do("GET", sonarAPI+"/integrations/"+id, nil, http.StatusOK); num(obj(it["records"])["read"]) != 3 || num(obj(it["records"])["failing"]) != 1 {
		t.Fatalf("conteggi: %v", it["records"])
	}

	// --- Qualità del codice dell'applicazione, per chi legge le applicazioni.
	q := list(reader.do("GET", sonarAPI+"/quality?application="+apps["ORDW"], nil, http.StatusOK)["items"])
	if len(q) != 1 {
		t.Fatalf("qualità di Vendite online: %v", q)
	}
	o := obj(q[0])
	if o["gate"] != "error" || num(o["bugs"]) != 3 || o["coverage"] != 58.7 || obj(o["ratings"])["reliability"] != "C" || len(list(o["conditions"])) != 3 ||
		o["analysis_at"] == nil || !strings.HasPrefix(o["url"].(string), fakeSrv.URL+"/dashboard?id=acme_ordini-web") {
		t.Fatalf("qualità letta: %v", o)
	}
	if l := list(adminB.do("GET", sonarAPI+"/quality?application="+apps["ORDW"], nil, http.StatusOK)["items"]); len(l) != 0 {
		t.Fatalf("qualità vista da un altro tenant: %v", l)
	}

	// --- Gate di rilascio: regola «Qualità del codice» e condizione sui fatti.
	policy := func(rules ...any) map[string]any {
		return map[string]any{"mode": "block", "override_enabled": false, "override_hours": 24, "rules": rules}
	}
	quality := func(params map[string]any) map[string]any {
		return map[string]any{"kind": "code_quality", "enabled": true, "level": "block", "params": params}
	}
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", policy(quality(map[string]any{"max_age_days": -1})), http.StatusUnprocessableEntity)
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", policy(quality(map[string]any{"forse": true})), http.StatusUnprocessableEntity)
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", policy(quality(map[string]any{"require_analysis": true}),
		map[string]any{"kind": "condition", "enabled": true, "level": "warn", "label": "Copertura Sonar", "params": map[string]any{"when": "sonar_coverage: >=80"}}), http.StatusOK)
	gateTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Gate", "scopes": []string{"devsecops.gate"}}, http.StatusCreated)["token"].(string)
	gate := func(app string, want int) (map[string]any, map[string]string) {
		t.Helper()
		g := bearerDo(t, hs.URL, gateTok, "POST", "/api/v1/devsecops/gate", map[string]any{"format": "regia.devsecops/v1", "application": app, "environment": "prod"}, want)
		msgs := map[string]string{}
		for _, r := range list(g["reasons"]) {
			msgs[obj(r)["kind"].(string)] = obj(r)["message"].(string)
		}
		return g, msgs
	}
	if g, m := gate("ORDW", http.StatusConflict); g["result"] != "fail" || !strings.Contains(m["code_quality"], "quality gate non superato") ||
		!strings.Contains(m["code_quality"], "new_coverage 62.5 (minimo 80)") || !strings.Contains(m["condition"], "Copertura dei test secondo Sonar") {
		t.Fatalf("gate con il quality gate fallito: %v", g)
	}
	if g, m := gate("CAT", http.StatusOK); g["result"] != "pass" || !strings.Contains(m["code_quality"], "superato per «Catalogo prodotti»") {
		t.Fatalf("gate con il quality gate superato: %v", g)
	}
	if g, m := gate("TOOL", http.StatusConflict); g["result"] != "fail" || !strings.Contains(m["code_quality"], "nessun quality gate calcolato") {
		t.Fatalf("gate di un progetto mai analizzato: %v", g)
	}
	// Il gate di Sonar torna verde: alla lettura successiva il rilascio passa.
	p := fake.Project("acme_ordini-web")
	p.Branches[0].Gate, p.Branches[0].Conditions = "OK", nil
	p.Branches[0].Measures["coverage"] = "81.0"
	sync()
	if g, m := gate("ORDW", http.StatusOK); g["result"] != "pass" || m["code_quality"] == "" {
		t.Fatalf("gate dopo la correzione: %v", g)
	}
	// Età massima dell'analisi: quella di Ordini web è di ieri.
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", policy(quality(map[string]any{"max_age_days": 0}),
		map[string]any{"kind": "condition", "enabled": true, "level": "block", "params": map[string]any{"when": "sonar_gate_passed: sì sonar_analysis_days: <=1"}}), http.StatusOK)
	if g, _ := gate("ORDW", http.StatusOK); g["result"] != "pass" {
		t.Fatalf("condizione sui fatti di Sonar: %v", g)
	}
	// Senza progetti Sonar la regola non si applica (require_analysis spento), la condizione non è vera.
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", policy(quality(map[string]any{})), http.StatusOK)
	admin.do("PUT", sonarAPI+"/integrations/"+id+"/projects/"+tool["id"].(string), map[string]any{"status": "ignored"}, http.StatusOK)
	if g, m := gate("TOOL", http.StatusOK); g["result"] != "pass" || !strings.Contains(m["code_quality"], "non si applica") {
		t.Fatalf("gate senza progetti Sonar: %v", g)
	}

	// --- Cambiare ramo cancella le letture; un ramo non analizzato è un errore del progetto.
	upd(with("branch", "release/9.9"))
	if it := admin.do("GET", sonarAPI+"/integrations/"+id, nil, http.StatusOK); num(obj(it["records"])["read"]) != 0 {
		t.Fatalf("letture dopo il cambio di ramo: %v", it["records"])
	}
	if run := sync(); run["status"] != "partial" || !strings.Contains(jsonString(obj(run["stats"])["errors"]), "release/9.9") {
		t.Fatalf("ramo inesistente: %v", run)
	}

	// --- Isolamento tra tenant e cancellazione.
	adminB.do("GET", sonarAPI+"/integrations/"+id, nil, http.StatusNotFound)
	name := admin.do("GET", sonarAPI+"/integrations/"+id, nil, http.StatusOK)["name"].(string)
	admin.do("DELETE", sonarAPI+"/integrations/"+id, nil, http.StatusNoContent)
	wantDeletedName(t, "devsecops.sonar.delete", id, name)
	if l := list(admin.do("GET", sonarAPI+"/quality", nil, http.StatusOK)["items"]); len(l) != 0 {
		t.Fatalf("qualità dopo la cancellazione: %v", l)
	}
}
