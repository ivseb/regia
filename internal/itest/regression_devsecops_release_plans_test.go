//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// dsoReleaseRegressionPlanTables sono le tabelle che le rotte dei rilasci possono toccare.
var dsoReleaseRegressionPlanTables = []string{"release_plans", "release_manual_items", "releases", "asset_releases", "release_certifications", "release_duties", "devsecops_release_settings"}

// dsoReleaseRegressionDetail rilegge un rilascio (o il suo piano) come chi può leggerlo.
func dsoReleaseRegressionDetail(o *dsoReleaseRegressionOrg, id string) string {
	return jsonString(o.rm.do("GET", "/api/v1/devsecops/releases/"+id, nil, http.StatusOK))
}

func dsoReleaseRegressionPlanCases() []dsoReleaseRegressionCase {
	// plan è il caso tipico: un piano appena pianificato dal release manager; chi può è il release manager, chi non può un lettore.
	plan := func(route string, call func(e *dsoReleaseRegressionEnv, planID string) dsoReleaseRegressionCall) dsoReleaseRegressionCase {
		return dsoReleaseRegressionCase{route: route, prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			planID := o.plan(nil)
			c := call(e, planID)
			c.allowed, c.denied, c.foreign = o.rm, o.viewer, e.b.rm
			c.wantDenied, c.wantForeign = http.StatusForbidden, http.StatusNotFound
			c.tables = dsoReleaseRegressionPlanTables
			c.observe = func() string { return dsoReleaseRegressionDetail(o, planID) }
			c.noLeak = []string{planID}
			return c
		}}
	}
	cases := []dsoReleaseRegressionCase{
		{route: "POST /api/v1/devsecops/release-plans", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			version := o.version()
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/release-plans", body: map[string]any{"version": version, "application": o.appCode},
				allowed: o.rm, denied: o.viewer, foreign: e.b.rm, wantOK: http.StatusCreated, wantDenied: http.StatusForbidden, wantForeign: http.StatusUnprocessableEntity,
				tables: dsoReleaseRegressionPlanTables,
				effect: func(t *testing.T, r rawResp) {
					if l := jsonString(o.rm.do("GET", "/api/v1/devsecops/releases?status=planned", nil, http.StatusOK)["items"]); !strings.Contains(l, version) {
						t.Fatalf("il piano %s non è nell'elenco: %s", version, l)
					}
				}}
		}},
		plan("POST /api/v1/devsecops/release-plans/{id}/cancel", func(e *dsoReleaseRegressionEnv, id string) dsoReleaseRegressionCall {
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/release-plans/" + id + "/cancel", body: map[string]any{"reason": "Slitta a gennaio"}, wantOK: http.StatusOK,
				effect: func(t *testing.T, r rawResp) {
					if d := dsoReleaseRegressionDetail(e.a, id); !strings.Contains(d, `"cancelled"`) || !strings.Contains(d, "Slitta a gennaio") {
						t.Fatalf("piano non annullato: %s", d)
					}
				}}
		}),
		plan("PUT /api/v1/devsecops/release-plans/{id}", func(e *dsoReleaseRegressionEnv, id string) dsoReleaseRegressionCall {
			version := e.a.version()
			return dsoReleaseRegressionCall{method: "PUT", path: "/api/v1/devsecops/release-plans/" + id, body: map[string]any{"version": version, "note": "Con la nota"}, wantOK: http.StatusOK,
				effect: func(t *testing.T, r rawResp) {
					if d := dsoReleaseRegressionDetail(e.a, id); !strings.Contains(d, version) || !strings.Contains(d, "Con la nota") {
						t.Fatalf("piano non modificato: %s", d)
					}
				}}
		}),
		plan("POST /api/v1/devsecops/release-plans/{id}/declare", func(e *dsoReleaseRegressionEnv, id string) dsoReleaseRegressionCall {
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/release-plans/" + id + "/declare", body: map[string]any{"reason": "Uscito fuori pipeline"}, wantOK: http.StatusCreated,
				effect: func(t *testing.T, r rawResp) {
					if d := dsoReleaseRegressionDetail(e.a, id); !strings.Contains(d, `"released"`) {
						t.Fatalf("piano non registrato come uscito: %s", d)
					}
				}}
		}),
		plan("POST /api/v1/devsecops/releases/{id}/items", func(e *dsoReleaseRegressionEnv, id string) dsoReleaseRegressionCall {
			story := e.a.stories[0]
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/releases/" + id + "/items", body: map[string]any{"element": story, "reason": "Il commit non citava la chiave"}, wantOK: http.StatusCreated,
				foreignBody: map[string]any{"element": e.b.stories[0], "reason": "Il commit non citava la chiave"},
				effect: func(t *testing.T, r rawResp) {
					if d := dsoReleaseRegressionDetail(e.a, id); !strings.Contains(d, story) {
						t.Fatalf("elemento non collegato: %s", d)
					}
				}}
		}),
		{route: "POST /api/v1/devsecops/release-items/{id}/remove", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			planID := o.plan(nil)
			det := o.rm.do("POST", "/api/v1/devsecops/releases/"+planID+"/items", map[string]any{"element": o.stories[1], "reason": "Collegata a mano"}, http.StatusCreated)
			link := det["items"].([]any)[0].(map[string]any)["manual"].(map[string]any)["id"].(string)
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/release-items/" + link + "/remove", body: map[string]any{"reason": "Rimandata"},
				allowed: o.rm, denied: o.viewer, foreign: e.b.rm, wantOK: http.StatusOK, wantDenied: http.StatusForbidden, wantForeign: http.StatusNotFound,
				tables: dsoReleaseRegressionPlanTables, noLeak: []string{link, planID},
				observe: func() string { return dsoReleaseRegressionDetail(o, planID) },
				effect: func(t *testing.T, r rawResp) {
					items := jsonString(o.rm.do("GET", "/api/v1/devsecops/releases/"+planID, nil, http.StatusOK)["items"])
					if strings.Contains(items, o.stories[1]) {
						t.Fatalf("elemento ancora collegato: %s", items)
					}
				}}
		}},
		{route: "PUT /api/v1/devsecops/releases/{id}/change", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			rel := o.declare(o.plan(nil))
			number := fmt.Sprintf("CHG-%d", 500+o.next())
			return dsoReleaseRegressionCall{method: "PUT", path: "/api/v1/devsecops/releases/" + rel + "/change", body: map[string]any{"change": number},
				allowed: o.rm, denied: o.viewer, foreign: e.b.rm, wantOK: http.StatusOK, wantDenied: http.StatusForbidden, wantForeign: http.StatusNotFound,
				tables: dsoReleaseRegressionPlanTables, noLeak: []string{rel},
				observe: func() string { return dsoReleaseRegressionDetail(o, rel) },
				effect: func(t *testing.T, r rawResp) {
					if d := dsoReleaseRegressionDetail(o, rel); !strings.Contains(d, number) {
						t.Fatalf("change non collegato: %s", d)
					}
				}}
		}},
		{route: "POST /api/v1/devsecops/releases/{id}/void", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			rel := o.declare(o.plan(nil))
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/releases/" + rel + "/void", body: map[string]any{"reason": "Registrato per errore"},
				allowed: o.rm, denied: o.viewer, foreign: e.b.rm, wantOK: http.StatusOK, wantDenied: http.StatusForbidden, wantForeign: http.StatusNotFound,
				tables: dsoReleaseRegressionPlanTables, noLeak: []string{rel},
				observe: func() string { return dsoReleaseRegressionDetail(o, rel) },
				effect: func(t *testing.T, r rawResp) {
					if d := dsoReleaseRegressionDetail(o, rel); !strings.Contains(d, "Registrato per errore") {
						t.Fatalf("registrazione non annullata: %s", d)
					}
				}}
		}},
		{route: "POST /api/v1/devsecops/scope", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			planID := o.plan(nil)
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/scope", body: map[string]any{"action": "name", "plan": planID, "name": "Rilascio di Natale"},
				allowed: o.rm, denied: o.viewer, foreign: e.b.rm, wantOK: http.StatusOK, wantDenied: http.StatusForbidden, wantForeign: http.StatusUnprocessableEntity,
				tables: dsoReleaseRegressionPlanTables, noLeak: []string{planID},
				observe: func() string { return dsoReleaseRegressionDetail(o, planID) },
				effect: func(t *testing.T, r rawResp) {
					if d := dsoReleaseRegressionDetail(o, planID); !strings.Contains(d, "Rilascio di Natale") {
						t.Fatalf("piano non rinominato: %s", d)
					}
				}}
		}},
		{route: "POST /api/v1/devsecops/changes/{number}/certification", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			number := fmt.Sprintf("CHG-%d", 700+o.next())
			o.plan(map[string]any{"change": number})
			path := "/api/v1/devsecops/changes/" + number + "/certification"
			return dsoReleaseRegressionCall{method: "POST", path: path, allowed: o.rm, denied: o.viewer, foreign: e.b.rm,
				wantOK: http.StatusCreated, wantDenied: http.StatusForbidden, wantForeign: http.StatusNotFound,
				tables: dsoReleaseRegressionPlanTables, noLeak: []string{number},
				observe: func() string { return jsonString(o.rm.do("GET", path, nil, http.StatusOK)) },
				effect: func(t *testing.T, r rawResp) {
					if v := dsoReleaseRegressionJSON(t, r.body, "version.version"); v != float64(1) {
						t.Fatalf("versione della certificazione: %v", r.body)
					}
					if n := e.count(o, "release_certifications"); n < 1 {
						t.Fatalf("nessuna certificazione scritta")
					}
				}}
		}},
		{route: "PUT /api/v1/devsecops/release-settings", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			return dsoReleaseRegressionCall{method: "PUT", path: "/api/v1/devsecops/release-settings", body: map[string]any{"close_on_keywords": true, "cert_sections": []string{"change", "releases"}},
				allowed: o.dso, denied: o.rm, foreign: e.b.dso, wantOK: http.StatusOK, wantDenied: http.StatusForbidden, wantForeign: http.StatusOK,
				tables: []string{"devsecops_release_settings"}, foreignOwnOrg: true,
				observe: func() string {
					return jsonString(o.dso.do("GET", "/api/v1/devsecops/release-settings", nil, http.StatusOK)["cert_sections"])
				},
				effect: func(t *testing.T, r rawResp) {
					s := o.dso.do("GET", "/api/v1/devsecops/release-settings", nil, http.StatusOK)
					if s["close_on_keywords"] != true || len(s["cert_sections"].([]any)) != 2 {
						t.Fatalf("impostazioni non salvate: %v", s)
					}
				}}
		}},
	}
	return append(cases, dsoReleaseRegressionAssetCases()...)
}

// dsoReleaseRegressionAssetCases: creare, modificare e annullare il rilascio di un asset (un solo change per più applicazioni).
func dsoReleaseRegressionAssetCases() []dsoReleaseRegressionCase {
	input := func(o *dsoReleaseRegressionOrg, change, note string) map[string]any {
		return map[string]any{"asset": o.assetKey, "change": change, "note": note, "planned_for": "2027-02-01",
			"items": []any{map[string]any{"application": "MAG", "version": o.version()}}}
	}
	create := func(o *dsoReleaseRegressionOrg) string {
		out := o.rm.do("POST", "/api/v1/devsecops/asset-releases", input(o, fmt.Sprintf("chg-%d", 800+o.next()), "Prima nota"), http.StatusCreated)
		return out["id"].(string)
	}
	form := func(o *dsoReleaseRegressionOrg, id string) rawResp {
		return o.rm.doRaw("GET", "/api/v1/devsecops/asset-releases/form?id="+id, nil)
	}
	tables := []string{"asset_releases", "release_plans", "releases"}
	return []dsoReleaseRegressionCase{
		{route: "POST /api/v1/devsecops/asset-releases", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			change := fmt.Sprintf("CHG-%d", 800+o.next())
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/asset-releases", body: input(o, change, "Prima nota"),
				allowed: o.rm, denied: o.viewer, foreign: e.b.rm, wantOK: http.StatusCreated, wantDenied: http.StatusForbidden, wantForeign: http.StatusUnprocessableEntity,
				tables: tables,
				effect: func(t *testing.T, r rawResp) {
					if n := e.count(o, "asset_releases"); n != 1 {
						t.Fatalf("rilasci dell'asset scritti: %d", n)
					}
					if d := dsoReleaseRegressionJSON(t, r.body, "change"); d != change {
						t.Fatalf("change del rilascio dell'asset: %v", r.body)
					}
				}}
		}},
		{route: "PUT /api/v1/devsecops/asset-releases/{id}", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			id := create(o)
			body := input(o, "", "Nota aggiornata")
			return dsoReleaseRegressionCall{method: "PUT", path: "/api/v1/devsecops/asset-releases/" + id, body: body,
				allowed: o.rm, denied: o.viewer, foreign: e.b.rm, wantOK: http.StatusOK, wantDenied: http.StatusForbidden, wantForeign: http.StatusNotFound,
				tables: tables, noLeak: []string{id},
				observe: func() string { return form(o, id).body },
				effect: func(t *testing.T, r rawResp) {
					if f := form(o, id); !strings.Contains(f.body, "Nota aggiornata") {
						t.Fatalf("nota non aggiornata: %s", f.body)
					}
				}}
		}},
		{route: "POST /api/v1/devsecops/asset-releases/{id}/cancel", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			id := create(o)
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/asset-releases/" + id + "/cancel", body: map[string]any{"reason": "Non si fa più"},
				allowed: o.rm, denied: o.viewer, foreign: e.b.rm, wantOK: http.StatusOK, wantDenied: http.StatusForbidden, wantForeign: http.StatusNotFound,
				tables: tables, noLeak: []string{id},
				observe: func() string { return form(o, id).body },
				effect: func(t *testing.T, r rawResp) {
					var open int
					if err := e.d.Owner.QueryRow(t.Context(), `select count(*) from release_plans where tenant_id = $1 and asset_release_id = $2 and status <> 'cancelled'`, o.tenantID, id).Scan(&open); err != nil {
						t.Fatal(err)
					}
					if open != 0 {
						t.Fatalf("piani ancora aperti dopo l'annullamento: %d", open)
					}
				}}
		}},
	}
}
