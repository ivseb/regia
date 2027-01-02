//go:build devtools

package itest

import (
	"net/http"
	"testing"
	"time"
)

// Le parti di progetto da accettare si vedono qualunque sia il periodo scelto; quelle già accettate lo seguono.
func TestIncomingWorkAlwaysListsPartsToAccept(t *testing.T) {
	e := newOndata3bEnv(t, nil)
	admin := e.users["admin"]
	team := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)["id"]
	project := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Portale", "template": "mixed"}, http.StatusCreated)["key"].(string)
	plan := admin.do("GET", "/api/v1/projects/"+project+"/plan", nil, http.StatusOK)
	phase := asObj(asList(plan["phases"])[0])["id"]
	day := func(weeks int) string { return time.Now().AddDate(0, 0, 7*weeks).Format(time.DateOnly) }
	part := func(title string, dates map[string]any, to ...string) string {
		in := map[string]any{"kind": "work_package", "title": title, "delivery_mode": "waterfall", "phase_id": phase, "team_id": team}
		for k, v := range dates {
			in[k] = v
		}
		it := admin.do("POST", "/api/v1/projects/"+project+"/items", in, http.StatusCreated)
		for _, state := range to {
			admin.do("POST", "/api/v1/elements/"+it["id"].(string)+"/transitions", map[string]any{"to": state, "comment": "Preparazione"}, http.StatusOK)
		}
		return it["key"].(string)
	}
	far := map[string]any{"start": day(30), "end": day(34)}
	proposed := part("Lontana da accettare", far, "Proposto")
	undated := part("Senza date da accettare", nil, "Proposto")
	accepted := part("Lontana accettata", far, "Proposto", "Accettato")

	listed := func(weeks string) map[string]bool {
		keys := map[string]bool{}
		for _, it := range asList(admin.do("GET", "/api/v1/projects/incoming?space=WEB&weeks="+weeks, nil, http.StatusOK)["items"]) {
			keys[asObj(it)["key"].(string)] = asObj(it)["proposed"] == true
		}
		return keys
	}
	near, year := listed("4"), listed("52")
	if !near[proposed] || !near[undated] || !year[proposed] || !year[undated] {
		t.Errorf("mancano parti da accettare: 4 settimane %v, 52 settimane %v", near, year)
	}
	if _, ok := near[accepted]; ok {
		t.Errorf("la parte accettata sta fuori dal periodo: %v", near)
	}
	if p, ok := year[accepted]; !ok || p {
		t.Errorf("la parte accettata sta nel periodo lungo e non è più da accettare: %v", year)
	}
}
