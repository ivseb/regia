package itest

import (
	"net/http"
	"strings"
	"testing"

	"regia/internal/modules/grc"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/risk"
)

// Fastidi di usabilità (terzo giro): «Aggiungi un ruolo…» propone i ruoli del tipo, non tutti quelli
// dell'organizzazione, e un nome compare una volta sola; chi può sollecitare o ritirare un'approvazione
// in attesa ha qualcosa da fare nel percorso; un blocco che nomina la fase d'arrivo si scrive una volta.

func TestRuoliPerTipoSenzaDoppioni(t *testing.T) {
	e := newRuoliEnv(t, "ruotip", risk.Provision, reviews.Provision, requirements.Provision, grc.Provision)
	u := e.users
	br := u["admin"].do("POST", "/api/v1/demand/requests", map[string]any{"title": "Archivio delle delibere", "sponsor_id": u["sponsor"].member}, http.StatusCreated)
	key := br["key"].(string)

	m := u["admin"].do("GET", "/api/v1/elements/"+key+"/roles", nil, http.StatusOK)
	names := []string{}
	for _, r := range m["roles"].([]any) {
		names = append(names, r.(map[string]any)["name"].(string))
	}
	for _, r := range m["others"].([]any) {
		names = append(names, r.(map[string]any)["name"].(string))
	}
	// I ruoli dei rischi, degli incidenti e delle deroghe non riguardano una richiesta.
	for _, no := range []string{"Titolare del rischio", "Responsabile dell'incidente", "Richiedente della deroga", "Responsabile del controllo"} {
		for _, n := range names {
			if n == no {
				t.Fatalf("«%s» proposto su una richiesta: %v", no, names)
			}
		}
	}
	// Ci sono quelli previsti per la richiesta.
	for _, yes := range []string{"Sponsor", "Referente di business", "Demand manager", "PMO"} {
		found := false
		for _, n := range names {
			found = found || n == yes
		}
		if !found {
			t.Fatalf("manca «%s» tra i ruoli della richiesta: %v", yes, names)
		}
	}
	// Un nome una volta sola (demand e conformità hanno entrambi un ruolo «Compliance»).
	seen := map[string]bool{}
	for _, n := range names {
		k := strings.ToLower(n)
		if seen[k] {
			t.Fatalf("«%s» compare due volte: %v", n, names)
		}
		seen[k] = true
	}
	if len(m["others"].([]any)) != 0 {
		t.Fatalf("una richiesta ha i suoi ruoli: niente «altri ruoli» dell'organizzazione, invece %v", m["others"])
	}

	// Un ruolo già assegnato resta, anche se il tipo non lo prevede: altrimenti se ne perderebbero i titolari.
	u["admin"].do("PUT", "/api/v1/elements/"+key+"/stakeholders/"+risk.RoleRiskOwner, map[string]any{"member_id": u["altro"].member, "reason": "prova"}, http.StatusOK)
	m = u["admin"].do("GET", "/api/v1/elements/"+key+"/roles", nil, http.StatusOK)
	if slotOf(m, risk.RoleRiskOwner) == nil || len(holders(m, risk.RoleRiskOwner)) != 1 {
		t.Fatalf("il ruolo assegnato non si vede più: %v", m["roles"])
	}
}

func TestPercorsoSollecitoApprovazione(t *testing.T) {
	e := newOndataEnv(t, "sollecito")
	key, id := e.request("Firma dei verbali", 4_000_000)
	budgetApprovato(t, id)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione", "comment": "pronta per lo sponsor"}, http.StatusOK)

	todo := func(u *user) []map[string]any {
		t.Helper()
		out := []map[string]any{}
		for _, x := range u.do("GET", "/api/v1/elements/"+key+"/percorso", nil, http.StatusOK)["todo"].([]any) {
			out = append(out, x.(map[string]any))
		}
		return out
	}
	kinds := func(items []map[string]any) []string {
		out := []string{}
		for _, x := range items {
			out = append(out, x["kind"].(string))
		}
		return out
	}

	// Il demand manager (ha chiesto l'approvazione) può sollecitarla o ritirarla: è una cosa sua, che porta alle approvazioni.
	dm := todo(e.dm)
	var nudge map[string]any
	for _, x := range dm {
		if x["kind"] == "nudge_approval" {
			nudge = x
		}
		if x["kind"] == "wait_approval" || x["kind"] == "nothing" {
			t.Fatalf("il demand manager risulta solo in attesa: %v", kinds(dm))
		}
	}
	if nudge == nil || nudge["mine"] != true || nudge["tab"] != "approvazioni" || nudge["detail"] == "" {
		t.Fatalf("sollecito del demand manager: %v", dm)
	}
	// Il PMO può ritirarla anche lui.
	if k := kinds(todo(e.pmo)); !contains(k, "nudge_approval") {
		t.Fatalf("PMO: %v", k)
	}
	// Lo sponsor decide; chi legge soltanto aspetta.
	if k := kinds(todo(e.sponsor)); !contains(k, "decide") || contains(k, "nudge_approval") {
		t.Fatalf("sponsor: %v", k)
	}
	if k := kinds(todo(e.cur)); contains(k, "nudge_approval") || !contains(k, "wait_approval") {
		t.Fatalf("chi legge soltanto: %v", k)
	}
}

func TestBloccoScrittoUnaVolta(t *testing.T) {
	e := newOndataEnv(t, "blocco")
	r := e.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Registro dei fornitori", "sponsor_id": e.sponsor.member}, http.StatusCreated)
	id := r["id"].(string)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	sum := e.dm.do("GET", "/api/v1/elements/"+r["key"].(string)+"/summary", nil, http.StatusOK)
	for _, x := range sum["missing"].([]any) {
		a := x.(map[string]any)
		if a["kind"] != "blocked" {
			continue
		}
		detail, _ := a["detail"].(string)
		step, _ := a["step"].(string)
		// «per passare a «Triage» compila: …» si legge da solo: niente «Per «Prendi in carico»:» davanti.
		if strings.Contains(detail, "per passare a «") && step != "" {
			t.Fatalf("blocco con il passaggio ripetuto: step %q, motivo %q", step, detail)
		}
	}
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
