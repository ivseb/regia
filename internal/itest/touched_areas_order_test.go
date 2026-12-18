//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// Le aree toccate fanno da deliverable della richiesta: chi può modificarle le mette in ordine di priorità, l'elenco
// esce in quell'ordine con il posto di ognuna, e l'ordine passa alle parti del progetto che ne nascono. Chi non può
// modificare le aree non le ordina; in portafoglio l'ordine è fermo come le aree, e chi amministra passa d'ufficio.
func TestOrdineDelleAreeToccate(t *testing.T) {
	e := newDpEnv(t, "aor")
	d := needDB(t)
	ctx := context.Background()
	admin, sponsor, membro := e.users["admin"], e.users["sponsor"], e.users["membro"]
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: e.slug, Email: "lettore@" + e.slug + ".test", Name: "Lettore",
		Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		t.Fatal(err)
	}
	lettore := login(t, e.srv.URL, "lettore@"+e.slug+".test", testPassword)
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": e.users["lead"].member}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome,team,criticita\nCRM,CRM clienti,Web,alta\nSITO,Sito pubblico,Web,media\nAPP,App mobile,Web,media\nINT,Intranet,Web,bassa\nPOR,Portale fornitori,Web,bassa\n"}, http.StatusOK)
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
	area := func(u *user, app string) string {
		t.Helper()
		return u.do("POST", "/api/v1/demand/requests/"+key+"/impacts", map[string]any{"application_id": apps[app], "change_kind": "change"}, http.StatusCreated)["id"].(string)
	}
	order := func(u *user, ids ...string) rawResp {
		t.Helper()
		return u.doRaw("PUT", "/api/v1/demand/requests/"+key+"/impacts/order", map[string]any{"ids": ids})
	}
	// listed: le aree come le dà l'elenco, «applicazione=posto» («-» senza posto), nell'ordine in cui escono.
	listed := func(an map[string]any) string {
		t.Helper()
		out := []string{}
		for _, i := range an["impacts"].([]any) {
			p := "-"
			if v, ok := obj(i)["priority"].(float64); ok {
				p = fmt.Sprint(int(v))
			}
			out = append(out, obj(i)["application"].(string)+"="+p)
		}
		return strings.Join(out, ", ")
	}
	analysis := func(u *user) map[string]any {
		t.Helper()
		return u.do("GET", "/api/v1/demand/requests/"+key+"/analysis", nil, http.StatusOK)
	}
	want := func(what, got, exp string) {
		t.Helper()
		if got != exp {
			t.Fatalf("%s:\n  ho      %s\n  atteso  %s", what, got, exp)
		}
	}
	refused := func(what string, r rawResp, code string) {
		t.Helper()
		if r.status != http.StatusUnprocessableEntity || codiceErrore(r) != code {
			t.Fatalf("%s va rifiutato con %s: %d %s", what, code, r.status, r.body)
		}
	}
	move(admin, id, "Candidata", "", http.StatusOK)
	move(admin, id, "In messa a punto", "", http.StatusOK)

	// --- Senza ordine: le aree escono com'erano, nessuna ha un posto ----------------------------------
	crm, sito, app, intranet := area(admin, "CRM clienti"), area(membro, "Sito pubblico"), area(admin, "App mobile"), area(admin, "Intranet")
	want("le aree senza ordine", listed(analysis(membro)), "CRM clienti=-, Sito pubblico=-, App mobile=-, Intranet=-")

	// --- Chi non può modificare le aree non le ordina -------------------------------------------------
	if an := analysis(lettore); an["can_edit"] != false {
		t.Fatalf("chi legge soltanto non modifica le aree: %v", an["can_edit"])
	}
	if r := order(lettore, app, crm, sito, intranet); r.status != http.StatusForbidden {
		t.Fatalf("chi non può modificare le aree non le ordina: %d %s", r.status, r.body)
	}
	want("dopo il rifiuto nulla è cambiato", listed(analysis(membro)), "CRM clienti=-, Sito pubblico=-, App mobile=-, Intranet=-")

	// --- L'ordine dato: l'elenco esce in ordine, ogni area col suo posto ------------------------------
	refused("un ordine vuoto", order(membro), "validation.required")
	refused("un'area di un'altra richiesta", order(membro, app, "00000000-0000-0000-0000-000000000000"), "validation.architecture.depends_on_unknown")
	refused("la stessa area due volte", order(membro, app, crm, app), "validation.duplicate")
	// Intranet manca dall'elenco: resta in coda, dopo quelle indicate.
	r := order(membro, app, crm, sito)
	if r.status != http.StatusOK {
		t.Fatalf("chi modifica le aree le ordina: %d %s", r.status, r.body)
	}
	var back map[string]any
	if err := json.Unmarshal([]byte(r.body), &back); err != nil {
		t.Fatal(err)
	}
	const first = "App mobile=1, CRM clienti=2, Sito pubblico=3, Intranet=4"
	want("la risposta del riordino", listed(back), first)
	want("l'elenco in ordine", listed(analysis(lettore)), first)
	if im := admin.do("GET", "/api/v1/elements/"+crm, nil, http.StatusOK); obj(im["impact"])["priority"] != float64(2) {
		t.Fatalf("la scheda dell'area porta il suo posto: %v", obj(im["impact"])["priority"])
	}
	if acts, _ := json.Marshal(membro.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)); !strings.Contains(string(acts), `"reordered"`) || !strings.Contains(string(acts), "App mobile") {
		t.Fatalf("il riordino resta nella storia della richiesta: %s", acts)
	}
	// Un'area annullata non occupa un posto: i numeri restano senza buchi e lei va in fondo.
	move(admin, sito, "Non necessario", "non serve", http.StatusOK)
	want("dopo l'annullamento di un'area", listed(analysis(membro)), "App mobile=1, CRM clienti=2, Intranet=3, Sito pubblico=-")
	// Un'area che nasce dopo prende l'ultimo posto.
	portale := area(membro, "Portale fornitori")
	want("un'area nuova va in coda", listed(analysis(membro)), "App mobile=1, CRM clienti=2, Intranet=3, Portale fornitori=4, Sito pubblico=-")
	if r := order(membro, intranet, app, crm, portale); r.status != http.StatusOK {
		t.Fatalf("l'ordine si cambia: %d %s", r.status, r.body)
	}
	const second = "Intranet=1, App mobile=2, CRM clienti=3, Portale fornitori=4, Sito pubblico=-"
	want("l'ordine cambiato", listed(analysis(membro)), second)
	// Anche il percorso della richiesta elenca le aree in ordine di priorità (senza quella annullata).
	inPath := []string{}
	for _, i := range membro.do("GET", "/api/v1/elements/"+key+"/path", nil, http.StatusOK)["impacts"].([]any) {
		inPath = append(inPath, obj(i)["application"].(string))
	}
	want("le aree nel percorso", strings.Join(inPath, ", "), "Intranet, App mobile, CRM clienti, Portale fornitori")

	// --- In portafoglio l'ordine è fermo come le aree; chi amministra passa d'ufficio -----------------
	move(admin, crm, "In analisi", "", http.StatusOK)
	admin.do("PATCH", "/api/v1/impacts/"+crm, map[string]any{"estimate_effort_days": 12, "estimate_cost_cents": 500_000}, http.StatusOK)
	move(admin, crm, "Stimato", "", http.StatusOK)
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
	refused("il riordino in portafoglio", order(membro, app, intranet, crm, portale), "validation.demand.frozen")
	want("dopo il rifiuto l'ordine è quello di prima", listed(analysis(membro)), second)

	// --- Le parti del progetto nascono nell'ordine di priorità e portano la priorità dell'area --------
	pr := obj(admin.do("GET", "/api/v1/demand/requests/"+key+"/project", nil, http.StatusOK)["project"])
	if pr == nil {
		t.Fatal("l'ingresso in portafoglio fa nascere il progetto")
	}
	pk := pr["key"].(string)
	// parts: le parti come le dà il quadro, «titolo=priorità», nell'ordine in cui sono nate.
	parts := func() (string, map[string]string) {
		t.Helper()
		out, keys := []string{}, map[string]string{}
		for _, p := range admin.do("GET", "/api/v1/projects/"+pk+"/parts", nil, http.StatusOK)["parts"].([]any) {
			v := "-"
			if n, ok := obj(p)["priority"].(float64); ok {
				v = fmt.Sprint(int(n))
			}
			out = append(out, obj(p)["title"].(string)+"="+v)
			keys[obj(p)["title"].(string)] = obj(p)["key"].(string)
		}
		return strings.Join(out, ", "), keys
	}
	got, wp := parts()
	want("le parti nate in ordine di priorità", got, "Intranet=1, App mobile=2, CRM clienti=3, Portale fornitori=4")
	if it := admin.do("GET", "/api/v1/plan-items/"+wp["App mobile"], nil, http.StatusOK); it["business_priority"] != float64(2) {
		t.Fatalf("la parte porta la priorità dell'area da cui nasce: %v", it["business_priority"])
	}
	// Una parte aggiunta a mano non nasce da un'area: non ha priorità.
	extra := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Formazione delle filiali"}, http.StatusCreated)
	if it := admin.do("GET", "/api/v1/plan-items/"+extra["key"].(string), nil, http.StatusOK); it["business_priority"] != nil {
		t.Fatalf("una parte che non nasce da un'area non ha priorità: %v", it["business_priority"])
	}

	// Chi amministra riordina anche in portafoglio, e la storia lo segna. La priorità delle parti si legge dall'area:
	// cambia con lei, senza riordinare il piano.
	if r := order(admin, crm, app, intranet, portale); r.status != http.StatusOK {
		t.Fatalf("chi amministra riordina anche in portafoglio: %d %s", r.status, r.body)
	}
	if acts, _ := json.Marshal(admin.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)); !strings.Contains(string(acts), "element.edit_frozen") {
		t.Fatalf("il riordino d'ufficio deve restare nella storia: %s", acts)
	}
	got, _ = parts()
	want("la priorità delle parti segue quella delle aree", got, "Intranet=3, App mobile=2, CRM clienti=1, Portale fornitori=4, Formazione delle filiali=-")
}
