// Package returnplan descrive che cosa torna, e a chi, quando un lavoro lascia i soldi che non ha usato. Non legge e non scrive il database.
package returnplan

import (
	"encoding/json"
	"time"
)

// ReturnLine è un nodo dell'elemento da cui qualcosa torna al padre.
type ReturnLine struct {
	AllocationID     string `json:"allocation_id"`
	ElementKey       string `json:"element_key"`
	Label            string `json:"label"`
	PeriodID         string `json:"period_id"`
	Period           string `json:"period"`
	FiscalYear       string `json:"fiscal_year"`
	ParentID         string `json:"parent_id"`
	ParentLabel      string `json:"parent_label"`
	AllocatedCents   int64  `json:"allocated_cents"`
	DistributedCents int64  `json:"distributed_cents"`
	UsedCents        int64  `json:"used_cents"` // già ordinato o speso
	ReturnCents      int64  `json:"return_cents"`
	OverCents        int64  `json:"over_cents"` // approvato o speso oltre il budget: niente da restituire
}

// ReturnTarget: il padre che riceve e quanto.
type ReturnTarget struct {
	ParentID    string `json:"parent_id"`
	ParentLabel string `json:"parent_label"`
	Period      string `json:"period"`
	FiscalYear  string `json:"fiscal_year"`
	Cents       int64  `json:"cents"`
}

// ReturnPreview è ciò che tornerebbe e a chi.
type ReturnPreview struct {
	Lines      []ReturnLine `json:"lines"`
	TotalCents int64        `json:"total_cents"`
	// ByTarget: quanto torna a ciascun padre («74 k€ al plafond 2027 della Direzione Sinistri»).
	ByTarget []ReturnTarget `json:"by_target"`
	// SkippedPeriods: i periodi chiusi o in chiusura, dove non si restituisce niente.
	SkippedPeriods []SkippedPeriod `json:"skipped_periods"`
}

// SkippedPeriod è un periodo in cui non si restituisce niente; Status è closing o closed.
type SkippedPeriod struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// ReturnResult è l'esito della conferma.
type ReturnResult struct {
	BatchID string `json:"batch_id"`
	ReturnPreview
}

// Targets raggruppa per padre ciò che torna, nell'ordine in cui compaiono i padri.
func Targets(lines []ReturnLine) []ReturnTarget {
	out := []ReturnTarget{}
	targets := map[string]*ReturnTarget{}
	var order []string
	for _, l := range lines {
		if l.ReturnCents == 0 {
			continue
		}
		t := targets[l.ParentID]
		if t == nil {
			t = &ReturnTarget{ParentID: l.ParentID, ParentLabel: l.ParentLabel, Period: l.Period, FiscalYear: l.FiscalYear}
			targets[l.ParentID] = t
			order = append(order, l.ParentID)
		}
		t.Cents += l.ReturnCents
	}
	for _, id := range order {
		out = append(out, *targets[id])
	}
	return out
}

// ProjectReturnRecord è la restituzione registrata alla chiusura di un progetto.
type ProjectReturnRecord struct {
	ID         string       `json:"id"`
	ReturnID   *string      `json:"return_id"`
	BatchID    string       `json:"batch_id"`
	Reason     string       `json:"reason"`
	TotalCents int64        `json:"total_cents"`
	Lines      []ReturnLine `json:"lines"`
	CreatedAt  time.Time    `json:"created_at"`
}

// ReadLines legge le righe salvate con la restituzione: un elenco vuoto, mai nullo.
func ReadLines(raw []byte) ([]ReturnLine, error) {
	out := []ReturnLine{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []ReturnLine{}
	}
	return out, nil
}
