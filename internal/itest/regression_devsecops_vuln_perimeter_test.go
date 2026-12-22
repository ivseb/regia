//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// dsoVulnRegressionPendingStep trova il passo di approvazione ancora aperto sull'applicazione indicata.
func dsoVulnRegressionPendingStep(e *dsoVulnRegressionEnv, app string) string {
	e.t.Helper()
	for _, a := range dsoVulnRegressionList(e.u("admin").do("GET", "/api/v1/elements/"+e.apps[app], nil, http.StatusOK)["approvals"]) {
		if dsoVulnRegressionObj(a)["status"] != "pending" {
			continue
		}
		for _, s := range dsoVulnRegressionList(dsoVulnRegressionObj(a)["steps"]) {
			if dsoVulnRegressionObj(s)["decision"] == "pending" {
				return dsoVulnRegressionObj(s)["id"].(string)
			}
		}
	}
	e.t.Fatalf("nessun passo aperto su %s", app)
	return ""
}

// L'azione in blocco tocca solo ciò che chi la lancia può chiudere: le altre si saltano e si contano a parte.
func TestRegressionDevSecOpsVulnBulkPerimeter(t *testing.T) {
	e := newDsoVulnRegressionEnv(t)
	const V = dsoVulnRegressionV
	id := func(n string) string { return e.ids["CVE-2026-"+n] }
	// Il referente di Ordini chiude la critica degli ordini ma non quella della vetrina, che è di un altro team.
	r := e.u("lead").do("POST", V+"/bulk", map[string]any{"ids": []string{id("90001"), id("90004")}, "action": "resolve"}, http.StatusOK)
	if r["changed"] != 1.0 || r["skipped"] != 1.0 || r["reserved"] != 1.0 {
		t.Fatalf("risultato del referente di Ordini: %v", r)
	}
	if e.stage("CVE-2026-90001") != "resolved" || e.stage("CVE-2026-90004") != "open" {
		t.Fatalf("stadi: ordini %s, vetrina %s", e.stage("CVE-2026-90001"), e.stage("CVE-2026-90004"))
	}
	// Chi non guida nessun team non segna falsi positivi: tutte riservate, niente cambia.
	e.unchanged(e.a, func() {
		r := e.u("dm").do("POST", V+"/bulk", map[string]any{"ids": []string{id("90002"), id("90005")}, "action": "false_positive", "note": "Non raggiungibile"}, http.StatusOK)
		if r["changed"] != 0.0 || r["skipped"] != 2.0 || r["reserved"] != 2.0 {
			t.Fatalf("falsi positivi di chi non guida un team: %v", r)
		}
	})
	// Chi fa sicurezza chiude qualunque critica.
	r = e.u("sec").do("POST", V+"/bulk", map[string]any{"ids": []string{id("90004")}, "action": "resolve"}, http.StatusOK)
	if r["changed"] != 1.0 || r["reserved"] != 0.0 || e.stage("CVE-2026-90004") != "resolved" {
		t.Fatalf("chiusura da sicurezza: %v", r)
	}
	// Una vulnerabilità inesistente ferma tutta l'azione: né cambiate né saltate.
	e.unchanged(e.a, func() {
		e.need(e.u("sec"), "POST", V+"/bulk", map[string]any{"ids": []string{id("90002"), "00000000-0000-0000-0000-000000000000"}, "action": "take"}, http.StatusNotFound)
	})
}

// I dettagli delle vulnerabilità sono riservati: chi legge soltanto gli esiti delle pipeline non li vede e non li tocca.
func TestRegressionDevSecOpsVulnConfidential(t *testing.T) {
	e := newDsoVulnRegressionEnv(t)
	const V = dsoVulnRegressionV
	l := e.u("lettore")
	if n := len(dsoVulnRegressionList(l.do("GET", V+"/items?stage=all", nil, http.StatusOK)["items"])); n != 0 {
		t.Fatalf("il lettore vede %d vulnerabilità", n)
	}
	e.need(l, "GET", V+"/items/"+e.ids["CVE-2026-90001"], nil, http.StatusNotFound)
	e.need(l, "GET", "/api/v1/devsecops/vuln/exposure", nil, http.StatusForbidden)
	e.need(l, "GET", V+"/campaigns", nil, http.StatusForbidden)
	e.need(l, "GET", V+"/fixes", nil, http.StatusForbidden)
	e.unchanged(e.a, func() {
		e.need(l, "POST", V+"/bulk", map[string]any{"ids": []string{e.ids["CVE-2026-90001"]}, "action": "take"}, http.StatusForbidden)
	})
}

// L'eccezione ha doppia firma: chi la chiede non la approva, la approva chi è stato designato.
func TestRegressionDevSecOpsVulnExceptionSeparation(t *testing.T) {
	e := newDsoVulnRegressionEnv(t)
	step := dsoVulnRegressionPendingStep(e, "WEB")
	path := "/api/v1/approvals/steps/" + step + "/decision"
	approve := map[string]any{"decision": "approved", "comment": "Va bene"}
	// Il richiedente (dm) non è tra gli approvatori; neppure chi lavora le vulnerabilità da sicurezza né chi legge.
	for _, name := range []string{"dm", "sec", "lettore"} {
		e.unchanged(e.a, func() { e.need(e.u(name), "POST", path, approve, http.StatusForbidden) })
	}
	if st, _ := dsoVulnRegressionExceptionRow(e, e.excID["web"]); st != "pending" {
		t.Fatalf("stato dopo i dinieghi: %s", st)
	}
	// Un'altra organizzazione non vede il passo.
	e.unchanged(e.a, func() { e.need(e.ub("dm"), "POST", path, approve, http.StatusNotFound) })
	e.need(e.u("lead"), "POST", path, approve, http.StatusNoContent)
	if st, _ := dsoVulnRegressionExceptionRow(e, e.excID["web"]); st != "approved" || e.stage("CVE-2026-90010") != "exception" {
		t.Fatalf("dopo la firma di chi è designato: %s, vulnerabilità %s", st, e.stage("CVE-2026-90010"))
	}
}

// Anche se la politica designa come approvatore proprio chi ha chiesto l'eccezione, la firma gli è negata.
func TestRegressionDevSecOpsVulnExceptionSelfApproval(t *testing.T) {
	e := newDsoVulnRegressionEnv(t)
	const V = dsoVulnRegressionV
	e.u("admin").do("PUT", V+"/config/exception-policy", map[string]any{"rules": dsoVulnRegressionExceptionRules(e.u("dm").member)}, http.StatusOK)
	r := e.u("dm").do("POST", V+"/exceptions", dsoVulnRegressionExceptionBody(e), http.StatusCreated)
	id := dsoVulnRegressionObj(dsoVulnRegressionList(r["items"])[0])["id"].(string)
	var step string
	if err := e.d.Owner.QueryRow(context.Background(), `select s.id::text from approval_steps s join approval_requests r on r.id = s.request_id
		join vuln_exceptions x on x.approval_request_id = r.id where x.id = $1::uuid and s.decision = 'pending'`, id).Scan(&step); err != nil {
		t.Fatalf("passo di approvazione: %v", err)
	}
	e.unchanged(e.a, func() {
		e.need(e.u("dm"), "POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)
	})
	if st, _ := dsoVulnRegressionExceptionRow(e, id); st != "pending" {
		t.Fatalf("stato dopo l'autoapprovazione negata: %s", st)
	}
}
