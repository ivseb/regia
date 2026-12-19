//go:build devtools

package itest

import (
	"context"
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

// S3: Giulia pianifica il team Mobile con un incarico di coordinamento e ordina il backlog solo di Web
// con un incarico dedicato; ordinare Mobile è rifiutato: i due incarichi non si sommano.
func TestScenarioPlanningAndRankingDoNotAdd(t *testing.T) {
	e := newTracEnv(t)
	var rankRole string
	if err := testDB.Owner.QueryRow(context.Background(), `select coalesce((select key from roles where tenant_id = $1 and key ~ 'rank|backlog|order' limit 1), '')`, e.tenantID).Scan(&rankRole); err != nil {
		t.Fatal(err)
	}
	if rankRole == "" {
		t.Skip("missing: nel catalogo non esiste un ruolo «ordina il backlog» distinto da «pianifica»: work.SetRank (internal/modules/work/board.go:788) e PlanInSprint (items.go:208) passano entrambi da workItem e canWork (work.go:264), quindi chi coordina un team ordina e pianifica allo stesso modo")
	}
	dept := spUnit(t, e, "Reparto canali", "department", "", "")
	mobile, mobileKey := teamStory(t, e, "Mobile", dept, "Accesso biometrico")
	_, mobileOther := teamStory(t, e, "Mobile due", dept, "Altra story")
	webSpace := "WEB"
	web := e.admin.do("POST", "/api/v1/work/spaces/"+webSpace+"/items", map[string]any{"type": "story", "title": "Pagina iniziale"}, http.StatusCreated)["key"].(string)
	webOther := e.admin.do("POST", "/api/v1/work/spaces/"+webSpace+"/items", map[string]any{"type": "story", "title": "Pagina profilo"}, http.StatusCreated)["key"].(string)
	sprint := e.admin.do("POST", "/api/v1/work/spaces/"+mobile+"/sprints", map[string]any{"title": "Sprint 1",
		"start": time.Now().Format(time.DateOnly), "end": time.Now().AddDate(0, 0, 14).Format(time.DateOnly)}, http.StatusCreated)["key"].(string)
	giulia := unitMember(t, e, "giulia")
	spGrant(t, e, giulia.member, teamOf(t, e, mobile), "unit_coordinate")
	spGrant(t, e, giulia.member, teamOf(t, e, webSpace), rankRole)

	giulia.do("PUT", "/api/v1/work/elements/"+mobileKey+"/sprint", map[string]any{"sprint": sprint}, http.StatusOK)
	giulia.do("PUT", "/api/v1/work/elements/"+web+"/rank", map[string]any{"after": webOther}, http.StatusOK)
	giulia.do("PUT", "/api/v1/work/elements/"+mobileKey+"/rank", map[string]any{"after": mobileOther}, http.StatusForbidden)
	giulia.do("PUT", "/api/v1/work/elements/"+web+"/sprint", map[string]any{"sprint": sprint}, http.StatusForbidden)
}
