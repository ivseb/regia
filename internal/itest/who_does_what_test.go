//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// «Chi fa cosa» (docs/development/who-does-what.md): copertura dei ruoli per l'amministratore, voce in «Da
// fare» e passo «Persone» di «Inizia da qui», «chi può farlo» per gli altri, code che senza nessuno con
// il permesso vanno all'amministratore, e la conformità che vede le campagne di revisione degli accessi.
func TestWhoDoesWhat(t *testing.T) {
	e := newAccEnv(t)

	duty := func(key string) map[string]any {
		t.Helper()
		for _, it := range cList(e.admin.do("GET", "/api/v1/admin/who-does-what", nil, http.StatusOK)["items"]) {
			if d := cObj(it); d["key"] == key {
				return d
			}
		}
		t.Fatalf("azione %q non trovata", key)
		return nil
	}
	names := func(d map[string]any) []string {
		out := []string{}
		for _, h := range cList(d["holders"]) {
			out = append(out, cObj(h)["name"].(string))
		}
		return out
	}
	gaps := func() int {
		return int(e.admin.do("GET", "/api/v1/admin/who-does-what", nil, http.StatusOK)["blocking_gaps"].(float64))
	}
	todoKinds := func(u *user) []map[string]any {
		out := []map[string]any{}
		for _, it := range cList(u.do("GET", "/api/v1/todo", nil, http.StatusOK)["checks"]) {
			out = append(out, cObj(it))
		}
		return out
	}

	// Solo l'amministratore: nessuno crea elementi e nessuno gestisce i rischi; i test sono spenti.
	if d := duty("element_write"); len(names(d)) != 0 || d["enabled"] != true {
		t.Fatalf("element_write con la sola amministratrice: %v", d)
	}
	if d := duty("testing_write"); d["enabled"] != false {
		t.Fatalf("i test sono spenti in un'organizzazione nuova: %v", d)
	}
	if d := duty("risk_admin"); len(cList(d["roles"])) == 0 {
		t.Fatalf("il ruolo Risk manager dà risk.admin: %v", d)
	}
	before := gaps()
	if before == 0 {
		t.Fatal("un'organizzazione con la sola amministratrice ha azioni scoperte")
	}
	if av := e.admin.do("GET", "/api/v1/setup", nil, http.StatusOK); int(av["role_gaps"].(float64)) != before {
		t.Fatalf("role_gaps di «Inizia da qui» = %v, «Chi fa cosa» = %d", av["role_gaps"], before)
	}
	if !slices.ContainsFunc(todoKinds(e.admin), func(m map[string]any) bool { return m["kind"] == "coverage" && m["note"] == fmt.Sprint(before) }) {
		t.Fatal("«Da fare» dell'amministratrice: manca la voce dei ruoli da assegnare")
	}

	// Un editor copre element_write; la conformità copre grc_admin.
	lead := e.createMember("lead", "editor")
	conf := e.createMember("conf", "compliance_officer")
	if got := names(duty("element_write")); !slices.Equal(got, []string{"Conf", "Lead"}) {
		t.Fatalf("element_write: %v", got)
	}
	if got := names(duty("grc_admin")); !slices.Equal(got, []string{"Conf"}) {
		t.Fatalf("grc_admin: %v", got)
	}
	if after := gaps(); after != before-2 {
		t.Fatalf("azioni scoperte: prima %d, dopo %d (attese %d)", before, after, before-2)
	}

	// Chi può farlo: chi lo ha (escluso chi chiede), il ruolo, chi lo concede.
	w := lead.do("GET", "/api/v1/who-can?perm=grc.admin", nil, http.StatusOK)
	if fmt.Sprint(w["holders"]) != "[Conf]" || !strings.Contains(fmt.Sprint(w["roles"]), "Compliance") || fmt.Sprint(w["grantors"]) != "[Amministratrice]" {
		t.Fatalf("chi può grc.admin: %v", w)
	}
	if w := conf.do("GET", "/api/v1/who-can?perm=grc.admin", nil, http.StatusOK); len(cList(w["holders"])) != 0 {
		t.Fatalf("chi chiede non si conta: %v", w)
	}
	if w := lead.do("GET", "/api/v1/who-can?perm=access.review", nil, http.StatusOK); len(cList(w["holders"])) != 0 || len(cList(w["roles"])) != 1 {
		t.Fatalf("nessuno gestisce le revisioni degli accessi: %v", w)
	}
	lead.do("GET", "/api/v1/who-can?perm=boh.boh", nil, http.StatusBadRequest)
	lead.do("GET", "/api/v1/who-can?perm=tenant.admin", nil, http.StatusBadRequest)
	lead.do("GET", "/api/v1/admin/who-does-what", nil, http.StatusForbidden)

	// Evidenza in bozza della conformità: la valida lei, l'amministratrice non la vede in «Da fare».
	ctl := conf.do("POST", "/api/v1/grc/controls", map[string]any{"title": "Revisione degli accessi privilegiati", "text": "Revisione semestrale.", "frequency": "semiannual"}, http.StatusCreated)
	ev := e.admin.do("POST", "/api/v1/grc/evidence", map[string]any{"controls": []string{ctl["key"].(string)}, "kind": "note", "title": "Verbale della revisione", "note": "Esito."}, http.StatusCreated)
	evidence := func(u *user) map[string]any {
		for _, it := range todoKinds(u) {
			if it["kind"] == "evidence" && it["key"] == ev["key"] {
				return it
			}
		}
		return nil
	}
	if it := evidence(conf); it == nil || it["fallback"] != nil {
		t.Fatalf("la conformità valida l'evidenza: %v", it)
	}
	if it := evidence(e.admin); it != nil {
		t.Fatalf("con una persona che valida, l'evidenza non va all'amministratrice: %v", it)
	}
	// La conformità perde il ruolo: nessuno valida più, l'evidenza va all'amministratrice (che però non
	// valida le sue: la crea un'altra persona).
	ev2 := conf.do("POST", "/api/v1/grc/evidence", map[string]any{"controls": []string{ctl["key"].(string)}, "kind": "note", "title": "Secondo verbale", "note": "Esito."}, http.StatusCreated)
	role := e.roleID("compliance_officer")
	e.admin.do("DELETE", "/api/v1/admin/role-assignments/"+roleAssignment(e.memberDetail(conf.member), role), nil, http.StatusNoContent)
	found := false
	for _, it := range todoKinds(e.admin) {
		if it["kind"] == "evidence" && it["key"] == ev2["key"] {
			found = it["fallback"] == "grc_admin"
		}
	}
	if !found {
		t.Fatal("senza nessuno con grc.admin l'evidenza va all'amministratrice con il ripiego")
	}

	// Revisione degli accessi: la conformità vede le campagne (non in bozza), un editor solo le sue.
	ciso := e.createMember("ciso", "access_manager")
	conf2 := e.createMember("conf2", "compliance_officer")
	c := ciso.do("POST", "/api/v1/access-reviews", map[string]any{"kind": "regia", "title": "Revisione semestrale",
		"due_on": time.Now().AddDate(0, 0, 14).Format(time.DateOnly), "default_reviewer_id": ciso.member}, http.StatusCreated)
	ref := fmt.Sprint(c["number"])
	if l := conf2.do("GET", "/api/v1/access-reviews", nil, http.StatusOK); len(cList(l["items"])) != 0 || l["can_see_all"] != true || l["can_manage"] != false {
		t.Fatalf("la bozza non si vede: %v", l)
	}
	ciso.do("POST", "/api/v1/access-reviews/"+ref+"/launch", nil, http.StatusOK)
	if l := conf2.do("GET", "/api/v1/access-reviews", nil, http.StatusOK); len(cList(l["items"])) != 1 {
		t.Fatalf("la conformità vede la campagna lanciata: %v", l)
	}
	if n := len(itemsOf(conf2, ref, "")); n == 0 {
		t.Fatal("la conformità vede le voci della campagna")
	}
	conf2.do("POST", "/api/v1/access-reviews/"+ref+"/close", nil, http.StatusForbidden)
	if l := lead.do("GET", "/api/v1/access-reviews", nil, http.StatusOK); len(cList(l["items"])) != 0 || l["can_see_all"] != false {
		t.Fatalf("un editor senza voci non vede la campagna: %v", l)
	}
}
