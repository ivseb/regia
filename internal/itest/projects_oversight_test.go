//go:build devtools

package itest

import (
	"net/http"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/reviews"
	"regia/internal/platform/tenant"
)

// oversightEnv è un'organizzazione con un progetto in ritardo su una valutazione obbligatoria che ne ferma il passaggio.
type oversightEnv struct {
	*linksEnv
	project, review string
	next            string // la fase dopo la prima
}

func newOversightEnv(t *testing.T) *oversightEnv {
	e := &oversightEnv{linksEnv: newLinksEnv(t)}
	admin := e.admin
	e.tx(func(tx pgx.Tx) error { return reviews.ProvisionBase(t.Context(), tx, admin.member) })
	admin.do("PUT", "/api/v1/review-config/templates/q_short/draft", map[string]any{"definition": map[string]any{"name": "Breve",
		"sections": []any{map[string]any{"key": "g", "title": "Generale", "questions": []any{
			map[string]any{"key": "why", "label": "Perché?", "type": "text", "required": true}}}}}}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/templates/q_short/publish", map[string]any{}, http.StatusOK)
	unit := admin.do("POST", "/api/v1/org-units", map[string]any{"name": "Chi valuta", "kind": "department"}, http.StatusCreated)
	admin.do("POST", "/api/v1/review-config/types", map[string]any{"key": "short", "name": "Esame breve", "unit_id": unit["id"],
		"scope": "project", "template_key": "q_short", "compile_days": 5, "sla_days": 4}, http.StatusCreated)

	def := e.definition("project_standard")
	first := def["initial"].(string)
	phases := def["phases"].([]any)
	for _, x := range phases {
		// Un massimo anche sulle fasi finali, da cui non si esce: fra i tempi non devono comparire lo stesso.
		if ph := x.(map[string]any); ph["name"] == first || ph["category"] == "done" {
			ph["max_days"] = 10
		}
	}
	def["gates"] = append(def["gates"].([]any),
		map[string]any{"key": "exams", "name": "Gli esami sono chiusi", "condition": "-open_mandatory_project_assessments: >0", "message": "manca un esame", "warn": true})
	for _, x := range def["transitions"].([]any) {
		tr := x.(map[string]any)
		if slices.Contains(tr["from"].([]any), any(first)) && e.next == "" && tr["to"] == phases[1].(map[string]any)["name"] {
			gates, _ := tr["gates"].([]any)
			tr["gates"], e.next = append(gates, "exams"), tr["to"].(string)
		}
	}
	rules, _ := def["rules"].([]any)
	def["rules"] = append(rules, map[string]any{"key": "exam", "name": "Esame alla nascita", "on": "create",
		"actions": []any{map[string]any{"kind": "open_review", "ref": "short"}}})
	admin.do("PUT", "/api/v1/processes/project_standard/draft", map[string]any{"definition": def}, http.StatusOK)
	admin.do("POST", "/api/v1/processes/project_standard/publish", map[string]any{"notes": ""}, http.StatusOK)

	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Fermo da un esame", "template": "waterfall", "manager_id": e.users["pm"].member}, http.StatusCreated)
	e.project = pj["id"].(string)
	e.review = e.text(`select element_id::text from ext_review where project_id = $1`, e.project)
	return e
}

// age sposta indietro di n giorni la nascita del progetto e della valutazione, con le sue scadenze.
func (e *oversightEnv) age(days int) {
	e.t.Helper()
	db := needDB(e.t).Owner
	for _, q := range []string{
		`update elements set created_at = created_at - make_interval(days => $2) where id in ($1, (select element_id from ext_review where project_id = $1))`,
		`update ext_review set compile_due_on = compile_due_on - $2::int, due_on = due_on - $2::int, submitted_at = submitted_at - make_interval(days => $2) where project_id = $1`,
		`update activities set created_at = created_at - make_interval(days => $2) where element_id = $1`,
	} {
		if _, err := db.Exec(e.t.Context(), q, e.project, days); err != nil {
			e.t.Fatal(err)
		}
	}
}

func (e *oversightEnv) overview(who string) map[string]any {
	e.t.Helper()
	return e.users[who].do("GET", "/api/v1/projects/oversight", nil, http.StatusOK)
}

func first(t *testing.T, v any) map[string]any {
	t.Helper()
	l, _ := v.([]any)
	if len(l) != 1 {
		t.Fatalf("una voce sola: %v", jsonString(v))
	}
	return l[0].(map[string]any)
}

// Chi governa i progetti vede quale è fermo e per colpa di che cosa, con il nome solo quando c'è un ritardo; sollecita una
// volta al giorno; chi verifica legge e basta, gli altri non entrano.
func TestProjectsOversightWaits(t *testing.T) {
	e := newOversightEnv(t)
	boss := e.addPerson("boss", tenant.MemberInput{Roles: []string{"portfolio_manager"}})
	auditor := e.addPerson("rev", tenant.MemberInput{Roles: []string{"auditor"}})
	e.users["req"].do("GET", "/api/v1/projects/oversight", nil, http.StatusForbidden)
	e.users["pm"].do("GET", "/api/v1/projects/oversight/times", nil, http.StatusForbidden)

	o := e.overview("boss")
	p, w := first(t, o["projects"]), first(t, o["waits"])
	if p["state"] != "ok" || p["change"] != nil || p["next"] == nil || o["since"] != nil {
		t.Fatalf("appena nato è in regola: %s", jsonString(p))
	}
	if w["kind"] != "compile" || w["late"] != 0.0 || w["people"] != nil || w["coordinator"] != true || w["holds"] != e.next {
		t.Fatalf("il questionario aspetta chi coordina: %s", jsonString(w))
	}
	item := map[string]any{"kind": "compile", "id": e.review}
	boss.do("POST", "/api/v1/projects/oversight/remind", item, http.StatusUnprocessableEntity)
	auditor.do("POST", "/api/v1/projects/oversight/point", map[string]any{}, http.StatusForbidden)
	boss.do("POST", "/api/v1/projects/oversight/point", map[string]any{}, http.StatusNoContent)

	e.age(21)
	o = e.overview("boss")
	p, w = first(t, o["projects"]), first(t, o["waits"])
	if p["state"] != "stalled" || p["change"] != "new" || o["since"] == nil {
		t.Fatalf("ora è fermo: %s", jsonString(p))
	}
	if why := p["reasons"].([]any); why[0].(map[string]any)["code"] != "wait_compile" || why[1].(map[string]any)["code"] != "phase_over" {
		t.Fatalf("motivi: %s", jsonString(why))
	}
	if w["late"].(float64) < 5 || jsonString(w["people"]) != `["Pm"]` {
		t.Fatalf("in ritardo il nome si legge: %s", jsonString(w))
	}
	auditor.do("POST", "/api/v1/projects/oversight/remind", item, http.StatusForbidden)
	boss.do("POST", "/api/v1/projects/oversight/remind", item, http.StatusNoContent)
	boss.do("POST", "/api/v1/projects/oversight/remind", item, http.StatusUnprocessableEntity)
	key := e.text(`select ref::text from elements where id = $1`, e.review)
	if slaEvents(e.users["pm"], key)["chased"] != 1 {
		t.Fatalf("il sollecito arriva a chi compila: %v", slaEvents(e.users["pm"], key))
	}
	if w = first(t, e.overview("rev")["waits"]); w["reminded"] != true {
		t.Fatalf("chi verifica vede che è già stato sollecitato: %s", jsonString(w))
	}
}

// Chi passa con una valutazione aperta lascia un passo saltato con il motivo, che chi governa rilegge una volta; i conti
// della pagina e del percorso del singolo progetto sono gli stessi.
func TestProjectsOversightSkips(t *testing.T) {
	e := newOversightEnv(t)
	boss := e.addPerson("boss", tenant.MemberInput{Roles: []string{"portfolio_manager"}})
	e.admin.do("POST", "/api/v1/elements/"+e.project+"/transitions", map[string]any{"to": e.next, "comment": "scade per legge"}, http.StatusOK)

	o := e.overview("boss")
	p, k := first(t, o["projects"]), first(t, o["skips"])
	if k["kind"] != "passage" || k["what"] != e.next || k["reason"] != "scade per legge" || k["who"] == "" || k["read_at"] != nil {
		t.Fatalf("passo saltato: %s", jsonString(k))
	}
	if p["state"] != "at_risk" {
		t.Fatalf("partito con un esame aperto: %s", jsonString(p))
	}
	path := boss.do("GET", "/api/v1/projects/"+p["key"].(string)+"/followed-path", nil, http.StatusOK)
	if jsonString(path["counts"]) != jsonString(p["counts"]) || p["counts"].(map[string]any)["skipped"] != 1.0 {
		t.Fatalf("conti diversi: %s e %s", jsonString(path["counts"]), jsonString(p["counts"]))
	}
	group := path["groups"].([]any)[1].(map[string]any)
	if group["current"] != false || !slices.ContainsFunc(group["steps"].([]any), func(s any) bool {
		m := s.(map[string]any)
		return m["kind"] == "review" && m["status"] == "skipped" && m["reason"] == "scade per legge"
	}) {
		t.Fatalf("la valutazione risulta saltata nella fase lasciata: %s", jsonString(group))
	}
	item := map[string]any{"kind": "passage", "id": k["id"]}
	boss.do("POST", "/api/v1/projects/oversight/read", map[string]any{"kind": "passage", "id": "0"}, http.StatusNotFound)
	boss.do("POST", "/api/v1/projects/oversight/read", item, http.StatusNoContent)
	boss.do("POST", "/api/v1/projects/oversight/read", item, http.StatusNoContent)
	if k = first(t, e.overview("boss")["skips"]); k["read_at"] == nil {
		t.Fatalf("riletto: %s", jsonString(k))
	}
	if n := e.count(`select count(*) from audit_log where action = 'projects.oversight.read' and tenant_id = $1`, e.ten.TenantID); n != 1 {
		t.Fatalf("nel registro una volta sola: %d", n)
	}
}

// I tempi dei team non contano i giorni in cui aspettavano un chiarimento e non portano nomi di persone.
func TestProjectsOversightTimes(t *testing.T) {
	e := newOversightEnv(t)
	boss := e.addPerson("boss", tenant.MemberInput{Roles: []string{"portfolio_manager"}})
	e.age(28)
	if _, err := needDB(t).Owner.Exec(t.Context(), `update ext_review set stage = 'concluded', submitted_at = now() - interval '21 days', due_on = current_date - 7,
		decided_at = now() - interval '7 days', outcome = 'ok', outcome_label = 'Favorevole', outcome_polarity = 'positive', paused_days = 4 where element_id = $1`, e.review); err != nil {
		t.Fatal(err)
	}
	e.admin.do("POST", "/api/v1/elements/"+e.project+"/transitions", map[string]any{"to": e.next}, http.StatusOK)
	got := boss.do("GET", "/api/v1/projects/oversight/times", nil, http.StatusOK)
	teams := got["teams"].([]any)
	if len(teams) != 2 {
		t.Fatalf("un team e chi compila: %s", jsonString(teams))
	}
	team, own := teams[0].(map[string]any), teams[1].(map[string]any)
	if d := team["median"].(float64); team["team"] != "Chi valuta" || d < 4 || d > 6 || team["limit"] != 4.0 || team["in_time"] != 1.0 || team["type"] != "short" {
		t.Fatalf("dieci giorni meno quattro di chiarimenti: %s", jsonString(team))
	}
	if own["coordinator"] != true || own["limit"] != 5.0 || own["answers"] != 1.0 {
		t.Fatalf("chi compila: %s", jsonString(own))
	}
	phase := first(t, got["phases"]) // le altre non hanno un massimo e nessuno ne è uscito, l'ultima è finale
	if d, _ := phase["median"].(float64); d < 17 || phase["max_days"] != 10.0 {
		t.Fatalf("permanenza nella prima fase: %s", jsonString(phase))
	}
}
