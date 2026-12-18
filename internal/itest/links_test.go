//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Collegamenti dalla scheda (engine/item_links.go) e appartenenza di story, bug e task
// (work/items.go): si aggiungono e si tolgono da dove si leggono, con i permessi dell'elemento.
func TestCollegamentiDallaScheda(t *testing.T) {
	e := newDafareEnv(t)
	u := e.users
	admin := u["admin"]
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	item := func(typ, title, parent string) map[string]any {
		in := map[string]any{"type": typ, "title": title}
		if parent != "" {
			in["parent"] = parent
		}
		return admin.do("POST", "/api/v1/work/spaces/WEB/items", in, http.StatusCreated)
	}
	e1, e2 := item("epic", "Ordini", ""), item("epic", "Fatture", "")
	s1, s2 := item("story", "Nuovo ordine", e1["key"].(string)), item("story", "Storico ordini", e1["key"].(string))
	task := item("task", "Maschera d'ordine", s1["key"].(string))
	k1, k2 := s1["key"].(string), s2["key"].(string)

	links := func(who, ref string) map[string]any {
		return u[who].do("GET", "/api/v1/elements/"+ref+"/links", nil, http.StatusOK)
	}
	// rel cerca nell'elenco dei collegamenti quello con l'altro elemento (e, se indicato, la chiave del tipo).
	rel := func(l map[string]any, other string) map[string]any {
		for _, r := range l["relations"].([]any) {
			m := r.(map[string]any)
			if m["key"] == other || m["id"] == other {
				return m
			}
		}
		return nil
	}
	count := func(l map[string]any, other string) int {
		n := 0
		for _, r := range l["relations"].([]any) {
			if m := r.(map[string]any); m["key"] == other || m["id"] == other {
				n++
			}
		}
		return n
	}
	has := func(l map[string]any, key, dir string) bool {
		for _, a := range l["add_types"].([]any) {
			m := a.(map[string]any)
			if m["key"] == key && m["direction"] == dir {
				return true
			}
		}
		return false
	}

	// Chi può scrivere trova i tipi da aggiungere, anche se la scheda è vuota.
	l := links("admin", k1)
	if l["can_add"] != true || !has(l, "relates", "out") || !has(l, "blocks", "out") || !has(l, "blocks", "in") ||
		!has(l, "duplicates", "out") || !has(l, "documents", "in") || has(l, "documents", "out") {
		t.Fatalf("tipi aggiungibili: %v", l["add_types"])
	}
	// «Collegato a» è simmetrico: un solo verso, nessuna scelta tra «collega» e «è collegato da».
	if has(l, "relates", "in") {
		t.Fatalf("«collegato a» offerto nei due versi: %v", l["add_types"])
	}

	// Aggiungi: compare su entrambi, con la possibilità di toglierlo.
	l = admin.do("POST", "/api/v1/elements/"+k1+"/links", map[string]any{"type": "relates", "direction": "out", "target": k2}, http.StatusCreated)
	r := rel(l, k2)
	if r == nil || r["can_remove"] != true || r["relation_id"] == nil || r["relation_key"] != "relates" || r["relation"] != "collegato a" {
		t.Fatalf("collegamento sulla prima scheda: %v", l["relations"])
	}
	if r2 := rel(links("admin", k2), k1); r2 == nil || r2["can_remove"] != true {
		t.Fatalf("collegamento sulla seconda scheda: %v", links("admin", k2)["relations"])
	}
	// Dall'altra parte non nasce il doppione.
	admin.do("POST", "/api/v1/elements/"+k2+"/links", map[string]any{"type": "relates", "direction": "out", "target": k1}, http.StatusCreated)
	if n1, n2 := count(links("admin", k1), k2), count(links("admin", k2), k1); n1 != 1 || n2 != 1 {
		t.Fatalf("doppione di «collegato a»: %d e %d", n1, n2)
	}
	// Ripetuto è un no-op.
	admin.do("POST", "/api/v1/elements/"+k1+"/links", map[string]any{"type": "relates", "direction": "out", "target": k2}, http.StatusCreated)
	if n := count(links("admin", k1), k2); n != 1 {
		t.Fatalf("collegamento ripetuto: %d", n)
	}

	// «Blocca» ha due versi con due nomi.
	admin.do("POST", "/api/v1/elements/"+k1+"/links", map[string]any{"type": "blocks", "direction": "out", "target": task["key"]}, http.StatusCreated)
	if r := rel(links("admin", task["key"].(string)), k1); r == nil || r["relation"] != "è bloccato da" {
		t.Fatalf("verso opposto di «blocca»: %v", links("admin", task["key"].(string))["relations"])
	}
	if r := rel(links("admin", k1), task["key"].(string)); r == nil || r["relation"] != "blocca" {
		t.Fatalf("verso di «blocca»: %v", links("admin", k1)["relations"])
	}

	// Errori: sé stesso, tipo non ammesso, verso sbagliato, elemento inesistente.
	admin.do("POST", "/api/v1/elements/"+k1+"/links", map[string]any{"type": "relates", "direction": "out", "target": k1}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/elements/"+k1+"/links", map[string]any{"type": "planned_in", "direction": "out", "target": k2}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/elements/"+k1+"/links", map[string]any{"type": "documents", "direction": "out", "target": k2}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/elements/"+k1+"/links", map[string]any{"type": "documents", "direction": "in", "target": k2}, http.StatusUnprocessableEntity) // k2 non è una pagina
	admin.do("POST", "/api/v1/elements/"+k1+"/links", map[string]any{"type": "relates", "direction": "out", "target": "WEB-99999"}, http.StatusUnprocessableEntity)

	// Chi non può scrivere vede i collegamenti ma non li cambia.
	if l := links("altro", k1); l["can_add"] == true || rel(l, k2) == nil || rel(l, k2)["can_remove"] == true {
		t.Fatalf("lettore: %v", l)
	}
	id := rel(links("admin", k1), k2)["relation_id"].(string)
	u["altro"].do("POST", "/api/v1/elements/"+k1+"/links", map[string]any{"type": "relates", "direction": "out", "target": e2["key"]}, http.StatusForbidden)
	u["altro"].do("DELETE", "/api/v1/elements/"+k1+"/links/"+id, nil, http.StatusForbidden)

	// Un riservato che non si vede: 404 come se non esistesse, e se è già collegato non compare.
	rq := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Acquisizione riservata", "sponsor_id": u["spo"].member}, http.StatusCreated)
	rid := rq["id"].(string)
	admin.do("PUT", "/api/v1/elements/"+rid+"/confidential", map[string]any{"on": true, "members": []string{u["dm1"].member}}, http.StatusOK)
	u["req"].do("GET", "/api/v1/elements/"+rid, nil, http.StatusNotFound)
	u["req"].do("POST", "/api/v1/elements/"+k1+"/links", map[string]any{"type": "relates", "direction": "out", "target": rid}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/elements/"+k1+"/links", map[string]any{"type": "relates", "direction": "out", "target": rid}, http.StatusCreated)
	if l := links("admin", k1); count(l, rid) != 1 {
		t.Fatalf("l'amministratore non trova il riservato collegato: %v", l["relations"])
	}
	before := len(links("req", k1)["relations"].([]any))
	for _, r := range links("req", k1)["relations"].([]any) {
		if r.(map[string]any)["id"] == rid || r.(map[string]any)["title"] == "Acquisizione riservata" {
			t.Fatalf("il collegamento rivela il riservato: %v", r)
		}
	}
	if before != len(links("altro", k1)["relations"].([]any)) {
		t.Fatalf("chi non vede il riservato ne conta le tracce: %d", before)
	}
	// E non lo si toglie senza vederlo.
	var ridRel string
	for _, r := range links("admin", k1)["relations"].([]any) {
		if m := r.(map[string]any); m["id"] == rid {
			ridRel = m["relation_id"].(string)
		}
	}
	u["req"].do("DELETE", "/api/v1/elements/"+k1+"/links/"+ridRel, nil, http.StatusNotFound)

	// Togli: sparisce da entrambi. Le relazioni di sistema non si tolgono da qui.
	admin.do("DELETE", "/api/v1/elements/"+k1+"/links/"+id, nil, http.StatusOK)
	if rel(links("admin", k1), k2) != nil || rel(links("admin", k2), k1) != nil {
		t.Fatal("collegamento non tolto")
	}
	admin.do("DELETE", "/api/v1/elements/"+k1+"/links/"+id, nil, http.StatusNotFound)
	if _, err := needDB(t).Owner.Exec(t.Context(), `insert into relations (tenant_id, type_id, source_id, target_id)
		select $1, rt.id, $2, $3 from relation_types rt where rt.tenant_id = $1 and rt.key = 'planned_in'`, e.ten.TenantID, s1["id"], e2["id"]); err != nil {
		t.Fatal(err)
	}
	var sys map[string]any
	for _, r := range links("admin", k1)["relations"].([]any) {
		if m := r.(map[string]any); m["relation_key"] == "planned_in" {
			sys = m
		}
	}
	if sys == nil || sys["can_remove"] == true || sys["manage"] != "sprint" {
		t.Fatalf("relazione di sistema: %v", sys)
	}
	admin.do("DELETE", "/api/v1/elements/"+k1+"/links/"+sys["relation_id"].(string), nil, http.StatusUnprocessableEntity)

	// Appartenenza: il task passa da una story all'altra; sotto un epic o fuori dallo spazio no.
	d := admin.do("GET", "/api/v1/work/elements/"+task["key"].(string)+"/delivery", nil, http.StatusOK)
	if p, _ := d["parent"].(map[string]any); p == nil || p["key"] != k1 || len(d["parent_types"].([]any)) != 2 {
		t.Fatalf("a chi appartiene il task: %v", d)
	}
	tk := task["key"].(string)
	got := admin.do("PUT", "/api/v1/work/elements/"+tk+"/parent", map[string]any{"parent": k2}, http.StatusOK)
	if got["parent_id"] != s2["id"] {
		t.Fatalf("task spostato: %v", got["parent_id"])
	}
	admin.do("PUT", "/api/v1/work/elements/"+tk+"/parent", map[string]any{"parent": e1["key"]}, http.StatusUnprocessableEntity)
	admin.do("PUT", "/api/v1/work/elements/"+tk+"/parent", map[string]any{"parent": "WEB-99999"}, http.StatusUnprocessableEntity)
	admin.do("PUT", "/api/v1/work/elements/"+e1["key"].(string)+"/parent", map[string]any{"parent": e2["key"]}, http.StatusUnprocessableEntity)
	// La story passa a un altro epic; vuoto la toglie.
	admin.do("PUT", "/api/v1/work/elements/"+k1+"/parent", map[string]any{"parent": e2["key"]}, http.StatusOK)
	if got := admin.do("PUT", "/api/v1/work/elements/"+k1+"/parent", map[string]any{"parent": ""}, http.StatusOK); got["parent_id"] != nil {
		t.Fatalf("story senza epic: %v", got["parent_id"])
	}
	// Senza permesso di scrittura nemmeno questo.
	u["altro"].do("PUT", "/api/v1/work/elements/"+tk+"/parent", map[string]any{"parent": k1}, http.StatusForbidden)
}
