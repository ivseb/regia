package finance

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/modules/finance/internal/closeplan"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Fine periodo
// ---------------------------------------------------------------------

// ClosureLine è l'effetto della chiusura su un nodo: la politica applicata (return, carry o lapse) e da dove viene (organizzazione o nodo),
// il non impegnato e non ripartito che ne risulta e quanto va restituito, riportato o decade, in centesimi.
type ClosureLine struct {
	AllocationID   string `json:"allocation_id"`
	Label          string `json:"label"`
	Depth          int    `json:"depth"`
	Kind           string `json:"kind"`
	Policy         string `json:"policy"`        // return | carry | lapse
	PolicySource   string `json:"policy_source"` // tenant | node
	AllocatedCents int64  `json:"allocated_cents"`
	CommittedCents int64  `json:"committed_cents"`
	RemainderCents int64  `json:"remainder_cents"` // non impegnato e non ripartito del nodo
	ReturnCents    int64  `json:"return_cents"`    // movimenti del nodo (anche per effetto dei discendenti)
	CarryCents     int64  `json:"carry_cents"`
	LapseCents     int64  `json:"lapse_cents"`
	// La chiusura non tocca né gli ordini ancora da fatturare di chi usa i soldi di questo nodo né ciò che supera il suo budget.
	OpenOrdersCents int64 `json:"open_orders_cents"`
	OverCents       int64 `json:"over_cents"`
}

// ClosurePreview è l'anteprima della chiusura di un periodo: una riga per nodo e i totali da restituire, riportare e lasciar decadere.
// NeedsApproval è vero se c'è un riporto, che va confermato in modo esplicito.
type ClosurePreview struct {
	PeriodID       string        `json:"period_id"`
	NextPeriodID   *string       `json:"next_period_id"`
	NextPeriod     *string       `json:"next_period"`
	DefaultPolicy  string        `json:"default_policy"`
	Lines          []ClosureLine `json:"lines"`
	ReturnCents    int64         `json:"return_cents"`
	CarryCents     int64         `json:"carry_cents"`
	LapseCents     int64         `json:"lapse_cents"`
	OpenCommitment int           `json:"open_commitments"` // nodi con ordini aperti o sforamento
	// NextPeriodMissing è vero se ci sono soldi da passare al periodo dopo e il periodo dopo non c'è: va creato prima di chiudere.
	NextPeriodMissing bool `json:"next_period_missing"`
	NeedsApproval     bool `json:"needs_approval"` // c'è un riporto: va confermato in modo esplicito
	CanConfirm        bool `json:"can_confirm"`
	// Le decisioni sui soldi del periodo che la chiusura lascia a metà.
	OpenDecisions []OpenDecision `json:"open_decisions"`
	// Interni: i movimenti da scrivere.
	moves []closeplan.Move
}

// OpenDecision è una decisione ancora aperta sui soldi del periodo: un budget o uno spostamento in approvazione (budget, transfer),
// o una promessa di un anno prima da confermare (promise). Work è il lavoro, Place l'area o il fondo che paga, Towards chi riceve.
type OpenDecision struct {
	Kind        string `json:"kind"`
	Work        string `json:"work"`
	Place       string `json:"place"`
	Towards     string `json:"towards"`
	AmountCents int64  `json:"amount_cents"`
}

// planClosure prepara l'anteprima della chiusura con il calcolo di closeplan, nell'ordine dell'albero.
func (s *Service) planClosure(ctx context.Context, tx pgx.Tx, p *Period, nodes []*Node) (*ClosurePreview, error) {
	st, err := GetBudgetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	pv := &ClosurePreview{PeriodID: p.ID, DefaultPolicy: st.EndPolicy, Lines: []ClosureLine{}}
	nx, err := budgetsql.New(tx).NextPeriod(ctx, p.start)
	if err == nil {
		pv.NextPeriodID, pv.NextPeriod = &nx.ID, &nx.Name
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	ordered, _ := forest(nodes)
	in := make([]closeplan.Node, len(ordered))
	for i, n := range ordered {
		own, _ := n.ownTotals()
		in[i] = closeplan.Node{ID: n.ID, Parent: sqlval.Deref(n.ParentID), Policy: cmp.Or(sqlval.Deref(n.EndPolicy), st.EndPolicy), Root: n.Kind == "root",
			Element: n.Kind == "element", Allocated: n.AllocatedCents, Committed: n.CommittedCents, OpenOrders: own.orders}
	}
	plan := closeplan.Compute(in)
	for i, n := range ordered {
		e, src := plan.Effects[n.ID], "tenant"
		if n.EndPolicy != nil {
			src = "node"
		}
		pv.Lines = append(pv.Lines, ClosureLine{AllocationID: n.ID, Label: n.Label, Depth: n.Depth, Kind: n.Kind, Policy: in[i].Policy, PolicySource: src,
			AllocatedCents: n.AllocatedCents, CommittedCents: n.CommittedCents, RemainderCents: e.Remainder, ReturnCents: e.Return, CarryCents: e.Carry,
			LapseCents: e.Lapse, OpenOrdersCents: e.OpenOrders, OverCents: e.Over})
	}
	pv.ReturnCents, pv.CarryCents, pv.LapseCents, pv.OpenCommitment, pv.moves = plan.Return, plan.Carry, plan.Lapse, plan.Attention, plan.Moves
	pv.NeedsApproval = pv.CarryCents > 0
	pv.NextPeriodMissing = pv.CarryCents > 0 && pv.NextPeriodID == nil
	pv.CanConfirm = !pv.NextPeriodMissing && (p.Status == "open" || p.Status == "closing")
	return pv, nil
}

// ClosePreview mostra area per area cosa tornerebbe, si riporterebbe o decadrebbe. Nessuna scrittura.
func (s *Service) ClosePreview(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string) (*ClosurePreview, error) {
	if err := requireWrite(a); err != nil {
		return nil, err
	}
	p, err := s.period(ctx, tx, periodID)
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
	pv, err := s.planClosure(ctx, tx, p, nodes)
	if err != nil {
		return nil, err
	}
	open, err := budgetsql.New(tx).OpenDecisionsOfPeriod(ctx, budgetsql.OpenDecisionsOfPeriodParams{PeriodID: periodID, HiddenLabel: engine.ConfLabel(ctx)})
	pv.OpenDecisions = make([]OpenDecision, len(open))
	for i, o := range open {
		pv.OpenDecisions[i] = OpenDecision(o)
	}
	return pv, err
}

// StartClosing porta il periodo in chiusura: da qui solo la finanza modifica gli stanziamenti.
func (s *Service) StartClosing(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string) (*Period, error) {
	if err := requireWrite(a); err != nil {
		return nil, err
	}
	p, err := s.lockPeriod(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	if p.Status != "open" {
		return nil, engine.InvalidCode("validation.finance.period_only_open_to_closing", "status", "solo un periodo aperto passa in chiusura")
	}
	if err := budgetsql.New(tx).SetPeriodClosing(ctx, periodID); err != nil {
		return nil, err
	}
	if err := s.aud(ctx, tx, a, "budget.period.closing", "budget_period", periodID, nil); err != nil {
		return nil, err
	}
	return s.period(ctx, tx, periodID)
}

// mirror trova o crea nel periodo successivo il nodo corrispondente a src, con i suoi antenati.
func (s *Service) mirror(ctx context.Context, tx pgx.Tx, a engine.Actor, next *Period, src *Node, byID map[string]*Node, cache map[string]string) (string, error) {
	if id, ok := cache[src.ID]; ok {
		return id, nil
	}
	q := budgetsql.New(tx)
	var id string
	var err error
	if src.Kind == "root" {
		id, err = q.RootNodeID(ctx, next.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			id = db.NewID()
			if err := q.InsertRootNode(ctx, budgetsql.InsertRootNodeParams{ID: id, PeriodID: next.ID, Name: "Plafond " + next.Name, CreatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
				return "", err
			}
		} else if err != nil {
			return "", err
		}
		cache[src.ID] = id
		return id, nil
	}
	id, err = q.FindMirrorNode(ctx, budgetsql.FindMirrorNodeParams{PeriodID: next.ID, Kind: src.Kind, FundID: src.FundID, OrgUnitID: src.OrgUnitID,
		ElementID: src.ElementID, Nature: src.Nature, FundingSourceID: src.FundingSourceID})
	if errors.Is(err, pgx.ErrNoRows) {
		if src.ParentID == nil || byID[*src.ParentID] == nil {
			return "", engine.Required("period", "manca il nodo padre da riportare")
		}
		parent, err := s.mirror(ctx, tx, a, next, byID[*src.ParentID], byID, cache)
		if err != nil {
			return "", err
		}
		id = db.NewID()
		// La nota si copia dal database: quella letta nel nodo è vuota se l'elemento è riservato per chi chiude.
		if err := q.InsertMirrorNode(ctx, budgetsql.InsertMirrorNodeParams{ID: id, PeriodID: next.ID, ParentID: &parent, Kind: src.Kind, FundID: src.FundID, OrgUnitID: src.OrgUnitID,
			ElementID: src.ElementID, Nature: src.Nature, FundingSourceID: src.FundingSourceID, CostCategoryID: src.CostCategoryID, EndPolicy: src.EndPolicy,
			SourceID: src.ID, CreatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	cache[src.ID] = id
	return id, nil
}

// Closure è una chiusura di periodo registrata; Status è confirmed o undone se è stata annullata.
type Closure struct {
	ID           string     `json:"id"`
	PeriodID     string     `json:"period_id"`
	NextPeriodID *string    `json:"next_period_id"`
	Status       string     `json:"status"` // confirmed | undone
	ReturnCents  int64      `json:"return_cents"`
	CarryCents   int64      `json:"carry_cents"`
	LapseCents   int64      `json:"lapse_cents"`
	CreatedAt    time.Time  `json:"created_at"`
	UndoneAt     *time.Time `json:"undone_at"`
	// UndoBlocked è il codice del motivo per cui la chiusura non si annulla più; vuoto se si può.
	UndoBlocked string `json:"undo_blocked"`
}

func closureOf(r budgetsql.ClosureByIDRow) Closure {
	return Closure{ID: r.ID, PeriodID: r.PeriodID, NextPeriodID: r.NextPeriodID, Status: r.Status, ReturnCents: r.ReturnCents, CarryCents: r.CarryCents,
		LapseCents: r.LapseCents, CreatedAt: r.CreatedAt, UndoneAt: r.UndoneAt}
}

// CloseInput conferma la chiusura. Se c'è un riporto serve approve_carry: il riporto lo
// approva esplicitamente chi chiude.
type CloseInput struct {
	ApproveCarry bool `json:"approve_carry"`
}

// ClosePeriod scrive i movimenti di fine periodo e chiude il periodo.
func (s *Service) ClosePeriod(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string, in CloseInput) (*Closure, error) {
	if err := requireWrite(a); err != nil {
		return nil, err
	}
	p, err := s.lockPeriod(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	if p.Status != "open" && p.Status != "closing" {
		return nil, engine.InvalidCode("validation.finance.period_must_be_open_or_closing", "status", "il periodo deve essere aperto o in chiusura")
	}
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
		return nil, err
	}
	pv, err := s.planClosure(ctx, tx, p, nodes)
	if err != nil {
		return nil, err
	}
	if err := checkClosureConfirmable(pv, in); err != nil {
		return nil, err
	}
	var next *Period
	if pv.CarryCents > 0 {
		if next, err = s.lockNextPeriodForCarry(ctx, tx, *pv.NextPeriodID); err != nil {
			return nil, err
		}
	}
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	closureID := db.NewID()
	summary, _ := json.Marshal(closureSummary{pv.ReturnCents, pv.CarryCents, pv.LapseCents, pv.Lines})
	if err := budgetsql.New(tx).InsertClosure(ctx, budgetsql.InsertClosureParams{ID: closureID, PeriodID: periodID, NextPeriodID: pv.NextPeriodID,
		Summary: summary, CreatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return nil, err
	}
	touched, err := s.writeClosureMoves(ctx, tx, a, p, next, pv, byID, closureID)
	if err != nil {
		return nil, err
	}
	if err := s.verify(ctx, tx, touched...); err != nil {
		return nil, err
	}
	if err := budgetsql.New(tx).ClosePeriodRow(ctx, budgetsql.ClosePeriodRowParams{ID: periodID, ClosedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return nil, err
	}
	if err := s.syncEnvelope(ctx, tx, p.FiscalYearID); err != nil {
		return nil, err
	}
	if next != nil {
		if err := s.syncEnvelope(ctx, tx, next.FiscalYearID); err != nil {
			return nil, err
		}
	}
	if err := audTyped(ctx, tx, a, "budget.period.close", "budget_period", periodID,
		periodCloseAudit{closureID, pv.ReturnCents, pv.CarryCents, pv.LapseCents}); err != nil {
		return nil, err
	}
	return s.closure(ctx, tx, closureID)
}

// checkClosureConfirmable rifiuta la chiusura se manca il periodo che riceve i soldi o se il riporto non è stato approvato.
func checkClosureConfirmable(pv *ClosurePreview, in CloseInput) error {
	if pv.NextPeriodMissing {
		return engine.InvalidCode("validation.finance.next_period_missing", "period", "ci sono soldi da passare al periodo dopo, ma il periodo dopo non c'è: crealo prima di chiudere")
	}
	if pv.NeedsApproval && !in.ApproveCarry {
		return engine.InvalidParams("validation.finance.carry_needs_approval", "approve_carry", map[string]any{"amount": money(pv.CarryCents)}, "il riporto di %s al periodo successivo richiede la tua approvazione esplicita", money(pv.CarryCents))
	}
	return nil
}

func (s *Service) closure(ctx context.Context, tx pgx.Tx, id string) (*Closure, error) {
	row, err := budgetsql.New(tx).ClosureByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	c := closureOf(row)
	return &c, err
}

// Closures elenca le chiusure di un periodo; di quella in vigore dice se non si annulla più.
func (s *Service) Closures(ctx context.Context, tx pgx.Tx, periodID string) ([]Closure, error) {
	q := budgetsql.New(tx)
	rows, err := q.ClosuresOfPeriod(ctx, periodID)
	if err != nil {
		return nil, err
	}
	out := make([]Closure, len(rows))
	for i, r := range rows {
		out[i] = closureOf(budgetsql.ClosureByIDRow(r))
		if r.Status != "confirmed" {
			continue
		}
		ms, err := q.ClosureMovements(ctx, &r.ID)
		if err != nil {
			return nil, err
		}
		if !carriedInto(ms, r.NextPeriodID) {
			continue
		}
		var why *engine.ValidationError
		if err := nextPeriodUntouched(ctx, q, *r.NextPeriodID); errors.As(err, &why) {
			out[i].UndoBlocked = why.Code
		} else if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// carriedInto dice se la chiusura ha passato dei soldi al periodo dopo. Senza un riporto quel periodo non è stato toccato: i
// suoi importi non impediscono di tornare indietro.
func carriedInto(ms []budgetsql.ClosureMovementsRow, next *string) bool {
	return next != nil && slices.ContainsFunc(ms, func(m budgetsql.ClosureMovementsRow) bool { return m.PeriodID == *next })
}

// UndoClose annulla l'ultima chiusura del periodo; se dei soldi sono passati al periodo successivo, solo finché lì non ci sono
// ripartizioni: scrive i movimenti opposti (il registro non si modifica) e riapre il periodo.
func (s *Service) UndoClose(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string) (*Period, error) {
	if err := requireWrite(a); err != nil {
		return nil, err
	}
	p, err := s.lockPeriod(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	if p.Status != "closed" {
		return nil, engine.InvalidCode("validation.finance.period_not_closed", "status", "il periodo non è chiuso")
	}
	q := budgetsql.New(tx)
	last, err := q.LastConfirmedClosure(ctx, periodID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidCode("validation.finance.no_closing_to_undo", "status", "nessuna chiusura da annullare")
		}
		return nil, err
	}
	cid, next := last.ID, last.NextPeriodID
	ms, err := q.ClosureMovements(ctx, &cid)
	if err != nil {
		return nil, err
	}
	if carriedInto(ms, next) {
		if _, err := s.lockPeriod(ctx, tx, *next); err != nil {
			return nil, err
		}
		if err := nextPeriodUntouched(ctx, q, *next); err != nil {
			return nil, err
		}
	}
	batch := db.NewID()
	var touched []string
	for _, m := range ms {
		if err := s.addMove(ctx, tx, a, m.PeriodID, move{alloc: m.AllocationID, counterpart: sqlval.Deref(m.CounterpartID), kind: m.Kind, amount: -m.AmountCents,
			batch: batch, closure: cid, reason: "Annullamento della chiusura"}); err != nil {
			return nil, err
		}
		touched = append(touched, m.AllocationID)
	}
	if err := s.verify(ctx, tx, touched...); err != nil {
		return nil, err
	}
	if err := q.MarkClosureUndone(ctx, budgetsql.MarkClosureUndoneParams{ID: cid, UndoneBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return nil, err
	}
	if err := q.ReopenPeriod(ctx, periodID); err != nil {
		return nil, err
	}
	if err := s.syncEnvelope(ctx, tx, p.FiscalYearID); err != nil {
		return nil, err
	}
	if err := audTyped(ctx, tx, a, "budget.period.undo_close", "budget_period", periodID, struct {
		ClosureID string `json:"closure_id"`
	}{cid}); err != nil {
		return nil, err
	}
	return s.period(ctx, tx, periodID)
}

// nextPeriodUntouched verifica che il periodo successivo a una chiusura non abbia ripartizioni né sia già in chiusura,
// altrimenti la chiusura non si annulla più.
func nextPeriodUntouched(ctx context.Context, q *budgetsql.Queries, next string) error {
	n, err := q.CountAllocationMovements(ctx, next)
	if err != nil {
		return err
	}
	if n > 0 {
		return engine.InvalidCode("validation.finance.next_period_has_allocations", "status", "nel periodo successivo le aree hanno già dei soldi: la chiusura non si annulla più")
	}
	st, err := q.PeriodStatus(ctx, next)
	if err != nil {
		return err
	}
	if st == "closed" || st == "closing" {
		return engine.InvalidCode("validation.finance.next_period_closed", "status", "il periodo successivo è già in chiusura o chiuso")
	}
	return nil
}

// lockNextPeriodForCarry blocca il periodo che riceve il riporto e rifiuta se è già chiuso o in chiusura.
func (s *Service) lockNextPeriodForCarry(ctx context.Context, tx pgx.Tx, nextID string) (*Period, error) {
	next, err := s.lockPeriod(ctx, tx, nextID)
	if err != nil {
		return nil, err
	}
	if next.Status == "closed" || next.Status == "closing" {
		return nil, engine.InvalidCode("validation.finance.next_period_closed", "period", "il periodo successivo è già chiuso o in chiusura")
	}
	return next, nil
}

// writeClosureMoves scrive nel registro i movimenti di chiusura (e i riporti speculari nel periodo successivo) e
// restituisce i nodi toccati, da verificare.
func (s *Service) writeClosureMoves(ctx context.Context, tx pgx.Tx, a engine.Actor, p, next *Period, pv *ClosurePreview, byID map[string]*Node, closureID string) ([]string, error) {
	batch := db.NewID()
	cache := map[string]string{}
	touched := []string{}
	for _, m := range pv.moves {
		mv := move{alloc: m.Node, kind: m.Kind, amount: -m.Amount, batch: batch, closure: closureID,
			reason: map[string]string{MoveReturn: "Restituzione di fine periodo", MoveCarry: "Riporto al periodo successivo", MoveLapse: "Decadenza di fine periodo"}[m.Kind]}
		if m.Kind == MoveReturn {
			if n := byID[m.Node]; n != nil && n.ParentID != nil {
				mv.counterpart = *n.ParentID
			}
		}
		if m.Kind == MoveCarry {
			mid, err := s.mirror(ctx, tx, a, next, byID[m.Node], byID, cache)
			if err != nil {
				return nil, err
			}
			mv.counterpart = mid
			if err := s.addMove(ctx, tx, a, next.ID, move{alloc: mid, counterpart: m.Node, kind: MoveCarry, amount: m.Amount, batch: batch, closure: closureID,
				reason: "Riporto dal periodo " + p.Name}); err != nil {
				return nil, err
			}
			touched = append(touched, mid)
		}
		if err := s.addMove(ctx, tx, a, p.ID, mv); err != nil {
			return nil, err
		}
		touched = append(touched, m.Node)
	}
	return touched, nil
}
