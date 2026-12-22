//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Catalogo e impostazioni del portale: li configura solo chi amministra il portale. Chi apre richieste dal
// portale o legge soltanto riceve 403 e il catalogo resta com'era; l'altra organizzazione ha il suo catalogo.

func portalRegressionCatalogDenials() []portalRegressionDenial {
	return []portalRegressionDenial{
		{"richiedente del portale", func(o *portalRegressionOrg) *user { return o.owner }, http.StatusForbidden},
		{"lettore", func(o *portalRegressionOrg) *user { return o.viewer }, http.StatusForbidden},
	}
}

func portalRegressionCatalogState(o *portalRegressionOrg, c portalRegressionCall) string {
	return o.scalar(`select coalesce(string_agg(key || ':' || position::text || ':' || label || ':' || active::text || ':' || coalesce(draft::text, '') || ':' ||
		coalesce(published_at::text, ''), ';' order by position, key), 'vuoto') from portal_entries where tenant_id = $1`)
}

func portalRegressionCatalogCases() []portalRegressionCase {
	// entry crea una voce nuova nel catalogo e la restituisce con il suo modulo.
	entry := func(o *portalRegressionOrg) map[string]any {
		return o.admin.do("POST", "/api/v1/portal/catalog", map[string]any{"label": "Accesso ai sistemi", "type": "business_request"}, http.StatusCreated)
	}
	// withDraft aggiunge alla voce un modulo in bozza, pronto da pubblicare.
	withDraft := func(o *portalRegressionOrg) portalRegressionCall {
		e := entry(o)
		form := e["form"].(map[string]any)
		form["intro"] = "Scrivi che cosa ti serve."
		o.admin.do("PUT", "/api/v1/portal/catalog/"+e["key"].(string), map[string]any{"form": form}, http.StatusOK)
		return portalRegressionCall{ref: e["key"].(string), body: form}
	}
	admin := func(o *portalRegressionOrg) *user { return o.admin }
	return []portalRegressionCase{
		{
			route: "PUT /api/v1/portal/settings",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				return portalRegressionCall{method: "PUT", path: "/api/v1/portal/settings", body: map[string]any{"welcome": "Benvenuti nel portale."}}
			},
			actor: admin,
			want:  http.StatusOK,
			state: func(o *portalRegressionOrg, c portalRegressionCall) string {
				return o.scalar(`select coalesce((select welcome from portal_settings where tenant_id = $1), '')`)
			},
			denied: portalRegressionCatalogDenials(),
			scoped: true,
		},
		{
			route: "POST /api/v1/portal/catalog",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				return portalRegressionCall{method: "POST", path: "/api/v1/portal/catalog", body: map[string]any{"label": "Voce di prova", "type": "business_request"}}
			},
			actor:  admin,
			want:   http.StatusCreated,
			state:  portalRegressionCatalogState,
			denied: portalRegressionCatalogDenials(),
			scoped: true,
		},
		{
			route: "PUT /api/v1/portal/catalog/order",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				e := entry(o)
				return portalRegressionCall{method: "PUT", path: "/api/v1/portal/catalog/order", ref: e["key"].(string),
					body: map[string]any{"keys": []string{e["key"].(string), "business_request"}}}
			},
			actor:    admin,
			want:     http.StatusNoContent,
			state:    portalRegressionCatalogState,
			denied:   portalRegressionCatalogDenials(),
			isolated: http.StatusNoContent,
		},
		{
			route: "PUT /api/v1/portal/catalog/{key}",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				e := entry(o)
				return portalRegressionCall{method: "PUT", path: "/api/v1/portal/catalog/" + e["key"].(string), ref: e["key"].(string),
					body: map[string]any{"label": "Rinominata"}}
			},
			actor:    admin,
			want:     http.StatusOK,
			state:    portalRegressionCatalogState,
			denied:   portalRegressionCatalogDenials(),
			isolated: http.StatusNotFound,
		},
		{
			route: "POST /api/v1/portal/catalog/{key}/publish",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				c := withDraft(o)
				c.method, c.path = "POST", "/api/v1/portal/catalog/"+c.ref+"/publish"
				c.body = nil
				return c
			},
			actor:    admin,
			want:     http.StatusOK,
			state:    portalRegressionCatalogState,
			denied:   portalRegressionCatalogDenials(),
			isolated: http.StatusNotFound,
		},
		{
			route: "DELETE /api/v1/portal/catalog/{key}/draft",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				c := withDraft(o)
				c.method, c.path = "DELETE", "/api/v1/portal/catalog/"+c.ref+"/draft"
				c.body = nil
				return c
			},
			actor:    admin,
			want:     http.StatusOK,
			state:    portalRegressionCatalogState,
			denied:   portalRegressionCatalogDenials(),
			isolated: http.StatusNotFound,
		},
		{
			route: "POST /api/v1/portal/catalog/{key}/preview",
			prepare: func(o *portalRegressionOrg) portalRegressionCall {
				c := withDraft(o)
				c.method, c.path = "POST", "/api/v1/portal/catalog/"+c.ref+"/preview"
				return c
			},
			actor:    admin,
			want:     http.StatusOK,
			state:    portalRegressionCatalogState,
			denied:   portalRegressionCatalogDenials(),
			isolated: http.StatusNotFound,
			readOnly: true,
		},
	}
}

func TestRegressionPortalCatalogAllowed(t *testing.T) {
	portalRegressionRun(t, "allowed", portalRegressionCatalogCases())
}

func TestRegressionPortalCatalogDenied(t *testing.T) {
	portalRegressionRun(t, "denied", portalRegressionCatalogCases())
}

func TestRegressionPortalCatalogIsolated(t *testing.T) {
	portalRegressionRun(t, "isolated", portalRegressionCatalogCases())
}
