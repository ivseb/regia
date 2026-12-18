//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"regia/internal/platform/tenant"
)

// «Quattro occhi» (docs/sviluppo/quattro-occhi.md): un responsabile prepara una modifica sensibile,
// un secondo responsabile (o l'amministratore) la approva; chi l'ha preparata non può.
func TestQuattroOcchi(t *testing.T) {
	e := newRespEnv(t, map[string]tenant.MemberInput{
		"prima": {Roles: []string{"viewer"}}, "seconda": {Roles: []string{"viewer"}}, "estraneo": {Roles: []string{"viewer"}},
	})
	d := needDB(t)
	adm := e.adm
	prima, seconda, estraneo := e.as("prima"), e.as("seconda"), e.as("estraneo")

	// L'iter «Cancello di fase» ha due responsabili: prima e seconda.
	var gateID string
	for _, it := range asList(adm.do("GET", "/api/v1/approval-policies", nil, http.StatusOK)["items"]) {
		if asObj(it)["area"] == "process" {
			gateID = asObj(it)["id"].(string)
		}
	}
	if gateID == "" {
		t.Fatal("iter del cancello di fase non trovato")
	}
	e.assign("approvals", "approval_policy", gateID, map[string]any{"member_id": e.ids["prima"]})
	e.assign("approvals", "approval_policy", gateID, map[string]any{"member_id": e.ids["seconda"]})
	url := "/api/v1/approval-policies/" + gateID
	detail := func(u *user) map[string]any { return u.do("GET", url, nil, http.StatusOK) }
	approveOf := func(m map[string]any) string {
		return asObj(m["rules"])["outcomes"].(map[string]any)["approve"].(string)
	}
	with := func(approve string) map[string]any {
		det := detail(adm)
		rules := asObj(det["rules"])
		out := asObj(rules["outcomes"])
		return map[string]any{"version": det["version"], "rules": map[string]any{
			"outcomes": map[string]any{"approve": approve, "reject": out["reject"], "defer": out["defer"]}, "rules": rules["rules"]}}
	}
	before := approveOf(detail(adm))
	const nuovo = "Prioritizzazione"
	if before == nuovo {
		t.Fatalf("il valore di partenza non deve essere già %q", nuovo)
	}

	// 1. Il responsabile propone: 202 e il valore è ancora quello vecchio.
	prop := prima.do("PUT", url, with(nuovo), http.StatusAccepted)
	id := prop["proposal_id"].(string)
	if prop["proposed"] != true || id == "" {
		t.Fatalf("risposta della proposta: %v", prop)
	}
	if got := approveOf(detail(adm)); got != before {
		t.Fatalf("prima dell'approvazione il valore deve restare %q, è %q", before, got)
	}
	pr := prima.do("GET", "/api/v1/config-proposals/"+id, nil, http.StatusOK)
	if pr["status"] != "pending" || pr["can_approve"] != false || pr["can_withdraw"] != true || len(asList(pr["changes"])) == 0 {
		t.Fatalf("proposta vista da chi l'ha preparata: %v", pr)
	}

	// 2. Chi l'ha preparata non approva; un estraneo non la vede né la decide.
	prima.do("POST", "/api/v1/config-proposals/"+id+"/approve", nil, http.StatusForbidden)
	estraneo.do("GET", "/api/v1/config-proposals/"+id, nil, http.StatusNotFound)
	estraneo.do("POST", "/api/v1/config-proposals/"+id+"/approve", nil, http.StatusForbidden)
	if n := len(asList(estraneo.do("GET", "/api/v1/config-proposals", nil, http.StatusOK)["items"])); n != 0 {
		t.Fatalf("l'estraneo vede %d proposte", n)
	}

	// 3. Compare nel «Da fare» del secondo responsabile, con l'avviso in app; non in quello del proponente.
	td := seconda.do("GET", "/api/v1/todo", nil, http.StatusOK)
	if asObj(td["counts"])["config_changes"] != float64(1) || len(asList(td["config_proposals"])) != 1 {
		t.Fatalf("Da fare del secondo responsabile: %v", td["counts"])
	}
	if c := asObj(prima.do("GET", "/api/v1/todo/count", nil, http.StatusOK)); c["config_changes"] != float64(0) {
		t.Fatalf("Da fare del proponente: %v", c)
	}
	notif := func(u *user, event string) bool {
		for _, n := range asList(u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
			if asObj(n)["kind"] == "config_change" && asObj(asObj(n)["payload"])["event"] == event {
				return true
			}
		}
		return false
	}
	if !notif(seconda, "proposed") || notif(prima, "proposed") {
		t.Fatal("l'avviso di proposta va al secondo responsabile e non a chi ha proposto")
	}

	// 4. Il secondo responsabile approva: ora la modifica è in vigore e chi ha proposto lo sa.
	seconda.do("POST", "/api/v1/config-proposals/"+id+"/approve", nil, http.StatusOK)
	if got := approveOf(detail(adm)); got != nuovo {
		t.Fatalf("dopo l'approvazione il valore deve essere %q, è %q", nuovo, got)
	}
	if !notif(prima, "approved") {
		t.Fatal("manca l'avviso di approvazione a chi ha proposto")
	}
	seconda.do("POST", "/api/v1/config-proposals/"+id+"/approve", nil, http.StatusConflict) // già decisa
	if c := asObj(seconda.do("GET", "/api/v1/todo/count", nil, http.StatusOK)); c["config_changes"] != float64(0) {
		t.Fatalf("deciso: non è più da fare: %v", c)
	}

	// 5. Rifiuto con motivazione obbligatoria; ritiro solo di chi ha proposto.
	p2 := prima.do("PUT", url, with(before), http.StatusAccepted)["proposal_id"].(string)
	if r := seconda.doRaw("POST", "/api/v1/config-proposals/"+p2+"/reject", map[string]any{"note": ""}); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("rifiuto senza motivazione: %d %s", r.status, r.body)
	}
	seconda.do("POST", "/api/v1/config-proposals/"+p2+"/withdraw", nil, http.StatusForbidden)
	if r := seconda.do("POST", "/api/v1/config-proposals/"+p2+"/reject", map[string]any{"note": "Non ora"}, http.StatusOK); r["status"] != "rejected" {
		t.Fatalf("rifiuto: %v", r)
	}
	if got := approveOf(detail(adm)); got != nuovo || !notif(prima, "rejected") {
		t.Fatalf("un rifiuto non cambia nulla e avvisa chi ha proposto: %q", got)
	}
	p3 := prima.do("PUT", url, with(before), http.StatusAccepted)["proposal_id"].(string)
	if r := prima.do("POST", "/api/v1/config-proposals/"+p3+"/withdraw", nil, http.StatusOK); r["status"] != "withdrawn" {
		t.Fatalf("ritiro: %v", r)
	}

	// 6. Proposta superata: l'oggetto cambia dopo la proposta, l'approvazione è un 409 e la proposta va rifatta.
	p4 := prima.do("PUT", url, with(before), http.StatusAccepted)["proposal_id"].(string)
	adm.do("PUT", url, with(before), http.StatusOK) // l'amministratore pubblica direttamente: la versione cambia
	if r := seconda.doRaw("POST", "/api/v1/config-proposals/"+p4+"/approve", nil); r.status != http.StatusConflict {
		t.Fatalf("approvazione di una proposta superata: %d %s", r.status, r.body)
	}
	if r := seconda.do("GET", "/api/v1/config-proposals/"+p4, nil, http.StatusOK); r["status"] != "superseded" {
		t.Fatalf("la proposta deve risultare superata: %v", r)
	}
	if !notif(prima, "superseded") {
		t.Fatal("chi ha proposto deve sapere che la proposta va rifatta")
	}

	// 7. L'amministratore pubblica direttamente: l'audit dice «senza seconda approvazione».
	var tid string
	if err := d.Owner.QueryRow(context.Background(), `select id::text from tenants where slug = $1`, e.slug).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	var four string
	if err := d.Owner.QueryRow(context.Background(), `select payload->>'four_eyes' from audit_log where tenant_id = $1 and action = 'config.change.skipped'
		order by seq desc limit 1`, tid).Scan(&four); err != nil || four != "skipped" {
		t.Fatalf("audit dell'amministratore: %q %v", four, err)
	}
	var approved int
	if err := d.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = 'config.proposal.approve' and payload->>'four_eyes' = 'approved'`, tid).Scan(&approved); err != nil || approved != 1 {
		t.Fatalf("audit dell'approvazione: %d %v", approved, err)
	}

	// 8. L'elenco delle cose sensibili lo cambia solo l'amministratore; ciò che non è sensibile si pubblica subito.
	set := adm.do("GET", "/api/v1/config-sensitive", nil, http.StatusOK)
	if len(asList(set["items"])) < 10 || set["customized"] != false {
		t.Fatalf("elenco predefinito: %v", set)
	}
	var kinds []any
	for _, it := range asList(set["items"]) {
		if k := asObj(it)["kind"]; k != "approval_policy" {
			kinds = append(kinds, k)
		}
	}
	for _, u := range []*user{prima, seconda, estraneo} {
		u.do("PUT", "/api/v1/config-sensitive", map[string]any{"kinds": kinds}, http.StatusForbidden)
	}
	adm.do("PUT", "/api/v1/config-sensitive", map[string]any{"kinds": kinds}, http.StatusOK)
	prima.do("PUT", url, with(nuovo), http.StatusOK) // non più sensibile: in vigore subito
	if got := approveOf(detail(adm)); got != nuovo {
		t.Fatalf("modifica non sensibile: %q", got)
	}
	adm.do("PUT", "/api/v1/config-sensitive", map[string]any{"kinds": []any{"non_esiste"}}, http.StatusUnprocessableEntity)
}
