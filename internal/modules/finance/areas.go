package finance

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// La tabella «Aree»: budget dell'anno e importi di ogni area si salvano insieme. Finché il periodo è in pianificazione è
// una bozza che vede solo la finanza; «Assegna alle aree» lo apre e avvisa chi guida ogni area. Chi guida un'area divide
// allo stesso modo tra le unità che ha sotto.

// AreaAmount è l'importo di un'area o di un fondo: il nodo se c'è già (AllocationID), altrimenti l'unità o il fondo. Nature è «capex», «opex» o vuoto;
// se manca resta com'è.
type AreaAmount struct {
	AllocationID string  `json:"allocation_id"`
	OrgUnitID    string  `json:"org_unit_id"`
	FundID       string  `json:"fund_id"`
	Nature       *string `json:"nature"`
	AmountCents  int64   `json:"amount_cents"`
}

// AreasInput sono gli importi da salvare in un periodo. EnvelopeCents è il budget dell'anno (se manca resta com'è); Assign apre
// il periodo e avvisa le aree.
type AreasInput struct {
	PeriodID      string       `json:"-"`
	EnvelopeCents *int64       `json:"envelope_cents"`
	Areas         []AreaAmount `json:"areas"`
	Assign        bool         `json:"assign"`
	// Redivide rifà la divisione di un anno già assegnato: gli importi scendono anche oltre la soglia degli spostamenti. Vale solo per
	// la finanza e finché nessuno ha usato i soldi dell'anno.
	Redivide bool `json:"redivide"`
}

// AreasResult dice com'è rimasto il periodo, chi è stato avvisato e quali aree con un budget non hanno un responsabile.
type AreasResult struct {
	Period         *Period  `json:"period"`
	Notified       []string `json:"notified"`
	WithoutManager []string `json:"without_manager"`
}

// areasEdit è il salvataggio in corso: i nodi del periodo, chi scrive e quanto cambia la disponibilità di ogni nodo.
type areasEdit struct {
	s       *Service
	a       engine.Actor
	q       *allocsql.Queries
	period  *Period
	scope   *actorScope
	nodes   map[string]*Node
	byUnit  map[string]*Node // per unità o per fondo
	root    *Node
	batch   string
	redo    bool             // la divisione si rifà: la soglia degli spostamenti non vale
	free    map[string]int64 // variazione di ciò che il nodo ha da dividere o da spendere
	changed []string         // nodi il cui importo è cambiato, nell'ordine dell'organigramma
}

// SaveAreas salva insieme il budget dell'anno e gli importi delle aree: o valgono tutti, o nessuno.
func (s *Service) SaveAreas(ctx context.Context, tx pgx.Tx, a engine.Actor, in AreasInput) (*AreasResult, error) {
	if err := checkAreas(in); err != nil {
		return nil, err
	}
	e, err := s.startAreas(ctx, tx, a, in)
	if err != nil {
		return nil, err
	}
	if in.EnvelopeCents != nil {
		if err := e.setEnvelope(ctx, tx, *in.EnvelopeCents); err != nil {
			return nil, err
		}
	}
	parents, order, err := e.unitOrder(ctx, in.Areas)
	if err != nil {
		return nil, err
	}
	for _, x := range order {
		if err := e.setArea(ctx, tx, parents, x); err != nil {
			return nil, err
		}
	}
	if err := e.check(ctx, tx); err != nil {
		return nil, err
	}
	if in.EnvelopeCents != nil {
		if err := s.syncEnvelope(ctx, tx, e.period.FiscalYearID); err != nil {
			return nil, err
		}
	}
	if err := allocAudit(ctx, tx, a, "budget.areas", "budget_period", e.period.ID, areasAudit{Changed: len(e.changed), Assigned: in.Assign, Redivided: e.redo}); err != nil {
		return nil, err
	}
	return e.finish(ctx, tx, in.Assign)
}

type areasAudit struct {
	Changed   int  `json:"changed"`
	Assigned  bool `json:"assigned"`
	Redivided bool `json:"redivided,omitempty"`
}

// checkAreas rifiuta importi negativi e tipi di spesa sconosciuti prima di toccare qualcosa.
func checkAreas(in AreasInput) error {
	if in.EnvelopeCents != nil && *in.EnvelopeCents < 0 {
		return engine.InvalidCode("validation.not_negative", "envelope_cents", "l'importo non può essere negativo")
	}
	for _, x := range in.Areas {
		if x.AmountCents < 0 {
			return engine.InvalidCode("validation.not_negative", "amount_cents", "l'importo non può essere negativo")
		}
		if x.Nature != nil && *x.Nature != "" && *x.Nature != "capex" && *x.Nature != "opex" {
			return engine.InvalidValue("nature", "natura non ammessa (capex, opex)")
		}
	}
	return nil
}

// startAreas blocca il periodo, controlla chi scrive e carica i nodi. La radice si crea se manca.
func (s *Service) startAreas(ctx context.Context, tx pgx.Tx, a engine.Actor, in AreasInput) (*areasEdit, error) {
	p, err := s.writablePeriod(ctx, tx, a, in.PeriodID)
	if err != nil {
		return nil, err
	}
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	if !sc.finance && (in.EnvelopeCents != nil || in.Assign || p.Status == "planning") {
		return nil, engine.ErrForbidden
	}
	if in.Redivide {
		if !sc.finance {
			return nil, engine.ErrForbidden
		}
		if unused, err := s.PeriodUnused(ctx, tx, p.ID); err != nil {
			return nil, err
		} else if !unused {
			return nil, engine.InvalidCode("validation.finance.year_in_use", "redivide", "una parte dei soldi dell'anno è già approvata o spostata: la divisione non si rifà, si spostano gli importi da un'area all'altra")
		}
	}
	if sc.finance {
		if _, err := s.EnsureRoot(ctx, tx, a, RootInput{PeriodID: p.ID}); err != nil {
			return nil, err
		}
	}
	list, err := s.loadNodes(ctx, tx, p.ID)
	if err != nil {
		return nil, err
	}
	e := &areasEdit{s: s, a: a, q: allocsql.New(tx), period: p, scope: sc, nodes: map[string]*Node{}, byUnit: map[string]*Node{},
		batch: db.NewID(), redo: in.Redivide, free: map[string]int64{}}
	for _, n := range list {
		e.nodes[n.ID] = n
		if n.Kind == "root" {
			e.root = n
		}
		if target := sqlval.Deref(n.OrgUnitID) + sqlval.Deref(n.FundID); target != "" && !n.Archived && e.byUnit[target] == nil {
			e.byUnit[target] = n
		}
	}
	return e, nil
}

func (e *areasEdit) setEnvelope(ctx context.Context, tx pgx.Tx, amount int64) error {
	delta := amount - e.root.AllocatedCents
	if delta == 0 {
		return nil
	}
	kind, _, err := e.s.amountMoveKind(ctx, tx, "root", e.root.ID, nil, e.root.AllocatedCents, delta)
	if err != nil {
		return err
	}
	e.root.AllocatedCents = amount
	e.free[e.root.ID] += delta
	return e.s.addMove(ctx, tx, e.a, e.period.ID, move{alloc: e.root.ID, kind: kind, amount: delta, batch: e.batch})
}

// unitOrder ordina le aree da quelle in alto a quelle in basso: il nodo di una divisione deve esistere prima dei suoi reparti.
func (e *areasEdit) unitOrder(ctx context.Context, areas []AreaAmount) (parents map[string]string, order []AreaAmount, err error) {
	rows, err := e.q.OrgUnitParents(ctx)
	if err != nil {
		return nil, nil, err
	}
	parents = make(map[string]string, len(rows))
	for _, r := range rows {
		parents[r.ID] = r.ParentID
	}
	depth := func(unit string) (n int) {
		for u := parents[unit]; u != "" && n < len(parents); u = parents[u] {
			n++
		}
		return n
	}
	order = slices.Clone(areas)
	slices.SortStableFunc(order, func(x, y AreaAmount) int { return depth(e.unitOf(x)) - depth(e.unitOf(y)) })
	return parents, order, nil
}

func (e *areasEdit) unitOf(x AreaAmount) string {
	if n := e.nodes[x.AllocationID]; n != nil {
		return sqlval.Deref(n.OrgUnitID)
	}
	return x.OrgUnitID
}

// setArea porta un'area all'importo indicato; un'area nuova va sotto la più vicina delle unità che ha sopra.
func (e *areasEdit) setArea(ctx context.Context, tx pgx.Tx, parents map[string]string, x AreaAmount) error {
	n := e.nodes[x.AllocationID]
	if n == nil && x.AllocationID != "" {
		return engine.NotFound("allocation_id", "", "area inesistente in questo periodo")
	}
	if n == nil {
		n = e.byUnit[x.OrgUnitID+x.FundID]
	}
	if n == nil {
		if x.AmountCents == 0 {
			return nil
		}
		var err error
		if n, err = e.addArea(ctx, tx, parents, x); err != nil {
			return err
		}
	} else if err := e.mayChange(n); err != nil {
		return err
	}
	if x.Nature != nil && *x.Nature != sqlval.Deref(n.Nature) {
		err := e.q.PatchAllocation(ctx, allocsql.PatchAllocationParams{ID: n.ID, SetNature: true, Nature: presentOrNil(x.Nature)})
		if err != nil {
			return err
		}
	}
	delta := x.AmountCents - n.AllocatedCents
	if delta == 0 {
		return nil
	}
	if !e.redo {
		if err := e.s.checkThreshold(ctx, tx, e.period, n.AllocatedCents, delta); err != nil {
			return err
		}
	}
	kind := MoveAdjust
	if n.AllocatedCents == 0 {
		kind = MoveAllocate
	}
	n.AllocatedCents = x.AmountCents
	e.free[n.ID] += delta
	e.free[*n.ParentID] -= delta
	e.changed = append(e.changed, n.ID)
	return e.s.addMove(ctx, tx, e.a, e.period.ID, move{alloc: n.ID, counterpart: *n.ParentID, kind: kind, amount: delta, batch: e.batch})
}

// PeriodUnused dice se i soldi dell'esercizio del periodo sono ancora tutti da usare: nessun budget approvato e nessuno spostamento
// deciso o in attesa.
func (s *Service) PeriodUnused(ctx context.Context, tx pgx.Tx, periodID string) (unused bool, err error) {
	err = WithFinance(ctx, tx, func() error {
		unused, err = allocsql.New(tx).PeriodUnused(ctx, periodID)
		return err
	})
	return unused, err
}

// mayChange: l'importo di un'area lo cambia la finanza o chi guida l'unità che sta sopra.
func (e *areasEdit) mayChange(n *Node) error {
	if n.Kind != "unit" && n.Kind != "fund" {
		return engine.InvalidCode("validation.finance.item_not_allocatable", "allocation_id", "il budget di una richiesta o di un progetto non si divide ancora")
	}
	if e.scope.finance || (n.ParentID != nil && e.nodes[*n.ParentID] != nil && e.scope.canAllocateUnder(e.nodes[*n.ParentID])) {
		return nil
	}
	return engine.ErrForbidden
}

func (e *areasEdit) addArea(ctx context.Context, tx pgx.Tx, parents map[string]string, x AreaAmount) (*Node, error) {
	parent := e.root
	for u, i := parents[x.OrgUnitID], 0; u != "" && i < len(parents); u, i = parents[u], i+1 {
		if e.byUnit[u] != nil {
			parent = e.byUnit[u]
			break
		}
	}
	if parent == nil || !e.scope.canAllocateUnder(parent) {
		return nil, engine.ErrForbidden
	}
	unit, fund, kind := presentOrNil(&x.OrgUnitID), presentOrNil(&x.FundID), "unit"
	if fund != nil {
		kind = "fund"
	}
	id, err := e.s.insertNode(ctx, tx, e.a, parent, NodeInput{PeriodID: e.period.ID, ParentID: parent.ID, OrgUnitID: unit, FundID: fund, Nature: x.Nature})
	if err != nil {
		return nil, err
	}
	// Un'area tolta e rimessa ritrova la sua storia: può avere già un importo.
	cur, err := e.s.allocated(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	n := &Node{ID: id, PeriodID: e.period.ID, ParentID: &parent.ID, Kind: kind, OrgUnitID: unit, FundID: fund, Nature: presentOrNil(x.Nature)}
	n.AllocatedCents = cur
	e.nodes[id], e.byUnit[x.OrgUnitID+x.FundID] = n, n
	return n, nil
}

// check verifica l'albero una volta sola, a importi tutti scritti: i passi intermedi possono non tornare.
func (e *areasEdit) check(ctx context.Context, tx pgx.Tx) error {
	var touched, losers []string
	for id, d := range e.free {
		touched = append(touched, id)
		if d < 0 {
			losers = append(losers, id)
		}
	}
	slices.Sort(touched)
	slices.Sort(losers)
	if err := e.s.verify(ctx, tx, touched...); err != nil {
		return err
	}
	return e.s.checkPromised(ctx, tx, losers...)
}

// finish apre il periodo se si assegna, e avvisa chi guida le aree: tutte la prima volta, poi solo quelle cambiate.
func (e *areasEdit) finish(ctx context.Context, tx pgx.Tx, assign bool) (*AreasResult, error) {
	res := &AreasResult{Period: e.period, Notified: []string{}, WithoutManager: []string{}}
	tell := e.changed
	if assign && e.period.Status == "planning" {
		p, err := e.s.OpenPeriod(ctx, tx, e.a, e.period.ID)
		if err != nil {
			return nil, err
		}
		res.Period, tell = p, nil
		for id, n := range e.nodes {
			if n.Kind == "unit" && !n.Archived && n.AllocatedCents > 0 {
				tell = append(tell, id)
			}
		}
		slices.Sort(tell)
	}
	if res.Period.Status == "planning" || len(tell) == 0 {
		return res, nil
	}
	return res, WithFinance(ctx, tx, func() error { return e.notifyManagers(ctx, tx, tell, res) })
}

// areaNotice è il contenuto dell'avviso a chi guida un'area.
type areaNotice struct {
	Event       string `json:"event"`
	PeriodID    string `json:"period_id"`
	Period      string `json:"period"`
	NodeID      string `json:"node_id"`
	Node        string `json:"node"`
	AmountCents int64  `json:"amount_cents"`
	ByMemberID  string `json:"by_member_id"`
}

func (e *areasEdit) notifyManagers(ctx context.Context, tx pgx.Tx, ids []string, res *AreasResult) error {
	rows, err := e.q.AllocationManagers(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		who := r.MemberID
		if who == "" {
			res.WithoutManager = append(res.WithoutManager, r.Unit)
			continue
		}
		if who == e.a.MemberID {
			continue
		}
		if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindBudget, []string{who}, areaNotice{Event: notify.AreaAssignedEvent, PeriodID: e.period.ID,
			Period: e.period.Name, NodeID: r.ID, Node: r.Unit, AmountCents: e.nodes[r.ID].AllocatedCents, ByMemberID: e.a.MemberID}); err != nil {
			return err
		}
		if !slices.Contains(res.Notified, r.Member) {
			res.Notified = append(res.Notified, r.Member)
		}
	}
	return nil
}
