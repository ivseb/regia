//go:build devtools

package itest

import "testing"

func TestPortfolioCacheIsolatesProgramReaders(t *testing.T) {
	e := newTracEnv(t)
	const path = "/api/v1/org/programs"
	program := e.admin.do("POST", path+"/configuration", map[string]any{
		"name": "Canali", "owner": e.pm.member, "mode": "restricted", "reason": "Pianificazione"}, 200)
	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo portale"}, 201)
	e.admin.do("POST", path+"/items", map[string]any{"ref": req["key"], "program": program["id"], "reason": "Assegnazione"}, 204)
	// Stesso ruolo e permessi, ma solo il responsabile può leggere il programma.
	// I due filtri equivalenti partono da chiavi distinte per provare entrambi gli ordini.
	for i, order := range [][]*user{{e.pm, e.ref2}, {e.ref2, e.pm}} {
		route := "/api/v1/dashboard/portfolio?from=" + []string{"2000-01-01", "2000-01-02"}[i]
		for _, reader := range order {
			want := float64(0)
			if reader == e.pm {
				want = 1
			}
			got := cObj(reader.do("GET", route, nil, 200)["total"])["count"]
			if got != want {
				t.Errorf("ordine %d, responsabile %t: conteggio %v, atteso %v", i, reader == e.pm, got, want)
			}
		}
	}
}
