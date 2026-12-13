package itest

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/devtools/fakealm"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	almconn "regia/internal/modules/devsecops/connectors/alm"
	"regia/internal/modules/grc"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/tenant"
)

// tmEnv è l'ambiente dei test della gestione dei test: un tenant con lavoro e architettura,
// un team «Web» con il suo spazio, il modulo acceso, un responsabile dei test, un tester e un
// lettore.
type tmEnv struct {
	srv                       *httptest.Server
	url                       string
	slug                      string
	admin, qa, tester, viewer *user
}

func newTMEnv(t *testing.T, prefix string) *tmEnv { return newTMEnvWith(t, prefix, nil) }

// newTMEnvWith come newTMEnv, con il connettore ALM (per la migrazione).
func newTMEnvWith(t *testing.T, prefix string, almSvc *almconn.Service) *tmEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	eng := engine.New()
	ap := approval.Register(eng)
	rq := requirements.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Requirements: rq, Devsecops: devsecops.Register(eng, rq), GRC: grc.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(), ALM: almSvc,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Test", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, work.Provision, grc.Provision}}); err != nil {
		t.Fatal(err)
	}
	e := &tmEnv{srv: srv, url: srv.URL, slug: slug, admin: login(t, srv.URL, "admin@"+slug+".test", testPassword)}
	e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	e.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]any{"testing": true}}, http.StatusOK)
	// I ruoli di sistema nascono con la preparazione del modulo: i membri li ricevono dopo.
	for name, roles := range map[string][]string{"qa": {"test_manager"}, "tester": {"tester"}, "viewer": {"viewer"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles}); err != nil {
			t.Fatal(err)
		}
	}
	e.qa = login(t, srv.URL, "qa@"+slug+".test", testPassword)
	e.tester = login(t, srv.URL, "tester@"+slug+".test", testPassword)
	e.viewer = login(t, srv.URL, "viewer@"+slug+".test", testPassword)
	return e
}

// Gestione dei test, ondata 1: piano dei test con cartelle, casi con passi versionati,
// copertura su story ed epic, permessi.
func TestGestioneTestPiano(t *testing.T) {
	e := newTMEnv(t, "tm1")
	const base = "/api/v1/testing"
	admin, qa, viewer := e.admin, e.qa, e.viewer

	// Il modulo acceso è preparato: lo spazio del team compare.
	sp := cList(viewer.do("GET", base+"/spaces", nil, http.StatusOK)["items"])
	if len(sp) != 1 || cObj(sp[0])["key"] != "WEB" || cObj(sp[0])["write"] != false {
		t.Fatalf("spazi: %s", jsonString(sp))
	}
	if r := admin.do("POST", base+"/setup", nil, http.StatusOK); r["ready"] != true {
		t.Fatalf("setup idempotente: %v", r)
	}
	viewer.do("POST", base+"/setup", nil, http.StatusForbidden)

	// --- Cartelle ---------------------------------------------------------------------
	viewer.do("POST", base+"/folders", map[string]any{"space": "WEB", "name": "Pagamenti"}, http.StatusForbidden)
	pay := qa.do("POST", base+"/folders", map[string]any{"space": "WEB", "name": "Pagamenti"}, http.StatusCreated)
	qa.do("POST", base+"/folders", map[string]any{"space": "WEB", "name": "pagamenti"}, http.StatusUnprocessableEntity) // già presente
	sepa := qa.do("POST", base+"/folders", map[string]any{"space": "WEB", "name": "SEPA", "parent_id": pay["id"]}, http.StatusCreated)
	qa.do("POST", base+"/folders", map[string]any{"space": "WEB", "name": "a/b"}, http.StatusUnprocessableEntity)
	qa.do("PUT", base+"/folders/"+pay["id"].(string), map[string]any{"parent_id": sepa["id"]}, http.StatusUnprocessableEntity) // ciclo

	// --- Casi --------------------------------------------------------------------------
	epic := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "epic", "title": "Pagamenti 2027"}, http.StatusCreated)
	story := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Bonifico istantaneo", "parent": epic["key"]}, http.StatusCreated)

	viewer.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "x"}, http.StatusForbidden)
	qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "x", "steps": []any{map[string]any{"expected": "senza azione"}}}, http.StatusUnprocessableEntity)
	c := qa.do("POST", base+"/cases", map[string]any{
		"space": "WEB", "folder_id": sepa["id"], "title": "Bonifico istantaneo sotto soglia",
		"preconditions": "Utente con conto attivo",
		"steps": []any{
			map[string]any{"action": "Apri la pagina dei bonifici", "expected": "Compare il modulo"},
			map[string]any{"action": "", "expected": "", "data": ""}, // vuoto: si toglie
			map[string]any{"action": "Inserisci importo e IBAN", "expected": "Il bonifico parte subito", "data": "100 €"},
		},
		"verifies": []string{story["key"].(string)},
	}, http.StatusCreated)
	key := c["key"].(string)
	if c["state"] != "Bozza" || c["steps"].(float64) != 2 || c["steps_version"].(float64) != 1 || c["folder_path"] != "Pagamenti / SEPA" ||
		len(cList(c["verifies"])) != 1 || cObj(c["can"])["edit"] != true || c["kind"] != "manual" {
		t.Fatalf("caso nuovo: %s", jsonString(c))
	}

	// Modifica dei passi: versione nuova; versione vecchia = conflitto; senza cambi niente versione.
	c2 := qa.do("PUT", base+"/cases/"+key, map[string]any{"steps_version": 1, "steps": []any{
		map[string]any{"action": "Apri la pagina dei bonifici", "expected": "Compare il modulo"},
		map[string]any{"action": "Inserisci importo e IBAN", "expected": "Il bonifico parte subito", "data": "100 €"},
		map[string]any{"action": "Apri l'elenco dei movimenti", "expected": "Il bonifico è contabilizzato"},
	}}, http.StatusOK)
	if c2["steps_version"].(float64) != 2 || c2["steps"].(float64) != 3 {
		t.Fatalf("versione nuova: %s", jsonString(c2))
	}
	qa.do("PUT", base+"/cases/"+key, map[string]any{"steps_version": 1, "preconditions": "altro"}, http.StatusUnprocessableEntity)

	// Il responsabile del caso: lo cambia chi scrive i casi; una persona inesistente no.
	viewer.do("PUT", base+"/cases/"+key, map[string]any{"assignee": qa.member}, http.StatusForbidden)
	qa.do("PUT", base+"/cases/"+key, map[string]any{"assignee": "00000000-0000-0000-0000-000000000000"}, http.StatusUnprocessableEntity)
	if r := qa.do("PUT", base+"/cases/"+key, map[string]any{"assignee": e.tester.member}, http.StatusOK); cObj(r["assignee"])["id"] != e.tester.member {
		t.Fatalf("responsabile: %s", jsonString(r))
	}
	if r := qa.do("PUT", base+"/cases/"+key, map[string]any{"assignee": ""}, http.StatusOK); r["assignee"] != nil {
		t.Fatalf("responsabile tolto: %s", jsonString(r))
	}
	if c3 := qa.do("PUT", base+"/cases/"+key, map[string]any{"steps_version": 2, "preconditions": "Utente con conto attivo"}, http.StatusOK); c3["steps_version"].(float64) != 2 {
		t.Fatalf("nessun cambio, nessuna versione: %s", jsonString(c3))
	}
	if vs := cList(viewer.do("GET", base+"/cases/"+key+"/versions", nil, http.StatusOK)["items"]); len(vs) != 2 || len(cList(cObj(vs[1])["steps"])) != 2 {
		t.Fatalf("versioni: %s", jsonString(vs))
	}
	viewer.do("PUT", base+"/cases/"+key, map[string]any{"kind": "automated"}, http.StatusForbidden)

	// Caso automatico con identificativo, unico per applicazione.
	auto := qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "API: saldo", "kind": "automated", "automation_key": "it.banca.SaldoTest.saldo"}, http.StatusCreated)
	qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "doppio", "kind": "automated", "automation_key": "it.banca.SaldoTest.saldo"}, http.StatusUnprocessableEntity)

	// --- Piano ------------------------------------------------------------------------
	pl := viewer.do("GET", base+"/plan?space=WEB", nil, http.StatusOK)
	if pl["total"].(float64) != 2 || len(cList(pl["folders"])) != 2 || cObj(pl["can"])["write"] != false || cObj(pl["space"])["cases"].(float64) != 2 {
		t.Fatalf("piano: %s", jsonString(pl))
	}
	if pl := viewer.do("GET", base+"/plan?space=WEB&folder="+pay["id"].(string), nil, http.StatusOK); pl["total"].(float64) != 0 {
		t.Fatalf("cartella senza sottocartelle: %s", jsonString(pl))
	}
	if pl := viewer.do("GET", base+"/plan?space=WEB&deep=true&folder="+pay["id"].(string), nil, http.StatusOK); pl["total"].(float64) != 1 {
		t.Fatalf("cartella con sottocartelle: %s", jsonString(pl))
	}
	if pl := viewer.do("GET", base+"/plan?space=WEB&folder=none", nil, http.StatusOK); pl["total"].(float64) != 1 || cObj(cList(pl["items"])[0])["key"] != auto["key"] {
		t.Fatalf("senza cartella: %s", jsonString(pl))
	}
	if pl := viewer.do("GET", base+"/plan?space=WEB&q=saldotest", nil, http.StatusOK); pl["total"].(float64) != 1 {
		t.Fatalf("ricerca per identificativo: %s", jsonString(pl))
	}
	if pl := viewer.do("GET", base+"/plan?space=WEB&kind=manual", nil, http.StatusOK); pl["total"].(float64) != 1 {
		t.Fatalf("filtro per tipo: %s", jsonString(pl))
	}

	// Cartella non vuota: non si cancella; vuota sì.
	qa.do("DELETE", base+"/folders/"+sepa["id"].(string), nil, http.StatusUnprocessableEntity)
	empty := qa.do("POST", base+"/folders", map[string]any{"space": "WEB", "name": "Vuota"}, http.StatusCreated)
	qa.do("DELETE", base+"/folders/"+empty["id"].(string), nil, http.StatusNoContent)

	// --- Copertura ----------------------------------------------------------------------
	cv := viewer.do("GET", base+"/coverage/"+story["key"].(string), nil, http.StatusOK)
	if s := cObj(cv["summary"]); s["cases"].(float64) != 1 || s["not_run"].(float64) != 1 {
		t.Fatalf("copertura della story: %s", jsonString(cv))
	}
	if cv := viewer.do("GET", base+"/coverage/"+epic["key"].(string), nil, http.StatusOK); len(cList(cv["cases"])) != 1 || cObj(cList(cv["cases"])[0])["via"] == nil {
		t.Fatalf("copertura dell'epic dalle story: %s", jsonString(cv))
	}
	qa.do("POST", base+"/cases/"+auto["key"].(string)+"/verifies", map[string]any{"target": epic["key"]}, http.StatusCreated)
	qa.do("POST", base+"/cases/"+auto["key"].(string)+"/verifies", map[string]any{"target": key}, http.StatusUnprocessableEntity) // un caso non verifica un caso
	if cv := viewer.do("GET", base+"/coverage/"+epic["key"].(string), nil, http.StatusOK); len(cList(cv["cases"])) != 2 {
		t.Fatalf("copertura dell'epic: %s", jsonString(cv))
	}
	qa.do("DELETE", base+"/cases/"+auto["key"].(string)+"/verifies?target="+epic["key"].(string), nil, http.StatusNoContent)
	if cv := viewer.do("GET", base+"/coverage/"+epic["key"].(string), nil, http.StatusOK); len(cList(cv["cases"])) != 1 {
		t.Fatalf("collegamento tolto: %s", jsonString(cv))
	}

	// Il caso è un elemento: si legge e cambia fase come gli altri.
	el := viewer.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	if cObj(el["element"])["type"] != "test_case" {
		t.Fatalf("elemento: %s", jsonString(el))
	}

	// Modulo spento: le API rispondono 404.
	admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]any{"testing": false}}, http.StatusOK)
	viewer.do("GET", base+"/plan?space=WEB", nil, http.StatusNotFound)
}

// Gestione dei test, ondata 2: ciclo su applicazione, versione, ambiente e change; esecuzione
// passo per passo; bug dal passo che diventa difetto del change; certificazione e gate leggono
// il ciclo nativo come un test set di ALM.
func TestGestioneTestCicli(t *testing.T) {
	e := newTMEnv(t, "tm2")
	const base = "/api/v1/testing"
	admin, qa, tester, viewer := e.admin, e.qa, e.tester, e.viewer
	list := func(v any) []any { l, _ := v.([]any); return l }
	num := func(v any) int { f, _ := v.(float64); return int(f) }

	admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini online", "code": "ORD"}, http.StatusCreated)
	f := qa.do("POST", base+"/folders", map[string]any{"space": "WEB", "name": "Ordini"}, http.StatusCreated)
	step := func(a, x string) map[string]any { return map[string]any{"action": a, "expected": x} }
	c1 := qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "folder_id": f["id"], "title": "Nuovo ordine", "steps": []any{step("Apri il carrello", "Compare il carrello"), step("Conferma", "Ordine creato")}}, http.StatusCreated)
	c2 := qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "folder_id": f["id"], "title": "Annulla ordine", "steps": []any{step("Apri l'ordine", "Compare"), step("Annulla", "Ordine annullato")}}, http.StatusCreated)
	c3 := qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "folder_id": f["id"], "title": "Ordine senza passi"}, http.StatusCreated)

	// --- Ciclo ------------------------------------------------------------------------
	tester.do("POST", base+"/cycles", map[string]any{"name": "x"}, http.StatusForbidden)
	qa.do("POST", base+"/cycles", map[string]any{"name": " "}, http.StatusUnprocessableEntity)
	qa.do("POST", base+"/cycles", map[string]any{"name": "x", "starts_on": "2026-12-10", "ends_on": "2026-12-01"}, http.StatusUnprocessableEntity)
	cy := qa.do("POST", base+"/cycles", map[string]any{"name": "Regressione 2.5", "application": "ORD", "version": "2.5.0", "environment": "collaudo",
		"change_number": "chg0045200", "starts_on": "2026-12-01", "ends_on": "2026-12-10"}, http.StatusCreated)
	cid := cy["id"].(string)
	if cy["change_number"] != "CHG0045200" || cy["status"] != "open" || cy["application"] == nil || cy["version"] != "2.5.0" {
		t.Fatalf("ciclo nuovo: %s", jsonString(cy))
	}
	// Nessun change con quel numero, ancora: l'interfaccia avvisa del possibile refuso (G30).
	if cy["change_known"] != false {
		t.Fatalf("change sconosciuto non segnalato: %v", cy["change_known"])
	}
	if r := qa.do("POST", base+"/cycles/"+cid+"/items", map[string]any{"folder": f["id"], "assignee": tester.member}, http.StatusOK); num(r["added"]) != 3 {
		t.Fatalf("pianificazione dalla cartella: %v", r)
	}
	if r := qa.do("POST", base+"/cycles/"+cid+"/items", map[string]any{"cases": []string{c1["key"].(string)}}, http.StatusOK); num(r["added"]) != 0 || num(r["skipped"]) != 1 {
		t.Fatalf("già pianificato: %v", r)
	}
	v := viewer.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)
	items := list(v["items"])
	if len(items) != 3 || num(cObj(v["counts"])["no_run"]) != 3 || cObj(v["can"])["execute"] != false {
		t.Fatalf("ciclo pianificato: %s", jsonString(v))
	}
	// Chi non può eseguire né modificare sa chi concede i ruoli (gli amministratori); chi può, no.
	if len(list(v["access_from"])) == 0 {
		t.Fatalf("il ciclo deve dire chi concede i ruoli dei test: %v", v["access_from"])
	}
	if from := list(qa.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)["access_from"]); len(from) != 0 {
		t.Fatalf("al responsabile dei test non serve chi concede i ruoli: %v", from)
	}
	item := func(key string) map[string]any {
		for _, it := range list(viewer.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)["items"]) {
			if cObj(it)["case_key"] == key {
				return cObj(it)
			}
		}
		t.Fatalf("caso %s non pianificato", key)
		return nil
	}
	if mine := list(tester.do("GET", base+"/mine", nil, http.StatusOK)["items"]); len(mine) != 3 {
		t.Fatalf("assegnati al tester: %s", jsonString(mine))
	}
	if cs := list(tester.do("GET", base+"/cycles?mine=true", nil, http.StatusOK)["items"]); len(cs) != 1 || num(cObj(cs[0])["mine"]) != 3 {
		t.Fatalf("cicli del tester: %s", jsonString(cs))
	}

	// --- Esecuzione: il primo caso passa ------------------------------------------------
	viewer.do("POST", base+"/items/"+item(c1["key"].(string))["id"].(string)+"/runs", nil, http.StatusForbidden)
	run := tester.do("POST", base+"/items/"+item(c1["key"].(string))["id"].(string)+"/runs", nil, http.StatusOK)
	rid := run["id"].(string)
	if run["in_progress"] != true || len(list(run["steps"])) != 2 || num(run["case_version"]) != 1 || len(list(run["bug_spaces"])) == 0 {
		t.Fatalf("esecuzione avviata: %s", jsonString(run))
	}
	if again := tester.do("POST", base+"/items/"+item(c1["key"].(string))["id"].(string)+"/runs", nil, http.StatusOK); again["id"] != rid {
		t.Fatal("riprendere l'esecuzione in corso non ne crea un'altra")
	}
	tester.do("PUT", base+"/runs/"+rid+"/steps/1", map[string]any{"status": "forse"}, http.StatusUnprocessableEntity)
	tester.do("PUT", base+"/runs/"+rid+"/steps/9", map[string]any{"status": "passed"}, http.StatusUnprocessableEntity)
	tester.do("PUT", base+"/runs/"+rid+"/steps/1", map[string]any{"status": "passed"}, http.StatusOK)
	tester.do("POST", base+"/runs/"+rid+"/finish", map[string]any{"status": "passed"}, http.StatusUnprocessableEntity) // il passo 2 non è superato
	tester.do("PUT", base+"/runs/"+rid+"/steps/2", map[string]any{"status": "passed", "actual": "Ordine 123 creato"}, http.StatusOK)
	done := tester.do("POST", base+"/runs/"+rid+"/finish", map[string]any{"notes": "ok"}, http.StatusOK)
	if done["status"] != "passed" || done["in_progress"] != false {
		t.Fatalf("esecuzione conclusa: %s", jsonString(done))
	}
	tester.do("PUT", base+"/runs/"+rid+"/steps/1", map[string]any{"status": "failed"}, http.StatusUnprocessableEntity) // conclusa

	// --- Il secondo caso fallisce: bug dal passo ---------------------------------------
	run2 := tester.do("POST", base+"/items/"+item(c2["key"].(string))["id"].(string)+"/runs", nil, http.StatusOK)
	r2 := run2["id"].(string)
	tester.do("PUT", base+"/runs/"+r2+"/steps/1", map[string]any{"status": "passed"}, http.StatusOK)
	tester.do("PUT", base+"/runs/"+r2+"/steps/2", map[string]any{"status": "failed", "actual": "Errore 500"}, http.StatusOK)
	withBug := tester.do("POST", base+"/runs/"+r2+"/steps/2/bug", map[string]any{"space": "WEB", "priority": "Alta"}, http.StatusCreated)
	bug := cObj(cObj(list(withBug["steps"])[1])["bug"])
	if bug["key"] == nil {
		t.Fatalf("bug dal passo: %s", jsonString(withBug))
	}
	tester.do("POST", base+"/runs/"+r2+"/steps/2/bug", map[string]any{"space": "WEB"}, http.StatusUnprocessableEntity) // già aperto
	bugEl := viewer.do("GET", "/api/v1/elements/"+bug["key"].(string), nil, http.StatusOK)
	body := cObj(bugEl["element"])["body_text"].(string)
	if !strings.Contains(body, "Risultato atteso: Ordine annullato") || !strings.Contains(body, "Risultato effettivo: Errore 500") || !strings.Contains(body, "CHG0045200") {
		t.Fatalf("descrizione del bug: %q", body)
	}
	tester.do("DELETE", base+"/runs/"+r2, nil, http.StatusUnprocessableEntity) // ha bug: non si annulla
	if r := tester.do("POST", base+"/runs/"+r2+"/finish", nil, http.StatusOK); r["status"] != "failed" {
		t.Fatalf("esito con un passo fallito: %v", r["status"])
	}
	// Il caso che ha trovato il bug lo verifica.
	if cv := viewer.do("GET", base+"/coverage/"+bug["key"].(string), nil, http.StatusOK); len(list(cv["cases"])) != 1 || cObj(list(cv["cases"])[0])["last_outcome"] != "failed" {
		t.Fatalf("copertura del bug: %s", jsonString(cv))
	}

	// Il terzo caso, senza passi, chiede l'esito; si può anche annullare un'esecuzione senza bug.
	run3 := tester.do("POST", base+"/items/"+item(c3["key"].(string))["id"].(string)+"/runs", nil, http.StatusOK)
	tester.do("POST", base+"/runs/"+run3["id"].(string)+"/finish", nil, http.StatusUnprocessableEntity)
	tester.do("DELETE", base+"/runs/"+run3["id"].(string), nil, http.StatusNoContent)
	if it := item(c3["key"].(string)); it["status"] != "no_run" || it["open_run_id"] != nil {
		t.Fatalf("esecuzione annullata: %v", it)
	}

	v = viewer.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)
	cnt := cObj(v["counts"])
	if num(cnt["passed"]) != 1 || num(cnt["failed"]) != 1 || num(cnt["no_run"]) != 1 || len(list(v["defects"])) != 1 || cObj(list(v["defects"])[0])["severity"] != "high" {
		t.Fatalf("ciclo dopo le esecuzioni: %s", jsonString(v))
	}
	if runs := list(viewer.do("GET", base+"/cases/"+c2["key"].(string)+"/runs", nil, http.StatusOK)["items"]); len(runs) != 1 || cObj(runs[0])["status"] != "failed" {
		t.Fatalf("storia del caso: %s", jsonString(runs))
	}

	// --- Certificazione e gate: il ciclo nativo conta come un test set ------------------------
	ciTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	bearerDo(t, e.url, ciTok, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "ordini-api", "repository": "acme/ordini-api", "provider": "github", "application": "ORD"},
		"version": "2.5.0", "commit": strings.Repeat("c", 40), "environment": "prod", "change_number": "CHG0045200", "at": time.Now().UTC().Format(time.RFC3339)}, http.StatusAccepted)
	if k := qa.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)["change_known"]; k != true {
		t.Fatalf("change noto dopo il rilascio: %v", k)
	}
	cert := viewer.do("GET", "/api/v1/devsecops/changes/CHG0045200/certification", nil, http.StatusOK)
	tot := cObj(cert["test_totals"])
	if num(tot["planned"]) != 3 || num(tot["passed"]) != 1 || num(tot["failed"]) != 1 || num(tot["not_run"]) != 1 || num(cObj(cert["defects"])["open"]) != 1 {
		t.Fatalf("certificazione con il ciclo nativo: %s / %s", jsonString(cert["tests"]), jsonString(tot))
	}
	native := false
	for _, r := range list(cert["tests"]) {
		native = native || cObj(r)["origin"] == "native"
	}
	if !native {
		t.Fatalf("origine nativa nella certificazione: %s", jsonString(cert["tests"]))
	}
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": false, "override_hours": 24,
		"rules": []any{map[string]any{"kind": "tests", "enabled": true, "level": "block", "params": map[string]any{"max_failed": 0, "min_executed_pct": 0,
			"defects_severity": "high", "max_open_defects": 0, "require_results": true}}}}, http.StatusOK)
	gateTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Gate", "scopes": []string{"devsecops.gate"}}, http.StatusCreated)["token"].(string)
	gate := func(want int) string {
		g := bearerDo(t, e.url, gateTok, "POST", "/api/v1/devsecops/gate", map[string]any{"format": "regia.devsecops/v1", "application": "ORD", "environment": "prod", "change": "CHG0045200"}, want)
		for _, r := range list(g["reasons"]) {
			if cObj(r)["kind"] == "tests" {
				return cObj(r)["message"].(string)
			}
		}
		return ""
	}
	if msg := gate(http.StatusConflict); !strings.Contains(msg, "1 falliti") || !strings.Contains(msg, "1 difetti aperti") {
		t.Fatalf("gate con il caso fallito: %s", msg)
	}

	// Il bug si chiude (il trigger allinea il difetto), il caso si riesegue e passa: il gate passa.
	bugID := cObj(bugEl["element"])["id"].(string)
	for _, to := range []string{"Annullato"} {
		admin.do("POST", "/api/v1/elements/"+bugID+"/transitions", map[string]any{"to": to, "comment": "risolto altrove"}, http.StatusOK)
	}
	if v := viewer.do("GET", base+"/cycles/"+cid, nil, http.StatusOK); cObj(list(v["defects"])[0])["open"] != false {
		t.Fatalf("difetto chiuso col bug: %s", jsonString(v["defects"]))
	}
	re := tester.do("POST", base+"/items/"+item(c2["key"].(string))["id"].(string)+"/runs", nil, http.StatusOK)
	for _, n := range []string{"1", "2"} {
		tester.do("PUT", base+"/runs/"+re["id"].(string)+"/steps/"+n, map[string]any{"status": "passed"}, http.StatusOK)
	}
	tester.do("POST", base+"/runs/"+re["id"].(string)+"/finish", nil, http.StatusOK)
	if msg := gate(http.StatusOK); !strings.Contains(msg, "superati 2") {
		t.Fatalf("gate dopo la riesecuzione: %s", msg)
	}

	// --- Ciclo chiuso: niente più esecuzioni; i casi eseguiti non si tolgono ----------------
	tester.do("PUT", base+"/cycles/"+cid, map[string]any{"status": "closed"}, http.StatusForbidden)
	qa.do("PUT", base+"/cycles/"+cid, map[string]any{"status": "closed"}, http.StatusOK)
	tester.do("POST", base+"/items/"+item(c3["key"].(string))["id"].(string)+"/runs", nil, http.StatusUnprocessableEntity)
	qa.do("DELETE", base+"/items/"+item(c1["key"].(string))["id"].(string), nil, http.StatusUnprocessableEntity)
	qa.do("DELETE", base+"/items/"+item(c3["key"].(string))["id"].(string), nil, http.StatusNoContent)
	if cs := list(viewer.do("GET", base+"/cycles?status=closed", nil, http.StatusOK)["items"]); len(cs) != 1 {
		t.Fatalf("cicli chiusi: %s", jsonString(cs))
	}
	// Ultimo esito nel piano.
	pl := viewer.do("GET", base+"/plan?space=WEB", nil, http.StatusOK)
	for _, it := range list(pl["items"]) {
		if cObj(it)["key"] == c2["key"] && cObj(it)["last_outcome"] != "passed" {
			t.Fatalf("ultimo esito nel piano: %v", it)
		}
	}
}

// pushXML manda un corpo XML con un token, come fa la pipeline.
func pushXML(t *testing.T, base, token, path, body string, want int) map[string]any {
	t.Helper()
	req, err := http.NewRequest("POST", base+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/xml")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != want {
		t.Fatalf("POST %s: stato %d, atteso %d: %v", path, res.StatusCode, want, out)
	}
	return out
}

const junitXML = `<?xml version="1.0" encoding="UTF-8"?>
<testsuites>
  <testsuite name="OrdiniTest" timestamp="2026-11-28T10:00:00" tests="3">
    <testcase classname="it.esempio.OrdiniTest" name="creaOrdine" time="0.42"/>
    <testcase classname="it.esempio.OrdiniTest" name="annullaOrdine" time="1.1">
      <failure message="atteso ANNULLATO" type="AssertionError">expected ANNULLATO but was APERTO</failure>
    </testcase>
    <testcase classname="it.esempio.OrdiniTest" name="esportaOrdini"><skipped/></testcase>
  </testsuite>
</testsuites>`

// Gestione dei test, ondata 3: risultati JUnit dalla pipeline (casi automatici creati per
// identificativo, ciclo automatico, file rimandato senza doppioni) e strumento dei test per
// organizzazione e applicazione, che decide cosa contano certificazione e gate.
func TestGestioneTestJUnitEStrumento(t *testing.T) {
	e := newTMEnv(t, "tm3")
	const base = "/api/v1/testing"
	admin, qa, viewer := e.admin, e.qa, e.viewer
	list := func(v any) []any { l, _ := v.([]any); return l }
	num := func(v any) int { f, _ := v.(float64); return int(f) }

	admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini online", "code": "ORD"}, http.StatusCreated)
	ci := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	rd := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Lettura", "scopes": []string{"element.read"}}, http.StatusCreated)["token"].(string)
	q := "?application=ORD&version=2.6.0&environment=ci&change=chg0045300"

	// --- JUnit ------------------------------------------------------------------------
	pushXML(t, e.url, rd, base+"/junit"+q, junitXML, http.StatusForbidden)
	pushXML(t, e.url, ci, base+"/junit"+q, "<html/>", http.StatusUnprocessableEntity)
	pushXML(t, e.url, ci, base+"/junit?version=1", junitXML, http.StatusUnprocessableEntity) // senza applicazione
	rep := pushXML(t, e.url, ci, base+"/junit"+q, junitXML, http.StatusAccepted)
	if num(rep["tests"]) != 3 || num(rep["passed"]) != 1 || num(rep["failed"]) != 1 || num(rep["skipped"]) != 1 || num(rep["cases_created"]) != 3 || rep["duplicate"] != false {
		t.Fatalf("primo invio: %v", rep)
	}
	cid := cObj(rep["cycle"])["id"].(string)
	cy := viewer.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)
	if cy["change_number"] != "CHG0045300" || cy["name"] != "Automatici · 2.6.0 · ci" || num(cObj(cy["counts"])["failed"]) != 1 || num(cObj(cy["counts"])["na"]) != 1 {
		t.Fatalf("ciclo automatico: %s", jsonString(cy))
	}
	pl := viewer.do("GET", base+"/plan?space=WEB&q=it.esempio.OrdiniTest.annullaOrdine", nil, http.StatusOK)
	if num(pl["total"]) != 1 || cObj(list(pl["items"])[0])["kind"] != "automated" || cObj(list(pl["items"])[0])["last_outcome"] != "failed" {
		t.Fatalf("caso automatico: %s", jsonString(pl))
	}
	// Lo stesso file rimandato: nulla di nuovo.
	if again := pushXML(t, e.url, ci, base+"/junit"+q, junitXML, http.StatusAccepted); again["duplicate"] != true || num(again["cases_created"]) != 0 {
		t.Fatalf("file rimandato: %v", again)
	}
	// Il test corretto passa: il caso pianificato prende l'esito più recente.
	fixed := strings.Replace(strings.Replace(junitXML, `<failure message="atteso ANNULLATO" type="AssertionError">expected ANNULLATO but was APERTO</failure>`, "", 1),
		"2026-11-28T10:00:00", "2026-11-28T11:00:00", 1)
	if r := pushXML(t, e.url, ci, base+"/junit"+q, fixed, http.StatusAccepted); num(r["failed"]) != 0 || num(r["cases_created"]) != 0 {
		t.Fatalf("secondo invio: %v", r)
	}
	if cy := viewer.do("GET", base+"/cycles/"+cid, nil, http.StatusOK); num(cObj(cy["counts"])["passed"]) != 2 || num(cObj(cy["counts"])["failed"]) != 0 {
		t.Fatalf("ciclo dopo la correzione: %s", jsonString(cy["counts"]))
	}
	// Il messaggio del fallimento resta nella storia del caso.
	auto := cObj(list(pl["items"])[0])["key"].(string)
	if runs := list(viewer.do("GET", base+"/cases/"+auto+"/runs", nil, http.StatusOK)["items"]); len(runs) != 2 {
		t.Fatalf("storia del caso automatico: %s", jsonString(runs))
	}

	// --- Strumento dei test -------------------------------------------------------------------
	st := viewer.do("GET", base+"/settings", nil, http.StatusOK)
	if st["source"] != "both" || num(cObj(st["native"])["cycles"]) != 1 {
		t.Fatalf("impostazioni di partenza: %s", jsonString(st))
	}
	viewer.do("PUT", base+"/settings", map[string]any{"source": "alm"}, http.StatusForbidden)
	qa.do("PUT", base+"/settings", map[string]any{"source": "forse"}, http.StatusUnprocessableEntity)

	bearerDo(t, e.url, ci, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "ordini-api", "repository": "acme/ordini-api", "provider": "github", "application": "ORD"},
		"version": "2.6.0", "commit": strings.Repeat("d", 40), "environment": "prod", "change_number": "CHG0045300", "at": time.Now().UTC().Format(time.RFC3339)}, http.StatusAccepted)
	planned := func() int {
		cert := viewer.do("GET", "/api/v1/devsecops/changes/CHG0045300/certification", nil, http.StatusOK)
		return num(cObj(cert["test_totals"])["planned"])
	}
	if planned() != 3 {
		t.Fatal("con «entrambi» contano i test di Regia")
	}
	if s := qa.do("PUT", base+"/settings", map[string]any{"source": "alm"}, http.StatusOK); s["source"] != "alm" {
		t.Fatalf("strumento ALM: %v", s)
	}
	if planned() != 0 {
		t.Fatal("con ALM i test di Regia non contano")
	}
	// L'applicazione già migrata usa Regia anche se l'organizzazione è su ALM.
	if s := qa.do("PUT", base+"/settings/applications/ORD", map[string]any{"source": "native"}, http.StatusOK); len(list(s["applications"])) != 1 {
		t.Fatalf("eccezione per applicazione: %v", s)
	}
	if planned() != 3 {
		t.Fatal("l'eccezione dell'applicazione vince")
	}
	qa.do("PUT", base+"/settings/applications/ORD", map[string]any{"source": ""}, http.StatusOK)
	qa.do("PUT", base+"/settings", map[string]any{"source": "both"}, http.StatusOK)
	if planned() != 3 {
		t.Fatal("di nuovo entrambi")
	}
}

// Gestione dei test, ondata 4: migrazione da ALM con lo storico (finto ALM): anteprima con le
// persone da abbinare, cartelle e casi con i passi dal Test Plan, test set importati con gli
// esiti, esecuzioni con i passi, difetti (gli aperti come bug), allegati come link; rieseguire
// non duplica; annullare toglie tutto.
func TestGestioneTestMigrazioneALM(t *testing.T) {
	d := needDB(t)
	fake := fakealm.New()
	fake.AddAPIKey("regia-client", "segreto-api-key-di-prova")
	rome, _ := time.LoadLocation("Europe/Rome")
	fake.Loc = rome
	now := time.Now()
	fakealm.Demo(fake, now)
	fakealm.DemoPlan(fake, now)
	fakeSrv := httptest.NewServer(fake.Handler())
	t.Cleanup(fakeSrv.Close)
	box := secretbox.Random()
	svc := almconn.New(almconn.Options{DB: d, Box: box, AllowPrivate: true, Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})), Timeout: 5 * time.Second})
	e := newTMEnvWith(t, "tm4", svc)
	const base = "/api/v1/testing"
	admin, qa, viewer, tester := e.admin, e.qa, e.viewer, e.tester
	list := func(v any) []any { l, _ := v.([]any); return l }
	num := func(v any) int { f, _ := v.(float64); return int(f) }

	admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini online", "code": "ORD"}, http.StatusCreated)
	integ := admin.do("POST", "/api/v1/devsecops/alm/integrations", map[string]any{"name": "ALM", "base_url": fakeSrv.URL, "auth": "apikey", "client_id": "regia-client",
		"client_secret": "segreto-api-key-di-prova", "private_network": true,
		"projects": []any{map[string]any{"domain": "QUALITA", "project": "Ordini_online"}}}, http.StatusCreated)["id"].(string)

	// --- Fonti e anteprima ---------------------------------------------------------------------
	viewer.do("GET", base+"/alm-imports/sources", nil, http.StatusForbidden)
	src := list(qa.do("GET", base+"/alm-imports/sources", nil, http.StatusOK)["items"])
	if len(src) != 1 || list(cObj(src[0])["projects"])[0] != "QUALITA/Ordini_online" {
		t.Fatalf("fonti: %s", jsonString(src))
	}
	qa.do("POST", base+"/alm-imports/preview", map[string]any{"integration": integ, "project": "QUALITA/Pagamenti"}, http.StatusUnprocessableEntity)
	pv := qa.do("POST", base+"/alm-imports/preview", map[string]any{"integration": integ, "project": "QUALITA/Ordini_online"}, http.StatusOK)
	cnt := cObj(pv["counts"])
	if num(cnt["tests"]) != 5 || num(cnt["test-folders"]) != 4 || num(cnt["design-steps"]) != 8 || num(cnt["runs"]) < 8 || len(list(pv["users"])) != 1 ||
		cObj(list(pv["users"])[0])["login"] != "tester.finto" {
		t.Fatalf("anteprima: %s", jsonString(pv))
	}

	// --- Migrazione --------------------------------------------------------------------------
	in := map[string]any{"integration": integ, "project": "QUALITA/Ordini_online", "space": "WEB", "application": "ORD",
		"options": map[string]any{"runs": true, "run_steps": true, "defects": true, "users": map[string]string{"tester.finto": tester.member}}}
	viewer.do("POST", base+"/alm-imports", in, http.StatusForbidden)
	job := qa.do("POST", base+"/alm-imports", in, http.StatusAccepted)
	jid := job["id"].(string)
	wait := func() map[string]any {
		t.Helper()
		for range 300 {
			v := qa.do("GET", base+"/alm-imports/"+jid, nil, http.StatusOK)
			if v["status"] != "queued" && v["status"] != "running" {
				return v
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("la migrazione non finisce")
		return nil
	}
	done := wait()
	c := cObj(done["counts"])
	if done["status"] != "done" || num(c["folders"]) != 3 || num(c["cases"]) != 5 || num(c["steps"]) != 8 || num(c["sets"]) != 3 || num(c["items"]) != 12 ||
		num(c["runs"]) < 8 || num(c["run_steps"]) < 16 || num(c["defects"]) != 2 || num(c["bugs"]) != 1 || num(c["attachments"]) != 1 {
		t.Fatalf("migrazione: %s", jsonString(done))
	}

	// Piano: cartelle dal Test Plan, casi con i passi senza HTML, fase dallo stato di ALM.
	pl := viewer.do("GET", base+"/plan?space=WEB", nil, http.StatusOK)
	folders := []string{}
	for _, f := range list(pl["folders"]) {
		folders = append(folders, cObj(f)["name"].(string))
	}
	if strings.Join(folders, ",") != "Acquisto,Automatici,Funzionali" && !strings.Contains(strings.Join(folders, ","), "Acquisto") {
		t.Fatalf("cartelle: %v", folders)
	}
	var login map[string]any
	for _, it := range list(pl["items"]) {
		if strings.HasPrefix(cObj(it)["title"].(string), "Login") {
			login = cObj(it)
		}
	}
	if login == nil {
		t.Fatalf("caso Login non importato: %s", jsonString(pl))
	}
	cv := viewer.do("GET", base+"/cases/"+login["key"].(string), nil, http.StatusOK)
	steps := list(cv["step_list"])
	if cv["imported"] != true || cv["state"] != "Pronto" || len(steps) != 2 || cObj(steps[1])["action"] != "Completa l'operazione\ncon i dati di prova" ||
		cObj(steps[1])["expected"] != "Conferma a video" || len(list(cv["links"])) != 1 || cv["folder_path"] != "Funzionali / Acquisto" || cObj(qa.do("GET", base+"/cases/"+login["key"].(string), nil, http.StatusOK)["can"])["edit"] != true {
		t.Fatalf("caso importato: %s", jsonString(cv))
	}
	// Storia delle esecuzioni, con il tester abbinato e i passi.
	runs := list(viewer.do("GET", base+"/cases/"+login["key"].(string)+"/runs", nil, http.StatusOK)["items"])
	if len(runs) == 0 || cObj(runs[0])["origin"] != "import" || cObj(runs[0])["tester"] != "tester" {
		t.Fatalf("esecuzioni importate: %s", jsonString(runs))
	}
	rv := viewer.do("GET", base+"/runs/"+cObj(runs[0])["id"].(string), nil, http.StatusOK)
	if len(list(rv["steps"])) != 2 || rv["in_progress"] != false {
		t.Fatalf("passi dell'esecuzione: %s", jsonString(rv))
	}
	// Cicli importati, chiusi; il bug del difetto aperto.
	cs := list(viewer.do("GET", base+"/cycles?status=closed", nil, http.StatusOK)["items"])
	if len(cs) != 3 || cObj(cs[0])["origin"] != "import" {
		t.Fatalf("cicli importati: %s", jsonString(cs))
	}

	// Certificazione con lo storico: il change CHG0045120 vede i test set importati (origine import).
	ci := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	bearerDo(t, e.url, ci, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "ordini-api", "repository": "acme/ordini-api", "provider": "github", "application": "ORD"},
		"version": "2.5.0", "commit": strings.Repeat("e", 40), "environment": "prod", "change_number": "CHG0045120", "at": time.Now().UTC().Format(time.RFC3339)}, http.StatusAccepted)
	cert := viewer.do("GET", "/api/v1/devsecops/changes/CHG0045120/certification", nil, http.StatusOK)
	imported := 0
	for _, r := range list(cert["tests"]) {
		if cObj(r)["origin"] == "import" {
			imported++
		}
	}
	if imported != 2 || num(cObj(cert["defects"])["open"]) != 1 {
		t.Fatalf("certificazione con lo storico importato: %s / %s", jsonString(cert["tests"]), jsonString(cert["defects"]))
	}
	planned := num(cObj(cert["test_totals"])["planned"])

	// Il connettore continua a leggere lo stesso progetto: con «entrambi» lo stesso test non conta
	// due volte (conta la copia migrata), e la lettura non tocca le righe di Regia.
	admin.do("POST", "/api/v1/devsecops/alm/integrations/"+integ+"/sync", nil, http.StatusAccepted)
	svc.WaitIdle()
	cert = viewer.do("GET", "/api/v1/devsecops/changes/CHG0045120/certification", nil, http.StatusOK)
	byOrigin := map[string]int{}
	for _, r := range list(cert["tests"]) {
		byOrigin[cObj(r)["origin"].(string)]++
	}
	if byOrigin["alm"] != 0 || byOrigin["import"] != 2 || num(cObj(cert["test_totals"])["planned"]) != planned || num(cObj(cert["defects"])["open"]) != 1 {
		t.Fatalf("doppioni con il connettore: %v / %s / %s", byOrigin, jsonString(cert["test_totals"]), jsonString(cert["defects"]))
	}
	if pl := viewer.do("GET", base+"/plan?space=WEB", nil, http.StatusOK); num(pl["total"]) != 5 {
		t.Fatalf("la lettura del connettore ha toccato i casi: %v", pl["total"])
	}

	// --- Rieseguire non duplica ------------------------------------------------------------------
	qa.do("POST", base+"/alm-imports/"+jid+"/retry", nil, http.StatusOK)
	again := wait()
	if again["status"] != "done" || num(cObj(again["counts"])["cases"]) != 0 || num(cObj(again["counts"])["cases_existing"]) != 5 || num(cObj(again["counts"])["bugs"]) != 0 {
		t.Fatalf("seconda esecuzione: %s", jsonString(again))
	}
	if pl := viewer.do("GET", base+"/plan?space=WEB", nil, http.StatusOK); num(pl["total"]) != 5 {
		t.Fatalf("casi dopo la seconda esecuzione: %v", pl["total"])
	}

	// --- Annullare la migrazione toglie tutto ----------------------------------------------------
	qa.do("POST", base+"/alm-imports/"+jid+"/rollback", nil, http.StatusOK)
	if pl := viewer.do("GET", base+"/plan?space=WEB", nil, http.StatusOK); num(pl["total"]) != 0 || len(list(pl["folders"])) != 0 {
		t.Fatalf("piano dopo l'annullamento: %s", jsonString(pl))
	}
	if cs := list(viewer.do("GET", base+"/cycles?status=closed", nil, http.StatusOK)["items"]); len(cs) != 0 {
		t.Fatalf("cicli dopo l'annullamento: %s", jsonString(cs))
	}
	if v := qa.do("GET", base+"/alm-imports/"+jid, nil, http.StatusOK); v["status"] != "rolled_back" {
		t.Fatalf("stato dopo l'annullamento: %v", v["status"])
	}
	if fake.Open() != 0 {
		t.Fatalf("sessioni ALM rimaste aperte: %d", fake.Open())
	}
}

func TestGestioneTestVarianti(t *testing.T) {
	e := newTMEnv(t, "tmvarianti")
	qa, tester := e.qa, e.tester
	const base = "/api/v1/testing"
	c := qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "Richiesta", "steps": []any{map[string]any{"action": "Apri {{canale}}", "expected": "Profilo {{ruolo}}"}}}, http.StatusCreated)
	cy := qa.do("POST", base+"/cycles", map[string]any{"name": "Prove varianti", "version": "2.0"}, http.StatusCreated)
	path := base + "/cycles/" + cy["id"].(string)
	in := map[string]any{"cases": []any{c["key"]}, "variants": []string{"ruolo=cliente, canale=app", "canale=app,ruolo=cliente", "ruolo=agente, canale=app", "ruolo=cliente, canale=web", "ruolo=agente,canale=web"}}
	res := qa.do("POST", path+"/items", in, http.StatusOK)
	if res["added"] != float64(4) || res["skipped"] != float64(1) {
		t.Fatalf("configurazioni: %v", res)
	}
	if r := qa.do("POST", path+"/items", in, http.StatusOK); r["added"] != float64(0) {
		t.Fatal(r)
	}
	in["variants"] = []string{"ruolo=a, ruolo=b"}
	qa.do("POST", path+"/items", in, http.StatusUnprocessableEntity)
	items := qa.do("GET", path, nil, http.StatusOK)["items"].([]any)
	if len(items) != 4 {
		t.Fatal(items)
	}
	item := cObj(items[0])
	start := base + "/items/" + item["id"].(string) + "/runs"
	for n := 0; n < 2; n++ {
		run := tester.do("POST", start, nil, http.StatusOK)
		step := cObj(run["steps"].([]any)[0])
		if run["variant"] != "canale=app, ruolo=cliente" || step["action"] != "Apri app" || step["expected"] != "Profilo cliente" {
			t.Fatalf("prova: %v", run)
		}
		rid := base + "/runs/" + run["id"].(string)
		tester.do("PUT", rid+"/steps/1", map[string]any{"status": "passed"}, http.StatusOK)
		tester.do("POST", rid+"/finish", map[string]any{"notes": "ok"}, http.StatusOK)
	}
	qa.do("PUT", base+"/cases/"+c["key"].(string), map[string]any{"steps_version": 1, "steps": []any{
		map[string]any{"action": "Secondo percorso", "expected": "Nuova pagina"},
	}}, http.StatusOK)
	after := qa.do("GET", path, nil, http.StatusOK)
	checked := cObj(after["items"].([]any)[0])
	if checked["revision"] != float64(2) || checked["tested_revision"] != float64(1) || checked["case_state"] == nil {
		t.Fatalf("revisione provata e revisione corrente: %v", checked)
	}
	counts := cObj(after["counts"])
	newCycle := qa.do("POST", base+"/cycles", map[string]any{"name": "Copia", "version": "2.1"}, http.StatusCreated)
	dest := base + "/cycles/" + newCycle["id"].(string)
	qa.do("POST", dest+"/items", map[string]any{"from_cycle": cy["id"]}, http.StatusOK)
	copyCounts := cObj(qa.do("GET", dest, nil, http.StatusOK)["counts"])
	if copyCounts["planned"] != float64(4) || copyCounts["no_run"] != float64(4) {
		t.Fatal(copyCounts)
	}
	if counts["planned"] != float64(4) || counts["passed"] != float64(1) {
		t.Fatal(counts)
	}
}
