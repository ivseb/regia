//go:build devtools

package itest

import (
	"context"
	"testing"
)

func TestPlanTimeRequiresMatchingTeam(t *testing.T) {
	e := newTracEnv(t)
	worker := e.ref2
	other := e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Mobile"}, 201)["id"].(string)
	own := teamOf(t, e, "WEB")
	e.admin.do("PUT", "/api/v1/work/teams/"+own+"/members", map[string]any{"member_id": worker.member}, 200)
	project := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Canali", "template": "mixed", "no_phases": true}, 201)
	item := func(team string) string {
		wp := e.admin.do("POST", "/api/v1/projects/"+project["key"].(string)+"/items", map[string]any{
			"title": "Canale " + team, "kind": "work_package", "delivery_mode": "agile", "team_id": team, "start": "2031-03-03", "end": "2031-03-28"}, 201)
		return wp["key"].(string)
	}
	mine, foreign := item(own), item(other)
	for route, field := range map[string]string{"me": "plan", "timesheet": "projects"} {
		rows := cList(worker.do("GET", "/api/v1/work/"+route, nil, 200)[field])
		if len(rows) != 1 || cObj(rows[0])["key"] != mine {
			t.Errorf("%s: attesa solo %s, ottenute %d voci", route, mine, len(rows))
		}
	}
	log := func(key string) rawResp {
		return worker.doRaw("POST", "/api/v1/work/elements/"+key+"/time", map[string]any{"duration": "1h"})
	}
	if r := log(mine); r.status != 201 {
		t.Fatalf("team della persona: %d", r.status)
	}
	if r := log(foreign); r.status != 403 {
		t.Errorf("team estraneo: %d", r.status)
	}
	var count int
	err := testDB.Owner.QueryRow(context.Background(), `select count(*) from work_logs l join elements e on e.id=l.element_id and e.tenant_id=l.tenant_id where e.tenant_id=$1 and e.ref=$2`, e.tenantID, foreign).Scan(&count)
	if err != nil || count != 0 {
		t.Fatalf("registrazioni estranee: %d, %v", count, err)
	}
}
