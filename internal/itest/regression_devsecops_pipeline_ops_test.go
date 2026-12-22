//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"regia/internal/platform/tenant"
)

// Le operazioni che Regia avvia nel CI (catalogo delle azioni approvate, limiti, richieste e stato
// dal CI). Il motore è quello simulato, attivo solo in sviluppo: non chiama nessuno.

const dsoPipelineOps = "/api/v1/devsecops/ops/"

func dsoPipelineOpsAction(kind, workflow string) map[string]any {
	return map[string]any{"kind": kind, "name": "Azione " + kind, "engine": "simulated", "workflow": workflow, "ref": "main",
		"trigger_token": "credenziale-di-avvio-solo-per-la-prova"}
}

// seedOps prepara l'azione «rilancia l'analisi» già approvata (la usano le richieste), una seconda azione
// ancora da approvare (la usano le rotte del catalogo) e una richiesta in corso.
func (w *dsoPipelineRegressionWorld) seedOps(x *dsoPipelineRegressionTenant) dsoPipelineIDs {
	w.t.Helper()
	i := w.seedConfig(x)
	rescan := x.sec.do("POST", dsoPipelineOps+"catalog", dsoPipelineOpsAction("rescan", "regia-rescan.yml"), http.StatusCreated)["id"].(string)
	files := x.sec.do("POST", dsoPipelineOps+"catalog/"+rescan+"/check", nil, http.StatusOK)["files"].([]any)
	x.sec.do("POST", dsoPipelineOps+"catalog/"+rescan+"/approve", map[string]any{"sha": files[0].(map[string]any)["sha"]}, http.StatusOK)
	i.act = x.sec.do("POST", dsoPipelineOps+"catalog", dsoPipelineOpsAction("prepare_fix", "regia-fix.yml"), http.StatusCreated)["id"].(string)
	i.op = x.lead.do("POST", dsoPipelineOps+"requests", map[string]any{"kind": "rescan", "service": "orders-api"}, http.StatusAccepted)["id"].(string)
	return i
}

// actionSHA è lo SHA del file del workflow dell'azione, come lo legge la verifica.
func dsoPipelineActionSHA(x *dsoPipelineRegressionTenant, act string) string {
	files := x.sec.do("POST", dsoPipelineOps+"catalog/"+act+"/check", nil, http.StatusOK)["files"].([]any)
	return files[0].(map[string]any)["sha"].(string)
}

func dsoPipelineOpsCases() []dsoPipelineConfigCase {
	const base = "/api/v1/devsecops/ops/"
	count := func(table string) func(*dsoPipelineRegressionWorld, *dsoPipelineRegressionTenant, dsoPipelineIDs) string {
		return func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
			return w.str("select count(*)::text from "+table+" where tenant_id = $1", x.id)
		}
	}
	noSec := []string{"lead", "viewer", "rel", "arch"}
	return []dsoPipelineConfigCase{
		{route: "POST /api/v1/devsecops/ops/catalog", path: func(dsoPipelineIDs) string { return base + "catalog" },
			body: dsoPipelineStaticBody(dsoPipelineOpsAction("rerun", "regia-rerun.yml")), status: http.StatusCreated, foreign: http.StatusCreated,
			allowed: []string{"sec", "dso"}, denied: noSec, mutates: true, state: count("ops_actions")},
		{route: "PATCH /api/v1/devsecops/ops/catalog/{id}", path: func(i dsoPipelineIDs) string { return base + "catalog/" + i.act },
			body: dsoPipelineStaticBody(map[string]any{"name": "Nome cambiato"}), status: http.StatusOK, foreign: http.StatusNotFound,
			allowed: []string{"sec", "dso"}, denied: noSec, mutates: true,
			state: func(w *dsoPipelineRegressionWorld, _ *dsoPipelineRegressionTenant, i dsoPipelineIDs) string {
				return w.str("select name from ops_actions where id = $1", i.act)
			}},
		{route: "POST /api/v1/devsecops/ops/catalog/{id}/check", path: func(i dsoPipelineIDs) string { return base + "catalog/" + i.act + "/check" },
			body: func(*dsoPipelineRegressionWorld, *dsoPipelineRegressionTenant, dsoPipelineIDs) any { return nil }, status: http.StatusOK, foreign: http.StatusNotFound,
			allowed: []string{"sec", "dso"}, denied: noSec, mutates: false, state: count("ops_action_shas")},
		{route: "POST /api/v1/devsecops/ops/catalog/{id}/approve", path: func(i dsoPipelineIDs) string { return base + "catalog/" + i.act + "/approve" },
			body: func(_ *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, i dsoPipelineIDs) any {
				return map[string]any{"sha": dsoPipelineActionSHA(x, i.act), "note": "workflow rivisto"}
			}, status: http.StatusOK, foreign: http.StatusNotFound, allowed: []string{"sec", "dso"}, denied: noSec, mutates: true, state: count("ops_action_shas")},
		{route: "POST /api/v1/devsecops/ops/requests", path: func(dsoPipelineIDs) string { return base + "requests" },
			body: dsoPipelineStaticBody(map[string]any{"kind": "rescan", "service": "payments-api"}), status: http.StatusAccepted, foreign: http.StatusNotFound,
			allowed: []string{"lead"}, denied: []string{"viewer", "arch"}, mutates: true, state: count("ops_requests")},
		{route: "POST /api/v1/devsecops/ops/catalog/{id}/revoke", path: func(i dsoPipelineIDs) string { return base + "catalog/" + i.act + "/revoke" },
			body: func(_ *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, i dsoPipelineIDs) any {
				return map[string]any{"sha": dsoPipelineActionSHA(x, i.act)}
			}, status: http.StatusOK, foreign: http.StatusNotFound, allowed: []string{"sec", "dso"}, denied: noSec, mutates: true, state: count("ops_action_shas")},
		{route: "PUT /api/v1/devsecops/ops/settings", path: func(dsoPipelineIDs) string { return base + "settings" },
			body: dsoPipelineStaticBody(map[string]any{"per_service_hour": 7, "per_tenant_hour": 70, "window_minutes": 30}), status: http.StatusOK, foreign: http.StatusOK,
			allowed: []string{"sec", "dso"}, denied: noSec, mutates: true,
			state: func(_ *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
				return x.page(base+"requests?limit=1&settings=1") + x.page("/api/v1/devsecops/ops/catalog")
			}},
	}
}

func TestRegressionDevSecOpsPipelineOpsAllowed(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	dsoPipelineRunAllowed(t, w, dsoPipelineOpsCases(), w.seedOps)
}

func TestRegressionDevSecOpsPipelineOpsDenied(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	dsoPipelineRunDenied(t, w, dsoPipelineOpsCases(), w.seedOps)
}

func TestRegressionDevSecOpsPipelineOpsIsolated(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	dsoPipelineRunIsolated(t, w, dsoPipelineOpsCases(), w.seedOps)
}

// newSupplier crea un fornitore con la sua persona, che entra con la verifica a due passaggi come impone
// il portale; se assign è vero gli affida l'applicazione ORD per novanta giorni.
func (w *dsoPipelineRegressionWorld) newSupplier(x *dsoPipelineRegressionTenant, name string, assign bool) *user {
	w.t.Helper()
	ctx := context.Background()
	email := name + "@" + x.slug + ".test"
	id, err := tenant.AddMember(ctx, w.d, tenant.MemberInput{TenantSlug: x.slug, Email: email, Name: name, Password: testPassword, MemberType: "supplier"})
	if err != nil {
		w.t.Fatal(err)
	}
	sup := x.admin.do("POST", "/api/v1/suppliers", map[string]any{"name": "Fornitore " + name}, http.StatusCreated)
	if _, err := w.d.Owner.Exec(ctx, "insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)", x.id, sup["id"], id); err != nil {
		w.t.Fatal(err)
	}
	if assign {
		x.admin.do("POST", "/api/v1/suppliers/"+sup["id"].(string)+"/assignments", map[string]any{"application": x.appKey,
			"ends_on": time.Now().AddDate(0, 0, 90).Format(time.DateOnly)}, http.StatusCreated)
	}
	u := anonClient(w.t, w.base)
	u.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": testPassword}, http.StatusOK)
	setup := u.do("POST", "/api/v1/auth/mfa/setup", nil, http.StatusOK)
	u.do("POST", "/api/v1/auth/mfa/setup/confirm", map[string]any{"code": codeAt(w.t, strings.ReplaceAll(setup["secret"].(string), " ", ""), time.Now())}, http.StatusOK)
	u.member = id
	return u
}

const dsoPipelineSupplierOps = "/api/v1/supplier-portal/ops/requests"

func (w *dsoPipelineRegressionWorld) opsRequests(x *dsoPipelineRegressionTenant) int {
	return w.count(x.id, "ops_requests")
}

func TestRegressionDevSecOpsPipelineOpsSupplierAllowed(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	w.seedOps(w.a)
	sup := w.newSupplier(w.a, "paolo", true)
	before := w.opsRequests(w.a)
	sup.do("POST", dsoPipelineSupplierOps, map[string]any{"kind": "rescan", "service": "orders-api", "environment": "staging"}, http.StatusAccepted)
	if after := w.opsRequests(w.a); after != before+1 {
		t.Fatalf("la richiesta del fornitore non è nel registro: %d prima, %d dopo", before, after)
	}
}

func TestRegressionDevSecOpsPipelineOpsSupplierDenied(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	w.seedOps(w.a)
	unassigned := w.newSupplier(w.a, "senzaperimetro", false)
	body := map[string]any{"kind": "rescan", "service": "payments-api"}
	before := w.opsRequests(w.a)
	w.anon().doRaw("POST", dsoPipelineSupplierOps, body).expect(t, http.StatusUnauthorized)
	// Il portale è per i fornitori: chi lavora dentro l'organizzazione riceve un rifiuto.
	for name, u := range map[string]*user{"amministratore": w.a.admin, "responsabile del team": w.a.lead, "sicurezza": w.a.sec} {
		if r := u.doRaw("POST", dsoPipelineSupplierOps, body); r.status != http.StatusForbidden {
			t.Fatalf("%s: stato %d, atteso 403: %s", name, r.status, r.body)
		}
	}
	// Un fornitore senza applicazioni affidate non vede nemmeno i servizi.
	unassigned.doRaw("POST", dsoPipelineSupplierOps, body).expect(t, http.StatusNotFound)
	if after := w.opsRequests(w.a); after != before {
		t.Fatalf("una richiesta respinta è finita nel registro: %d prima, %d dopo", before, after)
	}
}

func TestRegressionDevSecOpsPipelineOpsSupplierIsolated(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	w.seedOps(w.a)
	foreign := w.newSupplier(w.b, "paolo", true)
	before := w.opsRequests(w.a)
	// Il fornitore dell'altra organizzazione ha un'applicazione affidata, ma nomina un servizio della prima.
	foreign.doRaw("POST", dsoPipelineSupplierOps, map[string]any{"kind": "rescan", "service": "payments-api"}).expect(t, http.StatusNotFound)
	foreign.doRaw("POST", dsoPipelineSupplierOps, map[string]any{"kind": "rescan", "service": "orders-api"}).expect(t, http.StatusNotFound)
	if after := w.opsRequests(w.a); after != before {
		t.Fatalf("il fornitore dell'altra organizzazione ha scritto nella prima: %d prima, %d dopo", before, after)
	}
	if n := w.opsRequests(w.b); n != 0 {
		t.Fatalf("la richiesta respinta è finita nell'organizzazione del fornitore: %d", n)
	}
}

// Lo stato dell'esecuzione lo comunica il CI con un token devsecops.write.
func dsoPipelineOpStatus(w *dsoPipelineRegressionWorld, id string) string {
	return w.str("select status from ops_requests where id = $1", id)
}

func TestRegressionDevSecOpsPipelineOpsStatusAllowed(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	ids := w.seedOps(w.a)
	if s := dsoPipelineOpStatus(w, ids.op); s != "running" {
		t.Fatalf("stato di partenza: %s", s)
	}
	w.bearer(w.a.write).do("POST", dsoPipelineOps+"requests/"+ids.op+"/status", map[string]any{"status": "succeeded", "url": "https://ci.example.test/run/1"}, http.StatusOK)
	if s := dsoPipelineOpStatus(w, ids.op); s != "succeeded" {
		t.Fatalf("stato dopo il resoconto del CI: %s", s)
	}
}

func TestRegressionDevSecOpsPipelineOpsStatusDenied(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	ids := w.seedOps(w.a)
	body := map[string]any{"status": "succeeded"}
	path := dsoPipelineOps + "requests/" + ids.op + "/status"
	for name, c := range map[string]struct {
		client *user
		want   int
	}{
		"senza credenziali":     {w.anon(), http.StatusUnauthorized},
		"token revocato":        {w.bearer(w.a.revoked), http.StatusUnauthorized},
		"token di sola lettura": {w.bearer(w.a.read), http.StatusForbidden},
		"responsabile del team": {w.a.lead, http.StatusForbidden},
		"sicurezza operativa":   {w.a.sec, http.StatusForbidden},
		"lettore":               {w.a.viewer, http.StatusForbidden},
	} {
		c.client.doRaw("POST", path, body).expect(t, c.want)
		if s := dsoPipelineOpStatus(w, ids.op); s != "running" {
			t.Fatalf("%s: lo stato è cambiato in %s", name, s)
		}
	}
}

func TestRegressionDevSecOpsPipelineOpsStatusIsolated(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	ids := w.seedOps(w.a)
	w.bearer(w.b.write).doRaw("POST", dsoPipelineOps+"requests/"+ids.op+"/status", map[string]any{"status": "failed"}).expect(t, http.StatusNotFound)
	if s := dsoPipelineOpStatus(w, ids.op); s != "running" {
		t.Fatalf("il token dell'altra organizzazione ha cambiato lo stato: %s", s)
	}
}
