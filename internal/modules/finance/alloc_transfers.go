package finance

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Trasferimenti tra nodi
// ---------------------------------------------------------------------

// AllocTransfer è il trasferimento di stanziato tra due nodi del budget gerarchico; ApprovalKind dice chi decide (nessuno, il responsabile
// o un organo). Se il trasferimento tocca una richiesta o un progetto la decisione sta su quell'elemento (ApprovalElement), altrimenti in Approval.
type AllocTransfer struct {
	ID           string  `json:"id"`
	PeriodID     string  `json:"period_id"`
	FromID       string  `json:"from_allocation_id"`
	ToID         string  `json:"to_allocation_id"`
	From         string  `json:"from"`
	To           string  `json:"to"`
	AmountCents  int64   `json:"amount_cents"`
	Reason       string  `json:"reason"`
	Status       string  `json:"status"`        // pending | approved | rejected
	ApprovalKind string  `json:"approval_kind"` // none | manager | body
	ApproverID   *string `json:"approver_member_id"`
	ApprovalID   *string `json:"approval_request_id"`
	// ApprovalElement: l'elemento su cui si decide l'approvazione, se il trasferimento sposta soldi da o verso una richiesta
	// o un progetto (il rimando dall'elenco); nullo se non lo si vede. Altrimenti si decide qui: Approval.
	ApprovalElement *string    `json:"approval_element"`
	CreatedBy       *string    `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	DecidedAt       *time.Time `json:"decided_at"`
	DecisionNote    *string    `json:"decision_note"`
	// Approval: per un trasferimento tra due aree ancora da approvare, chi decide e cosa può fare chi guarda.
	Approval *approval.RequestView `json:"approval,omitempty"`
}

// AllocTransfers elenca i trasferimenti di un periodo (quelli che l'attore vede), con l'approvazione di quelli in attesa.
func (s *Service) AllocTransfers(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string) ([]AllocTransfer, error) {
	out, err := s.allocTransfers(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Status != "pending" || out[i].ApprovalID == nil {
			continue
		}
		if out[i].Approval, err = s.ap.ForRequest(ctx, tx, a, *out[i].ApprovalID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) allocTransfers(ctx context.Context, tx pgx.Tx, periodID string) ([]AllocTransfer, error) {
	rows, err := budgetsql.New(tx).ListAllocationTransfers(ctx, budgetsql.ListAllocationTransfersParams{RestrictedLabel: engine.ConfLabel(ctx), PeriodID: periodID})
	out := make([]AllocTransfer, len(rows))
	for i, r := range rows {
		out[i] = AllocTransfer{ID: r.ID, PeriodID: r.PeriodID, FromID: r.FromAllocationID, ToID: r.ToAllocationID, From: sqlval.Deref(r.FromLabel), To: sqlval.Deref(r.ToLabel),
			AmountCents: r.AmountCents, Reason: r.Reason, Status: r.Status, ApprovalKind: r.ApprovalKind, ApproverID: r.ApproverMemberID, ApprovalID: r.ApprovalRequestID,
			ApprovalElement: r.ApprovalElement, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, DecidedAt: r.DecidedAt, DecisionNote: r.DecisionNote}
	}
	return out, err
}

// AllocTransferInput è la richiesta di trasferire AmountCents (centesimi) tra due nodi, con la motivazione.
type AllocTransferInput struct {
	FromID      string `json:"from_allocation_id"`
	ToID        string `json:"to_allocation_id"`
	ToFundID    string `json:"to_fund_id"` // al posto di ToID: un fondo che nel periodo può non avere ancora soldi
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

// ancestors: il nodo e i suoi antenati, dal basso.
func ancestors(n *Node, byID map[string]*Node) []*Node {
	var out []*Node
	for x := n; x != nil; {
		out = append(out, x)
		if x.ParentID == nil {
			break
		}
		x = byID[*x.ParentID]
	}
	return out
}

// approverOf: il responsabile del primo nodo, dal basso, che ne ha uno sull'unità.
func (s *Service) approverOf(ctx context.Context, tx pgx.Tx, chain []*Node) (string, error) {
	for _, n := range chain {
		if n.OrgUnitID == nil {
			continue
		}
		m, err := budgetsql.New(tx).UnitManager(ctx, *n.OrgUnitID)
		if err != nil {
			return "", err
		}
		if m != nil {
			return *m, nil
		}
	}
	return "", nil
}

// anchorElement: l'elemento a cui si aggancia la richiesta di approvazione di un trasferimento, se uno dei due nodi è
// una richiesta o un progetto. Tra due aree non ce n'è: la richiesta sta da sola, con il titolo «Da → A», e si decide dal
// budget per area e da «Da fare» (agganciarla a una richiesta qualunque la bloccava senza motivo).
func (s *Service) anchorElement(ctx context.Context, tx pgx.Tx, from, to *Node) (*engine.Element, error) {
	for _, n := range []*Node{from, to} {
		if n.ElementID == nil {
			continue
		}
		row, err := budgetsql.New(tx).TransferAnchorElement(ctx, *n.ElementID)
		if err == nil {
			return &engine.Element{ID: row.ID, TypeID: row.TypeID, TypeKey: row.Key}, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	return &engine.Element{Title: from.Label + " → " + to.Label}, nil
}

// transferPeriod restituisce il periodo dei due nodi del trasferimento, che deve essere lo stesso.
func transferPeriod(ctx context.Context, q *budgetsql.Queries, in AllocTransferInput) (string, error) {
	periodID, err := q.AllocationPeriodID(ctx, in.FromID)
	if err != nil {
		return "", engine.NotFound("from_allocation_id", "", "l'area da cui prendi i soldi non c'è più")
	}
	toPeriod, err := q.AllocationPeriodID(ctx, in.ToID)
	if err != nil {
		return "", engine.NotFound("to_allocation_id", "", "l'area che riceve i soldi non c'è più")
	}
	if periodID != toPeriod {
		return "", engine.InvalidCode("validation.finance.transfer_nodes_same_period", "to_allocation_id", "le due aree devono essere nello stesso periodo")
	}
	return periodID, nil
}

// CreateAllocTransfer chiede il trasferimento di un importo da un nodo a un altro dello stesso
// periodo. Fino alla soglia vale subito se lo chiede la finanza o il responsabile del nodo comune più vicino (con la
// ripartizione libera attiva), altrimenti lo approva quel responsabile; sopra la soglia decide chi è indicato nelle regole.
func (s *Service) CreateAllocTransfer(ctx context.Context, tx pgx.Tx, a engine.Actor, in AllocTransferInput) (*AllocTransfer, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if in.AmountCents <= 0 {
		return nil, engine.InvalidCode("validation.finance.amount_not_positive", "amount_cents", "l'importo deve essere positivo")
	}
	if in.FromID == in.ToID {
		return nil, engine.InvalidCode("validation.finance.transfer_node_same", "to_allocation_id", "scegli due aree diverse")
	}
	q := budgetsql.New(tx)
	if in.ToFundID != "" {
		var err error
		if in.ToID, err = s.fundNode(ctx, tx, a, q, in); err != nil {
			return nil, err
		}
	}
	periodID, err := transferPeriod(ctx, q, in)
	if err != nil {
		return nil, err
	}
	tp, err := s.checkTransferNodes(ctx, tx, a, q, in, periodID)
	if err != nil {
		return nil, err
	}
	from, to, sc, byID := tp.from, tp.to, tp.sc, tp.byID
	st, err := GetBudgetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	kind, approver, rule, noOwner, err := s.transferApprover(ctx, tx, a, sc, st, in, tp.lca, byID)
	if err != nil {
		return nil, err
	}
	if rule != nil && in.Reason == "" {
		return nil, engine.Required("reason", "serve una motivazione") // la legge chi decide
	}
	if err := q.InsertAllocationTransfer(ctx, budgetsql.InsertAllocationTransferParams{ID: id, PeriodID: periodID, FromAllocationID: from.ID, ToAllocationID: to.ID,
		AmountCents: in.AmountCents, Reason: in.Reason, ApprovalKind: kind, ApproverMemberID: sqlval.OptionalString(approver), CreatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return nil, err
	}
	payload := allocTransferPayload{From: from.ID, To: to.ID, AmountCents: in.AmountCents, ApprovalKind: kind}
	if rule != nil {
		anchor, err := s.anchorElement(ctx, tx, from, to)
		if err != nil {
			return nil, err
		}
		reqID, err := s.ap.OpenSubjectRule(ctx, tx, a, anchor, subjectTrans, "Spostamento di budget", in.AmountCents, *rule)
		if err != nil {
			return nil, err
		}
		if err := q.SetAllocationTransferApproval(ctx, budgetsql.SetAllocationTransferApprovalParams{ID: id, ApprovalRequestID: &reqID}); err != nil {
			return nil, err
		}
		payload.ApprovalRequestID = &reqID
	}
	if err := audTyped(ctx, tx, a, "budget.alloc_transfer", "allocation_transfer", id, payload); err != nil {
		return nil, err
	}
	if rule == nil {
		if err := s.applyAllocTransfer(ctx, tx, a, id, "approved", ""); err != nil {
			return nil, err
		}
		if noOwner {
			if err := s.notifyTransferDone(ctx, tx, a, from, to, in.AmountCents, in.Reason, ancestors(from, byID)); err != nil {
				return nil, err
			}
		}
	}
	return s.allocTransfer(ctx, tx, id)
}

// fundNode trova il posto del fondo nel periodo da cui partono i soldi; se non ce l'ha ancora, lo crea vuoto. Lo fa la finanza.
func (s *Service) fundNode(ctx context.Context, tx pgx.Tx, a engine.Actor, q *budgetsql.Queries, in AllocTransferInput) (string, error) {
	periodID, err := q.AllocationPeriodID(ctx, in.FromID)
	if err != nil {
		return "", engine.NotFound("from_allocation_id", "", "l'area da cui prendi i soldi non c'è più")
	}
	if err := requireWrite(a); err != nil {
		return "", err
	}
	if _, err := s.writablePeriod(ctx, tx, a, periodID); err != nil {
		return "", err
	}
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return "", err
	}
	var root *Node
	for _, n := range nodes {
		switch {
		case n.Kind == "root":
			root = n
		case !n.Archived && sqlval.Deref(n.FundID) == in.ToFundID:
			return n.ID, nil
		}
	}
	if open, err := q.OpenFund(ctx, in.ToFundID); err != nil {
		return "", err
	} else if !open || root == nil {
		return "", engine.NotFound("to_fund_id", "", "il fondo che riceve i soldi non c'è più")
	}
	return s.insertNode(ctx, tx, a, root, NodeInput{PeriodID: periodID, ParentID: root.ID, FundID: &in.ToFundID})
}

// transferNodes sono i due nodi di un trasferimento con il nodo comune più vicino e il contesto per decidere chi approva.
type transferNodes struct {
	from, to, lca *Node
	fromChain     []*Node
	sc            *actorScope
	byID          map[string]*Node
}

// commonNode cerca il nodo comune più vicino alle due catene di antenati (nil se non ce n'è).
func commonNode(fromChain, toChain []*Node) *Node {
	inTo := map[string]bool{}
	for _, n := range toChain {
		inTo[n.ID] = true
	}
	for _, n := range fromChain {
		if inTo[n.ID] {
			return n
		}
	}
	return nil
}

// checkTransferNodes carica il periodo e controlla che i due nodi siano visibili, non radici, con un nodo comune,
// gestiti da chi chiede e con abbastanza disponibile (riserva e residuo, meno i trasferimenti in attesa).
func (s *Service) checkTransferNodes(ctx context.Context, tx pgx.Tx, a engine.Actor, q *budgetsql.Queries, in AllocTransferInput, periodID string) (*transferNodes, error) {
	p, err := s.writablePeriod(ctx, tx, a, periodID)
	if err != nil {
		return nil, err
	}
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
		return nil, err
	}
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	from, to := byID[in.FromID], byID[in.ToID]
	if from == nil || to == nil {
		return nil, engine.InvalidCode("validation.finance.transfer_nodes_not_visible", "to_allocation_id", "puoi spostare soldi solo tra le aree che vedi: per le altre chiedi alla finanza")
	}
	fromChain, toChain := ancestors(from, byID), ancestors(to, byID)
	lca := commonNode(fromChain, toChain)
	if lca == nil {
		return nil, engine.InvalidCode("validation.finance.transfer_no_common_node", "to_allocation_id", "non c'è un'unità che le comprende entrambe")
	}
	// Da o verso un nodo superiore si muove ciò che non è ancora diviso: la radice è la parte non assegnata dell'anno.
	if (from.Kind == "root" || to.Kind == "root") && !sc.finance {
		return nil, engine.ErrForbidden
	}
	manages := func(n *Node) bool { return n.OrgUnitID != nil && sc.managed[*n.OrgUnitID] }
	if !sc.finance && !slices.ContainsFunc(fromChain, manages) {
		return nil, engine.ErrForbidden
	}
	pending, err := q.PendingAllocationOutflow(ctx, from.ID)
	if err != nil {
		return nil, err
	}
	avail := min(from.ReserveCents, from.ResidualCents) - pending
	if from.Kind == "root" {
		out, err := s.outsideAreas(ctx, tx, p, from)
		if err != nil {
			return nil, err
		}
		avail -= out.used + out.pending // i lavori senza area pesano su ciò che non è assegnato
	}
	if in.AmountCents > avail {
		return nil, engine.InvalidParams("validation.finance.transfer_available", "amount_cents", map[string]any{"label": from.Label, "amount": money(max(avail, 0))}, "«%s» può dare al massimo %s: il resto è già diviso, approvato o in attesa", from.Label, money(max(avail, 0)))
	}
	return &transferNodes{from: from, to: to, lca: lca, fromChain: fromChain, sc: sc, byID: byID}, nil
}

// transferApprover decide chi approva il trasferimento: l'organo sopra soglia, il responsabile del nodo comune, o nessuno
// (vale subito); noOwner dice che nessuno l'ha approvato e va detto a chi cede.
func (s *Service) transferApprover(ctx context.Context, tx pgx.Tx, a engine.Actor, sc *actorScope, st BudgetSettings, in AllocTransferInput, lca *Node, byID map[string]*Node) (kind, approver string, rule *approval.Rule, noOwner bool, err error) {
	kind = "none"
	switch {
	case st.TransferThresholdCents != nil && in.AmountCents > *st.TransferThresholdCents:
		if st.TransferBodyKind == decidedByFinance {
			who, err := s.financeDeciders(ctx, tx, a)
			if err != nil {
				return kind, approver, rule, noOwner, err
			}
			return "manager", "", anyOf(who), false, nil
		}
		kind = "body"
		rule = &approval.Rule{Steps: []approval.Step{{Approvers: []approval.Approver{{Body: st.TransferBodyKind}}}}}
	case sc.finance:
		noOwner = true // vale subito: chi guida l'area che cede lo viene a sapere
	default:
		approver, err = s.approverOf(ctx, tx, lca.chainFrom(byID))
		if err != nil {
			return kind, approver, rule, noOwner, err
		}
		switch {
		case approver == "":
			return kind, approver, rule, noOwner, engine.InvalidCode("validation.finance.transfer_no_approver", "approval", "nessuno può decidere questo spostamento: chiedilo alla finanza")
		case approver == a.MemberID:
			if !sc.free {
				return kind, approver, rule, noOwner, engine.InvalidCode("validation.finance.free_allocation_off", "approval", "dividere il budget tra i reparti è riservato alla finanza: chiedi a chi se ne occupa")
			}
			approver = ""
		default:
			kind = "manager"
			rule = &approval.Rule{Steps: []approval.Step{{Approvers: []approval.Approver{{Member: approver}}}}}
		}
	}
	return kind, approver, rule, noOwner, nil
}

// notifyTransferDone avvisa il responsabile (il più vicino) dell'unità che cede un trasferimento valso subito, senza
// approvazione: evento «transfer_done» del tipo budget. Non avvisa chi l'ha chiesto.
func (s *Service) notifyTransferDone(ctx context.Context, tx pgx.Tx, a engine.Actor, from, to *Node, amount int64, reason string, fromChain []*Node) error {
	mgr, err := s.approverOf(ctx, tx, fromChain)
	if err != nil || mgr == "" || mgr == a.MemberID {
		return err
	}
	// I nomi come li vede chi riceve l'avviso: un nodo può essere di una richiesta riservata che non vede.
	names := [2]string{from.Label, to.Label}
	for i, n := range []*Node{from, to} {
		if n.ElementID == nil {
			continue
		}
		seen, err := budgetsql.New(tx).ElementVisibleTo(ctx, budgetsql.ElementVisibleToParams{MemberID: mgr, ElementID: *n.ElementID})
		if err != nil {
			return err
		}
		names[i] = seen.Name
		if !seen.Sees {
			names[i], reason = engine.ConfLabel(ctx), "" // anche il motivo può dire di che cosa si tratta
		}
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindBudget, []string{mgr}, struct {
		Event       string `json:"event"`
		From        string `json:"from"`
		To          string `json:"to"`
		AmountCents int64  `json:"amount_cents"`
		Reason      string `json:"reason"`
		ByMemberID  string `json:"by_member_id"`
	}{"transfer_done", names[0], names[1], amount, reason, a.MemberID})
	return err
}

// chainFrom: il nodo e i suoi antenati (per cercare il responsabile dal basso).
func (n *Node) chainFrom(byID map[string]*Node) []*Node { return ancestors(n, byID) }

func (s *Service) allocTransfer(ctx context.Context, tx pgx.Tx, id string) (*AllocTransfer, error) {
	all, err := s.allocTransfers(ctx, tx, "")
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			return &all[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// applyAllocTransfer registra l'esito: se approvato scrive i movimenti sul percorso tra i due
// nodi fino al nodo comune (da una parte -X, dall'altra +X), così nessun nodo di mezzo viola la
// regola «figli entro il padre». Gira con la visibilità della finanza: chi decide può essere
// un organo o un responsabile che non vede tutti i nodi.
func (s *Service) applyAllocTransfer(ctx context.Context, tx pgx.Tx, a engine.Actor, id, outcome, note string) error {
	return WithFinance(ctx, tx, func() error {
		q := budgetsql.New(tx)
		row, err := q.AllocationTransferForUpdate(ctx, id)
		if err != nil {
			return err
		}
		periodID, fromID, toID, status, amount, reqID := row.PeriodID, row.FromAllocationID, row.ToAllocationID, row.Status, row.AmountCents, row.ApprovalRequestID
		if status != "pending" {
			return nil
		}
		newStatus := "rejected"
		if outcome == "approved" || outcome == "approved_with_conditions" {
			newStatus = "approved"
		}
		if newStatus == "approved" {
			if err := s.writeTransferMoves(ctx, tx, a, id, periodID, fromID, toID, amount, reqID); err != nil {
				return err
			}
		}
		if err := q.DecideAllocationTransfer(ctx, budgetsql.DecideAllocationTransferParams{ID: id, Status: newStatus, DecidedBy: sqlval.OptionalString(a.MemberID),
			DecisionNote: sqlval.OptionalString(note)}); err != nil {
			return err
		}
		return audTyped(ctx, tx, a, "budget.alloc_transfer."+newStatus, "allocation_transfer", id, struct {
			Outcome string `json:"outcome"`
		}{outcome})
	})
}

// writeTransferMoves scrive i movimenti di un trasferimento approvato sul percorso tra i due nodi fino al nodo comune
// (da una parte -X, dall'altra +X) e verifica i nodi toccati.
func (s *Service) writeTransferMoves(ctx context.Context, tx pgx.Tx, a engine.Actor, id, periodID, fromID, toID string, amount int64, reqID *string) error {
	p, err := s.lockPeriod(ctx, tx, periodID)
	if err != nil {
		return err
	}
	if p.Status == "closed" {
		return engine.InvalidCode("validation.finance.period_closed", "period_id", "il periodo è chiuso")
	}
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return err
	}
	if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
		return err
	}
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	from, to := byID[fromID], byID[toID]
	if from == nil || to == nil {
		return engine.NotFound("transfer", "", "le aree dello spostamento non ci sono più")
	}
	toSet := map[string]bool{}
	for _, n := range ancestors(to, byID) {
		toSet[n.ID] = true
	}
	batch := db.NewID()
	var touched []string
	for _, n := range ancestors(from, byID) {
		if toSet[n.ID] {
			break
		}
		if err := s.addMove(ctx, tx, a, periodID, move{alloc: n.ID, counterpart: toID, kind: MoveTransfer, amount: -amount, batch: batch, transfer: id,
			approval: sqlval.Deref(reqID), reason: "Trasferimento verso " + to.Label}); err != nil {
			return err
		}
		touched = append(touched, n.ID)
	}
	fromSet := map[string]bool{}
	for _, n := range ancestors(from, byID) {
		fromSet[n.ID] = true
	}
	for _, n := range ancestors(to, byID) {
		if fromSet[n.ID] {
			break
		}
		if err := s.addMove(ctx, tx, a, periodID, move{alloc: n.ID, counterpart: fromID, kind: MoveTransfer, amount: amount, batch: batch, transfer: id,
			approval: sqlval.Deref(reqID), reason: "Trasferimento da " + from.Label}); err != nil {
			return err
		}
		touched = append(touched, n.ID)
	}
	if err := s.verify(ctx, tx, touched...); err != nil {
		return err
	}
	return s.checkPromised(ctx, tx, fromID)
}

// closeAllocTransfer applica l'esito di una richiesta di approvazione di un trasferimento di
// stanziamento. Restituisce false se la richiesta non è di questo tipo.
func (s *Service) closeAllocTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, outcome, comment string) (bool, error) {
	var id string
	// Chi decide (un organo, un responsabile) può non vedere i nodi: la richiesta si cerca con la visibilità della finanza.
	err := WithFinance(ctx, tx, func() error {
		var err error
		id, err = budgetsql.New(tx).PendingAllocationTransferByRequest(ctx, reqID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, s.applyAllocTransfer(ctx, tx, actor, id, outcome, comment)
}
