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
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// tmEnv è l'ambiente dei test della gestione dei test: un tenant con lavoro e architettura,
// un team «Web» con il suo spazio, il modulo acceso, un responsabile dei test, un tester e un
// lettore.
type tmEnv struct {
	srv                       *httptest.Server
	slug                      string
	admin, qa, tester, viewer *user
}

func newTMEnv(t *testing.T, prefix string) *tmEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Test", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision}}); err != nil {
		t.Fatal(err)
	}
	e := &tmEnv{srv: srv, slug: slug, admin: login(t, srv.URL, "admin@"+slug+".test", testPassword)}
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
