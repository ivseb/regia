package itest

import (
	"net/http"
	"strings"
	"testing"
)

// Annullato il progetto, la richiesta non resta appesa: torna a chi governa la domanda nella fase «Progetto
// annullato», da cui si chiude oppure si rimette in portafoglio. Rientrando in portafoglio nasce un progetto nuovo;
// quello annullato resta tra i collegamenti della richiesta.
func TestProgettoAnnullatoLaRichiestaTornaAlDemand(t *testing.T) {
	e := newDpEnv(t, "pan")
	admin, sponsor, estraneo := e.users["admin"], e.users["sponsor"], e.users["estraneo"]
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	move := func(u *user, ref, to, comment string, status int) map[string]any {
		t.Helper()
		return u.do("POST", "/api/v1/elements/"+ref+"/transitions", map[string]any{"to": to, "comment": comment}, status)
	}
	inPortfolio := func(title string) (id, key string) {
		t.Helper()
		unit := admin.do("POST", "/api/v1/org-units", map[string]any{"name": "Unità " + title, "kind": "business_unit"}, http.StatusCreated)
		br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "description": "Un bisogno del business.",
			"sponsor_id": sponsor.member, "requesting_unit_id": unit["id"], "estimate_high_cents": 500_000,
			"fields": map[string]any{"obiettivi": "- Uno", "requisiti_business": "- Uno", "benefici_attesi": "Meno code", "perimetro_vincoli": "Nessuno"}}, http.StatusCreated)
		id, key = br["id"].(string), br["key"].(string)
		move(admin, id, "Candidata", "", http.StatusOK)
		move(admin, id, "In messa a punto", "", http.StatusOK)
		budgetApprovato(t, id)
		admin.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"period_from": "2027-Q1", "period_to": "2027-Q3"}, http.StatusNoContent)
		move(admin, id, "Verifica del budget", "", http.StatusOK)
		for _, it := range sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if obj(it)["element_key"] == key {
				sponsor.do("POST", "/api/v1/approvals/steps/"+obj(it)["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
			}
		}
		if s := state(t, admin, key); s != "In portafoglio" {
			t.Fatalf("%s dopo l'approvazione: %s", key, s)
		}
		return id, key
	}
	project := func(key string) map[string]any {
		t.Helper()
		return obj(admin.do("GET", "/api/v1/demand/requests/"+key+"/project", nil, http.StatusOK)["project"])
	}

	// --- Il progetto annullato riporta la richiesta a chi governa la domanda -------------------------------
	id, key := inPortfolio("Apertura conto online")
	p1 := project(key)
	if p1["key"] == nil {
		t.Fatalf("dall'ingresso in portafoglio nasce il progetto: %v", p1)
	}
	// Finché il progetto è aperto il passaggio a mano non esiste.
	move(admin, id, "Progetto annullato", "ci provo", http.StatusUnprocessableEntity)
	move(admin, p1["id"].(string), "Annullato", "Il fornitore si è ritirato", http.StatusOK)
	if s := state(t, admin, key); s != "Progetto annullato" {
		t.Fatalf("annullato il progetto la richiesta torna a chi governa la domanda: %s", s)
	}
	// Non è più ferma: chi la governa la può rimettere a posto.
	if det := admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK); det["frozen"] == true {
		t.Fatal("la richiesta col progetto annullato non è ferma")
	}
	// Chi governa la domanda la trova in «Da fare», con il progetto annullato; chi non c'entra no.
	todo := func(u *user) string {
		t.Helper()
		return jsonString(u.do("GET", "/api/v1/todo", nil, http.StatusOK)["requests"])
	}
	if got := todo(admin); !strings.Contains(got, `"project_cancelled"`) || !strings.Contains(got, key) || !strings.Contains(got, p1["key"].(string)) {
		t.Fatalf("la richiesta col progetto annullato è tra le cose da fare di chi governa la domanda: %s", got)
	}
	if got := todo(estraneo); strings.Contains(got, `"project_cancelled"`) {
		t.Fatalf("chi non ha un ruolo sulla richiesta non la trova tra le sue cose da fare: %s", got)
	}
	// I due passaggi sono di chi governa la domanda, con la motivazione.
	// La pagina della richiesta dice la stessa cosa: tocca a chi può decidere, e il progetto si presenta come annullato.
	if got := jsonString(admin.do("GET", "/api/v1/elements/"+key+"/percorso", nil, http.StatusOK)["todo"]); !strings.Contains(got, `"project_cancelled"`) {
		t.Fatalf("«Cosa faccio adesso» deve dire a chi governa la domanda di decidere: %s", got)
	}
	if rp := admin.do("GET", "/api/v1/demand/requests/"+key+"/project", nil, http.StatusOK); rp["cancelled"] != true {
		t.Fatalf("il progetto della richiesta deve risultare annullato: %v", rp)
	}
	move(estraneo, id, "Chiusa", "non mi serve", http.StatusForbidden)
	move(admin, id, "In portafoglio", "", http.StatusUnprocessableEntity)

	// --- Rimessa in portafoglio: nasce un progetto nuovo, quello annullato resta collegato -----------------
	move(admin, id, "In portafoglio", "Si riparte con un altro fornitore", http.StatusOK)
	p2 := project(key)
	if p2["key"] == nil || p2["key"] == p1["key"] {
		t.Fatalf("rientrando in portafoglio nasce un progetto nuovo: prima %v, ora %v", p1["key"], p2["key"])
	}
	if s := state(t, admin, p2["key"].(string)); s == "Annullato" {
		t.Fatalf("il progetto nuovo è aperto: %s", s)
	}
	linked := false
	links := admin.do("GET", "/api/v1/elements/"+key+"/links", nil, http.StatusOK)
	for _, it := range links["relations"].([]any) {
		linked = linked || obj(it)["key"] == p1["key"]
	}
	if !linked {
		t.Fatalf("il progetto annullato resta tra i collegamenti della richiesta: %s", jsonString(links))
	}
	// Annullato anche il secondo, la richiesta si chiude.
	move(admin, p2["id"].(string), "Annullato", "Non si fa più", http.StatusOK)
	if s := state(t, admin, key); s != "Progetto annullato" {
		t.Fatalf("anche il secondo annullamento riporta la richiesta: %s", s)
	}
	move(admin, id, "Chiusa", "Il bisogno non c'è più", http.StatusOK)
	if got := todo(admin); strings.Contains(got, `"project_cancelled"`) {
		t.Fatalf("chiusa la richiesta la voce esce da «Da fare»: %s", got)
	}
	if s := state(t, admin, key); s != "Chiusa" {
		t.Fatalf("la richiesta chiusa da chi governa la domanda: %s", s)
	}
}
