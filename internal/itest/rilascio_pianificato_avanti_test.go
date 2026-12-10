package itest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/change"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/tenant"
)

// Portare avanti un rilascio pianificato (docs/rilasci.md; devsecops/plans_manual.go): la modifica sul posto,
// la pianificazione dal change e la registrazione a mano, senza pipeline, con il gate dell'ambiente.

type avantiEnv struct {
	*changeEnv
	rm, reader *user
}

func newAvantiEnv(t *testing.T, prefix string) *avantiEnv {
	t.Helper()
	e := newChangeEnv(t, prefix, []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, change.Provision})
	for name, role := range map[string]string{"rm": "release_manager", "lettore": "viewer"} {
		if _, err := tenant.AddMember(context.Background(), e.d, tenant.MemberInput{TenantSlug: e.slug, Email: name + "@" + e.slug + ".test", Name: name,
			Password: testPassword, Roles: []string{role}}); err != nil {
			t.Fatal(err)
		}
	}
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nSIN;Gestione sinistri;alta\nPOL;Gestione polizze;media\n"}, http.StatusOK)
	return &avantiEnv{changeEnv: e, rm: login(t, e.srv.URL, "rm@"+e.slug+".test", testPassword), reader: login(t, e.srv.URL, "lettore@"+e.slug+".test", testPassword)}
}

func (e *avantiEnv) audits(action string) int {
	e.t.Helper()
	var n int
	if err := e.d.Owner.QueryRow(context.Background(), "select count(*) from audit_log where tenant_id = $1 and action = $2", e.ten.TenantID, action).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// Punto 2: un rilascio pianificato si modifica sul posto (versione, data, change), con il registro.
func TestRilascioPianificatoModifica(t *testing.T) {
	e := newAvantiEnv(t, "rpmod")
	p := e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "MyRelease", "application": "SIN", "planned_for": "2026-12-17"}, http.StatusCreated)
	plan := chgObj(p["plan"])
	id := plan["id"].(string)
	// Senza change il prossimo passo è sceglierlo.
	if n := chgObj(p["next"]); n["kind"] != "change" {
		t.Fatalf("prossimo passo senza change: %v", p["next"])
	}
	path := "/api/v1/devsecops/release-plans/" + id
	body := map[string]any{"version": "MyRelease", "planned_for": "2026-12-19", "change": "CHG-SIN-7"}
	e.reader.do("PUT", path, body, http.StatusForbidden)
	if r := e.rm.do("PUT", path, map[string]any{"version": " "}, http.StatusUnprocessableEntity); r["code"] != "validation.required" {
		t.Fatalf("versione vuota: %v", r)
	}
	d := e.rm.do("PUT", path, body, http.StatusOK)
	if pl := chgObj(d["plan"]); pl["id"] != id || pl["planned_for"] != "2026-12-19" || chgObj(pl["change"])["number"] != "CHG-SIN-7" || pl["status"] != "planned" {
		t.Fatalf("piano modificato: %v", d["plan"])
	}
	if n := chgObj(d["next"]); n["kind"] == "change" {
		t.Fatalf("con il change il passo non è più sceglierlo: %v", d["next"])
	}
	// Una modifica che non cambia niente non scrive nel registro.
	e.rm.do("PUT", path, body, http.StatusOK)
	if e.audits("devsecops.release_plan.update") != 1 {
		t.Fatalf("audit della modifica: %d", e.audits("devsecops.release_plan.update"))
	}
	var payload []byte
	if err := e.d.Owner.QueryRow(context.Background(), "select payload from audit_log where tenant_id = $1 and action = 'devsecops.release_plan.update'", e.ten.TenantID).Scan(&payload); err != nil ||
		!strings.Contains(string(payload), `"2026-12-17"`) || !strings.Contains(string(payload), `"CHG-SIN-7"`) {
		t.Fatalf("che cosa è cambiato: %s %v", payload, err)
	}
	// La versione nuova: si cambia, e un doppione è rifiutato.
	e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "2.0.0", "application": "SIN"}, http.StatusCreated)
	if r := e.rm.do("PUT", path, map[string]any{"version": "2.0.0", "change": "CHG-SIN-7"}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.plan_duplicate" {
		t.Fatalf("versione doppia: %v", r)
	}
	// Annullato, non si modifica più.
	e.rm.do("POST", path+"/cancel", map[string]any{"reason": "rimandato"}, http.StatusOK)
	if r := e.rm.do("PUT", path, body, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.plan_not_open" {
		t.Fatalf("piano annullato modificato: %v", r)
	}
}

// Punto 3: dalla scheda del change il release manager pianifica il rilascio, con le applicazioni del change proposte.
func TestRilascioPianificatoDalChange(t *testing.T) {
	e := newAvantiEnv(t, "rpchg")
	chg := e.rm.do("POST", "/api/v1/changes", map[string]any{"title": "Nuovo calcolo della franchigia", "class": "Normale", "applications": []string{"SIN"}}, http.StatusCreated)
	number := chg["number"].(string)
	if chg["can_plan_release"] != true {
		t.Fatalf("il release manager pianifica dal change: %v", chg["can_plan_release"])
	}
	apps := chgList(chg["applications"])
	if len(apps) != 1 || chgObj(apps[0])["code"] != "SIN" || chgObj(apps[0])["title"] != "Gestione sinistri" {
		t.Fatalf("applicazioni proposte: %v", chg["applications"])
	}
	if v := e.reader.do("GET", "/api/v1/changes/"+number, nil, http.StatusOK); v["can_plan_release"] != false {
		t.Fatalf("il lettore non pianifica: %v", v["can_plan_release"])
	}
	appKey := chgObj(apps[0])["key"].(string)
	p := e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "4.1.0", "application": appKey, "change": number, "planned_for": "2026-12-17"}, http.StatusCreated)
	if c := chgObj(chgObj(p["release"])["change"]); c["number"] != number || c["element_key"] != number {
		t.Fatalf("change del piano: %v", p["release"])
	}
	// Il change non è autorizzato: il prossimo passo dice in che fase è e chi lo porta avanti.
	n := chgObj(p["next"])
	if n["kind"] != "authorize" || n["change_key"] != number || n["change_state"] == "" || !strings.Contains(jsonString(n["who"]), "rm") {
		t.Fatalf("prossimo passo del change non autorizzato: %v", n)
	}
	// Il change si sceglie anche fra gli elementi (il selettore manda l'id dell'elemento): vale il suo numero.
	el := chgObj(e.rm.do("GET", "/api/v1/elements/"+number, nil, http.StatusOK)["element"])
	p2 := e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "4.1.1", "application": appKey, "change": el["id"]}, http.StatusCreated)
	if c := chgObj(chgObj(p2["release"])["change"]); c["number"] != number || c["element_id"] != el["id"] {
		t.Fatalf("change scelto dal selettore: %v", chgObj(p2["release"])["change"])
	}
	e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "4.1.2", "application": appKey, "change": "01a25edb-0641-76cc-a86e-f41d71006d2a"}, http.StatusUnprocessableEntity)
	// I rilasci pianificati per quel change si trovano dall'elenco filtrato per change.
	l := e.rm.do("GET", "/api/v1/devsecops/releases?change="+url.QueryEscape(number), nil, http.StatusOK)
	if items := chgList(l["items"]); len(items) != 2 || chgObj(items[0])["change_number"] != number || chgObj(items[1])["change_number"] != number || chgObj(items[0])["kind"] != "plan" {
		t.Fatalf("rilasci del change: %v", l["items"])
	}
}

// Punto 4: la registrazione a mano passa dal gate di produzione. Rosso: rifiutata con i motivi; verde: il
// rilascio entra con lo stesso ingest, si aggancia al piano e resta «dichiarato a mano». Il lettore riceve 403.
func TestRilascioRegistratoAMano(t *testing.T) {
	e := newAvantiEnv(t, "rpman")
	ctx := context.Background()
	e.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": true, "override_hours": 24,
		"rules": []any{map[string]any{"kind": "change_approved", "enabled": true, "level": "block", "params": map[string]any{"phases": []string{}, "require_change": true}}}}, http.StatusOK)
	p := e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "MyRelease", "application": "SIN", "change": "CHG-MAN-1", "planned_for": "2026-12-17"}, http.StatusCreated)
	id := chgObj(p["plan"])["id"].(string)
	if dc := chgObj(p["declare"]); dc["can"] != true || dc["pipeline"] != nil || len(chgList(dc["services"])) != 0 {
		t.Fatalf("registrazione a mano offerta: %v", p["declare"])
	}
	path := "/api/v1/devsecops/release-plans/" + id + "/declare"
	at := time.Now().UTC().Add(-30 * time.Minute).Truncate(time.Second)
	body := map[string]any{"at": at.Format(time.RFC3339), "reason": "Installata dal fornitore: l'applicazione non ha una pipeline"}

	// Il lettore no.
	e.reader.do("POST", path, body, http.StatusForbidden)
	if r := e.rm.do("POST", path, map[string]any{"reason": " "}, http.StatusUnprocessableEntity); r["code"] != "validation.reason_required" {
		t.Fatalf("senza motivo: %v", r)
	}
	if r := e.rm.do("POST", path, map[string]any{"reason": "domani", "at": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.release_manual_future" {
		t.Fatalf("data nel futuro: %v", r)
	}

	// Gate rosso: il change non è autorizzato. Rifiutata con i motivi, e non resta niente.
	r := e.rm.do("POST", path, body, http.StatusUnprocessableEntity)
	if r["code"] != "validation.devsecops.manual_gate_failed" || !strings.Contains(jsonString(chgObj(r["params"])["reasons"]), "CHG-MAN-1 non è ancora autorizzato") {
		t.Fatalf("gate rosso: %v", r)
	}
	var releases int
	if err := e.d.Owner.QueryRow(ctx, "select count(*) from releases where tenant_id = $1", e.ten.TenantID).Scan(&releases); err != nil || releases != 0 {
		t.Fatalf("il rifiuto ha lasciato un rilascio: %d %v", releases, err)
	}
	// Chi amministra va avanti solo d'ufficio, con la motivazione: senza, la chiede.
	if r := e.admin.do("POST", path, body, http.StatusUnprocessableEntity); r["code"] != "validation.by_admin_reason" {
		t.Fatalf("d'ufficio senza motivazione: %v", r)
	}

	// Gate verde: il change autorizzato.
	e.inTxFn(func(tx pgx.Tx) error {
		ca, err := devsecops.ChangeAuthorization(ctx, tx, "CHG-MAN-1")
		if err != nil || ca == nil {
			t.Fatalf("change del piano: %+v %v", ca, err)
		}
		return devsecops.SetChangeAuthorized(ctx, tx, engine.Actor{MemberID: e.admin.member}, ca.ID, devsecops.ChangeViaResponsabile, "")
	})
	d := e.rm.do("POST", path, body, http.StatusCreated)
	rel := chgObj(d["release"])
	m := chgObj(rel["manual"])
	if m["by"] != "rm" || m["reason"] != body["reason"] || rel["environment"] != "prod" || rel["version"] != "MyRelease" || rel["service"] != "sin" {
		t.Fatalf("rilascio dichiarato a mano: %v", rel)
	}
	if got, _ := time.Parse(time.RFC3339, rel["at"].(string)); !got.Equal(at) {
		t.Fatalf("data di uscita: %v, attesa %v", rel["at"], at)
	}
	if pl := chgObj(d["plan"]); pl["id"] != id || pl["status"] != "released" || chgObj(rel["change"])["number"] != "CHG-MAN-1" {
		t.Fatalf("aggancio al piano: %v", d["plan"])
	}
	if n := chgObj(d["next"]); n["kind"] != "certify" || n["change_number"] != "CHG-MAN-1" {
		t.Fatalf("prossimo passo dopo l'arrivo: %v", d["next"])
	}
	// Stessa strada della pipeline: decisione del gate registrata, deploy del rilascio, audit con il motivo.
	var decisions, deploys int
	if err := e.d.Owner.QueryRow(ctx, "select count(*) from gate_decisions where tenant_id = $1 and outcome = 'pass' and version = 'MyRelease'", e.ten.TenantID).Scan(&decisions); err != nil || decisions != 1 {
		t.Fatalf("decisione del gate: %d %v", decisions, err)
	}
	if err := e.d.Owner.QueryRow(ctx, "select count(*) from deployments where tenant_id = $1 and release_id = $2", e.ten.TenantID, rel["id"]).Scan(&deploys); err != nil || deploys != 1 {
		t.Fatalf("deploy del rilascio: %d %v", deploys, err)
	}
	var payload []byte
	if err := e.d.Owner.QueryRow(ctx, "select payload from audit_log where tenant_id = $1 and action = 'devsecops.release.manual'", e.ten.TenantID).Scan(&payload); err != nil ||
		!strings.Contains(string(payload), "Installata dal fornitore") || !strings.Contains(string(payload), `"gate": "pass"`) && !strings.Contains(string(payload), `"gate":"pass"`) {
		t.Fatalf("audit della registrazione a mano: %s %v", payload, err)
	}
	// Visibile nell'elenco e nella certificazione.
	l := e.rm.do("GET", "/api/v1/devsecops/releases?change=CHG-MAN-1", nil, http.StatusOK)
	if items := chgList(l["items"]); len(items) != 1 || chgObj(chgObj(items[0])["manual"])["by"] != "rm" {
		t.Fatalf("elenco: %v", l["items"])
	}
	c := e.rm.do("GET", "/api/v1/devsecops/changes/CHG-MAN-1/certification", nil, http.StatusOK)
	if rs := chgList(c["releases"]); len(rs) != 1 || chgObj(chgObj(rs[0])["manual"])["reason"] != body["reason"] {
		t.Fatalf("certificazione: %v", c["releases"])
	}
	// Già arrivato: non si registra di nuovo.
	if r := e.rm.do("POST", path, body, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.plan_not_open" {
		t.Fatalf("seconda registrazione: %v", r)
	}

	// Un'applicazione che ha una pipeline: l'avviso c'è, e l'amministratore supera d'ufficio il gate rosso.
	e.push("releases", map[string]any{"service": map[string]any{"name": "polizze-core", "application": "POL"}, "version": "7.0.0", "environment": "prod",
		"change_number": "CHG-POL-0", "at": time.Now().UTC().Add(-48 * time.Hour).Format(time.RFC3339)})
	p2 := e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "7.1.0", "application": "POL", "change": "CHG-POL-1"}, http.StatusCreated)
	if pw := chgObj(chgObj(p2["declare"])["pipeline"]); pw["releases"] != float64(1) || pw["service"] != "polizze-core" {
		t.Fatalf("avviso della pipeline: %v", p2["declare"])
	}
	path2 := "/api/v1/devsecops/release-plans/" + chgObj(p2["plan"])["id"].(string) + "/declare"
	b, _ := json.Marshal(map[string]any{"reason": "Correzione urgente installata a mano"})
	req, _ := http.NewRequest("POST", e.srv.URL+path2, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Regia-Reason", url.QueryEscape("Collaudo: il CAB ha approvato a voce"))
	resp, err := e.admin.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || !strings.Contains(string(raw), `"manual"`) {
		t.Fatalf("d'ufficio con la motivazione: %d %s", resp.StatusCode, raw)
	}
	if e.audits("admin.by_admin") != 1 || e.audits("devsecops.release.manual") != 2 {
		t.Fatalf("audit d'ufficio: %d, a mano: %d", e.audits("admin.by_admin"), e.audits("devsecops.release.manual"))
	}
}

// L24 della verifica di usabilità: il change nato dal rilascio pianificato ha dei ruoli (chi pianifica ne è
// responsabile, l'applicazione è collegata), si può compilare (finestra e piano) e dice chi può farlo.
func TestRilascioPianificatoChangeNato(t *testing.T) {
	e := newAvantiEnv(t, "rpnato")
	p := e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "5.0.0", "application": "SIN", "change": "CHG-NATO-1", "planned_for": "2026-12-17"}, http.StatusCreated)
	number := chgObj(chgObj(p["plan"])["change"])["number"].(string)
	v := e.rm.do("GET", "/api/v1/changes/"+number, nil, http.StatusOK)
	if len(chgList(v["applications"])) != 1 || v["can_edit_plan"] != true || v["external_number"] != true {
		t.Fatalf("change nato dal piano: %s", jsonString(v))
	}
	if who := chgList(v["plan_who"]); len(who) == 0 {
		t.Fatalf("nessuno è indicato come responsabile: %s", jsonString(v))
	}
	// Il responsabile può far avanzare il change: ha dei passaggi disponibili.
	if el := e.rm.do("GET", "/api/v1/elements/"+v["key"].(string), nil, http.StatusOK); len(chgList(el["transitions"])) == 0 {
		t.Fatalf("nessun passaggio disponibile: %s", jsonString(el))
	}
	path := "/api/v1/changes/" + number + "/plan"
	ok := map[string]any{"window_start": "2026-12-17T22:00:00+01:00", "window_end": "2026-12-17T23:30:00+01:00", "rollback": "Torno alla versione 4.9"}
	// Il lettore no; chi pianifica sì; l'amministratore (d'ufficio) sì.
	e.reader.do("PUT", path, ok, http.StatusForbidden)
	if r := e.rm.do("PUT", path, map[string]any{"window_start": "2026-12-17T23:00:00+01:00", "window_end": "2026-12-17T22:00:00+01:00"}, http.StatusUnprocessableEntity); r["code"] != "validation.change.window_order" {
		t.Fatalf("fine prima dell'inizio: %v", r)
	}
	if r := e.rm.do("PUT", path, map[string]any{"window_start": "domani"}, http.StatusUnprocessableEntity); r["code"] != "validation.change.window" {
		t.Fatalf("data non valida: %v", r)
	}
	e.rm.do("PUT", path, ok, http.StatusOK)
	e.admin.do("PUT", path, ok, http.StatusOK)
	v = e.rm.do("GET", "/api/v1/changes/"+number, nil, http.StatusOK)
	if v["window_start"] == nil && v["finestra_inizio"] == nil && !strings.Contains(jsonString(v), "2026-12-17T21:00:00") {
		t.Fatalf("finestra non salvata: %s", jsonString(v))
	}
	// Il lettore vede il perché e chi può.
	rv := e.reader.do("GET", "/api/v1/changes/"+number, nil, http.StatusOK)
	if rv["can_edit_plan"] != false || rv["plan_blocked"] != "role" {
		t.Fatalf("il lettore non compila: %s", jsonString(rv))
	}
}
