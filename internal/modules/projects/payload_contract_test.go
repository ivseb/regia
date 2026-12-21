package projects

import (
	"encoding/json"
	"reflect"
	"testing"

	"regia/internal/modules/planning"
)

// contractJSON confronta il JSON di un valore con quello atteso, chiave per chiave: distingue
// una chiave assente da `null` e da `[]`, cosa che una semplice uguaglianza di testo non farebbe
// (l'ordine delle chiavi non conta, come per le mappe che il codice precedente scriveva).
func contractJSON(t *testing.T, name string, got any, want string) {
	t.Helper()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("%s: serializzazione: %v", name, err)
	}
	var a, b any
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatalf("%s: JSON non valido: %v", name, err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatalf("%s: atteso non valido: %v", name, err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("%s:\n  ottenuto %s\n  atteso   %s", name, raw, want)
	}
}

func contractStr(v string) *string { return &v }
func contractInt(v int) *int       { return &v }

// Il contenuto degli eventi di storia e di audit è un contratto verso chi li legge (cronologia,
// registro, notifiche): le chiavi sono quelle delle vecchie mappe.
func TestChangeRecordPayloads(t *testing.T) {
	contractJSON(t, "opened activity", changeOpenedActivity{ChangeRequest: "CR-1", Origin: "manual"},
		`{"change_request":"CR-1","origin":"manual"}`)
	contractJSON(t, "opened audit", changeOpenedAudit{ProjectID: "p1", Origin: "tolerance", Deviations: 3},
		`{"project_id":"p1","origin":"tolerance","deviations":3}`)
	contractJSON(t, "opened audit zero", changeOpenedAudit{},
		`{"project_id":"","origin":"","deviations":0}`)
	contractJSON(t, "withdrawn activity", changeWithdrawnActivity{ChangeRequest: "CR-1", Was: "pending"},
		`{"change_request":"CR-1","was":"pending"}`)
	contractJSON(t, "withdrawn audit full", changeWithdrawnAudit{ProjectID: "p1", Status: "pending", ApprovalRequestID: contractStr("r1")},
		`{"project_id":"p1","status":"pending","approval_request_id":"r1"}`)
	// Senza richiesta di approvazione la chiave c'è e vale null (nella mappa era un puntatore nullo).
	contractJSON(t, "withdrawn audit nil", changeWithdrawnAudit{ProjectID: "p1", Status: "draft"},
		`{"project_id":"p1","status":"draft","approval_request_id":null}`)
	contractJSON(t, "deadline", changeDeadline{Deadline: "2026-03-31", ChangeRequest: "cr-id"},
		`{"deadline":"2026-03-31","change_request":"cr-id"}`)
	contractJSON(t, "closed activity", changeClosedActivity{Outcome: "approved", Comment: ""},
		`{"outcome":"approved","comment":""}`)
}

func TestItemPayloads(t *testing.T) {
	contractJSON(t, "created", itemCreated{ProjectID: "p1"}, `{"project_id":"p1"}`)
	contractJSON(t, "item activity with kind", itemActivity{Item: "WP-1", Kind: "work_package"}, `{"item":"WP-1","kind":"work_package"}`)
	// Nella rimozione la mappa aveva solo «item»: «kind» vuoto non deve comparire.
	contractJSON(t, "item activity removed", itemActivity{Item: "WP-1"}, `{"item":"WP-1"}`)
	contractJSON(t, "dates", scheduledDates{Start: "2026-01-05", End: "2026-01-09"}, `{"start":"2026-01-05","end":"2026-01-09"}`)
	contractJSON(t, "progress activity", progressActivity{Percent: 42.5, Note: ""}, `{"percent":42.5,"note":""}`)
	contractJSON(t, "progress recorded", progressRecorded{Percent: 0}, `{"percent":0}`)
}

func TestPlanUpdatedPayload(t *testing.T) {
	contractJSON(t, "full", planUpdated{Changes: []planning.Change{{ID: "i1", Key: "WP-1", Start: "2026-01-05", End: "2026-01-09", Cause: "moved"}}},
		`{"changes":[{"id":"i1","key":"WP-1","start":"2026-01-05","end":"2026-01-09","cause":"moved"}]}`)
	contractJSON(t, "empty list", planUpdated{Changes: []planning.Change{}}, `{"changes":[]}`)
	// Come la mappa con «changes» nullo: l'assenza di modifiche non diventa una lista vuota.
	contractJSON(t, "nil list", planUpdated{}, `{"changes":null}`)
}

func TestSupplierPayloads(t *testing.T) {
	contractJSON(t, "decision", decisionPayload{Note: "ok"}, `{"note":"ok"}`)
	contractJSON(t, "deliverable", deliverablePayload{Deliverable: "DL-1"}, `{"deliverable":"DL-1"}`)
	contractJSON(t, "delivery", deliveryPayload{Deliverable: "DL-1", Note: ""}, `{"deliverable":"DL-1","note":""}`)

	// L'evento si aggiunge alla notifica, e «no_pm» solo quando il progetto non ha PM.
	claim := &claimNotice{WorkPackage: "WP-1", Number: 2}
	claim.setEvent("claim_submitted", false)
	contractJSON(t, "claim notice", claim, `{"work_package":"WP-1","number":2,"event":"claim_submitted"}`)
	claim.setEvent("claim_submitted", true)
	contractJSON(t, "claim notice no PM", claim, `{"work_package":"WP-1","number":2,"event":"claim_submitted","no_pm":true}`)

	delivered := &deliveryNotice{Deliverable: "DL-1"}
	delivered.setEvent("deliverable_delivered", false)
	contractJSON(t, "delivery notice", delivered, `{"deliverable":"DL-1","event":"deliverable_delivered"}`)
	delivered.setEvent("deliverable_delivered", true)
	contractJSON(t, "delivery notice no PM", delivered, `{"deliverable":"DL-1","event":"deliverable_delivered","no_pm":true}`)
}

func TestRevocationPayloads(t *testing.T) {
	contractJSON(t, "claim audit", revocationAudit{WorkPackageID: "w1", Number: contractInt(3), Note: "errore"},
		`{"work_package_id":"w1","number":3,"note":"errore"}`)
	// Per il deliverable l'audit non aveva «number».
	contractJSON(t, "deliverable audit", revocationAudit{WorkPackageID: "w1", Note: "errore"},
		`{"work_package_id":"w1","note":"errore"}`)
	contractJSON(t, "claim notice", revocationNotice{Event: "claim_revoked", Number: contractInt(3), Key: "SAL-3"},
		`{"event":"claim_revoked","number":3,"key":"SAL-3"}`)
	contractJSON(t, "deliverable notice", revocationNotice{Event: "deliverable_revoked", Key: "DL-1"},
		`{"event":"deliverable_revoked","key":"DL-1"}`)
}

func TestDependencyPayloads(t *testing.T) {
	contractJSON(t, "created full", dependencyCreated{Dependency: "d1", Milestone: "m1", Item: contractStr("i1"), NeedBy: contractStr("2026-02-01")},
		`{"dependency":"d1","milestone":"m1","item":"i1","need_by":"2026-02-01"}`)
	// «item» e «need_by» assenti erano nil nella mappa: chiave presente, valore null.
	contractJSON(t, "created nil", dependencyCreated{Dependency: "d1", Milestone: "m1"},
		`{"dependency":"d1","milestone":"m1","item":null,"need_by":null}`)
	contractJSON(t, "deleted", dependencyDeleted{Dependency: "d1"}, `{"dependency":"d1"}`)

	late := &dependencyLateNotice{Project: "P-1", Other: "P-2", Milestone: "M-1", Need: "2026-02-01", Date: "2026-02-10", Days: 9, Item: contractStr("WP-1")}
	late.setEvent("dependency_late", false)
	contractJSON(t, "late full", late,
		`{"project":"P-1","other":"P-2","milestone":"M-1","need":"2026-02-01","date":"2026-02-10","days":9,"item":"WP-1","event":"dependency_late"}`)
	// Senza data della milestone la mappa aveva date "" e senza voce niente «item».
	bare := &dependencyLateNotice{Project: "P-1", Other: "P-2", Milestone: "M-1", Need: "2026-02-01", Days: 0}
	bare.setEvent("dependency_late", true)
	contractJSON(t, "late bare", bare,
		`{"project":"P-1","other":"P-2","milestone":"M-1","need":"2026-02-01","date":"","days":0,"event":"dependency_late","no_pm":true}`)
}

func TestPhasePayloads(t *testing.T) {
	contractJSON(t, "gate docs", gateDocsActivity{Phase: "Analisi", Documents: []string{"A", "B"}}, `{"phase":"Analisi","documents":["A","B"]}`)
	contractJSON(t, "phase", phaseActivity{Phase: "Analisi"}, `{"phase":"Analisi"}`)
	contractJSON(t, "gate cancelled", gateCancelledActivity{Phase: "Analisi", Why: "gate_off"}, `{"phase":"Analisi","why":"gate_off"}`)
	contractJSON(t, "phase deleted", phaseDeleted{ProjectID: "p1", Name: "Analisi", GateCancelled: true},
		`{"project_id":"p1","name":"Analisi","gate_cancelled":true}`)
	contractJSON(t, "phase deleted no gate", phaseDeleted{ProjectID: "p1", Name: "Analisi"},
		`{"project_id":"p1","name":"Analisi","gate_cancelled":false}`)
	contractJSON(t, "phase removed", phaseRemovedActivity{Phase: "Analisi"}, `{"phase":"Analisi","gate_cancelled":false}`)
	contractJSON(t, "gate outcome", gateOutcomeActivity{Phase: "Analisi", Outcome: "approved", Comment: ""},
		`{"phase":"Analisi","outcome":"approved","comment":""}`)
}

func TestStagePayloads(t *testing.T) {
	contractJSON(t, "stage", stageActivity{Document: "Specifica"}, `{"document":"Specifica"}`)
	contractJSON(t, "fitted", stagesFitted{Template: "std", Added: []string{"Test"}, Removed: []string{"Analisi"}},
		`{"template":"std","added":["Test"],"removed":["Analisi"]}`)
	// Elenchi mai valorizzati: nel codice precedente erano slice nulle, quindi null e non [].
	contractJSON(t, "fitted nil", stagesFitted{Template: "std"}, `{"template":"std","added":null,"removed":null}`)
	contractJSON(t, "fitted empty", stagesFitted{Template: "std", Added: []string{}, Removed: []string{}},
		`{"template":"std","added":[],"removed":[]}`)
}

func TestSmallEventPayloads(t *testing.T) {
	contractJSON(t, "aligned", alignmentEvent{Project: "P-1", To: "In corso"}, `{"project":"P-1","to":"In corso"}`)
	contractJSON(t, "deadline event", deadlineEvent{Deadline: "2026-05-01"}, `{"deadline":"2026-05-01"}`)
	contractJSON(t, "retro project", retroProjectActivity{Project: "P-1", Retro: true}, `{"project":"P-1","retro":true}`)
	contractJSON(t, "retro request", retroRequestActivity{Request: "REQ-1"}, `{"request":"REQ-1"}`)
	contractJSON(t, "manager", managerEvent{Role: "project_manager", MemberID: "m1"}, `{"role":"project_manager","member_id":"m1"}`)
	contractJSON(t, "template saved", templateSaved{Key: "std", Phases: 4, Archived: false}, `{"key":"std","phases":4,"archived":false}`)
}

func TestSupplierInputKeepsAllKeys(t *testing.T) {
	// Il contenuto dell'evento era toMap(input): ogni campo, anche nullo, con la sua chiave.
	contractJSON(t, "empty", SupplierInput{},
		`{"supplier_updates":null,"contract_ref":null,"contract_amount_cents":null,"clear_amount":false,"contract_currency":null,"contact_id":null,"contract_id":null}`)
	on, amount := true, int64(1200000)
	contractJSON(t, "full", SupplierInput{SupplierUpdates: &on, ContractRef: contractStr("C-1"), AmountCents: &amount, ClearAmount: true,
		Currency: contractStr("EUR"), ContactID: contractStr("c1"), ContractID: contractStr("")},
		`{"supplier_updates":true,"contract_ref":"C-1","contract_amount_cents":1200000,"clear_amount":true,"contract_currency":"EUR","contact_id":"c1","contract_id":""}`)
}
