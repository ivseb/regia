package finance

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Collegamento con i budget di progetto
// ---------------------------------------------------------------------

// WithFinance esegue fn con la visibilità della finanza: serve a chi decide un'approvazione
// (sponsor, organo) e non vede gli stanziamenti ma deve poterli impegnare o spostare.
// L'azione è già autorizzata dall'approvazione; il valore precedente viene ripristinato.
func WithFinance(ctx context.Context, tx pgx.Tx, fn func() error) error {
	q := allocsql.New(tx)
	prev, err := q.FinanceVisibility(ctx)
	if err != nil {
		return err
	}
	if err := q.SetFinanceVisibility(ctx, "on"); err != nil {
		return err
	}
	err = fn()
	if e2 := q.SetFinanceVisibility(ctx, prev); e2 != nil && err == nil {
		err = e2
	}
	return err
}

// commitCheck verifica che il budget (nel totale indicato) stia nello stanziamento da cui
// attinge, insieme agli altri budget approvati sullo stesso nodo. Chiamata all'invio e
// all'approvazione, con il periodo bloccato.
func (s *Service) commitCheck(ctx context.Context, tx pgx.Tx, budgetID, allocID string) error {
	return s.commitCheckWith(ctx, tx, budgetID, allocID, 0)
}

// commitCheckWith è commitCheck per un budget che sta per crescere di extra.
func (s *Service) commitCheckWith(ctx context.Context, tx pgx.Tx, budgetID, allocID string, extra int64) error {
	return WithFinance(ctx, tx, func() error {
		periodID, err := allocsql.New(tx).PeriodOfNode(ctx, allocID)
		if err != nil {
			return engine.NotFound("allocation_id", "", "quest'area non ha un budget")
		}
		if _, err := s.lockPeriod(ctx, tx, periodID); err != nil {
			return err
		}
		return s.commitFits(ctx, tx, budgetID, allocID, extra)
	})
}

// payerRoom è quanto ha l'area (o il fondo) che paga un budget: i soldi che può dare da sé, quelli già presi dagli altri e
// quelli che servono a questo.
type payerRoom struct {
	label                                string
	distributed, allocated, others, mine int64
	forecast                             bool // la previsione non impegna
}

// payerRoom fa i conti di chi paga, con la visibilità della finanza già aperta.
func (s *Service) payerRoom(ctx context.Context, tx pgx.Tx, budgetID, allocID string) (payerRoom, error) {
	var out payerRoom
	q := allocsql.New(tx)
	head, err := q.AllocationForCommit(ctx, allocsql.AllocationForCommitParams{AllocationID: allocID, HiddenLabel: engine.ConfLabel(ctx)})
	if err != nil {
		return out, engine.NotFound("allocation_id", "", "quest'area non ha un budget")
	}
	out.label = head.Label
	if out.allocated, err = s.allocated(ctx, tx, allocID); err != nil {
		return out, err
	}
	// Un nodo di unità ripartisce parte dei soldi ai figli: ai budget diretti resta la riserva.
	if out.distributed, err = s.distributed(ctx, tx, allocID); err != nil {
		return out, err
	}
	out.allocated -= out.distributed
	sums, err := q.CommitTotals(ctx, allocsql.CommitTotalsParams{AllocationID: &allocID, BudgetID: budgetID, PeriodStart: head.StartDate, PeriodEnd: head.EndDate})
	if err != nil {
		return out, err
	}
	out.others, out.mine = sums.Others, sums.Mine
	b, err := q.BudgetForCommit(ctx, budgetID)
	if err != nil {
		return out, err
	}
	if out.forecast = b.Forecast; out.forecast {
		return out, nil
	}
	work, err := q.WorkOfElement(ctx, b.ElementID)
	if err != nil {
		return out, err
	}
	nodes, err := s.periodNodes(ctx, tx, head.ID)
	if err != nil {
		return out, err
	}
	if n := nodes[allocID]; n != nil {
		out.others += n.overspent(work, b.ElementID) // chi ha speso oltre il suo budget ha già preso quei soldi
		out.others += n.ownPromised                  // promessi l'anno prima ad altri lavori
	}
	return out, nil
}

// commitFits è il controllo di commitCheckWith senza bloccare il periodo, per chi vuole solo saperlo prima.
func (s *Service) commitFits(ctx context.Context, tx pgx.Tx, budgetID, allocID string, extra int64) error {
	return WithFinance(ctx, tx, func() error {
		room, err := s.payerRoom(ctx, tx, budgetID, allocID)
		if err != nil || room.forecast {
			return err
		}
		label, distributed, allocated, others, mine := room.label, room.distributed, room.allocated, room.others, room.mine+extra
		if mine > 0 && distributed > 0 && allocated-others <= 0 {
			return engine.InvalidParams("validation.finance.budget_area_all_divided", "allocation_id", errParams("label", label, "budget", money(mine)),
				"«%s» ha già diviso tutto il suo budget tra i suoi reparti. Per %s scegli il reparto che paga, oppure lascia qualcosa non diviso", label, money(mine))
		}
		if others+mine > allocated {
			return engine.InvalidParams("validation.finance.budget_exceeds_allocation", "allocation_id", map[string]any{"budget": money(mine), "label": label, "available": money(max(allocated-others, 0)), "allocated": money(allocated)}, "«%s» non ha abbastanza soldi: servono %s, ne ha liberi %s su %s",
				label, money(mine), money(max(allocated-others, 0)), money(allocated))
		}
		return nil
	})
}

// distributed: quanto del nodo è già ripartito ai suoi figli.
func (s *Service) distributed(ctx context.Context, tx pgx.Tx, id string) (int64, error) {
	return allocsql.New(tx).DistributedSum(ctx, id)
}

// allocationProposal: il nodo che un budget nuovo propone, o il perché non ce n'è.
type allocationProposal struct {
	AllocationID string
	Label        string
	Reason       string // no_unit | no_node
}

// proposeAllocation cerca il nodo da cui un budget di richiesta attingerebbe: un fondo per i progetti, se costa abbastanza
// (cents; zero = la stima della richiesta), altrimenti il nodo dell'unità richiedente nell'esercizio
// (primo periodo non chiuso) o, se non c'è, quello della prima unità sopra di lei che ne ha uno. La lettura è completa
// (la finanza decide il collegamento); non sposta nulla e non controlla se il budget ci sta (lo fa l'invio).
func (s *Service) proposeAllocation(ctx context.Context, tx pgx.Tx, elementID, fyID string, cents int64) (*allocationProposal, error) {
	p := &allocationProposal{}
	err := WithFinance(ctx, tx, func() error {
		q := allocsql.New(tx)
		cents, err := costOrEstimate(ctx, q, elementID, cents)
		if err != nil {
			return err
		}
		fund, err := q.ProposedFund(ctx, allocsql.ProposedFundParams{FiscalYear: fyID, Cents: cents})
		if err == nil {
			p.AllocationID, p.Label = fund.ID, fund.Name
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		unit, err := q.RequestingUnit(ctx, elementID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if unit == nil {
			p.Reason = "no_unit"
			return nil
		}
		node, err := q.ProposedAllocation(ctx, allocsql.ProposedAllocationParams{Unit: *unit, FiscalYear: fyID})
		if errors.Is(err, pgx.ErrNoRows) {
			p.Reason = "no_node"
			return nil
		}
		p.AllocationID, p.Label = node.ID, node.Name
		return err
	})
	return p, err
}

func centsOf(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// costOrEstimate è quanto costa un lavoro: il suo budget o, se non c'è ancora, la stima della richiesta.
func costOrEstimate(ctx context.Context, q *allocsql.Queries, elementID string, cents int64) (int64, error) {
	if cents > 0 {
		return cents, nil
	}
	cents, err := q.RequestEstimate(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return cents, err
}

// SetBudgetAllocation collega un budget di progetto a uno stanziamento (o lo scollega).
func (s *Service) SetBudgetAllocation(ctx context.Context, tx pgx.Tx, a engine.Actor, budgetID string, allocID *string) error {
	q := allocsql.New(tx)
	link, err := q.BudgetForLink(ctx, budgetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !CanGovern(a) && link.Status != "draft" {
		return engine.ErrForbidden // un budget già deciso cambia area solo con la finanza
	}
	el, err := s.eng.Get(ctx, tx, a, link.ElementID)
	if err != nil {
		return err
	}
	if err := s.requireBudgetWrite(ctx, tx, a, el); err != nil {
		return err
	}
	elementID, fyID, status := link.ElementID, link.FiscalYearID, link.Status
	if status == "superseded" {
		return engine.InvalidCode("validation.finance.version_superseded", "status", "la versione è stata sostituita")
	}
	if allocID == nil || *allocID == "" {
		if err := q.UnlinkBudgetAllocation(ctx, budgetID); err != nil {
			return err
		}
		return allocAudit(ctx, tx, a, "budget.allocation.unlink", "budget", budgetID, nil)
	}
	if err := s.checkAllocationLink(ctx, tx, *allocID, elementID, fyID); err != nil {
		return err
	}
	if status == "approved" {
		if err := s.commitCheck(ctx, tx, budgetID, *allocID); err != nil {
			return err
		}
	}
	if err := q.LinkBudgetAllocation(ctx, allocsql.LinkBudgetAllocationParams{AllocationID: allocID, BudgetID: budgetID}); err != nil {
		return err
	}
	return allocAudit(ctx, tx, a, "budget.allocation.link", "budget", budgetID, allocationLinkAudit{AllocationID: *allocID})
}

// checkAllocationLink: il nodo è dell'elemento del budget e di un periodo dello stesso esercizio.
func (s *Service) checkAllocationLink(ctx context.Context, tx pgx.Tx, allocID, elementID, fyID string) error {
	ok, err := allocsql.New(tx).AllocationLinkAllowed(ctx, allocsql.AllocationLinkAllowedParams{AllocationID: allocID, FiscalYearID: fyID, ElementID: elementID})
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.finance.allocation_wrong_node", "allocation_id", "l'area che paga deve avere un budget nello stesso esercizio")
	}
	return nil
}

// ElementAllocation: un nodo dell'elemento a cui collegare un budget, con il percorso nell'albero e quanto ne resta.
type ElementAllocation struct {
	ID          string `json:"id"`
	PeriodID    string `json:"period_id"`
	Period      string `json:"period"`
	Allocated   int64  `json:"allocated_cents"`
	FiscalYear  string `json:"fiscal_year"`
	FiscalYearI string `json:"fiscal_year_id"`
	// PeriodStatus, StartDate e EndDate: il periodo, per sapere quali righe del budget cadono nel nodo.
	PeriodStatus string `json:"period_status"`
	StartDate    string `json:"start_date"`
	EndDate      string `json:"end_date"`
	// Path: le aree sopra, dalla più alta, che chi chiama vede (la RLS taglia gli altri).
	Path []string `json:"path"`
	// Others: impegnato dagli altri budget approvati sul nodo; Available = stanziato - altri (può essere negativo).
	Others    int64 `json:"others_cents"`
	Available int64 `json:"available_cents"`
	// Pending: budget di altri elementi sul nodo inviati e non ancora decisi (non previsioni): non impegnano, ma se
	// venissero approvati prima ridurrebbero il disponibile.
	Pending int64 `json:"pending_cents"`
	// Mine: il totale del budget indicato nel periodo del nodo (0 senza budget); Linked: il budget è già collegato qui.
	Mine   int64 `json:"mine_cents"`
	Linked bool  `json:"linked"`
	// Kind: «element» (il nodo del progetto), «fund» (un fondo per i progetti, che si propone sopra ProposeOver) o «unit» (il nodo di un'unità, proposto dall'unità richiedente); Label è il nome
	// dell'unità. Distributed: quanto del nodo è già ripartito ai figli (non resta ai budget diretti).
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Distributed int64  `json:"distributed_cents"`
	FundID      string `json:"fund_id"`
	ProposeOver *int64 `json:"propose_over_cents"`
	// Proposed: è il nodo che il sistema propone (il fondo se costa abbastanza, altrimenti l'unità richiedente, o la prima sopra di lei con un nodo).
	Proposed bool `json:"proposed"`
	// Own: è l'area da cui parte la richiesta, o la più vicina sopra di lei; paga se il lavoro non va su un fondo.
	Own bool `json:"-"`
}

// ElementAllocationsResult: le opzioni di collegamento di un elemento; LinkedHidden dice che il budget è collegato
// a un nodo che chi chiama non vede.
type ElementAllocationsResult struct {
	Items        []ElementAllocation `json:"items"`
	LinkedID     *string             `json:"linked_id"`
	LinkedHidden bool                `json:"linked_hidden"`
	// AutoReason: perché non c'è un nodo proposto: no_unit (la richiesta non ha un'unità richiedente), no_node (né
	// l'unità né quelle sopra hanno un nodo nell'esercizio), no_room (il nodo proposto non ha abbastanza residuo).
	AutoReason string `json:"auto_reason"`
	// Auto: il nodo collegato è stato proposto dall'unità richiedente.
	Auto bool `json:"auto"`
}

// ElementAllocationQuery: Element è l'id o la chiave (SPAZIO-N); FiscalYear restringe ai periodi dell'esercizio;
// BudgetID è il budget da collegare (per «il suo» totale, il nodo attuale e l'esclusione dei suoi impegni).
type ElementAllocationQuery struct {
	Element, FiscalYear, BudgetID string
}

// ElementAllocations elenca i nodi di un elemento che chi chiama vede (la RLS filtra), non archiviati e in periodi
// non chiusi (salvo quello già collegato), con percorso, disponibile e quanto ne userebbe il budget.
func (s *Service) ElementAllocations(ctx context.Context, tx pgx.Tx, q ElementAllocationQuery) (*ElementAllocationsResult, error) {
	var elementID string
	sq := allocsql.New(tx)
	if q.Element != "" {
		id, err := sq.ElementByRef(ctx, q.Element)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		elementID = id
	}
	res := &ElementAllocationsResult{Items: []ElementAllocation{}}
	var linked *string
	if q.BudgetID != "" {
		link, err := sq.BudgetAllocationLink(ctx, q.BudgetID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, engine.ErrNotFound
			}
			return nil, err
		}
		linked, elementID, q.FiscalYear = link.AllocationID, link.ElementID, link.FiscalYearID
		res.LinkedID = linked
	}
	if elementID == "" {
		return res, nil
	}
	rows, err := sq.ElementAllocationOptions(ctx, allocsql.ElementAllocationOptionsParams{ElementID: elementID, FiscalYear: q.FiscalYear,
		BudgetID: q.BudgetID, LinkedID: sqlval.Deref(linked)})
	if err != nil {
		return nil, err
	}
	var mine int64
	for _, r := range rows {
		mine = max(mine, r.MineCents)
	}
	if mine, err = costOrEstimate(ctx, sq, elementID, mine); err != nil {
		return nil, err
	}
	res.Items = allocationOptionItems(rows, mine)
	for i := range res.Items {
		path, err := s.nodePath(ctx, tx, res.Items[i].ID)
		if err != nil {
			return nil, err
		}
		res.Items[i].Path = path
	}
	// Perché non c'è un nodo proposto (solo per un budget non ancora collegato).
	if res.LinkedID == nil {
		reason, err := noProposalReason(ctx, sq, elementID, q.BudgetID, res.Items)
		if err != nil {
			return nil, err
		}
		res.AutoReason = reason
	}
	if q.BudgetID != "" {
		auto, err := sq.BudgetAllocationAuto(ctx, q.BudgetID)
		if err != nil {
			return nil, err
		}
		res.Auto = auto
	}
	if linked != nil {
		res.LinkedHidden = true
		for _, o := range res.Items {
			if o.ID == *linked {
				res.LinkedHidden = false
			}
		}
	}
	return res, nil
}

// allocationOptionItems trasforma le righe in opzioni e segna quella proposta per un lavoro che costa cents: il fondo con la
// soglia più alta tra quelle superate o, se non ce n'è, il nodo dell'unità più vicina alla richiesta.
func allocationOptionItems(rows []allocsql.ElementAllocationOptionsRow, cents int64) []ElementAllocation {
	items := []ElementAllocation{}
	bestDepth := -1
	for _, r := range rows {
		o := ElementAllocation{ID: r.ID, PeriodID: r.PeriodID, Period: r.Period, Allocated: r.AllocatedCents, FiscalYear: r.FiscalYear,
			FiscalYearI: r.FiscalYearID, PeriodStatus: r.PeriodStatus, StartDate: r.StartDate.Format(time.DateOnly), EndDate: r.EndDate.Format(time.DateOnly),
			Others: r.OthersCents, Pending: r.PendingCents, Mine: r.MineCents, Linked: r.Linked, Kind: r.Kind, Label: r.Label, Distributed: r.DistributedCents,
			FundID: sqlval.Deref(r.FundID), ProposeOver: r.ProposeOverCents}
		depth := int(r.Depth)
		o.Available = o.Allocated - o.Distributed - o.Others
		// Il nodo proposto: quello dell'unità più vicina alla richiesta (a parità, il primo periodo non chiuso).
		if o.Kind == "unit" && depth >= 0 && o.PeriodStatus != "closed" && (bestDepth < 0 || depth < bestDepth) {
			bestDepth = depth
			for i := range items {
				items[i].Own = false
			}
			o.Own = true
		}
		items = append(items, o)
	}
	best := -1
	for i, o := range items {
		if o.Kind == "fund" && o.PeriodStatus != "closed" && cents > centsOf(o.ProposeOver) &&
			(best < 0 || centsOf(o.ProposeOver) > centsOf(items[best].ProposeOver)) {
			best = i
		}
	}
	for i := range items {
		items[i].Proposed = i == best || (best < 0 && items[i].Own)
	}
	return items
}

// noProposalReason dice perché nessun nodo è proposto per un budget non ancora collegato (vuoto se ce n'è uno con spazio).
func noProposalReason(ctx context.Context, sq *allocsql.Queries, elementID, budgetID string, items []ElementAllocation) (string, error) {
	var proposed *ElementAllocation
	for i := range items {
		if items[i].Proposed {
			proposed = &items[i]
		}
	}
	unit, err := sq.RequestingUnit(ctx, elementID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	switch {
	case unit == nil:
		return "no_unit", nil
	case proposed == nil:
		return "no_node", nil
	case budgetID != "" && proposed.Mine > proposed.Available:
		return "no_room", nil
	}
	return "", nil
}

// nodePath: i nomi delle aree sopra il nodo, dalla più alta; ci si ferma alla prima che la RLS nasconde. Il budget
// dell'anno (la radice) non è un'area e non c'è.
func (s *Service) nodePath(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	out, err := allocsql.New(tx).NodePath(ctx, allocsql.NodePathParams{ID: id, HiddenLabel: engine.ConfLabel(ctx)})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// YearOfPeriod: i numeri del plafond dell'esercizio del periodo e i budget approvati senza area; per chi scrive o legge la finanza.
func (s *Service) YearOfPeriod(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string) (*YearTotals, error) {
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	if !sc.finance && !CanRead(a) {
		return nil, nil
	}
	p, err := s.period(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	return s.YearTotalsOf(ctx, tx, p.FiscalYearID)
}
