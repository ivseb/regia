//go:build devtools

package itest

import (
	"net/http"
	"slices"
	"testing"
)

// openRequest crea una richiesta riservata con lo sponsor: chi non c'entra non la vede.
func openRequest(e *dpEnv) (id string, summary func(*user) map[string]any) {
	e.t.Helper()
	admin := e.users["admin"]
	id = admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Registro dei fornitori", "sponsor_id": e.users["sponsor"].member,
		"estimate_high_cents": 500_000}, http.StatusCreated)["id"].(string)
	admin.do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": true, "members": []string{e.users["membro"].member}}, http.StatusOK)
	return id, func(u *user) map[string]any {
		e.t.Helper()
		return u.do("GET", "/api/v1/elements/"+id+"/summary", nil, http.StatusOK)
	}
}

// missing è la riga di ciò che manca di quel tipo, o nil.
func missing(summary map[string]any, kind string) map[string]any {
	for _, v := range summary["missing"].([]any) {
		if m := v.(map[string]any); m["kind"] == kind {
			return m
		}
	}
	return nil
}

func TestOpenQuestionsStayUntilAnswered(t *testing.T) {
	e := newDpEnv(t, "openq")
	admin, membro, estraneo := e.users["admin"], e.users["membro"], e.users["estraneo"]
	id, summary := openRequest(e)
	list := "/api/v1/demand/requests/" + id + "/questions"
	ask := func(u *user, body map[string]any, want int) { t.Helper(); u.do("POST", list, body, want) }
	ask(admin, map[string]any{"question": " "}, http.StatusUnprocessableEntity)
	ask(admin, map[string]any{"question": "Chi tiene l'elenco?", "member_id": membro.member}, http.StatusNoContent)
	ask(admin, map[string]any{"question": "Quanti fornitori sono?", "who": "Ufficio acquisti"}, http.StatusNoContent)
	// La stessa domanda non si ripete.
	ask(admin, map[string]any{"question": "chi tiene l'elenco?"}, http.StatusNoContent)

	items := admin.do("GET", list, nil, http.StatusOK)["items"].([]any)
	if len(items) != 2 {
		t.Fatal(items)
	}
	if m := missing(summary(admin), "questions"); m == nil || m["count"].(float64) != 2 {
		t.Fatal(m)
	}
	if m := missing(summary(membro), "questions"); m == nil || m["mine"] != true {
		t.Fatal(m)
	}
	if !slices.ContainsFunc(membro.notes(), func(n map[string]any) bool {
		p, _ := n["payload"].(map[string]any)
		return p["event"] == "question_asked" && p["quote"] == "Chi tiene l'elenco?"
	}) {
		t.Fatal(membro.notes())
	}

	// Il punteggio lo dà il portafoglio: finché la richiesta è in bozza non manca.
	if m := missing(summary(admin), "score"); m != nil {
		t.Fatal(m)
	}

	// Chi non vede la richiesta non vede le domande, non le aggiunge e non risponde.
	estraneo.do("GET", list, nil, http.StatusNotFound)
	ask(estraneo, map[string]any{"question": "Posso?"}, http.StatusNotFound)
	one := "/api/v1/demand/questions/" + rowWith(items, "question", "Chi tiene l'elenco?")["id"].(string)
	estraneo.do("PUT", one+"/answer", map[string]any{"answer": "Io"}, http.StatusNotFound)
	estraneo.do("DELETE", one, nil, http.StatusNotFound)

	membro.do("PUT", one+"/answer", map[string]any{"answer": "L'ufficio conformità"}, http.StatusNoContent)
	if m := missing(summary(admin), "questions"); m == nil || m["count"].(float64) != 1 {
		t.Fatal(m)
	}
	got := rowWith(admin.do("GET", list, nil, http.StatusOK)["items"], "question", "Chi tiene l'elenco?")
	if got["answer"] != "L'ufficio conformità" || got["answered_by"] != "Membro" {
		t.Fatal(got)
	}
	// Una risposta vuota riapre la domanda.
	admin.do("PUT", one+"/answer", map[string]any{"answer": ""}, http.StatusNoContent)
	if m := missing(summary(admin), "questions"); m["count"].(float64) != 2 {
		t.Fatal(m)
	}
	admin.do("DELETE", one, nil, http.StatusNoContent)
	if n := len(admin.do("GET", list, nil, http.StatusOK)["items"].([]any)); n != 1 {
		t.Fatal(n)
	}
}

// TestQuestionsWaitInTheToDoList: le domande affidate a una persona stanno fra le sue cose da fare, in una voce per
// richiesta, finché risponde; non quando la richiesta è in bozza, chiusa o non la può vedere.
func TestQuestionsWaitInTheToDoList(t *testing.T) {
	e := newDpEnv(t, "todoq")
	admin, membro, estraneo := e.users["admin"], e.users["membro"], e.users["estraneo"]
	id, _ := openRequest(e)
	list := "/api/v1/demand/requests/" + id + "/questions"
	todo := func(u *user) map[string]any {
		t.Helper()
		return rowWith(u.do("GET", "/api/v1/todo", nil, http.StatusOK)["requests"], "kind", "question_answer")
	}
	count := func(u *user) float64 {
		t.Helper()
		return u.do("GET", "/api/v1/todo/count", nil, http.StatusOK)["requests"].(float64)
	}
	path := func(u *user) map[string]any {
		t.Helper()
		return rowWith(u.do("GET", "/api/v1/elements/"+id+"/path", nil, http.StatusOK)["todo"], "kind", "answer_questions")
	}
	set := func(sql string) {
		t.Helper()
		if _, err := testDB.Owner.Exec(t.Context(), sql, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []map[string]any{
		{"question": "Chi tiene l'elenco?", "member_id": membro.member},
		{"question": "Ogni quanto si aggiorna?", "member_id": membro.member},
		{"question": "La vedi?", "member_id": estraneo.member},
		{"question": "Quanti fornitori sono?", "who": "Ufficio acquisti"},
	} {
		admin.do("POST", list, q, http.StatusNoContent)
	}
	set(`update elements set is_draft = true, number = null, draft_owner_id = (select id from members m where m.tenant_id = elements.tenant_id and m.display_name = 'Membro') where id = $1`)
	if it := todo(membro); it != nil {
		t.Fatalf("la richiesta in bozza non chiede niente: %v", it)
	}
	set(`update elements set is_draft = false, draft_owner_id = null, number = 4242 where id = $1`)

	it := todo(membro)
	if it == nil || it["id"] != id || it["title"] != "Registro dei fornitori" || it["key"] == "" || it["since"] == nil || count(membro) != 1 {
		t.Fatal(it, count(membro))
	}
	asked := it["questions"].([]any)
	if first := asked[0].(map[string]any); len(asked) != 2 || first["question"] != "Chi tiene l'elenco?" || first["by"] == nil {
		t.Fatal(asked)
	}
	if p := path(membro); p == nil || p["mine"] != true || p["count"].(float64) != 2 {
		t.Fatal(p)
	}
	// Chi ha fatto le domande non deve rispondere, e chi non vede la richiesta non ne sa niente.
	if todo(admin) != nil || path(admin) != nil || todo(estraneo) != nil || count(estraneo) != 0 {
		t.Fatal(todo(admin), path(admin), todo(estraneo))
	}

	answer := func(question, text string) {
		t.Helper()
		row := rowWith(admin.do("GET", list, nil, http.StatusOK)["items"], "question", question)
		membro.do("PUT", "/api/v1/demand/questions/"+row["id"].(string)+"/answer", map[string]any{"answer": text}, http.StatusNoContent)
	}
	answer("Chi tiene l'elenco?", "L'ufficio conformità")
	if p := path(membro); len(todo(membro)["questions"].([]any)) != 1 || p["detail"] != "Ogni quanto si aggiorna?" {
		t.Fatal(todo(membro), p)
	}
	set(`update elements set resolved_at = now() where id = $1`)
	if it := todo(membro); it != nil {
		t.Fatalf("la richiesta chiusa non chiede niente: %v", it)
	}
	set(`update elements set resolved_at = null where id = $1`)
	answer("Ogni quanto si aggiorna?", "Ogni mese")
	if todo(membro) != nil || path(membro) != nil || count(membro) != 0 {
		t.Fatal("dopo l'ultima risposta non resta niente da fare")
	}
}

func TestEstimateIsVerifiedByWhoKnowsTheWork(t *testing.T) {
	e := newDpEnv(t, "estcheck")
	admin, membro := e.users["admin"], e.users["membro"]
	id, summary := openRequest(e)
	url := "/api/v1/demand/requests/" + id + "/estimate-check"
	yes := map[string]any{"verified": true, "high_cents": 500_000}
	check := func() map[string]any { t.Helper(); return summary(admin)["estimate_check"].(map[string]any) }
	// Finché nessuno conosce il lavoro la verifica non è fra le cose che mancano.
	if missing(summary(admin), "estimate_check") != nil || check()["expected"] != true {
		t.Fatal(summary(admin))
	}
	// Vedere la richiesta non basta: serve il ruolo di chi conosce il lavoro.
	membro.do("PUT", url, yes, http.StatusForbidden)
	// Chi segue la richiesta trova quel ruolo fra quelli da assegnare, anche se il processo non lo cita.
	offered := false
	for _, r := range admin.do("GET", "/api/v1/elements/"+id+"/roles", nil, http.StatusOK)["roles"].([]any) {
		slot := r.(map[string]any)
		offered = offered || slot["key"] == "it_contact" && slot["can_edit"] == true
	}
	if !offered {
		t.Fatal("il ruolo che verifica la stima non si può assegnare dalla richiesta")
	}
	admin.do("PUT", "/api/v1/elements/"+id+"/stakeholders/it_contact", map[string]any{"member_id": membro.member}, http.StatusOK)
	if c := check(); c["who"] != "Membro" || missing(summary(membro), "estimate_check")["mine"] != true {
		t.Fatal(c)
	}
	// Se nel frattempo gli importi sono cambiati, si rileggono.
	membro.do("PUT", url, map[string]any{"verified": true, "high_cents": 400_000}, http.StatusConflict)
	membro.do("PUT", url, yes, http.StatusNoContent)
	if c := check(); c["verified"] != true || c["by"] != "Membro" || missing(summary(admin), "estimate_check") != nil {
		t.Fatal(c)
	}
	// Una stima nuova va riletta.
	admin.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_high_cents": 900_000}, http.StatusNoContent)
	if c := check(); c["verified"] != false {
		t.Fatal(c)
	}
	// Mentre la richiesta è ferma non si chiede niente; quando riprende sì.
	put := func(phase string) {
		t.Helper()
		if _, err := testDB.Owner.Exec(t.Context(), `update elements e set state_id = o.id from element_types t, options o
			where e.id = $1 and t.id = e.type_id and o.option_set_id = t.state_set_id and o.name = $2`, id, phase); err != nil {
			t.Fatal(err)
		}
	}
	put("Rimandata")
	if c := check(); c["expected"] != false || missing(summary(membro), "estimate_check") != nil {
		t.Fatalf("da ferma non si chiede la verifica: %v", c)
	}
	put("In messa a punto")
	if c := check(); c["expected"] != true {
		t.Fatalf("ripresa, la verifica si chiede di nuovo: %v", c)
	}
	// A budget deciso la verifica non si chiede più.
	if _, err := testDB.Owner.Exec(t.Context(), `insert into approval_requests (tenant_id, element_id, stage, subject, status, amount_cents, closed_at)
		select tenant_id, id, 'Approvazione', 'stage_gate', 'approved', 900000, now() from elements where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if c := check(); c["expected"] != false || missing(summary(membro), "estimate_check") != nil {
		t.Fatal(c)
	}
}
