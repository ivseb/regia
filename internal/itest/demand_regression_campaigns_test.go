//go:build devtools

package itest

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// Prove di regressione delle campagne di demand: le gestisce solo chi governa il portafoglio
// (portfolio.admin); le altre persone leggono soltanto. Ogni campagna sta su un esercizio proprio.

const demandRegressionCampaigns = "/api/v1/demand/campaigns"

var demandRegressionYear = 2100

// demandRegressionFiscalYear crea un esercizio nuovo nell'organizzazione e restituisce l'identificativo.
func demandRegressionFiscalYear(t *testing.T, o *demandRegressionOrg) string {
	t.Helper()
	demandRegressionYear++
	var id string
	err := needDB(t).Owner.QueryRow(context.Background(), `insert into fiscal_years (tenant_id, name, start_date, end_date, envelope_cents)
		values ($1, $2, $3, $4, 100000000) returning id::text`, o.tenantID, fmt.Sprint(demandRegressionYear),
		fmt.Sprintf("%d-01-01", demandRegressionYear), fmt.Sprintf("%d-12-31", demandRegressionYear)).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// demandRegressionCampaign crea una campagna in bozza su un esercizio nuovo.
func demandRegressionCampaign(t *testing.T, o *demandRegressionOrg) string {
	t.Helper()
	fy := demandRegressionFiscalYear(t, o)
	return o.u("pf").do("POST", demandRegressionCampaigns, map[string]any{"fiscal_year_id": fy, "title": demandRegressionName("Campagna")}, http.StatusCreated)["id"].(string)
}

func demandRegressionCampaignProbe(o *demandRegressionOrg, id string, extra ...string) func(t *testing.T) string {
	paths := append([]string{demandRegressionCampaigns + "/" + id, demandRegressionCampaigns + "/" + id + "/census"}, extra...)
	return func(t *testing.T) string { return demandRegressionSnapshot(t, o.u("admin"), paths...) }
}

func demandRegressionOpenCampaign(t *testing.T, o *demandRegressionOrg) string {
	t.Helper()
	id := demandRegressionCampaign(t, o)
	o.u("pf").do("POST", demandRegressionCampaigns+"/"+id+"/open", nil, http.StatusOK)
	return id
}

// demandRegressionLiveRequest apre una richiesta e la manda avanti, così entra tra le candidate della campagna.
func demandRegressionLiveRequest(o *demandRegressionOrg) string {
	_, id := demandRegressionNewRequest(o, "dm", demandRegressionName("Richiesta per campagna"))
	demandRegressionMove(o, "dm", id, "Inviata")
	return id
}

func demandRegressionCampaignCases() []demandRegressionCase {
	const gov = "pf"
	forbidden, notFound := http.StatusForbidden, http.StatusNotFound
	return []demandRegressionCase{
		{
			route: "POST /api/v1/demand/campaigns", ok: gov, deny: "editor", denyAt: forbidden, isoAt: http.StatusUnprocessableEntity,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				fy := demandRegressionFiscalYear(t, e.a)
				return demandRegressionTarget{
					path: demandRegressionCampaigns, okAt: http.StatusCreated,
					body: map[string]any{"fiscal_year_id": fy, "title": demandRegressionName("Campagna")},
					probe: func(t *testing.T) string {
						return demandRegressionSnapshot(t, e.a.u("admin"), demandRegressionCampaigns)
					},
				}
			},
		},
		{
			route: "PATCH /api/v1/demand/campaigns/{id}", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionCampaign(t, e.a)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id, body: map[string]any{"title": "Titolo cambiato dalla prova"},
					probe: demandRegressionCampaignProbe(e.a, id)}
			},
		},
		{
			route: "POST /api/v1/demand/campaigns/{id}/deadlines", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionCampaign(t, e.a)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/deadlines",
					body:  map[string]any{"phase_key": "estimate", "due_on": time.Now().UTC().AddDate(0, 0, 30).Format("2006-01-02")},
					probe: demandRegressionCampaignProbe(e.a, id)}
			},
		},
		{
			route: "DELETE /api/v1/demand/campaigns/{id}/deadlines/{deadline}", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionCampaign(t, e.a)
				dl := e.a.u(gov).do("POST", demandRegressionCampaigns+"/"+id+"/deadlines",
					map[string]any{"phase_key": "estimate", "due_on": time.Now().UTC().AddDate(0, 0, 30).Format("2006-01-02")}, http.StatusOK)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/deadlines/" + dl["id"].(string), okAt: http.StatusNoContent,
					probe: demandRegressionCampaignProbe(e.a, id)}
			},
		},
		{
			route: "POST /api/v1/demand/campaigns/{id}/open", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionCampaign(t, e.a)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/open", probe: demandRegressionCampaignProbe(e.a, id)}
			},
		},
		{
			route: "POST /api/v1/demand/campaigns/{id}/invites", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionCampaign(t, e.a)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/invites", okAt: http.StatusCreated,
					body: map[string]any{"member_id": e.a.u("requester").member}, probe: demandRegressionCampaignProbe(e.a, id)}
			},
		},
		{
			route: "DELETE /api/v1/demand/campaigns/{id}/invites/{member}", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionCampaign(t, e.a)
				member := e.a.u("requester").member
				e.a.u(gov).do("POST", demandRegressionCampaigns+"/"+id+"/invites", map[string]any{"member_id": member}, http.StatusCreated)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/invites/" + member, okAt: http.StatusNoContent,
					probe: demandRegressionCampaignProbe(e.a, id)}
			},
		},
		{
			route: "POST /api/v1/demand/campaigns/{id}/candidates", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionCampaign(t, e.a)
				key := demandRegressionLiveRequest(e.a)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/candidates", body: map[string]any{"refs": []string{key}},
					probe: demandRegressionCampaignProbe(e.a, id, demandRegressionCampaigns+"/"+id+"/candidates")}
			},
		},
		{
			route: "PUT /api/v1/demand/campaigns/{id}/proposals/{element}", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionCampaign(t, e.a)
				ref := demandRegressionLiveRequest(e.a)
				e.a.u(gov).do("POST", demandRegressionCampaigns+"/"+id+"/candidates", map[string]any{"refs": []string{ref}}, http.StatusOK)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/proposals/" + ref,
					body: map[string]any{"amount_cents": 0, "note": "Aspetta il prossimo anno"}, probe: demandRegressionCampaignProbe(e.a, id)}
			},
		},
		{
			route: "DELETE /api/v1/demand/campaigns/{id}/requests/{ref}", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionCampaign(t, e.a)
				key := demandRegressionLiveRequest(e.a)
				e.a.u(gov).do("POST", demandRegressionCampaigns+"/"+id+"/candidates", map[string]any{"refs": []string{key}}, http.StatusOK)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/requests/" + key, okAt: http.StatusNoContent,
					probe: demandRegressionCampaignProbe(e.a, id)}
			},
		},
		{
			route: "POST /api/v1/demand/campaigns/{id}/workshop", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionOpenCampaign(t, e.a)
				key := demandRegressionLiveRequest(e.a)
				e.a.u(gov).do("POST", demandRegressionCampaigns+"/"+id+"/candidates", map[string]any{"refs": []string{key}}, http.StatusOK)
				body := e.a.u("admin").do("GET", "/api/v1/governance/bodies", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)
				meeting := e.a.u("admin").do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": body["id"],
					"scheduled_at": time.Now().UTC().AddDate(0, 0, 10).Format(time.RFC3339)}, http.StatusCreated)["id"].(string)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/workshop", body: map[string]any{"meeting_id": meeting},
					probe: func(t *testing.T) string {
						return fmt.Sprint(demandRegressionCount(t, `select count(*) from meeting_items where tenant_id = $1 and meeting_id = $2`, e.a.tenantID, meeting))
					}}
			},
		},
		{
			route: "POST /api/v1/demand/campaigns/{id}/close", ok: "admin", deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionOpenCampaign(t, e.a)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/close", body: map[string]any{"note": "chiusa dalla prova"},
					probe: demandRegressionCampaignProbe(e.a, id, demandRegressionCampaigns+"/"+id+"/baselines")}
			},
		},
		{
			route: "POST /api/v1/demand/campaigns/{id}/reopen", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionOpenCampaign(t, e.a)
				e.a.u("admin").do("POST", demandRegressionCampaigns+"/"+id+"/close", map[string]any{"note": "chiusa dalla prova"}, http.StatusOK)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/reopen", body: map[string]any{"reason": "riaperta dalla prova"},
					probe: demandRegressionCampaignProbe(e.a, id)}
			},
		},
		{
			route: "POST /api/v1/demand/campaigns/{id}/approval", ok: "admin", deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionOpenCampaign(t, e.a)
				ref := demandRegressionLiveRequest(e.a)
				e.a.u("pf").do("PATCH", "/api/v1/demand/requests/"+ref, map[string]any{"estimate_low_cents": 1_000_000, "estimate_high_cents": 1_000_000}, http.StatusNoContent)
				e.a.u("pf").do("POST", demandRegressionCampaigns+"/"+id+"/candidates", map[string]any{"refs": []string{ref}}, http.StatusOK)
				e.a.u("admin").do("POST", demandRegressionCampaigns+"/"+id+"/close", map[string]any{"note": "chiusa dalla prova"}, http.StatusOK)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/approval", body: map[string]any{"decider": "self"},
					probe: demandRegressionCampaignProbe(e.a, id)}
			},
		},
		{
			route: "POST /api/v1/demand/campaigns/{id}/baseline", ok: gov, deny: "editor", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				id := demandRegressionOpenCampaign(t, e.a)
				return demandRegressionTarget{path: demandRegressionCampaigns + "/" + id + "/baseline", okAt: http.StatusCreated, body: map[string]any{"note": "baseline della prova"},
					probe: demandRegressionCampaignProbe(e.a, id, demandRegressionCampaigns+"/"+id+"/baselines")}
			},
		},
	}
}

func TestRegressionDemandCampaignsAllowed(t *testing.T) {
	demandRegressionRunAllowed(t, demandRegressionCampaignCases())
}

func TestRegressionDemandCampaignsDenied(t *testing.T) {
	demandRegressionRunDenied(t, demandRegressionCampaignCases())
}

func TestRegressionDemandCampaignsIsolated(t *testing.T) {
	demandRegressionRunIsolated(t, demandRegressionCampaignCases())
}
