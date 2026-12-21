package demand

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
)

// Il budget nelle condizioni dei processi. Regola: «la
// richiesta deve essere approvata dopo che il budget è statoState         string `json:"state"` // none | draft | submitted | approved». Il budget ha un suo ciclo
// (bozza → inviato → approvato, finance/budget.go), slegato da quello della richiesta: perché un
// processo possa aspettarlo, il suo stato diventa un fatto delle condizioni.
//
//   - approved_budget: l'importo approvato in euro (lo stesso che calcola il modulo finanza per le
//     richieste, finance.go); per un progetto somma il budget approvato del progetto e delle richieste
//     da cui nasce. «approved_budget: >0» vuol dire «c'è un budget approvato».
//   - budget_status: lo stato della versione più recente della proposta: draft, submitted, approved;
//     senza budget il fatto manca («budget_status: assente»).
//
// I fatti valgono per le richieste e per i progetti.

// Stati della proposta di budget, come si scrivono nelle condizioni.
const (
	BudgetNone      = "none"
	BudgetDraft     = "draft"
	BudgetSubmitted = "submitted"
	BudgetApproved  = "approved"
)

var budgetStates = map[string]string{"draft": BudgetDraft, "submitted": BudgetSubmitted, "approved": BudgetApproved}

// BudgetState è lo stato del budget di un elemento. L'esercizio è quello del periodo di budget indicato
// sulla richiesta; senza, uno qualunque.
type BudgetState struct {
	Approved bool `json:"approved"`
	// ApprovedCents: il totale approvato (non la previsione a finire), anche delle richieste d'origine.
	ApprovedCents int64  `json:"approved_cents"`
	State         string `json:"state"` // nessuno | bozza | inviato | approvato
	// Element: la chiave dell'elemento che ha il budget (il progetto o la richiesta d'origine).
	Element string `json:"element,omitempty"`
}

// BudgetStateOf legge lo stato del budget dell'elemento (e, per un progetto, delle sue richieste).
func BudgetStateOf(ctx context.Context, tx pgx.Tx, elementID string) (BudgetState, error) {
	out := BudgetState{State: BudgetNone}
	row, err := requestsql.New(tx).BudgetState(ctx, &elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Approved, out.Element, out.ApprovedCents = row.Approved, row.ElementKey, row.ApprovedCents
	if s, ok := budgetStates[row.Status]; ok {
		out.State = s
	}
	return out, nil
}

func budgetFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	st, err := BudgetStateOf(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	// Per le richieste lo calcola anche il modulo finanza (stesso valore): qui c'è anche senza di lui.
	f.Set("approved_budget", float64(st.ApprovedCents)/100)
	// Senza budget il fatto manca: «budget_status: assente» (nelle condizioni «none» vuol dire assente).
	if st.State != BudgetNone {
		f.Set("budget_status", st.State)
	}
	return nil
}

// budgetFactInfo descrive i fatti nell'editor dei processi.
var budgetFactInfo = []engine.FactInfo{
	{Key: "approved_budget", Name: "Budget approvato (euro; >0 = c'è un budget approvato)", Kind: "number", Example: ">0"},
	{Key: "budget_status", Name: "Stato della proposta di budget", Kind: "text", Values: []string{BudgetDraft, BudgetSubmitted, BudgetApproved},
		ValueNames: map[string]string{BudgetDraft: "in bozza", BudgetSubmitted: "in approvazione", BudgetApproved: "approvata"}},
}

// registerBudgetFacts collega i fatti del budget alle richieste e ai progetti (l'importo approvato delle
// richieste lo calcola il modulo finanza; qui lo si descrive per l'editor dei processi).
func registerBudgetFacts(eng *engine.Service) {
	eng.Facts(TypeKey, budgetFacts)
	eng.DescribeFacts(TypeKey, budgetFactInfo...)
	eng.Facts("project", budgetFacts)
	eng.DescribeFacts("project", budgetFactInfo...)
}
