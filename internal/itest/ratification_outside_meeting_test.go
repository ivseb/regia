//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance"
	"regia/internal/platform/db"
)

// Ratifica: la decisione presa dal comitato fuori seduta torna da ratificare solo se l'organo lo chiede, e solo
// quelle prese da quando lo chiede; ratificata o no, la decisione resta, e restano attività, notifica e audit.
func TestRatificationOutOfSession(t *testing.T) {
	c := newComitatiEnv(t, "ratifica")
	ctx := context.Background()
	patch := func(on bool) {
		c.admin.do("PATCH", "/api/v1/governance/bodies/"+c.bodyID, map[string]any{"name": "Comitato investimenti", "kind": "investment_committee",
			"chair_id": c.chair, "secretary_id": c.seg.member, "quorum": 1, "ratify_offsession": on,
			"members": []any{map[string]any{"member_id": c.mem.member}, map[string]any{"member_id": c.seg.member, "voting": false}}}, http.StatusOK)
	}
	offSession := func(title string) (id, key string) {
		id, key = c.toApproval(title, 300)
		c.toCommittee(key)
		c.admin.do("POST", "/api/v1/approvals/steps/"+c.obj(c.steps(key)[2])["id"].(string)+"/decision", map[string]any{"decision": "approved", "comment": "Urgente"}, http.StatusNoContent)
		return id, key
	}
	// L'impostazione spenta: la decisione fuori seduta non torna.
	offSession("Archivio documentale")
	if got := ratifyList(t, testDB, c.e.tenantID, c.bodyID); len(got) != 0 {
		t.Fatalf("con ratify_offsession spento non c'è nulla da ratificare: %+v", got)
	}
	patch(true)
	if b := c.obj(c.list(c.admin.do("GET", "/api/v1/governance/bodies", nil, http.StatusOK)["items"])[0]); b["ratify_offsession"] != true {
		t.Fatalf("impostazione non salvata: %v", b)
	}
	id1, key1 := offSession("Portale fornitori")
	id2, key2 := offSession("Sistema di prenotazioni")
	got := ratifyList(t, testDB, c.e.tenantID, c.bodyID)
	if len(got) != 2 || got[0].ElementKey != key1 || got[1].ElementKey != key2 || got[0].Steps[0].Decision != "approved" || got[0].Steps[0].Comment != "Urgente" {
		t.Fatalf("da ratificare: %+v", got)
	}
	mid := c.heldMeeting(t, "2027-03-02T15:00:00+01:00")
	record := func(elementID, outcome, note string) error {
		return testDB.InTenant(ctx, c.e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			return governance.RecordRatification(ctx, tx, engine.Actor{MemberID: c.seg.member}, mid, elementID, outcome, note)
		})
	}
	if err := record(id1, "boh", ""); err == nil {
		t.Fatal("un esito sconosciuto non si registra")
	}
	if err := record(id1, governance.Ratified, ""); err != nil {
		t.Fatal(err)
	}
	if got := ratifyList(t, testDB, c.e.tenantID, c.bodyID); len(got) != 1 || got[0].ElementKey != key2 {
		t.Fatalf("dopo la ratifica resta solo la seconda: %+v", got)
	}
	if err := record(id1, governance.Ratified, ""); err != nil { // ripetuta: nessun effetto
		t.Fatal(err)
	}
	if err := record(id2, governance.NotRatified, "Servivano le offerte comparate"); err != nil {
		t.Fatal(err)
	}
	if got := ratifyList(t, testDB, c.e.tenantID, c.bodyID); len(got) != 0 {
		t.Fatalf("tutto ratificato: %+v", got)
	}
	count := func(q string, args ...any) int {
		var n int
		if err := testDB.Owner.QueryRow(ctx, q, append([]any{c.e.tenantID}, args...)...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`select count(*) from approval_steps where tenant_id = $1 and ratified_meeting_id::text = $2 and ratification_outcome = 'ratified' and decision = 'approved'`, mid); n != 1 {
		t.Fatalf("passi ratificati: %d", n)
	}
	// La non ratifica non annulla: il passo resta approvato.
	if n := count(`select count(*) from approval_steps where tenant_id = $1 and ratified_meeting_id::text = $2 and ratification_outcome = 'not_ratified' and decision = 'approved'`, mid); n != 1 {
		t.Fatalf("passi non ratificati: %d", n)
	}
	if n := count(`select count(*) from activities a where a.tenant_id = $1 and a.kind = 'ratification'`); n != 2 {
		t.Fatalf("attività di ratifica: %d", n)
	}
	if n := count(`select count(*) from audit_log where tenant_id = $1 and action in ('governance.ratification.ratified', 'governance.ratification.not_ratified')`); n != 2 {
		t.Fatalf("audit: %d", n)
	}
	// Il richiedente viene avvisato di entrambe.
	if n := count(`select count(*) from notifications where tenant_id = $1 and kind = 'approval' and payload->>'event' in ('ratified', 'not_ratified')`); n != 2 {
		t.Fatalf("notifiche al richiedente: %d", n)
	}
	// Spegnere l'impostazione e riaccenderla non riporta in seduta le decisioni di prima.
	patch(false)
	patch(true)
	if got := ratifyList(t, testDB, c.e.tenantID, c.bodyID); len(got) != 0 {
		t.Fatalf("nulla da ratificare: %+v", got)
	}
}

// La ratifica passa dall'ordine del giorno: anche senza ordine del giorno automatico, comporre la seduta
// iscrive le decisioni fuori seduta come punti «ratifica»; la decisione sul punto registra la ratifica.
func TestRatificationOnAgenda(t *testing.T) {
	c := newComitatiEnv(t, "ratodg")
	c.admin.do("PATCH", "/api/v1/governance/bodies/"+c.bodyID, map[string]any{"name": "Comitato investimenti", "kind": "investment_committee",
		"chair_id": c.chair, "secretary_id": c.seg.member, "quorum": 1, "ratify_offsession": true,
		"members": []any{map[string]any{"member_id": c.mem.member}, map[string]any{"member_id": c.seg.member, "voting": false}}}, http.StatusOK)
	_, key := c.toApproval("Portale fornitori", 300)
	c.toCommittee(key)
	c.admin.do("POST", "/api/v1/approvals/steps/"+c.obj(c.steps(key)[2])["id"].(string)+"/decision", map[string]any{"decision": "approved", "comment": "Urgente"}, http.StatusNoContent)

	mt := c.seg.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": c.bodyID, "scheduled_at": "2027-03-02T15:00:00+01:00"}, http.StatusCreated)
	mid := mt["id"].(string)
	mt = c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/compose", nil, http.StatusOK)
	it := items(mt)[key]
	if it == nil || it["purpose"] != "ratification" || len(c.list(mt["items"])) != 1 {
		t.Fatalf("punto di ratifica iscritto: %v", mt["items"])
	}
	// Ricomporre non lo duplica.
	if mt = c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/compose", nil, http.StatusOK); len(c.list(mt["items"])) != 1 {
		t.Fatalf("la ricomposizione ha duplicato: %v", mt["items"])
	}
	c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/status", map[string]any{"status": "held"}, http.StatusOK)
	c.seg.do("PUT", "/api/v1/governance/meetings/"+mid+"/attendance", map[string]any{"attendance": []any{
		map[string]any{"member_id": c.mem.member, "present": true}}}, http.StatusOK)
	// Un esito che la ratifica non ammette è rifiutato.
	c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/items/"+key+"/decision", map[string]any{"decision": "approved_with_conditions"}, http.StatusUnprocessableEntity)
	c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/items/"+key+"/decision", map[string]any{"decision": "approved"}, http.StatusOK)
	if got := ratifyList(t, testDB, c.e.tenantID, c.bodyID); len(got) != 0 {
		t.Fatalf("dopo la seduta non resta nulla da ratificare: %+v", got)
	}
	var n int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from approval_steps where tenant_id = $1 and ratified_meeting_id::text = $2
		and ratification_outcome = 'ratified' and decision = 'approved'`, c.e.tenantID, mid).Scan(&n); err != nil || n != 1 {
		t.Fatalf("passo ratificato in seduta: %d %v", n, err)
	}
}
