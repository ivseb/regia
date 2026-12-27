package finance

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// AskInput è la richiesta di altri soldi per un'area: quanto e perché.
type AskInput struct {
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

// AskMoney chiede altri soldi per un'area a chi sta sopra: chi guida l'unità superiore o, se non c'è, la finanza. È uno
// spostamento dal nodo superiore che vale solo dopo il sì. Non si controlla quanto resta sopra: chi chiede non lo vede, e
// chi decide può prima trovare i soldi.
func (s *Service) AskMoney(ctx context.Context, tx pgx.Tx, a engine.Actor, nodeID string, in AskInput) (*AllocTransfer, error) {
	return s.askFor(ctx, tx, a, nodeID, in, false)
}

// askFor è AskMoney con la domanda «può chiederli?» già risolta (allowed): chi scrive il budget di una richiesta chiede i
// soldi che mancano all'area che la paga, anche se non la guida.
func (s *Service) askFor(ctx context.Context, tx pgx.Tx, a engine.Actor, nodeID string, in AskInput, allowed bool) (*AllocTransfer, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		return nil, engine.Required("reason", "serve una motivazione")
	}
	if in.AmountCents <= 0 {
		return nil, engine.InvalidCode("validation.finance.amount_not_positive", "amount_cents", "l'importo deve essere positivo")
	}
	periodID, err := budgetsql.New(tx).AllocationPeriodID(ctx, nodeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.writablePeriod(ctx, tx, a, periodID); err != nil {
		return nil, err
	}
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	sc.finance = sc.finance || allowed
	var id string
	// Il nodo superiore di solito non è visibile a chi chiede: serve solo a sapere a chi arriva la richiesta.
	err = withFinance(ctx, tx, func() (err error) {
		id, err = s.askAbove(ctx, tx, a, sc, periodID, nodeID, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.allocTransfer(ctx, tx, id)
}

func (s *Service) askAbove(ctx context.Context, tx pgx.Tx, a engine.Actor, sc *actorScope, periodID, nodeID string, in AskInput) (string, error) {
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return "", err
	}
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	to := byID[nodeID]
	if to == nil || to.ParentID == nil {
		return "", engine.ErrNotFound
	}
	if to.OrgUnitID == nil || (!sc.finance && !sc.managed[*to.OrgUnitID]) {
		return "", engine.ErrForbidden
	}
	from := byID[*to.ParentID]
	who, err := s.askDeciders(ctx, tx, a, from)
	if err != nil {
		return "", err
	}
	q, id := budgetsql.New(tx), db.NewID()
	var approver string
	if len(who) == 1 {
		approver = who[0]
	}
	if err := q.InsertAllocationTransfer(ctx, budgetsql.InsertAllocationTransferParams{ID: id, PeriodID: periodID, FromAllocationID: from.ID, ToAllocationID: to.ID,
		AmountCents: in.AmountCents, Reason: in.Reason, ApprovalKind: "manager", ApproverMemberID: sqlval.OptionalString(approver), CreatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return "", err
	}
	reqID, err := s.ap.OpenSubjectRule(ctx, tx, a, &engine.Element{Title: from.Label + " → " + to.Label}, subjectTrans, "Spostamento di budget",
		in.AmountCents, *anyOf(who))
	if err != nil {
		return "", err
	}
	if err := q.SetAllocationTransferApproval(ctx, budgetsql.SetAllocationTransferApprovalParams{ID: id, ApprovalRequestID: &reqID}); err != nil {
		return "", err
	}
	return id, audTyped(ctx, tx, a, "budget.alloc_transfer", "allocation_transfer", id,
		allocTransferPayload{From: from.ID, To: to.ID, AmountCents: in.AmountCents, ApprovalKind: "manager", ApprovalRequestID: &reqID})
}

// askDeciders: chi guida l'unità superiore; se non c'è, o è chi chiede, la finanza.
func (s *Service) askDeciders(ctx context.Context, tx pgx.Tx, a engine.Actor, above *Node) ([]string, error) {
	mgr, err := s.approverOf(ctx, tx, []*Node{above})
	if err != nil {
		return nil, err
	}
	if mgr != "" && mgr != a.MemberID {
		return []string{mgr}, nil
	}
	return s.financeDeciders(ctx, tx, a)
}

// decidedByFinance è il valore di «sopra decide» per chi lascia la decisione alla finanza invece che a un organo.
const decidedByFinance = "finance"

// anyOf è la regola di approvazione in cui basta il sì di una delle persone.
func anyOf(members []string) *approval.Rule {
	step := approval.Step{Mode: approval.ModeAny}
	for _, m := range members {
		step.Approvers = append(step.Approvers, approval.Approver{Member: m})
	}
	return &approval.Rule{Steps: []approval.Step{step}}
}

// financeDeciders: chi segue la finanza tranne chi chiede; se non c'è nessun altro, chi amministra.
func (s *Service) financeDeciders(ctx context.Context, tx pgx.Tx, a engine.Actor) ([]string, error) {
	for _, perm := range []string{"finance.write", "*"} {
		ids, err := budgetsql.New(tx).MembersWithPermission(ctx, perm)
		if err != nil {
			return nil, err
		}
		if ids = slices.DeleteFunc(ids, func(id string) bool { return id == a.MemberID }); len(ids) > 0 {
			return ids, nil
		}
	}
	return nil, engine.InvalidCode("validation.finance.transfer_no_approver", "approval", "nessun responsabile può approvare il trasferimento: chiedilo alla finanza")
}
