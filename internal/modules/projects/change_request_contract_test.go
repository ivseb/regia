package projects

import (
	"testing"

	"regia/internal/modules/projects/change"
	"regia/internal/modules/projects/internal/changesql"
)

func contractChangeRow() changesql.ListChangesRow {
	return changesql.ListChangesRow{
		ID: "c1", Ref: "CR-1", Title: "Slitta", State: "Approvata", StateCategory: "done", Status: "approved", Origin: "manual",
		Reason: "ritardo", Deviations: []byte(`[]`), ToleranceDays: 5, ToleranceBudgetPct: 10, CreatedAt: "2026-01-02T03:04:05Z",
	}
}

// Il JSON di una change request è quello che il vecchio codice componeva scorrendo le colonne:
// elenchi mai nulli quando la colonna è `[]`, «blocked» solo con un codice, facoltativi a null.
func TestChangeFromRowMinimal(t *testing.T) {
	c, err := change.ChangeFromRow(contractChangeRow())
	if err != nil {
		t.Fatal(err)
	}
	ContractJSON(t, "minimal", c, `{"id":"c1","key":"CR-1","title":"Slitta","state":"Approvata","state_category":"done","status":"approved",
		"origin":"manual","reason":"ritardo","baseline":null,"new_baseline":null,"new_baseline_id":null,"approval_request_id":null,
		"blocked":null,"deviations":[],"budget_pct":null,"tolerance":{"days":5,"budget_pct":10},"proposed_end":null,"current_target":null,
		"proposed_budget_cents":null,"current_budget_cents":null,"created_at":"2026-01-02T03:04:05Z","created_by":null,"decided_at":null,
		"can_submit":false,"can_withdraw":false}`)
}

func TestChangeFromRowFull(t *testing.T) {
	row := contractChangeRow()
	baseline, newBaseline := int32(1), int32(2)
	row.Baseline, row.NewBaseline = &baseline, &newBaseline
	row.NewBaselineID, row.ApprovalRequestID = contractStr("b2"), contractStr("r1")
	code := "approval.missing"
	row.BlockedCode, row.BlockedParams = &code, []byte(`{"detail":"manca il PM"}`)
	row.Deviations = []byte(`[{"id":"i1","kind":"work_package","key":"WP-1","title":"Uno","baseline_end":"2026-01-01","end":null,"days":4}]`)
	pct, amount := 12.5, int64(100)
	row.BudgetPct, row.ProposedBudgetCents, row.CurrentBudgetCents = &pct, &amount, &amount
	row.ProposedEnd, row.CurrentTarget, row.DecidedAt, row.DisplayName = contractStr("2026-06-30"), contractStr("2026-05-31"), contractStr("2026-01-03T00:00:00Z"), contractStr("Ada")
	c, err := change.ChangeFromRow(row)
	if err != nil {
		t.Fatal(err)
	}
	ContractJSON(t, "full", c, `{"id":"c1","key":"CR-1","title":"Slitta","state":"Approvata","state_category":"done","status":"approved",
		"origin":"manual","reason":"ritardo","baseline":1,"new_baseline":2,"new_baseline_id":"b2","approval_request_id":"r1",
		"blocked":{"code":"approval.missing","params":{"detail":"manca il PM"}},
		"deviations":[{"id":"i1","kind":"work_package","key":"WP-1","title":"Uno","baseline_end":"2026-01-01","end":null,"days":4}],
		"budget_pct":12.5,"tolerance":{"days":5,"budget_pct":10},"proposed_end":"2026-06-30","current_target":"2026-05-31",
		"proposed_budget_cents":100,"current_budget_cents":100,"created_at":"2026-01-02T03:04:05Z","created_by":"Ada",
		"decided_at":"2026-01-03T00:00:00Z","can_submit":false,"can_withdraw":false}`)
}

// Un blocco senza parametri non scrive «params» (omitempty), come prima.
func TestChangeFromRowBlockedWithoutParams(t *testing.T) {
	row := contractChangeRow()
	code := "approval.missing"
	row.BlockedCode = &code
	c, err := change.ChangeFromRow(row)
	if err != nil {
		t.Fatal(err)
	}
	blocked := c.Blocked
	ContractJSON(t, "blocked", blocked, `{"code":"approval.missing"}`)
}

// Deviazioni che non sono JSON valido erano un errore, non una lista vuota in silenzio.
func TestChangeFromRowBadDeviations(t *testing.T) {
	row := contractChangeRow()
	row.Deviations = nil
	if _, err := change.ChangeFromRow(row); err == nil {
		t.Fatal("attesa un errore con deviazioni assenti")
	}
}
