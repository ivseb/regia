//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// Con la graduatoria ristretta a un'area la posizione scelta è quella che si legge a schermo: la richiesta finisce
// accanto alle vicine viste, anche nella graduatoria completa, e le altre richieste restano nel loro ordine.
func TestPortfolioMoveInScopedRanking(t *testing.T) {
	e := newSGEnv(t, "scopedmove")
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	pmo := e.member("pmo", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"PMO"}})
	unit := func(name string) string {
		return admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "division"}, http.StatusCreated)["id"].(string)
	}
	units := map[string]string{"A": unit("Divisione A"), "B": unit("Divisione B")}
	names := map[string]string{} // chiave della richiesta → titolo breve
	keys := map[string]string{}
	// Senza punteggio l'ordine automatico è quello di creazione. L'iniziale del titolo dice la divisione.
	for _, name := range []string{"BM", "B1", "B2", "A1", "B3", "A2", "B4", "A3"} {
		body := map[string]any{"title": name, "sponsor_id": admin.member, "requesting_unit_id": units[name[:1]]}
		if name == "BM" {
			body["is_mandatory"], body["driver"], body["regulatory_deadline"] = true, "regulatory", "2027-03-31"
		}
		r := pmo.do("POST", "/api/v1/demand/requests", body, http.StatusCreated)
		pmo.do("POST", "/api/v1/elements/"+r["id"].(string)+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
		keys[name] = r["key"].(string)
		names[keys[name]] = name
	}
	order := func(query string) string {
		var out []string
		for _, it := range pmo.do("GET", "/api/v1/portfolio/ranking"+query, nil, http.StatusOK)["items"].([]any) {
			out = append(out, names[it.(map[string]any)["key"].(string)])
		}
		return strings.Join(out, " ")
	}
	check := func(when, all, a, b string) {
		t.Helper()
		for _, c := range []struct{ list, got, want string }{
			{"completa", order(""), all},
			{"divisione A", order("?unit=" + units["A"]), a},
			{"divisione B", order("?unit=" + units["B"]), b},
		} {
			if c.got != c.want {
				t.Errorf("%s, graduatoria %s: %s; attesa %s", when, c.list, c.got, c.want)
			}
		}
	}
	move := func(name, area string, position any, status int) map[string]any {
		t.Helper()
		query := ""
		if area != "" {
			query = "?unit=" + units[area]
		}
		return admin.do("PUT", "/api/v1/portfolio/ranking/"+keys[name]+query, map[string]any{"position": position, "reason": "Deciso in comitato"}, status)
	}
	check("all'inizio", "BM B1 B2 A1 B3 A2 B4 A3", "A1 A2 A3", "BM B1 B2 B3 B4")

	// Verso l'alto: seconda nella lista di A, subito prima di chi occupava quel posto.
	move("A3", "A", 2, http.StatusOK)
	check("A3 al secondo posto di A", "BM B1 B2 A1 B3 A3 A2 B4", "A1 A3 A2", "BM B1 B2 B3 B4")
	// Verso il basso: ultima nella lista di A, subito dopo chi occupava quel posto.
	move("A1", "A", 3, http.StatusOK)
	check("A1 in fondo ad A", "BM B1 B2 B3 A3 A2 A1 B4", "A3 A2 A1", "BM B1 B2 B3 B4")
	// L'obbligo normativo è di un'altra divisione: nella lista di A il primo posto è libero.
	move("A2", "A", 1, http.StatusOK)
	check("A2 in testa ad A", "BM B1 B2 B3 A2 A3 A1 B4", "A2 A3 A1", "BM B1 B2 B3 B4")
	// Nella lista di B il primo posto è dell'obbligo, e il messaggio usa i numeri di quella lista.
	if p := move("B4", "B", 1, http.StatusUnprocessableEntity); p["code"] != "validation.portfolio.position_first_available" {
		t.Errorf("obbligo in testa nella divisione B: %v", p)
	}
	// Una richiesta di B passa sopra le posizioni già forzate di A, che non cambiano ordine.
	move("B4", "B", 3, http.StatusOK)
	check("B4 al terzo posto di B", "BM B1 B4 B2 B3 A2 A3 A1", "A2 A3 A1", "BM B1 B4 B2 B3")
	// Senza filtro la posizione è quella della graduatoria completa.
	move("A1", "", 3, http.StatusOK)
	check("A1 al terzo posto di tutte", "BM B1 A1 B4 B2 B3 A2 A3", "A1 A2 A3", "BM B1 B4 B2 B3")
	// Una richiesta che non è nella lista ristretta non ha una posizione da cambiare lì.
	move("B1", "A", 1, http.StatusUnprocessableEntity)
	check("dopo la richiesta fuori lista", "BM B1 A1 B4 B2 B3 A2 A3", "A1 A2 A3", "BM B1 B4 B2 B3")
}
