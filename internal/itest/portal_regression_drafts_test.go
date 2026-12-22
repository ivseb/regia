//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Bozze del portale: sono personali. Chi non è il proprietario (anche della stessa organizzazione e con
// lo stesso ruolo) non le legge, non le modifica, non le invia e non ne tocca gli allegati.

func portalRegressionOwnerDenials(viewerWant, otherWant int) []portalRegressionDenial {
	return []portalRegressionDenial{
		{"lettore senza permesso del portale", func(o *portalRegressionOrg) *user { return o.viewer }, viewerWant},
		{"altro utente del portale della stessa organizzazione", func(o *portalRegressionOrg) *user { return o.other }, otherWant},
	}
}

func portalRegressionDraftState(o *portalRegressionOrg, c portalRegressionCall) string {
	return o.scalar(`select coalesce((select title || '|' || data::text || '|' || step from portal_drafts where tenant_id = $1 and id::text = $2), 'assente')`, c.ref)
}

func portalRegressionDraftCases() []portalRegressionCase {
	draft := func(o *portalRegressionOrg) portalRegressionCall {
		id := o.newDraft(o.owner, "Bozza di prova")
		return portalRegressionCall{ref: id}
	}
	return []portalRegressionCase{
		{
			route: "POST /api/v1/portal/drafts",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				return portalRegressionCall{method: "POST", path: "/api/v1/portal/drafts", body: map[string]any{"entry": "business_request", "type": "business_request",
					"title": "Nuova", "data": map[string]any{"description": "Serve."}, "step": 0}}
			},
			actor: func(o *portalRegressionOrg) *user { return o.owner },
			want:  http.StatusCreated,
			state: func(o *portalRegressionOrg, c portalRegressionCall) string {
				return o.scalar(`select count(*)::text from portal_drafts where tenant_id = $1`)
			},
			denied:   portalRegressionOwnerDenials(http.StatusForbidden, http.StatusCreated)[:1],
			scoped:   true,
			isolated: http.StatusCreated,
		},
		{
			route: "PUT /api/v1/portal/drafts/{id}",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				c := draft(o)
				c.method, c.path = "PUT", "/api/v1/portal/drafts/"+c.ref
				c.body = map[string]any{"entry": "business_request", "type": "business_request", "title": "Titolo cambiato",
					"data": map[string]any{"description": "Cambiata."}, "step": 1}
				return c
			},
			actor:    func(o *portalRegressionOrg) *user { return o.owner },
			want:     http.StatusOK,
			state:    portalRegressionDraftState,
			denied:   portalRegressionOwnerDenials(http.StatusForbidden, http.StatusNotFound),
			isolated: http.StatusNotFound,
		},
		{
			route: "DELETE /api/v1/portal/drafts/{id}",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				c := draft(o)
				c.method, c.path = "DELETE", "/api/v1/portal/drafts/"+c.ref
				return c
			},
			actor:    func(o *portalRegressionOrg) *user { return o.owner },
			want:     http.StatusNoContent,
			state:    portalRegressionDraftState,
			denied:   portalRegressionOwnerDenials(http.StatusForbidden, http.StatusNotFound),
			isolated: http.StatusNotFound,
		},
		{
			route: "POST /api/v1/portal/drafts/{id}/submit",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				c := draft(o)
				c.method, c.path = "POST", "/api/v1/portal/drafts/"+c.ref+"/submit"
				return c
			},
			actor: func(o *portalRegressionOrg) *user { return o.owner },
			want:  http.StatusCreated,
			// L'invio toglie la bozza e crea la richiesta: la fotografia comprende le due cose.
			state: func(o *portalRegressionOrg, c portalRegressionCall) string {
				return portalRegressionDraftState(o, c) + "#" + o.scalar(`select count(*)::text from elements where tenant_id = $1`)
			},
			denied:   portalRegressionOwnerDenials(http.StatusForbidden, http.StatusNotFound),
			isolated: http.StatusNotFound,
		},
		{
			route: "POST /api/v1/portal/drafts/{id}/files",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				c := draft(o)
				c.method, c.path, c.file = "POST", "/api/v1/portal/drafts/"+c.ref+"/files", "contenuto dell'allegato"
				return c
			},
			actor: func(o *portalRegressionOrg) *user { return o.owner },
			want:  http.StatusCreated,
			state: func(o *portalRegressionOrg, c portalRegressionCall) string {
				return o.scalar(`select count(*)::text from portal_draft_files where tenant_id = $1 and draft_id::text = $2`, c.ref)
			},
			denied:   portalRegressionOwnerDenials(http.StatusForbidden, http.StatusNotFound),
			isolated: http.StatusNotFound,
		},
		{
			route: "DELETE /api/v1/portal/drafts/{id}/files/{file}",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				c := draft(o)
				f := portalRegressionDo(o.owner, portalRegressionCall{method: "POST", path: "/api/v1/portal/drafts/" + c.ref + "/files", file: "da togliere"})
				f.expect(o.t, http.StatusCreated)
				c.ref2 = portalRegressionJSONString(o.t, f.body, "id")
				c.method, c.path = "DELETE", "/api/v1/portal/drafts/"+c.ref+"/files/"+c.ref2
				return c
			},
			actor: func(o *portalRegressionOrg) *user { return o.owner },
			want:  http.StatusNoContent,
			state: func(o *portalRegressionOrg, c portalRegressionCall) string {
				return o.scalar(`select count(*)::text from portal_draft_files where tenant_id = $1 and draft_id::text = $2`, c.ref)
			},
			denied:   portalRegressionOwnerDenials(http.StatusForbidden, http.StatusNotFound),
			isolated: http.StatusNotFound,
		},
	}
}

func TestRegressionPortalDraftsAllowed(t *testing.T) {
	portalRegressionRun(t, "allowed", portalRegressionDraftCases())
}

func TestRegressionPortalDraftsDenied(t *testing.T) {
	portalRegressionRun(t, "denied", portalRegressionDraftCases())
}

func TestRegressionPortalDraftsIsolated(t *testing.T) {
	portalRegressionRun(t, "isolated", portalRegressionDraftCases())
}
