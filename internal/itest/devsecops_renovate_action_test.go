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
	"regia/internal/modules/devsecops"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// L'azione «Aggiornamenti con Renovate» (tipo renovate): Regia avvia un workflow del repository, che
// agisce sul cruscotto di Renovate. Due compiti passati come input: check (cerca aggiornamenti sul
// servizio) e approve (apre la proposta di un aggiornamento in attesa, col ramo letto dal database).
// Qui col motore simulato: input del workflow, rifiuto di aggiornamenti aperti o chiusi, permessi,
// idempotenza, disponibilità.
func TestDevsecopsRenovateAction(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "rnv-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	email := func(n string) string { return n + "@" + slug + ".test" }
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Renovate", AdminEmail: email("admin"), AdminPassword: testPassword, Provision: provision}); err != nil {
		t.Fatal(err)
	}
	for n, role := range map[string]string{"lead": "editor", "altro": "editor", "lettore": "viewer", "sic": "security_ops"} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: email(n), Name: n, Password: testPassword, Roles: []string{role}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	work.Register(eng)
	rk := risk.Register(eng, ap)
	dso := devsecops.Register(eng, nil)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Risk: rk, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	u := func(name string) *user { return login(t, srv.URL, email(name), testPassword) }
	admin, lead, altro, lettore, sic := u("admin"), u("lead"), u("altro"), u("lettore"), u("sic")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	const O = "/api/v1/devsecops/ops"
	wantCode := func(r map[string]any, code string) {
		t.Helper()
		if r["code"] != "validation.devsecops."+code {
			t.Fatalf("atteso %s: %s", code, jsonString(r))
		}
	}

	// Il servizio orders-api è dell'applicazione ORD, del team guidato da lead; altro guida un altro team.
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": lead.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Pagamenti", "lead_id": altro.member}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;pubblici;Ordini;Commercio elettronico\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	orders := map[string]any{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"}
	voce := func(ref, state string) map[string]any {
		return map[string]any{"ref": ref, "title": "Aggiorna " + ref, "update_type": "minor", "state": state,
			"packages": []map[string]any{{"name": "express", "from": "4.0.0", "to": "4.1.0"}}}
	}
	invia := func(voci ...map[string]any) {
		t.Helper()
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/dependency-updates", map[string]any{"format": "regia.devsecops/v1", "service": orders, "engine": "renovate", "updates": voci}, http.StatusAccepted)
	}
	ids := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, it := range list(admin.do("GET", "/api/v1/devsecops/dependency-updates?service=orders-api", nil, http.StatusOK)["items"]) {
			out[obj(it)["ref"].(string)] = obj(it)["id"].(string)
		}
		return out
	}
	invia(voce("renovate/express-4.x", "pending_approval"), voce("renovate/lodash-4.x", "open"), voce("renovate/axios-1.x", "pending_approval"))
	up := ids()
	if len(up) != 3 {
		t.Fatalf("aggiornamenti: %v", up)
	}
	check := map[string]any{"kind": "renovate", "service": "orders-api"}
	approva := func(ref string) map[string]any { return map[string]any{"kind": "renovate", "update": up[ref]} }

	// --- Senza azione nel catalogo: niente da avviare, e il pulsante non c'è.
	wantCode(lead.do("POST", O+"/requests", check, http.StatusUnprocessableEntity), "ops_no_action")
	if a := lead.do("GET", O+"/availability?kind=renovate&service=orders-api", nil, http.StatusOK); a["state"] != "none" {
		t.Fatalf("disponibilità senza azioni: %s", jsonString(a))
	}

	// --- Il tipo è nel catalogo; la sicurezza la crea, imposta la credenziale e approva il file.
	cat := lead.do("GET", O+"/catalog", nil, http.StatusOK)
	if !strings.Contains(jsonString(cat["kinds"]), "renovate") {
		t.Fatalf("tipi del catalogo: %s", jsonString(cat["kinds"]))
	}
	act := sic.do("POST", O+"/catalog", map[string]any{"kind": "renovate", "engine": "simulated", "workflow": "renovate-actions.yml", "ref": "main", "trigger_token": "token-di-prova"}, http.StatusCreated)
	if act["name"] != "Aggiornamenti con Renovate" || act["kind"] != "renovate" {
		t.Fatalf("azione creata: %s", jsonString(act))
	}
	actID := act["id"].(string)
	chk := sic.do("POST", O+"/catalog/"+actID+"/check", nil, http.StatusOK)
	files := list(chk["files"])
	if len(files) == 0 {
		t.Fatalf("verifica dei file: %s", jsonString(chk))
	}
	wantCode(lead.do("POST", O+"/requests", check, http.StatusUnprocessableEntity), "ops_not_approved")
	sic.do("POST", O+"/catalog/"+actID+"/approve", map[string]any{"sha": obj(files[0])["sha"]}, http.StatusOK)

	// --- Cerca aggiornamenti: servizio obbligatorio; input del workflow senza ramo.
	if r := lead.do("POST", O+"/requests", map[string]any{"kind": "renovate"}, http.StatusUnprocessableEntity); r["code"] != "validation.required" {
		t.Fatalf("senza servizio: %s", jsonString(r))
	}
	c1 := lead.do("POST", O+"/requests", check, http.StatusAccepted)
	if c1["kind"] != "renovate" || c1["status"] != "running" || c1["via"] != "team" || c1["service"] != "orders-api" || c1["run_id"] != "sim-"+c1["code"].(string) {
		t.Fatalf("cerca aggiornamenti: %s", jsonString(c1))
	}
	// Idempotenza: la stessa richiesta in corso si restituisce, anche da un'altra persona.
	if r := sic.do("POST", O+"/requests", check, http.StatusOK); r["id"] != c1["id"] || r["deduplicated"] != true {
		t.Fatalf("richiesta ripetuta: %s", jsonString(r))
	}

	// --- Chiedi la proposta: l'aggiornamento in attesa, il servizio si ricava da lì.
	p1 := lead.do("POST", O+"/requests", approva("renovate/express-4.x"), http.StatusAccepted)
	if p1["kind"] != "renovate" || p1["status"] != "running" || p1["service"] != "orders-api" || p1["id"] == c1["id"] {
		t.Fatalf("chiedi la proposta: %s", jsonString(p1))
	}
	if r := lead.do("POST", O+"/requests", approva("renovate/express-4.x"), http.StatusOK); r["id"] != p1["id"] || r["deduplicated"] != true {
		t.Fatalf("proposta ripetuta: %s", jsonString(r))
	}
	// Un altro aggiornamento in attesa è un'altra richiesta (parametri diversi).
	p2 := lead.do("POST", O+"/requests", map[string]any{"kind": "renovate", "service": "orders-api", "update": up["renovate/axios-1.x"]}, http.StatusAccepted)
	if p2["id"] == p1["id"] {
		t.Fatalf("un altro aggiornamento deve essere un'altra richiesta: %s", jsonString(p2))
	}
	// La disponibilità dice l'ultima richiesta per aggiornamento, senza bisogno del servizio.
	if a := lead.do("GET", O+"/availability?kind=renovate&update="+up["renovate/express-4.x"], nil, http.StatusOK); a["state"] != "ready" || obj(a["last"])["id"] != p1["id"] || a["service"] != "orders-api" {
		t.Fatalf("disponibilità per l'aggiornamento: %s", jsonString(a))
	}
	// Il CI chiude l'esecuzione: lo stato dell'aggiornamento non lo cambia Regia, lo cambia il prossimo invio.
	bearerDo(t, srv.URL, tok, "POST", O+"/requests/"+p1["id"].(string)+"/status", map[string]any{"status": "succeeded"}, http.StatusOK)
	if st := ids(); len(st) != 3 {
		t.Fatalf("aggiornamenti dopo l'esito: %v", st)
	}
	l := list(admin.do("GET", "/api/v1/devsecops/dependency-updates?service=orders-api", nil, http.StatusOK)["items"])
	for _, it := range l {
		if obj(it)["ref"] == "renovate/express-4.x" && obj(it)["state"] != "pending_approval" {
			t.Fatalf("lo stato lo cambia l'invio dell'elenco, non l'esito: %s", jsonString(it))
		}
	}

	// --- Rifiuti: aggiornamento aperto, sconosciuto, di un altro servizio, chiuso.
	wantCode(lead.do("POST", O+"/requests", approva("renovate/lodash-4.x"), http.StatusUnprocessableEntity), "ops_update_not_pending")
	if a := lead.do("GET", O+"/availability?kind=renovate&update="+up["renovate/lodash-4.x"], nil, http.StatusOK); a["state"] != "closed" {
		t.Fatalf("disponibilità su un aggiornamento aperto: %s", jsonString(a))
	}
	generic := func(r map[string]any, code string) {
		t.Helper()
		if r["code"] != "validation."+code {
			t.Fatalf("atteso %s: %s", code, jsonString(r))
		}
	}
	generic(lead.do("POST", O+"/requests", map[string]any{"kind": "renovate", "update": "00000000-0000-0000-0000-000000000000"}, http.StatusUnprocessableEntity), "not_found")
	generic(lead.do("POST", O+"/requests", map[string]any{"kind": "renovate", "update": "non-un-id"}, http.StatusUnprocessableEntity), "not_found")
	generic(lead.do("POST", O+"/requests", map[string]any{"kind": "renovate", "service": "altro-servizio", "update": up["renovate/axios-1.x"]}, http.StatusUnprocessableEntity), "invalid_value")
	// L'invio successivo toglie axios dall'elenco: l'aggiornamento si chiude e non si può più chiedere.
	invia(voce("renovate/express-4.x", "open"), voce("renovate/lodash-4.x", "open"))
	wantCode(sic.do("POST", O+"/requests", approva("renovate/axios-1.x"), http.StatusUnprocessableEntity), "ops_update_closed")

	// --- Permessi: chi legge e l'altro team no, la sicurezza ovunque.
	invia(voce("renovate/express-4.x", "pending_approval"), voce("renovate/lodash-4.x", "open"))
	up = ids()
	lettore.do("POST", O+"/requests", check, http.StatusForbidden)
	altro.do("POST", O+"/requests", check, http.StatusForbidden)
	altro.do("POST", O+"/requests", approva("renovate/express-4.x"), http.StatusForbidden)
	if a := altro.do("GET", O+"/availability?kind=renovate&update="+up["renovate/express-4.x"], nil, http.StatusOK); a["state"] != "forbidden" {
		t.Fatalf("disponibilità per l'altro team: %s", jsonString(a))
	}
	invia(voce("renovate/express-4.x", "pending_approval"), voce("renovate/lodash-4.x", "open"), voce("renovate/zod-3.x", "pending_approval"))
	up = ids()
	if r := sic.do("POST", O+"/requests", approva("renovate/zod-3.x"), http.StatusAccepted); r["via"] != "security" {
		t.Fatalf("richiesta della sicurezza: %s", jsonString(r))
	}
}
