package itest

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Comitati (verifica di usabilità, terza ondata): l'organo preciso in «Chi approva» (G9), la seduta che si
// sposta e si annulla con la motivazione (G10), la decisione corretta prima del verbale e rettificata dopo
// (G11), le condizioni come voci con responsabile e scadenza (G12).

type comitatiEnv struct {
	e                        *sgEnv
	admin, dm, pmo, spo, seg *user
	mem                      *user
	bodyID, chair            string
	list                     func(v any) []any
	obj                      func(v any) map[string]any
	toApproval               func(title string, highK int64) (string, string)
	steps                    func(key string) []any
	auditCount               func(action string) int
}

func newComitatiEnv(t *testing.T, prefix string) *comitatiEnv {
	c := &comitatiEnv{e: newSGEnv(t, prefix)}
	e := c.e
	c.admin = login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	c.dm = e.member("demandmanager", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"Demand management"}})
	c.pmo = e.member("pmo", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"PMO"}})
	c.spo = e.member("sponsor", tenant.MemberInput{Roles: []string{"viewer"}})
	c.seg = e.member("segretario", tenant.MemberInput{Roles: []string{"viewer"}})
	c.mem = e.member("consigliere", tenant.MemberInput{Roles: []string{"viewer"}})
	c.list = func(v any) []any { l, _ := v.([]any); return l }
	c.obj = func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	body := c.obj(c.list(c.admin.do("GET", "/api/v1/governance/bodies", nil, http.StatusOK)["items"])[0])
	c.bodyID, c.chair = body["id"].(string), body["chair_id"].(string)
	c.admin.do("PATCH", "/api/v1/governance/bodies/"+c.bodyID, map[string]any{"name": "Comitato investimenti", "kind": "investment_committee",
		"chair_id": c.chair, "secretary_id": c.seg.member, "quorum": 1,
		"members": []any{map[string]any{"member_id": c.mem.member}, map[string]any{"member_id": c.seg.member, "voting": false}}}, http.StatusOK)
	c.toApproval = func(title string, highK int64) (string, string) {
		r := c.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "sponsor_id": c.spo.member,
			"estimate_low_cents": highK * 80_000, "estimate_high_cents": highK * 100_000}, http.StatusCreated)
		id := r["id"].(string)
		c.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
		budgetApprovato(t, id)
		for _, to := range []string{"Triage", "Valutazione", "Prioritizzazione", "Approvazione"} {
			c.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
		}
		return id, r["key"].(string)
	}
	c.steps = func(key string) []any {
		return c.obj(c.list(c.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"])[0])["steps"].([]any)
	}
	c.auditCount = func(action string) int {
		var n int
		if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = $2`, e.tenantID, action).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	return c
}

// toCommittee: sponsor e PMO approvano, la richiesta aspetta il comitato.
func (c *comitatiEnv) toCommittee(key string) {
	sp := c.steps(key)
	c.spo.do("POST", "/api/v1/approvals/steps/"+c.obj(sp[0])["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	c.pmo.do("POST", "/api/v1/approvals/steps/"+c.obj(sp[1])["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
}

// heldMeeting: una seduta del comitato con la richiesta all'ordine del giorno, svolta e con il quorum.
func (c *comitatiEnv) heldMeeting(t *testing.T, when string) string {
	mt := c.seg.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": c.bodyID, "scheduled_at": when}, http.StatusCreated)
	mid := mt["id"].(string)
	c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/status", map[string]any{"status": "held"}, http.StatusOK)
	c.seg.do("PUT", "/api/v1/governance/meetings/"+mid+"/attendance", map[string]any{"attendance": []any{
		map[string]any{"member_id": c.mem.member, "present": true}}}, http.StatusOK)
	return mid
}

// G9: con due comitati investimenti la politica che indica il tipo è ambigua; si sceglie l'organo preciso
// e l'approvazione va a quello. Una politica con il solo tipo continua a funzionare.
func TestComitatiOrganoPreciso(t *testing.T) {
	c := newComitatiEnv(t, "g9")
	const base = "/api/v1/approval-policies"
	var gate map[string]any
	for _, it := range c.list(c.admin.do("GET", base, nil, http.StatusOK)["items"]) {
		if c.obj(it)["area"] == "process" {
			gate = c.obj(it)
		}
	}
	url := base + "/" + gate["id"].(string)
	det := c.admin.do("GET", url, nil, http.StatusOK)
	if len(c.obj(det["ambiguous"])) != 0 {
		t.Fatalf("con un solo comitato nessuna ambiguità: %v", det["ambiguous"])
	}
	// Con il solo tipo e un organo, la richiesta arriva al comitato di sempre.
	_, oldKey := c.toApproval("Archivio documentale", 300)
	if got := c.obj(c.steps(oldKey)[2])["approver"]; got != "Comitato investimenti" {
		t.Fatalf("approvatore con il tipo: %v", got)
	}

	second := c.admin.do("POST", "/api/v1/governance/bodies", map[string]any{"name": "Comitato investimenti digitali", "kind": "investment_committee",
		"chair_id": c.pmo.member, "members": []any{map[string]any{"member_id": c.spo.member}}}, http.StatusCreated)
	secondID := second["id"].(string)
	det = c.admin.do("GET", url, nil, http.StatusOK)
	amb := c.list(c.obj(det["ambiguous"])["body:investment_committee"])
	if len(amb) != 2 || c.obj(amb[0])["name"] != "Comitato investimenti" || c.obj(amb[1])["key"] != secondID {
		t.Fatalf("organi tra cui scegliere: %v", det["ambiguous"])
	}
	// Gli approvatori sono gli organi, uno per uno.
	ch := c.admin.do("GET", base+"/approvers", nil, http.StatusOK)
	found := false
	for _, b := range c.list(ch["bodies"]) {
		if c.obj(b)["key"] == secondID && c.obj(b)["name"] == "Comitato investimenti digitali" {
			found = true
		}
	}
	if !found {
		t.Fatalf("approvatori: %v", ch["bodies"])
	}
	// Compatibilità: la politica con il tipo funziona ancora (il primo per nome), ma non si salva così.
	_, ambKey := c.toApproval("Portale fornitori", 300)
	if got := c.obj(c.steps(ambKey)[2])["approver"]; got != "Comitato investimenti" {
		t.Fatalf("approvatore con il tipo ambiguo: %v", got)
	}
	rules := c.obj(det["rules"])
	ver := det["version"]
	r := c.admin.doRaw("PUT", url, map[string]any{"version": ver, "rules": rules})
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "validation.chi_approva.body_ambiguous") {
		t.Fatalf("salvataggio con il tipo ambiguo: %d %s", r.status, r.body)
	}
	// Si sceglie l'organo preciso.
	raw, _ := json.Marshal(rules)
	fixed := strings.ReplaceAll(string(raw), `"body":"investment_committee"`, `"body":"`+secondID+`"`)
	var next map[string]any
	_ = json.Unmarshal([]byte(fixed), &next)
	saved := c.admin.do("PUT", url, map[string]any{"version": ver, "rules": next}, http.StatusOK)
	if c.obj(saved["names"])["body:"+secondID] != "Comitato investimenti digitali" || len(c.obj(saved["ambiguous"])) != 0 {
		t.Fatalf("politica con l'organo preciso: names %v, ambiguous %v", saved["names"], saved["ambiguous"])
	}
	_, newKey := c.toApproval("Firma elettronica avanzata", 300)
	if got := c.obj(c.steps(newKey)[2])["approver"]; got != "Comitato investimenti digitali" {
		t.Fatalf("approvatore preciso: %v", got)
	}
	// Archiviato l'organo scelto, chiedere l'approvazione dice cosa fare.
	var stepBody string
	if err := testDB.InTenant(context.Background(), c.e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `select approver_body_id::text from approval_steps where id = $1`, c.obj(c.steps(newKey)[2])["id"]).Scan(&stepBody)
	}); err != nil {
		t.Fatal(err)
	}
	if stepBody != secondID {
		t.Fatalf("il passo è dell'organo %s, atteso %s", stepBody, secondID)
	}
}

// G10: la seduta si sposta tenendo ordine del giorno e presenze; si annulla solo con la motivazione.
func TestComitatiSeduta(t *testing.T) {
	c := newComitatiEnv(t, "g10")
	id, key := c.toApproval("Nuovo CRM", 300)
	c.toCommittee(key)
	mt := c.seg.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": c.bodyID, "scheduled_at": "2027-03-02T15:00:00+01:00",
		"location": "Sala A"}, http.StatusCreated)
	mid := mt["id"].(string)
	path := "/api/v1/governance/meetings/" + mid
	if len(c.list(mt["items"])) != 1 {
		t.Fatalf("ordine del giorno: %v", mt["items"])
	}
	c.mem.do("PATCH", path, map[string]any{"scheduled_at": "2027-03-09T10:00:00+01:00"}, http.StatusForbidden)
	moved := c.seg.do("PATCH", path, map[string]any{"title": mt["title"], "scheduled_at": "2027-03-09T10:00:00+01:00", "location": "Sala B"}, http.StatusOK)
	if moved["location"] != "Sala B" || !strings.HasPrefix(moved["scheduled_at"].(string), "2027-03-09") || len(c.list(moved["items"])) != 1 || len(c.list(moved["attendance"])) == 0 {
		t.Fatalf("seduta spostata: %v", moved)
	}
	c.seg.do("POST", path+"/status", map[string]any{"status": "convened"}, http.StatusOK)
	c.seg.do("PATCH", path, map[string]any{"scheduled_at": "2027-03-10T10:00:00+01:00", "location": "Sala B"}, http.StatusOK) // anche convocata
	// Annullare: serve la motivazione, poi data e luogo non cambiano più.
	c.seg.do("POST", path+"/status", map[string]any{"status": "cancelled", "reason": "  "}, http.StatusUnprocessableEntity)
	gone := c.seg.do("POST", path+"/status", map[string]any{"status": "cancelled", "reason": "Il presidente è assente"}, http.StatusOK)
	if gone["status"] != "cancelled" || gone["cancel_reason"] != "Il presidente è assente" || gone["cancelled_by"] != "segretario" || gone["cancelled_at"] == nil {
		t.Fatalf("seduta annullata: %v", gone)
	}
	c.seg.do("PATCH", path, map[string]any{"scheduled_at": "2027-03-11T10:00:00+01:00"}, http.StatusUnprocessableEntity)
	// La storia della richiesta lo dice.
	kinds := map[string]int{}
	for _, h := range c.list(c.admin.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)["items"]) {
		if m := c.obj(h); m["kind"] == "meeting" {
			kinds[m["field_key"].(string)]++
		}
	}
	if kinds["moved"] != 2 || kinds["cancelled"] != 1 {
		t.Fatalf("storia della seduta: %v", kinds)
	}
	if c.auditCount("governance.meeting.update") != 2 {
		t.Fatalf("audit degli spostamenti")
	}
}

// G11: prima del verbale la decisione si corregge (il passo si riapre e la richiesta torna indietro);
// dopo, il presidente la rettifica con un atto nuovo, senza toccare il verbale.
func TestComitatiCorrezioneDecisione(t *testing.T) {
	c := newComitatiEnv(t, "g11")
	id, key := c.toApproval("Data platform", 300)
	c.toCommittee(key)
	mid := c.heldMeeting(t, "2027-04-06T15:00:00+02:00")
	base := "/api/v1/governance/meetings/" + mid + "/items/" + key
	corr := base + "/correction"
	c.seg.do("POST", corr, map[string]any{"decision": "rejected", "note": "x", "reason": "errore"}, http.StatusUnprocessableEntity) // non ancora deciso
	c.seg.do("POST", base+"/decision", map[string]any{"decision": "approved"}, http.StatusOK)
	if s := state(t, c.admin, key); s != "Pianificazione" {
		t.Fatalf("dopo l'approvazione: %s", s)
	}
	// Chi può e cosa serve.
	c.mem.do("POST", corr, map[string]any{"decision": "rejected", "note": "x", "reason": "errore"}, http.StatusForbidden)
	c.seg.do("POST", corr, map[string]any{"decision": "rejected", "note": "x"}, http.StatusUnprocessableEntity)                   // manca il perché
	c.seg.do("POST", corr, map[string]any{"decision": "approved", "reason": "nulla"}, http.StatusUnprocessableEntity)             // la stessa decisione
	c.seg.do("POST", corr, map[string]any{"decision": "rejected", "reason": "Votato per errore"}, http.StatusUnprocessableEntity) // il rifiuto vuole la nota
	got := c.seg.do("POST", corr, map[string]any{"decision": "rejected", "note": "Costi non sostenibili", "reason": "Il comitato aveva respinto: registrato per errore"}, http.StatusOK)
	it := c.obj(c.list(got["items"])[0])
	if it["outcome"] != "rejected" || len(c.list(it["corrections"])) != 1 || c.obj(c.list(it["corrections"])[0])["from_outcome"] != "approved" {
		t.Fatalf("punto corretto: %v", it)
	}
	if s := state(t, c.admin, key); s != "Respinta" {
		t.Fatalf("dopo la correzione: %s", s)
	}
	last := c.obj(c.steps(key)[2])
	if last["decision"] != "rejected" || last["comment"] != "Costi non sostenibili" {
		t.Fatalf("passo del comitato dopo la correzione: %v", last)
	}
	// Di nuovo, con le condizioni: la richiesta torna in Pianificazione e le condizioni diventano voci.
	c.seg.do("POST", corr, map[string]any{"decision": "approved_with_conditions", "conditions": "Piano di rientro dei costi\nRevisione a sei mesi",
		"reason": "Il verbale dice approvata con condizioni"}, http.StatusOK)
	if s := state(t, c.admin, key); s != "Pianificazione" {
		t.Fatalf("dopo la seconda correzione: %s", s)
	}
	conds := c.list(c.admin.do("GET", "/api/v1/elements/"+key+"/approval-conditions", nil, http.StatusOK)["items"])
	if len(conds) != 2 {
		t.Fatalf("condizioni: %v", conds)
	}
	// Approvato il verbale, il punto non cambia più: il segretario non rettifica, il presidente sì.
	c.admin.do("POST", "/api/v1/governance/meetings/"+mid+"/minutes/approve", nil, http.StatusOK)
	c.seg.do("POST", base+"/decision", map[string]any{"decision": "deferred", "note": "x"}, http.StatusUnprocessableEntity)
	c.seg.do("POST", corr, map[string]any{"decision": "deferred", "note": "Serve un'analisi", "reason": "Rettifica"}, http.StatusForbidden)
	rect := c.admin.do("POST", corr, map[string]any{"decision": "deferred", "note": "Serve un'analisi dei rischi", "reason": "Il verbale riporta un esito diverso da quello votato"}, http.StatusOK)
	it = c.obj(c.list(rect["items"])[0])
	cs := c.list(it["corrections"])
	if it["outcome"] != "approved_with_conditions" || len(cs) != 3 || c.obj(cs[2])["kind"] != "rectification" || c.obj(cs[2])["outcome"] != "deferred" {
		t.Fatalf("rettifica: il punto resta com'era nel verbale, con la rettifica accanto: %v", it)
	}
	if s := state(t, c.admin, key); s != "Prioritizzazione" {
		t.Fatalf("dopo la rettifica: %s", s)
	}
	if n := len(c.list(c.admin.do("GET", "/api/v1/elements/"+key+"/approval-conditions", nil, http.StatusOK)["items"])); n != 0 {
		t.Fatalf("le condizioni della decisione rettificata restano: %d", n)
	}
	if c.auditCount("governance.meeting.decision_correct") != 2 || c.auditCount("governance.minutes.rectify") != 1 || c.auditCount("approval.reopen") != 3 {
		t.Fatalf("audit delle correzioni")
	}
	// Le correzioni sono storia: non si cambiano nemmeno nel database.
	err := testDB.InTenant(context.Background(), c.e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `update meeting_decision_corrections set reason = 'manomessa' where meeting_id = $1`, mid)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "storia") {
		t.Fatalf("correzione modificata: %v", err)
	}
	// Se la richiesta è già andata avanti, la correzione non si fa e dice perché.
	_, key2 := c.toApproval("Gestione contratti", 300)
	c.toCommittee(key2)
	mid2 := c.heldMeeting(t, "2027-04-13T15:00:00+02:00")
	c.seg.do("POST", "/api/v1/governance/meetings/"+mid2+"/items/"+key2+"/decision", map[string]any{"decision": "rejected", "note": "No"}, http.StatusOK)
	c.admin.do("POST", "/api/v1/elements/"+key2+"/correct-phase", map[string]any{"to": "Valutazione", "reason": "Da rivalutare"}, http.StatusOK)
	r := c.seg.doRaw("POST", "/api/v1/governance/meetings/"+mid2+"/items/"+key2+"/correction", map[string]any{"decision": "approved", "reason": "errore"})
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "validation.approval.reopen_moved_on") {
		t.Fatalf("correzione di una richiesta andata avanti: %d %s", r.status, r.body)
	}
	_ = id
}

// G12: le condizioni sono voci con responsabile e scadenza, arrivano in «Da fare» e si segnano come soddisfatte.
func TestComitatiCondizioni(t *testing.T) {
	c := newComitatiEnv(t, "g12")
	_, key := c.toApproval("App mobile", 300)
	sp := c.steps(key)
	c.spo.do("POST", "/api/v1/approvals/steps/"+c.obj(sp[0])["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	stepPMO := "/api/v1/approvals/steps/" + c.obj(sp[1])["id"].(string) + "/decision"
	c.pmo.do("POST", stepPMO, map[string]any{"decision": "approved_with_conditions", "condition_items": []any{
		map[string]any{"text": "  "}}}, http.StatusUnprocessableEntity)
	c.pmo.do("POST", stepPMO, map[string]any{"decision": "approved_with_conditions", "condition_items": []any{
		map[string]any{"text": "Contratto di manutenzione firmato", "owner_id": c.spo.member, "due": "2020-01-31"},
		map[string]any{"text": "Test di sicurezza superati"},
	}}, http.StatusNoContent)
	if s := c.obj(c.steps(key)[1])["conditions"]; s != "Contratto di manutenzione firmato\nTest di sicurezza superati" {
		t.Fatalf("testo delle condizioni sul passo: %v", s)
	}
	conds := c.list(c.spo.do("GET", "/api/v1/elements/"+key+"/approval-conditions", nil, http.StatusOK)["items"])
	if len(conds) != 2 {
		t.Fatalf("condizioni: %v", conds)
	}
	a, b := c.obj(conds[0]), c.obj(conds[1])
	if a["owner"] != "sponsor" || a["due"] != "2020-01-31" || a["late"] != true || a["status"] != "open" || a["can_meet"] != true || a["can_edit"] != false {
		t.Fatalf("prima condizione: %v", a)
	}
	if b["owner"] != "demandmanager" || b["due"] != nil { // senza responsabile: chi ha chiesto l'approvazione
		t.Fatalf("seconda condizione: %v", b)
	}
	// «Da fare» di chi le deve soddisfare.
	todo := c.spo.do("GET", "/api/v1/todo", nil, http.StatusOK)
	if num(c.obj(todo["counts"])["conditions"]) != 1 || c.obj(c.list(todo["conditions"])[0])["text"] != "Contratto di manutenzione firmato" ||
		c.obj(c.list(todo["conditions"])[0])["element_key"] != key {
		t.Fatalf("da fare dello sponsor: %v / %v", todo["counts"], todo["conditions"])
	}
	if n := num(c.dm.do("GET", "/api/v1/todo/count", nil, http.StatusOK)["conditions"]); n != 1 {
		t.Fatalf("da fare del demand manager: %v", n)
	}
	// Chi può.
	aid, bid := a["id"].(string), b["id"].(string)
	c.mem.do("POST", "/api/v1/approval-conditions/"+aid+"/met", map[string]any{}, http.StatusForbidden)
	c.spo.do("PATCH", "/api/v1/approval-conditions/"+bid, map[string]any{"owner_id": c.spo.member}, http.StatusForbidden)
	ch := c.pmo.do("PATCH", "/api/v1/approval-conditions/"+bid, map[string]any{"owner_id": c.spo.member, "due": "2099-06-30"}, http.StatusOK)
	if ch["owner"] != "sponsor" || ch["due"] != "2099-06-30" || ch["late"] != false {
		t.Fatalf("condizione riassegnata: %v", ch)
	}
	c.pmo.do("PATCH", "/api/v1/approval-conditions/"+bid, map[string]any{"due": "31/06"}, http.StatusUnprocessableEntity)
	met := c.spo.do("POST", "/api/v1/approval-conditions/"+aid+"/met", map[string]any{"note": "Firmato il 3 marzo"}, http.StatusOK)
	if met["status"] != "met" || met["met_by"] != "sponsor" || met["met_note"] != "Firmato il 3 marzo" || met["late"] != false {
		t.Fatalf("condizione soddisfatta: %v", met)
	}
	if n := num(c.obj(c.spo.do("GET", "/api/v1/todo", nil, http.StatusOK)["counts"])["conditions"]); n != 1 { // resta quella riassegnata
		t.Fatalf("da fare dopo: %v", n)
	}
	if r := c.spo.do("POST", "/api/v1/approval-conditions/"+aid+"/reopen", nil, http.StatusOK); r["status"] != "open" || r["met_at"] != nil {
		t.Fatalf("condizione riaperta: %v", r)
	}
	// Un'altra organizzazione non le vede.
	other := newSGEnv(t, "g12altro")
	login(t, other.srv.URL, "admin@"+other.slug+".test", testPassword).do("POST", "/api/v1/approval-conditions/"+aid+"/met", nil, http.StatusNotFound)
	if c.auditCount("approval.condition.met") != 1 || c.auditCount("approval.condition.reopen") != 1 || c.auditCount("approval.condition.update") != 1 {
		t.Fatalf("audit delle condizioni")
	}
}
