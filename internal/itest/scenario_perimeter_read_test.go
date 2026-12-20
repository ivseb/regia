//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// S2: il PM con un incarico su un altro reparto non apre la story di Pagamenti dall'indirizzo diretto
// (404), non la trova nella ricerca e non la conta nei totali degli elenchi dei team.
func TestScenarioOutsiderStoryHiddenFromCounts(t *testing.T) {
	e := newTracEnv(t)
	payments, claims := spUnit(t, e, "Reparto pagamenti", "department", "", ""), spUnit(t, e, "Reparto sinistri", "department", "", "")
	core, key := teamStory(t, e, "Core", payments, "Bonifico istantaneo")
	pm := unitMember(t, e, "paola")
	spGrant(t, e, pm.member, claims, "editor")

	if got := spOpen(t, e.admin, core); got != 1 {
		t.Fatalf("chi amministra conta %v story aperte in Core, attesa 1", got)
	}
	pm.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	if body := pm.doRaw("GET", "/api/v1/elements?q=bonifico", nil).body; strings.Contains(body, key) {
		t.Fatalf("la ricerca mostra la story di un altro reparto: %s", body)
	}
	if got := spOpen(t, pm, core); got > 0 {
		t.Fatalf("il totale delle story aperte di Core include %v story fuori dal perimetro del PM", got)
	}
	if body := pm.doRaw("GET", "/api/v1/work/spaces/"+core+"/backlog", nil).body; strings.Contains(body, key) {
		t.Fatalf("il backlog di un altro reparto mostra la story: %s", body)
	}
}

// Giulia pianifica il team Mobile con un ruolo che modifica gli elementi e ordina il backlog di Mobile
// con il Coordinamento; ordina il backlog di Web solo con il compito «Ordinamento del backlog», che non
// le fa pianificare né modificare. Tolto l'ordinamento al Coordinamento, Mobile non lo ordina più ma
// lo pianifica ancora: i due poteri sono separati, e ogni rifiuto ha il suo motivo.
func TestScenarioPlanningAndRankingDoNotAdd(t *testing.T) {
	e := newTracEnv(t)
	dept := spUnit(t, e, "Reparto canali", "department", "", "")
	mobile, mobileKey := teamStory(t, e, "Mobile", dept, "Accesso biometrico")
	// item crea una story: dà la chiave e l'identificativo (che l'ordinamento vuole come riferimento).
	item := func(space, title string) (string, string) {
		out := e.admin.do("POST", "/api/v1/work/spaces/"+space+"/items", map[string]any{"type": "story", "title": title}, http.StatusCreated)
		return out["key"].(string), out["id"].(string)
	}
	_, mobileOther := item(mobile, "Altra story")
	const webSpace = "WEB"
	web, webID := item(webSpace, "Pagina iniziale")
	_, webOther := item(webSpace, "Pagina profilo")
	sprintBody := map[string]any{"title": "Sprint 1", "start": time.Now().Format(time.DateOnly), "end": time.Now().AddDate(0, 0, 14).Format(time.DateOnly)}
	mobileSprint := e.admin.do("POST", "/api/v1/work/spaces/"+mobile+"/sprints", sprintBody, http.StatusCreated)["key"].(string)
	webSprint := e.admin.do("POST", "/api/v1/work/spaces/"+webSpace+"/sprints", sprintBody, http.StatusCreated)["key"].(string)
	// Un ruolo d'unità che modifica gli elementi ma non li ordina.
	spExec(t, `insert into roles (tenant_id, key, name, permissions, scopes) values ($1, 'planner_only', 'Pianificatore', array['element.read','element.write'], '{unit}')`, e.tenantID)
	giulia := unitMember(t, e, "giulia")
	spGrant(t, e, giulia.member, teamOf(t, e, mobile), "planner_only")
	spGrant(t, e, giulia.member, teamOf(t, e, mobile), "unit_coordinate")
	spGrant(t, e, giulia.member, teamOf(t, e, webSpace), "unit_rank")

	rank := func(key, after string) rawResp {
		return giulia.doRaw("PUT", "/api/v1/work/elements/"+key+"/rank", map[string]any{"after": after})
	}
	plan := func(key, sprint string) rawResp {
		return giulia.doRaw("PUT", "/api/v1/work/elements/"+key+"/sprint", map[string]any{"sprint": sprint})
	}
	denied := func(what string, r rawResp) {
		t.Helper()
		if r.status != http.StatusForbidden || !strings.Contains(r.body, `"code":"auth.forbidden"`) {
			t.Fatalf("%s: atteso 403 auth.forbidden, ottenuto %d %s", what, r.status, r.body)
		}
	}

	// Mobile: pianifica e ordina.
	plan(mobileKey, mobileSprint).expect(t, http.StatusOK)
	rank(mobileKey, mobileOther).expect(t, http.StatusOK)
	// Web: ordina, ma non pianifica né modifica.
	rank(web, webOther).expect(t, http.StatusOK)
	denied("pianificare Web", plan(web, webSprint))
	denied("modificare Web", giulia.doRaw("PATCH", "/api/v1/elements/"+webID, map[string]any{"title": "Altro titolo", "version": 1}))
	// Il Coordinamento senza ordinamento: Mobile non si ordina più, si pianifica ancora.
	spExec(t, `update roles set permissions = '{element.read}' where tenant_id = $1 and key = 'unit_coordinate'`, e.tenantID)
	denied("ordinare Mobile senza ordinamento", rank(mobileKey, mobileOther))
	plan(mobileKey, mobileSprint).expect(t, http.StatusOK)
}

// Chi ordinava prima (editor sullo spazio, referente del team con il solo ruolo di lettura) continua a
// ordinare; chi ha un ruolo senza ordinamento no, e il lettore nemmeno.
func TestRankingKeepsWorkingForExistingRoles(t *testing.T) {
	e := newTracEnv(t)
	dept := spUnit(t, e, "Reparto canali", "department", "", "")
	mobile, first := teamStory(t, e, "Mobile", dept, "Accesso biometrico")
	second := e.admin.do("POST", "/api/v1/work/spaces/"+mobile+"/items", map[string]any{"type": "story", "title": "Seconda"}, http.StatusCreated)["id"].(string)
	team := teamOf(t, e, mobile)
	rank := func(u *user) rawResp {
		return u.doRaw("PUT", "/api/v1/work/elements/"+first+"/rank", map[string]any{"after": second})
	}

	editor := unitMember(t, e, "edoardo")
	spGrant(t, e, editor.member, team, "editor")
	rank(editor).expect(t, http.StatusOK)

	lead := unitMember(t, e, "rita")
	spExec(t, `update org_units set manager_id = $2 where id = $1`, team, lead.member)
	rank(lead).expect(t, http.StatusOK)

	reader := unitMember(t, e, "lorenzo")
	spGrant(t, e, reader.member, team, "unit_rank")
	rank(reader).expect(t, http.StatusOK)
	spExec(t, `update roles set permissions = '{element.read}' where tenant_id = $1 and key = 'unit_rank'`, e.tenantID)
	if r := rank(reader); r.status != http.StatusForbidden {
		t.Fatalf("senza ordinamento il compito non ordina: %d %s", r.status, r.body)
	}
}
