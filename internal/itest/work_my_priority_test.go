//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// «Il mio lavoro» dice quanto pesa la priorità senza passare dal suo nome, che ogni organizzazione può cambiare.
func TestMyWorkTellsHowUrgentThePriorityIs(t *testing.T) {
	e := newOndata3bEnv(t, nil)
	admin := e.users["admin"]
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	const sp = "/api/v1/work/spaces/WEB"
	priorities := asList(admin.do("GET", sp+"/board", nil, http.StatusOK)["priorities"])
	if len(priorities) != 4 {
		t.Fatalf("priorità di partenza: %v", priorities)
	}
	want := map[string]any{}
	for i, p := range priorities {
		it := admin.do("POST", sp+"/items", map[string]any{"type": "task", "title": "Voce", "assignee_id": admin.member,
			"fields": map[string]any{"priorita": asObj(p)["id"]}}, http.StatusCreated)
		want[it["key"].(string)] = 1 - float64(i)/3
	}
	mine := asList(admin.do("GET", "/api/v1/work/me", nil, http.StatusOK)["items"])
	if len(mine) != 4 {
		t.Fatalf("il mio lavoro: %v", mine)
	}
	for _, m := range mine {
		got, _ := asObj(m)["priority_urgency"].(float64)
		if d := got - want[asObj(m)["key"].(string)].(float64); d > 0.001 || d < -0.001 {
			t.Errorf("%v (%v): urgenza %v, attesa %v", asObj(m)["key"], asObj(m)["priority"], got, want[asObj(m)["key"].(string)])
		}
	}
}
