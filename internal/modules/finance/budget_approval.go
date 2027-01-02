package finance

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/modules/finance/internal/workmoney"
	"regia/internal/platform/sqlval"
)

// Submit manda in approvazione una versione in bozza con il motore di approvazione
// (politica "@budget", soglie sul totale). Senza politica, o con una regola senza passi,
// la versione è approvata subito da chi la invia, se segue la finanza; altrimenti decide la finanza. La previsione a
// finire non si approva: si pubblica.
func (s *Service) Submit(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Budget, error) {
	b, _, _, err := s.draft(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if s.Asks != nil {
		if err := s.Asks.Submitting(ctx, tx, actor, b); err != nil {
			return nil, err
		}
	}
	return s.submitDraft(ctx, tx, actor, b, CanGovern(actor))
}

// SubmitFor è Submit per chi ha fatto nascere la versione senza poter scrivere i budget (CreateFor). Anche se segue la finanza
// non se la approva da solo: senza regole decide un altro, e solo se non c'è nessun altro vale subito.
func (s *Service) SubmitFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Budget, error) {
	b, err := s.Budget(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	alone := false
	if CanGovern(actor) {
		_, err := s.financeDeciders(ctx, tx, actor)
		var nobody *engine.ValidationError
		if alone = errors.As(err, &nobody); err != nil && !alone {
			return nil, err
		}
	}
	return s.submitDraft(ctx, tx, actor, b, alone)
}

// submitDraft manda in approvazione una bozza; decides: senza una regola chi la invia la approva da sé.
func (s *Service) submitDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, b *Budget, decides bool) (*Budget, error) {
	if len(b.Lines) == 0 {
		return nil, engine.InvalidCode("validation.finance.budget_no_lines", "lines", "la versione non ha righe")
	}
	if b.Kind == "revised" && b.BasedOnID != nil {
		pending, err := budgetsql.New(tx).BudgetBasePendingTransfers(ctx, *b.BasedOnID)
		if err != nil {
			return nil, err
		}
		if pending {
			return nil, engine.InvalidCode("validation.finance.budget_pending_transfers", "status", "ci sono spostamenti in attesa su questo budget: decidili prima di rivederlo")
		}
	}
	q := budgetsql.New(tx)
	declined, err := q.AllocationDeclined(ctx, b.ID)
	if err != nil {
		return nil, err
	}
	if b.AllocationID == nil && b.Kind != "forecast" {
		if err := s.autoLinkProposedAllocation(ctx, tx, q, b, declined); err != nil {
			return nil, err
		}
	}
	if w, err := s.held(ctx, tx, b); err != nil {
		return nil, err
	} else if w != nil && w.InApproval {
		return nil, engine.InvalidParam("validation.finance.budget_in_campaign", "status", "campaign", w.Campaign,
			"questo budget si approva insieme alle altre richieste della campagna «%s»: aspetta quella decisione", w.Campaign)
	} else if w != nil {
		return nil, engine.InvalidParam("validation.finance.budget_waits_campaign", "status", "campaign", w.Campaign,
			"i budget dell'anno vanno in approvazione dopo la chiusura della campagna «%s»", w.Campaign)
	}
	if err := s.checkBudgetFits(ctx, tx, b); err != nil {
		return nil, err
	}
	if in, err := s.campaignCovers(ctx, tx, b); err != nil {
		return nil, err
	} else if in != nil {
		if err := s.approveDecided(ctx, tx, actor, q, b.ID, *in); err != nil {
			return nil, err
		}
		return s.Budget(ctx, tx, actor, b.ID)
	}
	if err := q.MarkBudgetSubmitting(ctx, b.ID); err != nil {
		return nil, err
	}
	if b.Kind != "forecast" {
		submitted, err := s.submitForApproval(ctx, tx, actor, q, b, decides)
		if err != nil {
			return nil, err
		}
		if submitted {
			return s.Budget(ctx, tx, actor, b.ID)
		}
	}
	if err := s.approve(ctx, tx, actor, b.ID); err != nil {
		return nil, err
	}
	if _, err := s.decidedAsk(ctx, tx, actor, b.ID, "approved", ""); err != nil {
		return nil, err
	}
	return s.Budget(ctx, tx, actor, b.ID)
}

// checkBudgetFits controlla all'invio che il budget stia nello stanziamento del nodo e nel plafond dell'esercizio (la previsione no).
func (s *Service) checkBudgetFits(ctx context.Context, tx pgx.Tx, b *Budget) error {
	if b.AllocationID != nil && b.Kind != "forecast" {
		// Meglio saperlo all'invio che all'approvazione: il budget deve stare nello stanziamento.
		// Vale anche per il nodo proposto dall'unità richiedente: un budget che non ci sta non parte, altrimenti
		// proseguirebbe senza nodo e verrebbe approvato fuori dai tetti. Chi lo invia
		// lo riduce, sceglie un altro nodo o chiede un trasferimento.
		if err := s.commitCheck(ctx, tx, b.ID, *b.AllocationID); err != nil {
			return err
		}
	}
	if b.Kind != "forecast" {
		// Il plafond dell'esercizio vale per tutti gli approvati, con o senza area.
		if err := s.ceilingCheck(ctx, tx, b.ID); err != nil {
			return err
		}
	}
	return nil
}

// submitForApproval apre la richiesta di approvazione di un budget; dice se è stata aperta (altrimenti, senza politica,
// il chiamante approva subito la versione).
func (s *Service) submitForApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *budgetsql.Queries, b *Budget, decides bool) (bool, error) {
	el, err := s.eng.Get(ctx, tx, actor, b.ElementID)
	if err != nil {
		return false, err
	}
	label := fmt.Sprintf("Budget %s · v%d", b.FiscalYear, b.Version)
	total := b.TotalCents + b.LaterCents // si firma tutto, anche ciò che resta promesso
	reqID, err := s.openBudgetApproval(ctx, tx, actor, el, b, label, total)
	if err != nil {
		return false, err
	}
	if reqID == "" {
		if decides {
			return false, nil
		}
		// Nessuna regola: chi segue la finanza lo approva inviandolo, ma chi ha scritto la richiesta non si approva i soldi da sé.
		who, err := s.financeDeciders(ctx, tx, actor)
		if err != nil {
			return false, err
		}
		if reqID, err = s.ap.OpenSubjectRule(ctx, tx, actor, el, subjectBudget, label, total, *anyOf(who)); err != nil {
			return false, err
		}
	}
	if err := q.MarkBudgetSubmitted(ctx, budgetsql.MarkBudgetSubmittedParams{ID: b.ID, ApprovalRequestID: &reqID}); err != nil {
		return false, err
	}
	if s.Asks != nil {
		if err := s.Asks.Submitted(ctx, tx, actor, b.ID, reqID); err != nil {
			return false, err
		}
	}
	err = audTyped(ctx, tx, actor, "budget.submit", "budget", b.ID, struct {
		ApprovalRequestID string `json:"approval_request_id"`
		TotalCents        int64  `json:"total_cents"`
	}{reqID, total})
	return err == nil, err
}

// autoLinkProposedAllocation collega a un budget senza nodo quello proposto dall'unità richiedente, oppure ferma l'invio
// se il nodo non si può scegliere da soli.
func (s *Service) autoLinkProposedAllocation(ctx context.Context, tx pgx.Tx, q *budgetsql.Queries, b *Budget, declined bool) error {
	// Senza nodo: se l'unità richiedente (o una sopra di lei) ne ha uno nell'esercizio, il budget deve attingere da un
	// nodo, altrimenti resterebbe fuori dai tetti. Il primo budget lo prende da solo; se il nodo è stato tolto a mano,
	// o è la revisione di un budget nato senza, l'invio si ferma e chi lo invia sceglie il nodo.
	p, err := s.proposeAllocation(ctx, tx, b.ElementID, b.FiscalYearID, b.TotalCents+b.LaterCents)
	if err != nil {
		return err
	}
	if p.AllocationID != "" {
		if declined || b.Kind != "requested" {
			return engine.InvalidParams("validation.finance.budget_needs_allocation", "allocation_id", map[string]any{"label": p.Label},
				"scegli quale area paga prima di inviare il budget: «%s» ha dei soldi in questo esercizio", p.Label)
		}
		if err := q.AutoLinkAllocation(ctx, budgetsql.AutoLinkAllocationParams{ID: b.ID, AllocationID: &p.AllocationID}); err != nil {
			return err
		}
		b.AllocationID = &p.AllocationID
		b.AllocationAuto = true
	}
	return nil
}

// approve rende corrente la versione: la precedente approvata (dello stesso genere)
// diventa superseded. Poi aggiorna la graduatoria se l'esercizio la alimenta.
func (s *Service) approve(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	q := budgetsql.New(tx)
	subject, err := q.ApprovalSubject(ctx, id)
	if err != nil {
		return err
	}
	elementID, fyID, kind, total := subject.ElementID, subject.FiscalYearID, subject.Kind, subject.TotalCents
	if err := q.SupersedeBudgets(ctx, budgetsql.SupersedeBudgetsParams{ElementID: elementID, FiscalYearID: fyID, Kind: kind, ID: id}); err != nil {
		return err
	}
	// L'approvazione impegna lo stanziamento da cui il budget attinge.
	allocID, err := q.BudgetAllocationID(ctx, id)
	if err != nil {
		return err
	}
	if allocID != nil && kind != "forecast" {
		if err := s.commitCheck(ctx, tx, id, *allocID); err != nil {
			return err
		}
	}
	if kind != "forecast" {
		if err := s.ceilingCheck(ctx, tx, id); err != nil {
			return err
		}
	}
	if err := q.MarkBudgetApproved(ctx, budgetsql.MarkBudgetApprovedParams{ID: id, ApprovedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	if err := q.PromiseLaterYears(ctx, id); err != nil {
		return err
	}
	if err := audTyped(ctx, tx, actor, "budget.approve", "budget", id, struct {
		ElementID  string `json:"element_id"`
		Kind       string `json:"kind"`
		TotalCents int64  `json:"total_cents"`
	}{elementID, kind, total}); err != nil {
		return err
	}
	if kind != "forecast" {
		if err := s.syncPortfolio(ctx, tx, actor, fyID); err != nil {
			return err
		}
	}
	// Un budget approvato dopo la fine del lavoro copre ciò che è già speso e lascia subito il resto.
	if err := WithFinance(ctx, tx, func() error { return s.settleWork(ctx, tx, actor, elementID) }); err != nil {
		return err
	}
	return s.changed(ctx, tx, actor, elementID)
}

// closeBudget applica l'esito dell'approvazione: approvata → versione corrente;
// respinta o rinviata → torna in bozza con la motivazione.
func (s *Service) closeBudget(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, outcome, comment string) error {
	q := budgetsql.New(tx)
	id, err := q.SubmittedBudgetByRequest(ctx, reqID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // la versione è stata eliminata o già decisa
	}
	if err != nil {
		return err
	}
	switch outcome {
	case "approved", "approved_with_conditions":
		if err := s.applyApprovedTarget(ctx, tx, actor, id, reqID); err != nil {
			return err
		}
		if err := s.approve(ctx, tx, actor, id); err != nil {
			return err
		}
		if _, err := s.decidedAsk(ctx, tx, actor, id, outcome, comment); err != nil {
			return err
		}
		return s.closeTogether(ctx, tx, actor, id) // una catena sola (chain.go)
	}
	st, err := q.ApprovedTargetState(ctx, id)
	if err != nil {
		return err
	}
	if err := q.ReturnBudgetToDraft(ctx, budgetsql.ReturnBudgetToDraftParams{ID: id, DecisionNote: sqlval.OptionalString(comment)}); err != nil {
		return err
	}
	told, err := s.decidedAsk(ctx, tx, actor, id, outcome, comment)
	if err != nil {
		return err
	}
	if outcome == "cancelled" { // ritirata da chi l'aveva inviata (approval.Service.Withdraw)
		return audTyped(ctx, tx, actor, "budget.withdrawn", "budget", id, struct {
			Reason            string `json:"reason"`
			ApprovalRequestID string `json:"approval_request_id"`
		}{comment, reqID})
	}
	if !told {
		if err := workmoney.TellReturned(ctx, tx, actor, st.ElementID, st.CreatedBy, outcome, st.TotalCents, comment); err != nil {
			return err
		}
	}
	return audTyped(ctx, tx, actor, "budget.returned", "budget", id, struct {
		Outcome           string `json:"outcome"`
		ApprovalRequestID string `json:"approval_request_id"`
	}{outcome, reqID})
}

func (s *Service) decidedAsk(ctx context.Context, tx pgx.Tx, actor engine.Actor, budgetID, outcome, comment string) (bool, error) {
	if s.Asks == nil {
		return false, nil
	}
	return s.Asks.Decided(ctx, tx, actor, budgetID, outcome, comment)
}

// BudgetReview è un budget portato in decisione, con la versione precedente per il confronto:
// chi decide vede le righe senza avere il permesso della finanza.
type BudgetReview struct {
	Budget   *Budget `json:"budget"`
	Previous *Budget `json:"previous"`
	// Changes: per categoria, il totale prima e dopo (solo le categorie che cambiano).
	Changes []BudgetChange `json:"changes"`
	// CanSetAmount: chi guarda decide l'ultimo passo e può indicare un importo approvato più basso (approved_amount.go).
	CanSetAmount bool `json:"can_set_amount"`
	// Decided: quanto aveva deciso la campagna dell'anno; chi firma vede se il budget chiede di più.
	Decided *Decided `json:"decided"`
	// Basis: la stima, chi non è d'accordo, quanto è già speso e se chi paga ha i soldi.
	Basis *DecisionBasis `json:"basis"`
}

// BudgetChange è la differenza di una categoria tra la versione precedente e quella in decisione.
type BudgetChange struct {
	Category    string `json:"category"`
	BeforeCents int64  `json:"before_cents"`
	AfterCents  int64  `json:"after_cents"`
}

// BudgetForApproval restituisce il budget della richiesta di approvazione indicata e la versione
// precedente. Chi chiama ha già verificato che l'attore possa vedere la richiesta (approval.StepRequest).
func (s *Service) BudgetForApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (*BudgetReview, error) {
	q := budgetsql.New(tx)
	id, err := q.BudgetByRequest(ctx, requestID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	b, err := s.Budget(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	out := &BudgetReview{Budget: b, Changes: []BudgetChange{}}
	if out.Decided, err = s.decided(ctx, tx, b.Kind, b.Status, b.ElementID, b.FiscalYearID); err != nil {
		return nil, err
	}
	prevID := ""
	if b.BasedOnID != nil {
		prevID = *b.BasedOnID
	} else if prevID, err = q.PreviousBudgetID(ctx, budgetsql.PreviousBudgetIDParams{ElementID: b.ElementID, FiscalYearID: b.FiscalYearID, BudgetID: b.ID,
		Kind: b.Kind, Version: int32(b.Version)}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	before := map[string]int64{}
	if prevID != "" {
		if out.Previous, err = s.Budget(ctx, tx, actor, prevID); err != nil {
			return nil, err
		}
		for _, l := range out.Previous.Lines {
			before[l.Category] += l.AmountCents
		}
	}
	if out.Basis, err = s.decisionBasis(ctx, tx, actor, b, out.Previous); err != nil {
		return nil, err
	}
	after, order := map[string]int64{}, []string{}
	for _, l := range b.Lines {
		if _, seen := after[l.Category]; !seen {
			order = append(order, l.Category)
		}
		after[l.Category] += l.AmountCents
	}
	for c := range before {
		if _, seen := after[c]; !seen {
			order = append(order, c)
		}
	}
	if out.Previous != nil {
		for _, c := range order {
			if before[c] != after[c] {
				out.Changes = append(out.Changes, BudgetChange{Category: c, BeforeCents: before[c], AfterCents: after[c]})
			}
		}
	}
	return out, nil
}
