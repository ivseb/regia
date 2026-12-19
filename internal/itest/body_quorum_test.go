//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// Un membro sospeso non conta per il quorum di un organo: la pagina dell'organo e la seduta avvisano che
// il quorum non è più raggiungibile, e presidente e segretario ricevono l'avviso alla sospensione.
func TestBodyQuorumSuspended(t *testing.T) {
	e := newAdminEnv(t)
	adm := e.admin
	ctx := context.Background()
	chair, secretary := e.createMember("presidente"), e.createMember("segretaria")
	m1, m2, m3 := e.createMember("uno"), e.createMember("due"), e.createMember("tre")
	body := adm.do("POST", "/api/v1/governance/bodies", map[string]any{
		"name": "Comitato prova", "kind": "steering", "chair_id": chair.member, "secretary_id": secretary.member,
		"quorum": 4, "members": []map[string]any{{"member_id": m1.member, "voting": true}, {"member_id": m2.member, "voting": true},
			{"member_id": m3.member, "voting": true}}}, http.StatusCreated)
	id := body["id"].(string)
	find := func() map[string]any {
		for _, b := range asList(adm.do("GET", "/api/v1/governance/bodies", nil, http.StatusOK)["items"]) {
			if asObj(b)["id"] == id {
				return asObj(b)
			}
		}
		t.Fatal("organo non trovato")
		return nil
	}
	if b := find(); b["quorum_unreachable"] != false || b["active_voting"] != float64(4) {
		t.Fatalf("organo al completo: %v", b)
	}
	meeting := adm.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": id, "title": "Seduta prova",
		"scheduled_at": "2031-03-10T10:00:00Z"}, http.StatusCreated)["id"].(string)
	if m := adm.do("GET", "/api/v1/governance/meetings/"+meeting, nil, http.StatusOK); asObj(m["quorum"])["unreachable"] != false {
		t.Fatalf("seduta al completo: %v", m["quorum"])
	}

	// Il sospeso non vota e non fa numero; presidente e segretario lo sanno.
	adm.do("POST", "/api/v1/admin/members/"+m3.member+"/suspend", nil, http.StatusNoContent)
	b := find()
	if b["quorum_unreachable"] != true || b["active_voting"] != float64(3) || b["quorum_required"] != float64(4) {
		t.Fatalf("organo dopo la sospensione: %v", b)
	}
	if q := asObj(adm.do("GET", "/api/v1/governance/meetings/"+meeting, nil, http.StatusOK)["quorum"]); q["unreachable"] != true || q["voting"] != float64(3) {
		t.Fatalf("seduta dopo la sospensione: %v", q)
	}
	for _, who := range []*user{chair, secretary} {
		found := false
		for _, n := range asList(who.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
			p := asObj(asObj(n)["payload"])
			if asObj(n)["kind"] == "meeting" && p["event"] == "quorum_at_risk" && p["body_id"] == id && p["voting"] == float64(3) && p["required"] == float64(4) {
				found = true
			}
		}
		if !found {
			t.Fatalf("manca l'avviso del quorum a %s", who.member)
		}
	}
	// Chi non guida l'organo non riceve nulla; riattivato, torna a contare.
	for _, n := range asList(m1.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
		if asObj(asObj(n)["payload"])["event"] == "quorum_at_risk" {
			t.Fatal("un membro semplice riceve l'avviso del quorum")
		}
	}
	var n int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from body_effective_members($1) where voting`, id).Scan(&n); err != nil || n != 3 {
		t.Fatalf("membri votanti per la funzione: %d %v", n, err)
	}
	adm.do("POST", "/api/v1/admin/members/"+m3.member+"/reactivate", nil, http.StatusNoContent)
	if b := find(); b["quorum_unreachable"] != false {
		t.Fatalf("organo dopo la riattivazione: %v", b)
	}
}
