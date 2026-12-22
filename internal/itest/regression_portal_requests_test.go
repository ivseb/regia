//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Richieste aperte dal portale: solo chi le ha aperte le modifica, le sollecita, chiede di chiuderle e
// risponde alle domande; chi le segue chiede chiarimenti e decide la chiusura. Un altro utente del portale,
// anche della stessa organizzazione, non le vede (404) e nessuno di un'altra organizzazione le tocca.

func portalRegressionRequestCall(method, suffix string, body any) func(o *portalRegressionOrg, id, key string) portalRegressionCall {
	return func(o *portalRegressionOrg, id, key string) portalRegressionCall {
		return portalRegressionCall{method: method, path: "/api/v1/portal/requests/" + key + suffix, body: body, ref: id, ref2: key}
	}
}

func portalRegressionDenyRole(label string, who func(o *portalRegressionOrg) *user, want int) portalRegressionDenial {
	return portalRegressionDenial{label, who, want}
}

func portalRegressionViewer(o *portalRegressionOrg) *user  { return o.viewer }
func portalRegressionOther(o *portalRegressionOrg) *user   { return o.other }
func portalRegressionOwner(o *portalRegressionOrg) *user   { return o.owner }
func portalRegressionManager(o *portalRegressionOrg) *user { return o.manager }

func portalRegressionRequestCases() []portalRegressionCase {
	// triaged: richiesta inviata e presa in carico (da qui non si ritira da soli).
	triaged := func(o *portalRegressionOrg) (string, string) {
		id, key := o.submit(o.owner, "Cruscotto vendite")
		o.transition(o.manager, id, "Triage", "")
		return id, key
	}
	closureOf := func(o *portalRegressionOrg, id string) string {
		return o.scalar(`select id::text from request_closures where tenant_id = $1 and element_id::text = $2 and answered_at is null`, id)
	}
	count := func(table, extra string) func(o *portalRegressionOrg, c portalRegressionCall) string {
		return func(o *portalRegressionOrg, c portalRegressionCall) string {
			return o.scalar(`select count(*)::text from `+table+` where tenant_id = $1 and element_id::text = $2`+extra, c.ref)
		}
	}
	return []portalRegressionCase{
		{
			route: "PUT /api/v1/portal/requests/{ref}",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				id, key := o.submit(o.owner, "Cruscotto vendite")
				o.transition(o.manager, id, "Bozza", "Manca il volume annuo.")
				return portalRegressionRequestCall("PUT", "", map[string]any{"title": "Cruscotto vendite e volumi",
					"data": map[string]any{"description": "Serve un cruscotto. Volume annuo: 12.000 ordini.", "requesting_unit_id": o.unit}})(o, id, key)
			},
			actor: portalRegressionOwner,
			want:  http.StatusOK,
			state: func(o *portalRegressionOrg, c portalRegressionCall) string {
				return o.scalar(`select title || '|' || version::text from elements where tenant_id = $1 and id::text = $2`, c.ref)
			},
			denied: []portalRegressionDenial{
				portalRegressionDenyRole("lettore", portalRegressionViewer, http.StatusForbidden),
				portalRegressionDenyRole("altro utente del portale", portalRegressionOther, http.StatusNotFound),
				portalRegressionDenyRole("chi segue la richiesta, non l'ha aperta", portalRegressionManager, http.StatusNotFound),
			},
			isolated: http.StatusNotFound,
		},
		{
			route: "POST /api/v1/portal/requests/{ref}/close-ask",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				id, key := triaged(o)
				return portalRegressionRequestCall("POST", "/close-ask", map[string]any{"reason": "Non serve più."})(o, id, key)
			},
			actor: portalRegressionOwner,
			want:  http.StatusCreated,
			state: count("request_closures", ""),
			denied: []portalRegressionDenial{
				portalRegressionDenyRole("lettore", portalRegressionViewer, http.StatusForbidden),
				portalRegressionDenyRole("altro utente del portale", portalRegressionOther, http.StatusNotFound),
				portalRegressionDenyRole("chi segue la richiesta, non l'ha aperta", portalRegressionManager, http.StatusForbidden),
			},
			isolated: http.StatusNotFound,
		},
		{
			route: "POST /api/v1/portal/closures/{id}/answer",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				id, key := triaged(o)
				o.owner.do("POST", "/api/v1/portal/requests/"+key+"/close-ask", map[string]any{"reason": "Non serve più."}, http.StatusCreated)
				cid := closureOf(o, id)
				return portalRegressionCall{method: "POST", path: "/api/v1/portal/closures/" + cid + "/answer", ref: id, ref2: cid,
					body: map[string]any{"answer": "decline", "note": "Prima si chiude il lavoro già pagato."}}
			},
			actor: portalRegressionManager,
			want:  http.StatusOK,
			state: func(o *portalRegressionOrg, c portalRegressionCall) string {
				return o.scalar(`select coalesce(answer, '-') || '|' || answer_note from request_closures where tenant_id = $1 and id::text = $2`, c.ref2)
			},
			denied: []portalRegressionDenial{
				portalRegressionDenyRole("il richiedente non decide la propria chiusura", portalRegressionOwner, http.StatusForbidden),
				portalRegressionDenyRole("lettore", portalRegressionViewer, http.StatusForbidden),
				portalRegressionDenyRole("altro utente del portale", portalRegressionOther, http.StatusNotFound),
			},
			isolated: http.StatusUnprocessableEntity,
		},
		{
			route: "POST /api/v1/portal/requests/{ref}/nudge",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				id, key := o.submit(o.owner, "Cruscotto vendite")
				return portalRegressionRequestCall("POST", "/nudge", map[string]any{"note": "Mi servirebbe entro fine mese."})(o, id, key)
			},
			actor: portalRegressionOwner,
			want:  http.StatusOK,
			state: func(o *portalRegressionOrg, c portalRegressionCall) string {
				return o.scalar(`select count(*)::text from notifications where tenant_id = $1 and element_id::text = $2 and payload->>'event' = 'follow_nudge'`, c.ref)
			},
			denied: []portalRegressionDenial{
				portalRegressionDenyRole("lettore", portalRegressionViewer, http.StatusForbidden),
				portalRegressionDenyRole("altro utente del portale", portalRegressionOther, http.StatusNotFound),
				portalRegressionDenyRole("chi segue la richiesta, non l'ha aperta", portalRegressionManager, http.StatusForbidden),
			},
			isolated: http.StatusNotFound,
		},
		{
			route: "POST /api/v1/portal/requests/{ref}/clarifications",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				id, key := triaged(o)
				return portalRegressionRequestCall("POST", "/clarifications", map[string]any{"question": "Quante persone useranno il cruscotto?"})(o, id, key)
			},
			actor: portalRegressionManager,
			want:  http.StatusCreated,
			state: count("clarifications", ""),
			denied: []portalRegressionDenial{
				portalRegressionDenyRole("il richiedente non fa domande a se stesso", portalRegressionOwner, http.StatusForbidden),
				portalRegressionDenyRole("lettore", portalRegressionViewer, http.StatusForbidden),
				portalRegressionDenyRole("altro utente del portale", portalRegressionOther, http.StatusNotFound),
			},
			isolated: http.StatusNotFound,
		},
		{
			route: "POST /api/v1/portal/clarifications/{id}/answer",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				id, key := triaged(o)
				q := o.manager.do("POST", "/api/v1/portal/requests/"+key+"/clarifications", map[string]any{"question": "Da quale data?"}, http.StatusCreated)
				qid := q["id"].(string)
				return portalRegressionCall{method: "POST", path: "/api/v1/portal/clarifications/" + qid + "/answer", ref: id, ref2: qid,
					body: map[string]any{"answer": "Dal primo gennaio."}}
			},
			actor: portalRegressionOwner,
			want:  http.StatusOK,
			state: func(o *portalRegressionOrg, c portalRegressionCall) string {
				return o.scalar(`select coalesce(answer, '-') from clarifications where tenant_id = $1 and id::text = $2`, c.ref2)
			},
			denied: []portalRegressionDenial{
				portalRegressionDenyRole("chi ha fatto la domanda non risponde", portalRegressionManager, http.StatusForbidden),
				portalRegressionDenyRole("lettore", portalRegressionViewer, http.StatusForbidden),
				portalRegressionDenyRole("altro utente del portale", portalRegressionOther, http.StatusNotFound),
			},
			isolated: http.StatusNotFound,
		},
		{
			route: "POST /api/v1/portal/requests/{ref}/return-answer",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				id, key := triaged(o)
				o.transition(o.manager, id, "Bozza", "Manca il budget stimato.")
				return portalRegressionRequestCall("POST", "/return-answer", map[string]any{"answer": "Budget: 20.000 euro."})(o, id, key)
			},
			actor: portalRegressionOwner,
			want:  http.StatusCreated,
			state: count("clarifications", ` and kind = 'return'`),
			denied: []portalRegressionDenial{
				portalRegressionDenyRole("lettore", portalRegressionViewer, http.StatusForbidden),
				portalRegressionDenyRole("altro utente del portale", portalRegressionOther, http.StatusNotFound),
				portalRegressionDenyRole("chi segue la richiesta, non l'ha aperta", portalRegressionManager, http.StatusForbidden),
			},
			isolated: http.StatusNotFound,
		},
		{
			route: "POST /api/v1/portal/support/{ref}",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				id, key := o.submit(o.owner, "Cruscotto vendite")
				return portalRegressionCall{method: "POST", path: "/api/v1/portal/support/" + key, ref: id, ref2: key, body: map[string]any{"comment": "Ho la stessa esigenza."}}
			},
			actor: portalRegressionManager,
			want:  http.StatusOK,
			state: func(o *portalRegressionOrg, c portalRegressionCall) string {
				return o.scalar(`select (select count(*) from comments where tenant_id = $1 and element_id::text = $2)::text || '/' ||
					(select count(*) from role_assignments where tenant_id = $1 and element_id::text = $2)::text`, c.ref)
			},
			denied: []portalRegressionDenial{
				portalRegressionDenyRole("lettore", portalRegressionViewer, http.StatusForbidden),
				portalRegressionDenyRole("altro utente del portale non vede la richiesta altrui", portalRegressionOther, http.StatusNotFound),
			},
			isolated: http.StatusNotFound,
		},
		{
			route: "POST /api/v1/portal/requests/{ref}/return/decide",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				id, key := o.submit(o.owner, "Portale clienti")
				// La richiesta è già in esecuzione (la catena di approvazioni non è in prova) e il progetto la riporta al business.
				o.exec(`update elements e set state_id = s.id from element_types t, options s
					where e.tenant_id = $1 and e.id::text = $2 and t.id = e.type_id and t.tenant_id = e.tenant_id and s.tenant_id = e.tenant_id
					and s.option_set_id = t.state_set_id and s.name = 'In esecuzione'`, id)
				p := o.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto portale clienti", "template": "mixed"}, http.StatusCreated)
				o.exec(`insert into project_requests (tenant_id, project_id, request_id) values ($1, $2::uuid, $3::uuid)`, p["id"], id)
				o.admin.do("POST", "/api/v1/projects/"+p["key"].(string)+"/return", map[string]any{"reason": "Il fornitore non consegna entro giugno",
					"alternatives": []map[string]any{{"text": "Consegna in due rilasci"}}}, http.StatusCreated)
				return portalRegressionRequestCall("POST", "/return/decide", map[string]any{"decision": "close", "note": "Non lo facciamo più quest'anno"})(o, id, key)
			},
			actor: portalRegressionOwner,
			want:  http.StatusOK,
			state: func(o *portalRegressionOrg, c portalRegressionCall) string {
				return o.scalar(`select coalesce(string_agg(status, ','), '-') from demand_returns where tenant_id = $1 and request_id::text = $2`, c.ref)
			},
			denied: []portalRegressionDenial{
				portalRegressionDenyRole("lettore", portalRegressionViewer, http.StatusForbidden),
				portalRegressionDenyRole("altro utente del portale", portalRegressionOther, http.StatusNotFound),
			},
			isolated: http.StatusNotFound,
		},
	}
}

func TestRegressionPortalRequestsAllowed(t *testing.T) {
	portalRegressionRun(t, "allowed", portalRegressionRequestCases())
}

func TestRegressionPortalRequestsDenied(t *testing.T) {
	portalRegressionRun(t, "denied", portalRegressionRequestCases())
}

func TestRegressionPortalRequestsIsolated(t *testing.T) {
	portalRegressionRun(t, "isolated", portalRegressionRequestCases())
}
