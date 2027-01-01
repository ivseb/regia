package finance

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"regia/internal/modules/finance/internal/budgetsql"
)

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Il contenuto del registro e delle notifiche deve restare quello che scrivevano le vecchie mappe.
func TestBudgetPayloadsKeepKeys(t *testing.T) {
	req := "r1"
	cases := []struct {
		name string
		got  any
		want any
	}{
		{"alloc transfer", allocTransferPayload{From: "a", To: "b", AmountCents: 5, ApprovalKind: "none"},
			map[string]any{"from": "a", "to": "b", "amount_cents": 5, "approval_kind": "none"}},
		{"alloc transfer con richiesta", allocTransferPayload{From: "a", To: "b", AmountCents: 5, ApprovalKind: "body", ApprovalRequestID: &req},
			map[string]any{"from": "a", "to": "b", "amount_cents": 5, "approval_kind": "body", "approval_request_id": "r1"}},
		{"budget transfer", budgetTransferPayload{FromLineID: "f", ToLineID: "t", AmountCents: 7, FromElementID: "fe", ToElementID: "te", ReasonSHA256: "h"},
			map[string]any{"from_line_id": "f", "to_line_id": "t", "amount_cents": 7, "from_element_id": "fe", "to_element_id": "te", "reason_sha256": "h"}},
		{"avviso di fine periodo", periodClosingNotice{Event: "period_closing", PeriodID: "p", Period: "P", NodeID: "n", Node: "N", ResidualCents: 9, Days: 3},
			map[string]any{"event": "period_closing", "period_id": "p", "period": "P", "node_id": "n", "node": "N", "residual_cents": 9, "days": 3}},
	}
	for _, c := range cases {
		var g, w map[string]any
		if err := json.Unmarshal([]byte(jsonOf(t, c.got)), &g); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(jsonOf(t, c.want)), &w); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(g, w) {
			t.Errorf("%s: %v, atteso %v", c.name, g, w)
		}
	}
}

// Una riga della query diventa il Budget con gli stessi nomi JSON, i nulli come null e gli interi come interi.
func TestBudgetFromRowJSON(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	row := budgetsql.GetBudgetRow{ID: "b", ElementID: "e", ElementKey: "DEM-1", ElementTitle: "T", FiscalYearID: "fy", FiscalYear: "2026", Kind: "requested",
		Version: 2, Status: "draft", Note: "n", TotalCents: 1200, EffectiveCents: 1100, CreatedAt: at, AllocationAuto: true}
	b := budgetFromRow(row)
	b.Lines = nil
	want := `{"id":"b","element_id":"e","element_key":"DEM-1","element_title":"T","fiscal_year_id":"fy","fiscal_year":"2026","kind":"requested","version":2,` +
		`"status":"draft","note":"n","decision_note":null,"based_on_id":null,"total_cents":1200,"later_cents":0,"effective_cents":1100,"returned_cents":0,"approval_request_id":null,` +
		`"approval_status":null,"approved_by":null,"approved_at":null,"submitted_at":null,"created_at":"2026-01-02T03:04:05Z","can_edit":false,` +
		`"pending_transfers":false,"allocation_id":null,"allocation_auto":true,"last_outcome":null,"presented_cents":null,"approved_target_cents":null,"reduction_reason":null}`
	if got := jsonOf(t, b); got != want {
		t.Errorf("%s\natteso %s", got, want)
	}
}
