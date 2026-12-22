package projects

import (
	"testing"
	"time"

	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/modules/projects/supplier"
)

func contractWaitingRow(kind string) projectsql.WaitingRow {
	return projectsql.WaitingRow{
		Kind: kind, EID: "e1", Ref: contractStr("SAL-1"), Title: "SAL 1", Number: 1,
		ProjectID: "p1", ProjectRef: contractStr("P-1"), ProjectTitle: "Progetto",
		WpID: "w1", WpRef: contractStr("WP-1"), WpTitle: "Pacchetto",
		Since: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Note: "nota",
	}
}

// Il fornitore e chi decide hanno viste diverse: gli importi li vede solo chi pianifica o decide,
// «can_decide» segue il permesso, la percentuale manca per i deliverable.
func TestWaitingItemsPermissions(t *testing.T) {
	amount := int64(5000)
	claim := contractWaitingRow("claim")
	claim.HasPct, claim.Pct, claim.Amt, claim.DisplayName = true, 40, &amount, contractStr("Ada")
	const withAmount = `[{"kind":"claim","id":"e1","key":"SAL-1","title":"SAL 1","number":1,"percent":40,"amount_cents":5000,
		"project":{"id":"p1","key":"P-1","title":"Progetto"},"work_package":{"id":"w1","key":"WP-1","title":"Pacchetto"},
		"by":"Ada","since":"2026-01-02T03:04:05Z","note":"nota","can_decide":true}]`
	ContractJSON(t, "decide and plan", supplier.WaitingItems([]projectsql.WaitingRow{claim}, true, true), withAmount)

	// Chi non pianifica né decide: importo nullo, ma la riga resta con i suoi campi.
	ContractJSON(t, "no amounts", supplier.WaitingItems([]projectsql.WaitingRow{claim}, false, false),
		`[{"kind":"claim","id":"e1","key":"SAL-1","title":"SAL 1","number":1,"percent":40,"amount_cents":null,
		"project":{"id":"p1","key":"P-1","title":"Progetto"},"work_package":{"id":"w1","key":"WP-1","title":"Pacchetto"},
		"by":"Ada","since":"2026-01-02T03:04:05Z","note":"nota","can_decide":false}]`)

	// Chi pianifica ma non decide vede l'importo senza poter decidere.
	ContractJSON(t, "plan only", supplier.WaitingItems([]projectsql.WaitingRow{claim}, true, false),
		`[{"kind":"claim","id":"e1","key":"SAL-1","title":"SAL 1","number":1,"percent":40,"amount_cents":5000,
		"project":{"id":"p1","key":"P-1","title":"Progetto"},"work_package":{"id":"w1","key":"WP-1","title":"Pacchetto"},
		"by":"Ada","since":"2026-01-02T03:04:05Z","note":"nota","can_decide":false}]`)
}

func TestWaitingItemsMissingValues(t *testing.T) {
	d := contractWaitingRow("deliverable")
	d.Number, d.Ref, d.ProjectRef, d.WpRef = 0, nil, nil, nil
	ContractJSON(t, "deliverable", supplier.WaitingItems([]projectsql.WaitingRow{d}, true, true),
		`[{"kind":"deliverable","id":"e1","key":"","title":"SAL 1","number":0,"percent":null,"amount_cents":null,
		"project":{"id":"p1","key":"","title":"Progetto"},"work_package":{"id":"w1","key":"","title":"Pacchetto"},
		"by":null,"since":"2026-01-02T03:04:05Z","note":"nota","can_decide":true}]`)
}

// Nessuna riga: lista vuota e non null, come prima.
func TestWaitingItemsEmpty(t *testing.T) {
	ContractJSON(t, "empty", supplier.WaitingItems(nil, true, true), `[]`)
}

// Una percentuale zero dichiarata è diversa da una percentuale assente, e le righe non condividono il valore.
func TestWaitingItemsPercentPerRow(t *testing.T) {
	zero, forty, none := contractWaitingRow("claim"), contractWaitingRow("claim"), contractWaitingRow("deliverable")
	zero.HasPct, zero.Pct = true, 0
	forty.HasPct, forty.Pct = true, 40
	got := supplier.WaitingItems([]projectsql.WaitingRow{zero, forty, none}, false, false)
	if got[0].Percent == nil || *got[0].Percent != 0 || got[1].Percent == nil || *got[1].Percent != 40 || got[2].Percent != nil {
		t.Fatalf("percentuali sbagliate: %v %v %v", got[0].Percent, got[1].Percent, got[2].Percent)
	}
}
