//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/modules/demandproject"
	"regia/internal/platform/tenant"
)

// riapplica applica di nuovo il modello «Dal demand al progetto» all'organizzazione di prova.
func (e *dpEnv) riapplica() {
	e.t.Helper()
	ctx := context.Background()
	if err := tenant.Apply(ctx, needDB(e.t), e.slug, func(tx pgx.Tx, adminID string) error {
		_, err := api.ApplyModelFull(ctx, tx, adminID, demandproject.ModelKey)
		return err
	}); err != nil {
		e.t.Fatalf("riapplicazione del modello: %v", err)
	}
}

// Dopo l'ingresso in portafoglio la richiesta si cambia solo nel budget, se l'organizzazione ha scelto così (il
// modello «Dal demand al progetto» accende la scelta): contenuto e aree toccate sono rifiutati con il loro codice,
// il budget e la stima delle aree che ci sono restano, chi amministra passa d'ufficio. Spenta la scelta, tutto come prima.
func TestRichiestaFermaInPortafoglio(t *testing.T) {
	e := newDpEnv(t, "rfp")
	d := needDB(t)
	ctx := context.Background()
	admin, sponsor, membro := e.users["admin"], e.users["sponsor"], e.users["membro"]
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: e.slug, Email: "finanza@" + e.slug + ".test", Name: "Finanza",
		Password: testPassword, Roles: []string{"editor", "finance"}}); err != nil {
		t.Fatal(err)
	}
	finanza := login(t, e.srv.URL, "finanza@"+e.slug+".test", testPassword)
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	const frozen = "validation.demand.frozen"

	// Il modello accende la scelta; riapplicarlo dopo che l'organizzazione l'ha spenta non la riaccende (in fondo).
	if st := admin.do("GET", "/api/v1/demand/settings", nil, http.StatusOK); st["freeze_after_portfolio"] != true {
		t.Fatalf("il modello deve accendere la richiesta ferma in portafoglio: %v", st)
	}

	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": e.users["lead"].member}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome,team,criticita\nCRM,CRM clienti,Web,alta\nSITO,Sito pubblico,Web,media\nAPP,App mobile,Web,media\nINT,Intranet,Web,bassa\n"}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		apps[obj(a)["name"].(string)] = obj(a)["id"].(string)
	}
	unit := admin.do("POST", "/api/v1/org-units", map[string]any{"name": "Filiali", "kind": "business_unit"}, http.StatusCreated)
	br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Apertura conto online", "description": "I clienti aprono il conto solo in filiale.",
		"sponsor_id": sponsor.member, "requesting_unit_id": unit["id"], "estimate_high_cents": 500_000,
		"fields": map[string]any{"obiettivi": "- Aprire il conto in due giorni", "requisiti_business": "- Identificazione a distanza", "benefici_attesi": "Meno code in filiale",
			"perimetro_vincoli": "Solo persone fisiche"}}, http.StatusCreated)
	id, key := br["id"].(string), br["key"].(string)
	move := func(u *user, ref, to, comment string, status int) map[string]any {
		t.Helper()
		return u.do("POST", "/api/v1/elements/"+ref+"/transitions", map[string]any{"to": to, "comment": comment}, status)
	}
	describe := func(u *user, text string) rawResp {
		t.Helper()
		v := obj(admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"])["version"]
		return u.doRaw("PATCH", "/api/v1/elements/"+id, map[string]any{"version": v, "body_text": text})
	}
	impact := func(u *user, app string) rawResp {
		t.Helper()
		return u.doRaw("POST", "/api/v1/demand/requests/"+key+"/impacts", map[string]any{"application_id": apps[app], "change_kind": "change"})
	}
	impactID := func(r rawResp) string {
		t.Helper()
		var m map[string]any
		if r.status != http.StatusCreated || json.Unmarshal([]byte(r.body), &m) != nil {
			t.Fatalf("l'area toccata non è nata: %d %s", r.status, r.body)
		}
		return m["id"].(string)
	}
	move(admin, id, "Candidata", "", http.StatusOK)
	move(admin, id, "In messa a punto", "", http.StatusOK)

	// --- Prima del portafoglio si modifica ------------------------------------------------------------
	if r := describe(membro, "I clienti aprono il conto solo in filiale, e ci mettono una settimana."); r.status != http.StatusOK {
		t.Fatalf("prima del portafoglio la descrizione si cambia: %d %s", r.status, r.body)
	}
	if r := membro.doRaw("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"driver": "efficiency"}); r.status != http.StatusNoContent {
		t.Fatalf("prima del portafoglio i dati della domanda si cambiano: %d %s", r.status, r.body)
	}
	im1 := impactID(impact(admin, "CRM clienti"))
	im2 := impactID(impact(membro, "Sito pubblico")) // chi la apre ne è l'analista: più sotto prova ad annullarla
	if det := membro.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK); det["frozen"] == true {
		t.Fatalf("prima del portafoglio la richiesta non è ferma: %v", det["frozen"])
	}
	move(admin, im1, "In analisi", "", http.StatusOK)
	admin.do("PATCH", "/api/v1/impacts/"+im1, map[string]any{"estimate_effort_days": 12, "estimate_cost_cents": 500_000}, http.StatusOK)
	move(admin, im1, "Stimato", "", http.StatusOK)
	budgetApprovato(t, id)
	admin.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"period_from": "2027-Q1", "period_to": "2027-Q3"}, http.StatusNoContent)
	move(admin, id, "Verifica del budget", "", http.StatusOK)
	inbox := sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any)
	if len(inbox) != 1 {
		t.Fatalf("l'approvazione della verifica del budget è dello sponsor: %v", inbox)
	}
	sponsor.do("POST", "/api/v1/approvals/steps/"+obj(inbox[0])["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	if s := state(t, admin, key); s != "In portafoglio" {
		t.Fatalf("stato dopo l'approvazione: %s", s)
	}

	// --- In portafoglio: contenuto e aree toccate fermi -----------------------------------------------
	refused := func(what string, r rawResp) {
		t.Helper()
		if r.status != http.StatusUnprocessableEntity || codiceErrore(r) != frozen {
			t.Fatalf("%s in portafoglio va rifiutata con %s: %d %s", what, frozen, r.status, r.body)
		}
	}
	r := describe(membro, "Un altro bisogno")
	refused("la descrizione", r)
	if !strings.Contains(r.body, "si cambia solo il budget") || !strings.Contains(r.body, "change request del progetto") {
		t.Fatalf("il rifiuto dice cosa si può fare: %s", r.body)
	}
	refused("la modifica dei dati della domanda", membro.doRaw("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"driver": "strategic"}))
	refused("una nuova area toccata", impact(membro, "App mobile"))
	refused("l'annullamento di un'area toccata", membro.doRaw("POST", "/api/v1/elements/"+im2+"/transitions", map[string]any{"to": "Non necessario", "comment": "non serve"}))
	// La pagina lo sa prima: a chi non amministra il dettaglio dice che la richiesta è ferma; a chi amministra no.
	if det := membro.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK); det["frozen"] != true {
		t.Fatalf("il dettaglio deve dire che la richiesta è ferma: %v", det["frozen"])
	}
	if det := admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK); det["frozen"] == true {
		t.Fatal("chi amministra modifica d'ufficio: per lui la richiesta non è ferma")
	}
	// La stima delle aree che ci sono resta: serve al progetto.
	if r := membro.doRaw("PATCH", "/api/v1/impacts/"+im2, map[string]any{"estimate_effort_days": 5}); r.status != http.StatusOK {
		t.Fatalf("la stima di un'area toccata resta modificabile: %d %s", r.status, r.body)
	}
	// Il budget si cambia ancora: una revisione della versione approvata.
	var fy string
	if err := d.Owner.QueryRow(ctx, `select fiscal_year_id::text from budgets where element_id::text = $1 limit 1`, id).Scan(&fy); err != nil {
		t.Fatal(err)
	}
	if r := finanza.doRaw("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": fy, "kind": "revised"}); r.status != http.StatusCreated {
		t.Fatalf("il budget della richiesta in portafoglio si rivede: %d %s", r.status, r.body)
	}
	// Chi amministra passa, e la storia lo segna.
	if r := describe(admin, "Corretta d'ufficio"); r.status != http.StatusOK {
		t.Fatalf("chi amministra modifica anche in portafoglio: %d %s", r.status, r.body)
	}
	impactID(impact(admin, "App mobile"))
	if acts, _ := json.Marshal(admin.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)); !strings.Contains(string(acts), "element.edit_frozen") {
		t.Fatalf("la modifica d'ufficio deve restare nella storia: %s", acts)
	}

	// --- Spenta la scelta, tutto come prima -----------------------------------------------------------
	if st := admin.do("PUT", "/api/v1/demand/settings", map[string]any{"freeze_after_portfolio": false}, http.StatusOK); st["freeze_after_portfolio"] != false {
		t.Fatalf("la scelta si spegne: %v", st)
	}
	if r := describe(membro, "Di nuovo modificabile"); r.status != http.StatusOK {
		t.Fatalf("con la scelta spenta la descrizione si cambia: %d %s", r.status, r.body)
	}
	impactID(impact(membro, "Intranet"))
	if r := membro.doRaw("POST", "/api/v1/elements/"+im2+"/transitions", map[string]any{"to": "Non necessario", "comment": "non serve"}); r.status != http.StatusOK {
		t.Fatalf("con la scelta spenta un'area toccata si annulla: %d %s", r.status, r.body)
	}
	if det := membro.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK); det["frozen"] == true {
		t.Fatal("con la scelta spenta la richiesta non è ferma")
	}
	// Riapplicare il modello non riaccende ciò che l'organizzazione ha spento.
	e.riapplica()
	if st := admin.do("GET", "/api/v1/demand/settings", nil, http.StatusOK); st["freeze_after_portfolio"] != false {
		t.Fatalf("riapplicando il modello la scelta spenta resta spenta: %v", st)
	}
}
