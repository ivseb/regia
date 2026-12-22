package projects

import (
	"encoding/json"
	"reflect"
	"testing"

	"regia/internal/modules/projects/change"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/plan"
	"regia/internal/modules/projects/program"
	"regia/internal/modules/projects/supplier"
)

// ContractJSON confronta il JSON di un valore con quello atteso, chiave per chiave: distingue
// una chiave assente da `null` e da `[]`, cosa che una semplice uguaglianza di testo non farebbe
// (l'ordine delle chiavi non conta, come per le mappe che il codice precedente scriveva).
func ContractJSON(t *testing.T, name string, got any, want string) {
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
	ContractJSON(t, "opened activity", change.ChangeOpenedActivity{ChangeRequest: "CR-1", Origin: "manual"},
		`{"change_request":"CR-1","origin":"manual"}`)
	ContractJSON(t, "opened audit", change.ChangeOpenedAudit{ProjectID: "p1", Origin: "tolerance", Deviations: 3},
		`{"project_id":"p1","origin":"tolerance","deviations":3}`)
	ContractJSON(t, "opened audit zero", change.ChangeOpenedAudit{},
		`{"project_id":"","origin":"","deviations":0}`)
	ContractJSON(t, "withdrawn activity", change.ChangeWithdrawnActivity{ChangeRequest: "CR-1", Was: "pending"},
		`{"change_request":"CR-1","was":"pending"}`)
	ContractJSON(t, "withdrawn audit full", change.ChangeWithdrawnAudit{ProjectID: "p1", Status: "pending", ApprovalRequestID: contractStr("r1")},
		`{"project_id":"p1","status":"pending","approval_request_id":"r1"}`)
	// Senza richiesta di approvazione la chiave c'è e vale null (nella mappa era un puntatore nullo).
	ContractJSON(t, "withdrawn audit nil", change.ChangeWithdrawnAudit{ProjectID: "p1", Status: "draft"},
		`{"project_id":"p1","status":"draft","approval_request_id":null}`)
	ContractJSON(t, "deadline", change.ChangeDeadline{Deadline: "2026-03-31", ChangeRequest: "cr-id"},
		`{"deadline":"2026-03-31","change_request":"cr-id"}`)
	ContractJSON(t, "closed activity", change.ChangeClosedActivity{Outcome: "approved", Comment: ""},
		`{"outcome":"approved","comment":""}`)
}

func TestItemPayloads(t *testing.T) {
	ContractJSON(t, "created", core.ItemCreated{ProjectID: "p1"}, `{"project_id":"p1"}`)
	ContractJSON(t, "item activity with kind", core.ItemActivity{Item: "WP-1", Kind: "work_package"}, `{"item":"WP-1","kind":"work_package"}`)
	// Nella rimozione la mappa aveva solo «item»: «kind» vuoto non deve comparire.
	ContractJSON(t, "item activity removed", core.ItemActivity{Item: "WP-1"}, `{"item":"WP-1"}`)
	ContractJSON(t, "dates", core.ScheduledDates{Start: "2026-01-05", End: "2026-01-09"}, `{"start":"2026-01-05","end":"2026-01-09"}`)
	ContractJSON(t, "progress activity", core.ProgressActivity{Percent: 42.5, Note: ""}, `{"percent":42.5,"note":""}`)
	ContractJSON(t, "progress recorded", core.ProgressRecorded{Percent: 0}, `{"percent":0}`)
}

func TestSupplierPayloads(t *testing.T) {
	ContractJSON(t, "decision", core.DecisionPayload{Note: "ok"}, `{"note":"ok"}`)
	ContractJSON(t, "deliverable", core.DeliverablePayload{Deliverable: "DL-1"}, `{"deliverable":"DL-1"}`)
	ContractJSON(t, "delivery", core.DeliveryPayload{Deliverable: "DL-1", Note: ""}, `{"deliverable":"DL-1","note":""}`)

	// L'evento si aggiunge alla notifica, e «no_pm» solo quando il progetto non ha PM.
	claim := &core.ClaimNotice{WorkPackage: "WP-1", Number: 2}
	claim.SetEvent("claim_submitted", false)
	ContractJSON(t, "claim notice", claim, `{"work_package":"WP-1","number":2,"event":"claim_submitted"}`)
	claim.SetEvent("claim_submitted", true)
	ContractJSON(t, "claim notice no PM", claim, `{"work_package":"WP-1","number":2,"event":"claim_submitted","no_pm":true}`)

	delivered := &core.DeliveryNotice{Deliverable: "DL-1"}
	delivered.SetEvent("deliverable_delivered", false)
	ContractJSON(t, "delivery notice", delivered, `{"deliverable":"DL-1","event":"deliverable_delivered"}`)
	delivered.SetEvent("deliverable_delivered", true)
	ContractJSON(t, "delivery notice no PM", delivered, `{"deliverable":"DL-1","event":"deliverable_delivered","no_pm":true}`)
}

func TestRevocationPayloads(t *testing.T) {
	ContractJSON(t, "claim audit", supplier.RevocationAudit{WorkPackageID: "w1", Number: contractInt(3), Note: "errore"},
		`{"work_package_id":"w1","number":3,"note":"errore"}`)
	// Per il deliverable l'audit non aveva «number».
	ContractJSON(t, "deliverable audit", supplier.RevocationAudit{WorkPackageID: "w1", Note: "errore"},
		`{"work_package_id":"w1","note":"errore"}`)
	ContractJSON(t, "claim notice", supplier.RevocationNotice{Event: "claim_revoked", Number: contractInt(3), Key: "SAL-3"},
		`{"event":"claim_revoked","number":3,"key":"SAL-3"}`)
	ContractJSON(t, "deliverable notice", supplier.RevocationNotice{Event: "deliverable_revoked", Key: "DL-1"},
		`{"event":"deliverable_revoked","key":"DL-1"}`)
}

func TestDependencyPayloads(t *testing.T) {
	ContractJSON(t, "created full", program.DependencyCreated{Dependency: "d1", Milestone: "m1", Item: contractStr("i1"), NeedBy: contractStr("2026-02-01")},
		`{"dependency":"d1","milestone":"m1","item":"i1","need_by":"2026-02-01"}`)
	// «item» e «need_by» assenti erano nil nella mappa: chiave presente, valore null.
	ContractJSON(t, "created nil", program.DependencyCreated{Dependency: "d1", Milestone: "m1"},
		`{"dependency":"d1","milestone":"m1","item":null,"need_by":null}`)
	ContractJSON(t, "deleted", program.DependencyDeleted{Dependency: "d1"}, `{"dependency":"d1"}`)

	late := &program.DependencyLateNotice{Project: "P-1", Other: "P-2", Milestone: "M-1", Need: "2026-02-01", Date: "2026-02-10", Days: 9, Item: contractStr("WP-1")}
	late.SetEvent("dependency_late", false)
	ContractJSON(t, "late full", late,
		`{"project":"P-1","other":"P-2","milestone":"M-1","need":"2026-02-01","date":"2026-02-10","days":9,"item":"WP-1","event":"dependency_late"}`)
	// Senza data della milestone la mappa aveva date "" e senza voce niente «item».
	bare := &program.DependencyLateNotice{Project: "P-1", Other: "P-2", Milestone: "M-1", Need: "2026-02-01", Days: 0}
	bare.SetEvent("dependency_late", true)
	ContractJSON(t, "late bare", bare,
		`{"project":"P-1","other":"P-2","milestone":"M-1","need":"2026-02-01","date":"","days":0,"event":"dependency_late","no_pm":true}`)
}

func TestPhasePayloads(t *testing.T) {
	ContractJSON(t, "gate docs", gates.GateDocsActivity{Phase: "Analisi", Documents: []string{"A", "B"}}, `{"phase":"Analisi","documents":["A","B"]}`)
	ContractJSON(t, "phase", plan.PhaseActivity{Phase: "Analisi"}, `{"phase":"Analisi"}`)
	ContractJSON(t, "gate cancelled", gates.GateCancelledActivity{Phase: "Analisi", Why: "gate_off"}, `{"phase":"Analisi","why":"gate_off"}`)
	ContractJSON(t, "phase deleted", plan.PhaseDeleted{ProjectID: "p1", Name: "Analisi", GateCancelled: true},
		`{"project_id":"p1","name":"Analisi","gate_cancelled":true}`)
	ContractJSON(t, "phase deleted no gate", plan.PhaseDeleted{ProjectID: "p1", Name: "Analisi"},
		`{"project_id":"p1","name":"Analisi","gate_cancelled":false}`)
	ContractJSON(t, "phase removed", plan.PhaseRemovedActivity{Phase: "Analisi"}, `{"phase":"Analisi","gate_cancelled":false}`)
	ContractJSON(t, "gate outcome", gates.GateOutcomeActivity{Phase: "Analisi", Outcome: "approved", Comment: ""},
		`{"phase":"Analisi","outcome":"approved","comment":""}`)
}

func TestStagePayloads(t *testing.T) {
	ContractJSON(t, "stage", plan.StageActivity{Document: "Specifica"}, `{"document":"Specifica"}`)
	ContractJSON(t, "fitted", plan.StagesFitted{Template: "std", Added: []string{"Test"}, Removed: []string{"Analisi"}},
		`{"template":"std","added":["Test"],"removed":["Analisi"]}`)
	// Elenchi mai valorizzati: nel codice precedente erano slice nulle, quindi null e non [].
	ContractJSON(t, "fitted nil", plan.StagesFitted{Template: "std"}, `{"template":"std","added":null,"removed":null}`)
	ContractJSON(t, "fitted empty", plan.StagesFitted{Template: "std", Added: []string{}, Removed: []string{}},
		`{"template":"std","added":[],"removed":[]}`)
}

func TestSmallEventPayloads(t *testing.T) {
	ContractJSON(t, "aligned", plan.AlignmentEvent{Project: "P-1", To: "In corso"}, `{"project":"P-1","to":"In corso"}`)
	ContractJSON(t, "deadline event", plan.DeadlineEvent{Deadline: "2026-05-01"}, `{"deadline":"2026-05-01"}`)
	ContractJSON(t, "retro project", change.RetroProjectActivity{Project: "P-1", Retro: true}, `{"project":"P-1","retro":true}`)
	ContractJSON(t, "retro request", change.RetroRequestActivity{Request: "REQ-1"}, `{"request":"REQ-1"}`)
	ContractJSON(t, "manager", core.ManagerEvent{Role: "project_manager", MemberID: "m1"}, `{"role":"project_manager","member_id":"m1"}`)
	ContractJSON(t, "template saved", plan.TemplateSaved{Key: "std", Phases: 4, Archived: false}, `{"key":"std","phases":4,"archived":false}`)
}

func TestSupplierInputKeepsAllKeys(t *testing.T) {
	// Il contenuto dell'evento era toMap(input): ogni campo, anche nullo, con la sua chiave.
	ContractJSON(t, "empty", supplier.SupplierInput{},
		`{"supplier_updates":null,"contract_ref":null,"contract_amount_cents":null,"clear_amount":false,"contract_currency":null,"contact_id":null,"contract_id":null}`)
	on, amount := true, int64(1200000)
	ContractJSON(t, "full", supplier.SupplierInput{SupplierUpdates: &on, ContractRef: contractStr("C-1"), AmountCents: &amount, ClearAmount: true,
		Currency: contractStr("EUR"), ContactID: contractStr("c1"), ContractID: contractStr("")},
		`{"supplier_updates":true,"contract_ref":"C-1","contract_amount_cents":1200000,"clear_amount":true,"contract_currency":"EUR","contact_id":"c1","contract_id":""}`)
}
