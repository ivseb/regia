//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"
)

// Board e backlog filtrati: i numeri dello sprint restano quelli veri, il piano di rilascio filtra tutte le voci e non
// solo quelle già in vista, le corsie contano anche le card delle pagine dopo.
func TestBoardAndBacklogCountsFollowTheFilter(t *testing.T) {
	e := newOndata3bEnv(t, nil)
	admin := e.users["admin"]
	num := func(m any, field string) int {
		n, _ := asObj(m)[field].(float64)
		return int(n)
	}
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	const sp = "/api/v1/work/spaces/WEB"
	var keys []string
	for i := range 60 {
		it := admin.do("POST", sp+"/items", map[string]any{"type": "task", "title": fmt.Sprintf("Voce %03d", i)}, http.StatusCreated)
		keys = append(keys, it["key"].(string))
	}

	// La persona ha una sola card, e sta nella seconda pagina della colonna.
	admin.do("PUT", "/api/v1/work/elements/"+keys[55]+"/assignee", map[string]any{"member_id": admin.member}, http.StatusOK)
	lanes := map[string]int{}
	b := admin.do("GET", sp+"/board?sprint=all&swimlane=assignee", nil, http.StatusOK)
	for _, l := range asList(b["lanes"]) {
		lanes[asObj(l)["key"].(string)] = num(l, "count")
	}
	if len(asList(b["cards"])) != 50 || lanes[""] != 59 || lanes[admin.member] != 1 {
		t.Fatalf("corsie: %v con %d card", lanes, len(asList(b["cards"])))
	}

	// Due voci fra le ultime, mai nella prima pagina della board.
	d := admin.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "1.0.0", "space": "WEB"}, http.StatusCreated)
	plan := asObj(d["plan"])["id"].(string)
	admin.do("POST", "/api/v1/devsecops/scope", map[string]any{"action": "assign", "keys": keys[57:59], "plan": plan}, http.StatusOK)
	for filter, want := range map[string]int{plan: 2, "none": 58} {
		b := admin.do("GET", sp+"/board?sprint=all&release_plan="+filter, nil, http.StatusOK)
		if n := num(asList(b["columns"])[0], "count"); n != want || len(asList(b["cards"])) != min(want, 50) {
			t.Errorf("board con piano %s: colonna %d, card %d, attese %d", filter, n, len(asList(b["cards"])), want)
		}
		bl := admin.do("GET", sp+"/backlog?limit=1&release_plan="+filter, nil, http.StatusOK)
		if n := num(bl, "backlog_total"); n != want || len(asList(bl["items"])) != 1 {
			t.Errorf("backlog con piano %s: totale %d, attese %d", filter, n, want)
		}
	}
	admin.do("GET", sp+"/board?release_plan=00000000-0000-0000-0000-000000000000", nil, http.StatusUnprocessableEntity)

	// Lo sprint ha due voci aperte e il filtro ne mostra una sola.
	sprint := admin.do("POST", sp+"/sprints", map[string]any{"title": "Sprint 1", "start": time.Now().Format(time.DateOnly),
		"end": time.Now().AddDate(0, 0, 10).Format(time.DateOnly)}, http.StatusCreated)["key"].(string)
	for _, k := range keys[:2] {
		admin.do("PUT", "/api/v1/work/elements/"+k+"/sprint", map[string]any{"sprint": sprint}, http.StatusOK)
	}
	for _, query := range []string{"?q=" + url.QueryEscape("chiave: "+keys[0]), "?release_plan=" + plan} {
		bl := admin.do("GET", sp+"/backlog"+query, nil, http.StatusOK)
		s := asList(bl["sprints"])[0]
		if num(s, "items") != 2 || num(s, "items_open") != 2 || num(s, "items_done") != 0 {
			t.Errorf("lo sprint con %s conta %v", query, s)
		}
	}
}
