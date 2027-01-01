package change

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/modules/projects/numbers"
	"regia/internal/modules/projects/plan"
)

// Variazioni con i soldi.
//
// Una variazione che chiede un importo diverso da quello in vigore si firma una volta sola, firmando la nuova versione del
// budget: approvata quella cambiano insieme budget, scadenza e baseline; respinta non cambia niente. Il budget lo prepara la
// finanza (core.Money); qui si segue che cosa succede alla variazione. Un progetto senza un budget approvato non ha un importo
// in vigore: la variazione passa da chi firma le variazioni e l'importo resta una dichiarazione.

// currentBudget è l'importo in vigore quando nasce la variazione: in tutto, anni dopo compresi, se ne chiede uno nuovo.
func (s *Service) currentBudget(ctx context.Context, tx pgx.Tx, projectID string, sn *core.Budget, ask crAsk) (*int64, error) {
	if s.Money != nil && ask.BudgetCents != nil {
		cents, found, err := s.Money.InForce(ctx, tx, projectID)
		if err != nil {
			return nil, err
		}
		if found {
			return &cents, nil
		}
	}
	return numbers.Cost(sn), nil
}

// BudgetInForce è quanto ha il progetto in tutto, anni dopo compresi, per chi sta per chiedere un importo nuovo; nil se non ha un
// budget approvato o se chi guarda non lo vede.
func (s *Service) BudgetInForce(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*int64, error) {
	proj, err := s.Project(ctx, tx, actor, ref)
	if err != nil || s.Money == nil {
		return nil, err
	}
	if ok, err := s.BudgetVisible(ctx, tx, actor, proj); err != nil || !ok {
		return nil, err
	}
	cents, found, err := s.Money.InForce(ctx, tx, proj.ID)
	if err != nil || !found {
		return nil, err
	}
	return &cents, nil
}

// submitMoney manda alla firma la variazione insieme ai soldi che chiede; falso se non chiede un importo diverso.
func (s *Service) submitMoney(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, cr crToSend, strict bool) (bool, error) {
	if s.Money == nil || cr.BudgetCents == nil {
		return false, nil
	}
	current, found, err := s.Money.InForce(ctx, tx, proj.ID)
	if err != nil {
		return false, err
	}
	if !found || current == *cr.BudgetCents {
		// I soldi chiesti possono essere arrivati nel frattempo per un'altra strada.
		_, err := s.Money.Withdraw(ctx, tx, actor, cr.ID, "L'importo chiesto è già quello in vigore")
		return false, err
	}
	why, err := s.Money.Ask(ctx, tx, actor, core.MoneyAsk{ChangeID: cr.ID, ProjectID: proj.ID, Reason: cr.Reason, DeltaCents: *cr.BudgetCents - current})
	if err == nil && why != nil && strict {
		err = why.Err
	}
	return true, err
}

// MoneySent: la versione del budget nata dalla variazione aspetta la firma, e con lei la variazione.
func (s *Service) MoneySent(ctx context.Context, tx pgx.Tx, crID, requestID string) error {
	if err := changesql.New(tx).SubmitChange(ctx, changesql.SubmitChangeParams{ElementID: crID, ApprovalRequestID: &requestID}); err != nil {
		return err
	}
	return plan.ForceState(ctx, tx, crID, core.TypeChangeRequest, "In approvazione")
}

// MoneyBack: la versione del budget non è partita, o è tornata indietro; la variazione è da inviare, con il motivo.
func (s *Service) MoneyBack(ctx context.Context, tx pgx.Tx, actor engine.Actor, crID string, why core.MoneyBlock) error {
	q := changesql.New(tx)
	row, err := q.LockStatus(ctx, crID)
	if err != nil {
		return err
	}
	if row.Status == "pending" {
		if err := s.closeChange(ctx, tx, actor, crID, "deferred", ""); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(why.Params)
	if err != nil {
		return err
	}
	return q.BlockChange(ctx, changesql.BlockChangeParams{ElementID: crID, BlockedCode: &why.Code, BlockedParams: raw})
}

// MoneyDecided: chi ha firmato i soldi ha deciso anche la variazione (approved, rejected o withdrawn).
func (s *Service) MoneyDecided(ctx context.Context, tx pgx.Tx, actor engine.Actor, crID, outcome, note string) error {
	return s.closeChange(ctx, tx, actor, crID, outcome, note)
}

// approvedBudget mette nella nuova baseline il budget approvato adesso, non quello di quando è nata la variazione: nel
// frattempo può essere cambiato, e chi ha firmato può aver concesso meno di quanto chiesto.
func (s *Service) approvedBudget(ctx context.Context, tx pgx.Tx, projectID string, sn *plan.Snapshot) error {
	proj, err := s.Eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return err
	}
	p, err := s.LoadPlan(ctx, tx, proj)
	if err != nil {
		return err
	}
	cur, err := s.BudgetSnapshot(ctx, tx, p)
	if err != nil || cur == nil || cur.ApprovedCents == nil {
		return err
	}
	if sn.Budget == nil {
		sn.Budget = cur
		return nil
	}
	sn.Budget.ApprovedCents = cur.ApprovedCents
	return nil
}
