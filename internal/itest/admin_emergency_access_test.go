//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/emergency"
	"regia/internal/platform/db"
)

// Accesso d'emergenza: spento di default; chi ha un ruolo marcato si eleva da sé su un'unità fuori dal suo perimetro
// per poche ore, con un motivo; il responsabile e chi amministra sono avvisati; scaduto, non lavora più; il
// riesame lo chiude il responsabile; un ruolo con permessi d'amministrazione non si può marcare.
func TestEmergencyAccess(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	const path = "/api/v1/me/emergency-access"
	capo1, capo2 := unitMember(t, e, "capo1"), unitMember(t, e, "capo2")
	notte, estraneo := unitMember(t, e, "notte"), unitMember(t, e, "estraneo")
	unit := func(name, manager string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department", "manager_id": manager}, http.StatusCreated)["id"].(string)
	}
	d1, d2 := unit("Reparto uno", capo1.member), unit("Reparto due", capo2.member)
	teamStory(t, e, "Team uno", d1, "Lavoro del reparto uno")
	space2, story2 := teamStory(t, e, "Team due", d2, "Applicazione del reparto due")

	role := e.admin.do("POST", "/api/v1/admin/roles", map[string]any{"name": "Reperibile incidenti",
		"permissions": []string{"element.read", "element.write", "comment.write"}}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/org/units/"+d1+"/assignments", map[string]any{"role_id": role, "member_id": notte.member, "reason": "Reperibilità"}, http.StatusCreated)
	mark := func(u *user, id string, on bool, want int) map[string]any {
		return u.do("PUT", "/api/v1/admin/roles/"+id+"/emergency", map[string]any{"emergency": on}, want)
	}
	mark(capo1, role, true, http.StatusForbidden)
	mark(e.admin, role, true, http.StatusNoContent)
	req := func(u *user, body map[string]any, want int) map[string]any {
		return u.do("POST", path, body, want)
	}
	body := func(hours int) map[string]any {
		return map[string]any{"role_id": role, "unit_id": d2, "reason": "Incidente di notte sulla liquidazione", "hours": hours}
	}

	// Spento di default.
	if c := errCode(t, notte, "POST", path, body(4), http.StatusUnprocessableEntity); c != "validation.emergency.disabled" {
		t.Fatalf("spento: %s", c)
	}
	notte.do("PUT", "/api/v1/admin/emergency-access", map[string]any{"enabled": true}, http.StatusForbidden)
	e.admin.do("PUT", "/api/v1/admin/emergency-access", map[string]any{"enabled": true}, http.StatusNoContent)
	if me := notte.do("GET", path, nil, http.StatusOK); me["enabled"] != true || len(cList(me["roles"])) != 1 {
		t.Fatalf("la persona con il ruolo lo vede: %s", jsonString(me))
	}
	if me := estraneo.do("GET", path, nil, http.StatusOK); len(cList(me["roles"])) != 0 {
		t.Fatalf("senza il ruolo non c'è nulla da chiedere: %s", jsonString(me))
	}
	if c := errCode(t, estraneo, "POST", path, body(4), http.StatusUnprocessableEntity); c != "validation.emergency.role" {
		t.Fatalf("senza ruolo: %s", c)
	}

	// Un ruolo con permessi d'amministrazione o di configurazione non si marca.
	for _, key := range []string{"tenant_admin", "finance", "process_admin"} {
		var id string
		if err := testDB.Owner.QueryRow(ctx, `select id::text from roles where tenant_id = $1 and key = $2`, e.tenantID, key).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if c, _ := mark(e.admin, id, true, http.StatusUnprocessableEntity)["code"].(string); c != "validation.emergency.role_admin" {
			t.Fatalf("ruolo %s marcabile: %s", key, c)
		}
	}

	// Fuori perimetro non lavora; con l'accesso d'emergenza sì, al più quattro ore, un solo accesso per bersaglio.
	notte.do("GET", "/api/v1/elements/"+story2, nil, http.StatusNotFound)
	req(notte, body(5), http.StatusUnprocessableEntity)
	req(notte, map[string]any{"role_id": role, "unit_id": d2, "hours": 2}, http.StatusUnprocessableEntity)
	acc := req(notte, body(4), http.StatusCreated)
	if acc["active"] != true || acc["review_status"] != "open" {
		t.Fatalf("accesso creato: %s", jsonString(acc))
	}
	notte.do("GET", "/api/v1/elements/"+story2, nil, http.StatusOK)
	notte.do("POST", "/api/v1/work/spaces/"+space2+"/items", map[string]any{"type": "story", "title": "Correzione urgente"}, http.StatusCreated)
	if c := errCode(t, notte, "POST", path, body(2), http.StatusUnprocessableEntity); c != "validation.emergency.already_active" {
		t.Fatalf("secondo accesso: %s", c)
	}
	var hours float64
	if err := testDB.Owner.QueryRow(ctx, `select extract(epoch from (expires_at - valid_from)) / 3600 from role_assignments where tenant_id = $1 and origin = 'emergency'`, e.tenantID).Scan(&hours); err != nil || hours > 4.01 {
		t.Fatalf("durata dell'incarico: %v ore (%v)", hours, err)
	}

	// Avviso subito al responsabile dell'unità e a chi amministra; non a chi ha chiesto.
	for name, u := range map[string]*user{"responsabile": capo2, "amministratore": e.admin} {
		found := false
		for _, n := range u.notes() {
			found = found || (n["kind"] == "access" && cObj(n["payload"])["event"] == "emergency_access")
		}
		if !found {
			t.Fatalf("%s non avvisato", name)
		}
	}
	for _, n := range notte.notes() {
		if cObj(n["payload"])["event"] == "emergency_access" {
			t.Fatal("chi ha chiesto l'accesso si avvisa da sé")
		}
	}

	// Da riesaminare: lo vedono il responsabile e chi amministra, non il resto, e solo loro lo chiudono.
	open := func(u *user) []any {
		return cList(u.do("GET", "/api/v1/emergency-access/reviews?status=open", nil, http.StatusOK)["items"])
	}
	if len(open(capo2)) != 1 || len(open(e.admin)) != 1 || len(open(capo1)) != 0 || len(open(notte)) != 0 {
		t.Fatal("elenco dei riesami per ruolo")
	}
	id := acc["id"].(string)
	review := func(u *user, outcome, note string, want int) {
		u.do("POST", "/api/v1/emergency-access/"+id+"/review", map[string]any{"outcome": outcome, "note": note}, want)
	}
	review(notte, "justified", "Sono stato io", http.StatusForbidden)
	review(capo1, "justified", "Non è il mio reparto", http.StatusForbidden)
	review(capo2, "justified", "", http.StatusUnprocessableEntity)

	// Scaduto, non lavora più; il riesame resta aperto finché il responsabile non lo chiude.
	if _, err := testDB.Owner.Exec(ctx, `update role_assignments set valid_from = now() - interval '5 hours', expires_at = now() - interval '1 minute' where tenant_id = $1 and origin = 'emergency'`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.Owner.Exec(ctx, `update emergency_accesses set starts_at = now() - interval '5 hours', ends_at = now() - interval '1 minute' where tenant_id = $1`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	notte.do("GET", "/api/v1/elements/"+story2, nil, http.StatusNotFound)
	if len(open(capo2)) != 1 {
		t.Fatal("il riesame non resta aperto dopo la scadenza")
	}
	// Finito l'accesso, chi deve riesaminare riceve un avviso, una volta sola; chi l'ha usato no.
	remind := func() int {
		var n int
		if err := testDB.InTenant(ctx, e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			var err error
			n, err = emergency.RemindEndedTenant(ctx, tx)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := remind(); n != 1 {
		t.Fatalf("avvisi di fine: %d", n)
	}
	if n := remind(); n != 0 {
		t.Fatalf("avviso di fine ripetuto: %d", n)
	}
	ended := func(u *user) bool {
		for _, n := range cList(u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
			if p, _ := n.(map[string]any)["payload"].(map[string]any); p["event"] == "emergency_review_due" {
				return true
			}
		}
		return false
	}
	if !ended(capo2) || ended(notte) {
		t.Fatal("avviso di fine al responsabile e non a chi ha usato l'accesso")
	}
	review(capo2, "justified", "Incidente confermato dal registro dell'on-call", http.StatusNoContent)
	if len(open(capo2)) != 0 || len(cList(capo2.do("GET", "/api/v1/emergency-access/reviews?status=closed", nil, http.StatusOK)["items"])) != 1 {
		t.Fatal("riesame chiuso")
	}
	review(capo2, "justified", "Di nuovo", http.StatusUnprocessableEntity)

	// Un accesso non giustificato, ancora in corso, finisce subito.
	acc = req(notte, body(3), http.StatusCreated)
	notte.do("GET", "/api/v1/elements/"+story2, nil, http.StatusOK)
	id = acc["id"].(string)
	review(e.admin, "not_justified", "Nessun incidente aperto", http.StatusNoContent)
	notte.do("GET", "/api/v1/elements/"+story2, nil, http.StatusNotFound)
}
