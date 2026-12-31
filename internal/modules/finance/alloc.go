package finance

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/modules/finance/internal/shares"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Nodi e numeri
// ---------------------------------------------------------------------

// Numbers sono i numeri di un nodo, calcolati sempre dalla stessa funzione (computeNumbers).
//
//   - stanziato: somma dei movimenti del nodo;
//   - approvato: budget approvati di richieste e progetti che attingono dal nodo o da uno sotto;
//   - impegnato: per ogni lavoro il maggiore tra budget approvato e speso più ordini ancora da fatturare,
//     sommato sui lavori del nodo e sui figli: chi spende oltre il suo budget toglie soldi all'area;
//   - ripartito: somma dello stanziato dei figli; riserva = stanziato - ripartito - impegnato dei lavori che
//     attingono direttamente dal nodo (soldi già promessi, che non si possono più dividere né spostare);
//   - speso e ordini: da cost_rollups nei mesi del periodo, per i lavori del nodo e per i figli;
//   - residuo: stanziato - impegnato (negativo = sforamento);
//   - forecast a fine periodo: la previsione pubblicata, altrimenti lo speso proiettato
//     linearmente sul periodo, mai sotto l'impegnato; per un'unità, la somma dei figli.
type Numbers struct {
	AllocatedCents   int64 `json:"allocated_cents"`
	DistributedCents int64 `json:"distributed_cents"`
	ReserveCents     int64 `json:"reserve_cents"`
	ApprovedCents    int64 `json:"approved_cents"`
	CommittedCents   int64 `json:"committed_cents"`
	OrdersCents      int64 `json:"orders_cents"` // ordini ancora da fatturare
	SpentCents       int64 `json:"spent_cents"`
	ResidualCents    int64 `json:"residual_cents"`
	ForecastCents    int64 `json:"forecast_cents"`
	// PendingCents: quanto toglierebbero in più al nodo (e sotto di lui) i budget inviati e non ancora decisi.
	PendingCents int64 `json:"pending_cents"`
	// PromisedCents: già promesso per questo periodo a lavori degli anni prima, in attesa della conferma della finanza.
	PromisedCents int64 `json:"promised_cents"`
	// works: i lavori (richieste e progetti) che attingono direttamente dal nodo, senza quelli dei figli.
	works       map[string]*workMoney
	ownForecast int64
	ownPromised int64
}

// workMoney sono i soldi di un lavoro su un nodo. share è il budget dato, anche se tornato libero: divide le spese tra le aree.
// pending è il budget che aspetta una decisione, replaced la parte di quello approvato che ne verrebbe sostituita.
type workMoney struct{ budget, spent, orders, share, pending, replaced int64 }

// used è quanto il lavoro toglie al nodo: il budget approvato, o di più se tra speso e ordini lo supera.
func (w workMoney) used() int64 { return max(w.budget, w.spent+w.orders) }

// more è quanto il lavoro toglierebbe in più se il budget in attesa fosse approvato: una revisione non si somma a ciò che sostituisce.
func (w workMoney) more() int64 {
	return max(max(w.budget-w.replaced+w.pending, w.spent+w.orders)-w.used(), 0)
}

// work trova o aggiunge il lavoro sul nodo.
func (n *Numbers) work(id string) *workMoney {
	if n.works == nil {
		n.works = map[string]*workMoney{}
	}
	if n.works[id] == nil {
		n.works[id] = &workMoney{}
	}
	return n.works[id]
}

// ownTotals somma i lavori che attingono direttamente dal nodo.
func (n *Numbers) ownTotals() (sum workMoney, used int64) {
	for _, w := range n.works {
		sum.budget, sum.spent, sum.orders, used = sum.budget+w.budget, sum.spent+w.spent, sum.orders+w.orders, used+w.used()
		sum.pending += w.more()
	}
	return sum, used
}

// Node è un nodo dell'albero del budget di un periodo: la radice, un'unità organizzativa, un fondo per i progetti o un elemento (richiesta o progetto).
// Gli importi sono quelli di Numbers, in centesimi; CanAllocate e CanEdit dicono che cosa può fare chi guarda e Restricted che
// il nodo è di una richiesta riservata (restano solo gli importi).
type Node struct {
	ID              string  `json:"id"`
	PeriodID        string  `json:"period_id"`
	ParentID        *string `json:"parent_id"`
	Kind            string  `json:"kind"` // root | unit | fund | element
	OrgUnitID       *string `json:"org_unit_id"`
	FundID          *string `json:"fund_id"`
	ElementID       *string `json:"element_id"`
	Label           string  `json:"label"`
	UnitCode        *string `json:"unit_code"`
	ManagerName     *string `json:"manager_name"`
	Nature          *string `json:"nature"`
	FundingSourceID *string `json:"funding_source_id"`
	CostCategoryID  *string `json:"cost_category_id"`
	EndPolicy       *string `json:"end_policy"`
	Note            string  `json:"note"`
	Archived        bool    `json:"archived"`
	Depth           int     `json:"depth"`
	Children        int     `json:"children"`
	// Restricted: il nodo è di una richiesta riservata che chi guarda non vede: restano gli importi.
	Restricted bool `json:"restricted,omitempty"`
	Numbers
	// CanAllocate: l'attore può ripartire a un figlio; CanEdit: può cambiare l'importo del nodo.
	CanAllocate bool `json:"can_allocate"`
	CanEdit     bool `json:"can_edit"`
	// Budgets: budget di progetto che attingono dal nodo (solo per i nodi di un elemento).
	Budgets []NodeBudget `json:"budgets,omitempty"`
}

// NodeBudget è un budget di progetto che attinge da un nodo. CommittedCents è ciò che impegna sul nodo: il totale se il budget è
// approvato e non è una previsione, altrimenti zero.
type NodeBudget struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Version    int    `json:"version"`
	Status     string `json:"status"`
	TotalCents int64  `json:"total_cents"`
	// ElementKey e ElementTitle: l'elemento del budget, per il link; CommittedCents: ciò che il budget impegna sul nodo
	// (il totale se è approvato e non è una previsione, altrimenti zero).
	ElementKey     string `json:"element_key"`
	ElementTitle   string `json:"element_title"`
	CommittedCents int64  `json:"committed_cents"`
	// Restricted: il budget è di una richiesta riservata che chi guarda non vede.
	Restricted bool `json:"restricted,omitempty"`
}

// loadNodes legge i nodi di un periodo visibili all'attore (la RLS filtra), con lo stanziato.
func (s *Service) loadNodes(ctx context.Context, tx pgx.Tx, periodID string) ([]*Node, error) {
	rows, err := allocsql.New(tx).LoadNodes(ctx, allocsql.LoadNodesParams{PeriodID: periodID, HiddenLabel: engine.ConfLabel(ctx)})
	if err != nil {
		return nil, err
	}
	out := make([]*Node, 0, len(rows))
	for _, r := range rows {
		n := &Node{ID: r.ID, PeriodID: r.PeriodID, ParentID: r.ParentID, Kind: r.Kind, OrgUnitID: r.OrgUnitID, FundID: r.FundID, ElementID: r.ElementID, Label: r.Label,
			Restricted: r.Restricted, UnitCode: r.UnitCode, ManagerName: r.ManagerName, Nature: r.Nature, FundingSourceID: r.FundingSourceID,
			CostCategoryID: r.CostCategoryID, EndPolicy: r.EndPolicy, Note: r.Note, Archived: r.Archived}
		n.AllocatedCents = r.AllocatedCents
		if n.Label == "" && n.Kind == "root" {
			n.Label = "Plafond"
		}
		out = append(out, n)
	}
	return out, nil
}

// kindOrder: le unità prima dei fondi, e i fondi prima di richieste e progetti.
var kindOrder = []string{"root", "unit", "fund", "element"}

// forest ordina i nodi in visita (padre prima dei figli, figli per etichetta) e ne imposta
// profondità e numero di figli. I nodi il cui padre non è visibile sono radici della vista.
func forest(nodes []*Node) (ordered []*Node, children map[string][]*Node) {
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	children = map[string][]*Node{}
	var roots []*Node
	for _, n := range nodes {
		if n.ParentID != nil && byID[*n.ParentID] != nil {
			children[*n.ParentID] = append(children[*n.ParentID], n)
		} else {
			roots = append(roots, n)
		}
	}
	less := func(l []*Node) {
		sort.SliceStable(l, func(i, j int) bool {
			if l[i].Kind != l[j].Kind {
				return slices.Index(kindOrder, l[i].Kind) < slices.Index(kindOrder, l[j].Kind)
			}
			return strings.ToLower(l[i].Label) < strings.ToLower(l[j].Label)
		})
	}
	less(roots)
	var walk func(n *Node, d int)
	walk = func(n *Node, d int) {
		n.Depth = d
		ordered = append(ordered, n)
		kids := children[n.ID]
		less(kids)
		n.Children = len(kids)
		for _, c := range kids {
			walk(c, d+1)
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
	return ordered, children
}

// loadWorks mette su ogni nodo i lavori che ne usano i soldi: i budget approvati collegati (e le previsioni) nei mesi del
// periodo, e speso e ordini letti dagli aggregati, mai dalle singole voci.
func (s *Service) loadWorks(ctx context.Context, q *allocsql.Queries, p *Period, byID map[string]*Node) error {
	linked, err := q.NodeLinkedBudgets(ctx, allocsql.NodeLinkedBudgetsParams{PeriodID: p.ID, PeriodStart: p.start, PeriodEnd: p.end})
	if err != nil {
		return err
	}
	areas := map[string][]*workMoney{} // i pezzi dello stesso lavoro nelle aree che lo pagano
	for _, r := range linked {
		n := byID[sqlval.Deref(r.AllocationID)]
		if n == nil {
			continue
		}
		n.ownForecast += r.ForecastCents
		if _, known := n.works[r.Work]; !known && n.Kind != "element" {
			areas[r.Work] = append(areas[r.Work], n.work(r.Work))
		}
		w := n.work(r.Work)
		w.budget, w.share = w.budget+r.ApprovedCents, w.share+r.ShareCents
	}
	nodes, err := q.ElementNodeSpent(ctx, allocsql.ElementNodeSpentParams{PeriodID: p.ID, PeriodStart: p.start, PeriodEnd: p.end})
	if err != nil {
		return err
	}
	for _, r := range nodes {
		if n := byID[r.Node]; n != nil {
			w := n.work(r.Work)
			w.spent, w.orders = r.SpentCents, r.OrdersCents
		}
	}
	works, err := q.AreaWorkSpent(ctx, allocsql.AreaWorkSpentParams{PeriodID: p.ID, PeriodStart: p.start, PeriodEnd: p.end})
	if err != nil {
		return err
	}
	for _, r := range works {
		shareCosts(areas[r.Work], r.SpentCents, r.OrdersCents)
	}
	return nil
}

// shareCosts divide speso e ordini di un lavoro tra le aree che lo pagano, in proporzione al budget che ciascuna ha dato:
// un progetto nato dalle richieste di due aree non pesa tutto su una.
func shareCosts(parts []*workMoney, spent, orders int64) {
	if len(parts) == 0 {
		return
	}
	given := make([]int64, len(parts))
	for i, w := range parts {
		given[i] = w.share
	}
	spentParts, orderParts := shares.ByAmount(spent, given), shares.ByAmount(orders, given)
	for i, w := range parts {
		w.spent, w.orders = spentParts[i], orderParts[i]
	}
}

// computeNumbers è l'unica funzione che calcola i numeri dei nodi di un periodo:
// la usano l'albero, l'anteprima della chiusura, i controlli di impegno e
// gli avvisi. I nodi devono arrivare da loadNodes.
func (s *Service) computeNumbers(ctx context.Context, tx pgx.Tx, p *Period, nodes []*Node) (map[string][]*Node, error) {
	ordered, children := forest(nodes)
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	q := allocsql.New(tx)
	if err := s.loadWorks(ctx, q, p, byID); err != nil {
		return nil, err
	}
	// Budget inviati e non ancora decisi: il dato «in approvazione» del nodo.
	pending, err := q.NodePendingBudgets(ctx, allocsql.NodePendingBudgetsParams{PeriodID: p.ID, PeriodStart: p.start, PeriodEnd: p.end})
	if err != nil {
		return nil, err
	}
	for _, r := range pending {
		if n := byID[sqlval.Deref(r.AllocationID)]; n != nil {
			w := n.work(r.Work)
			w.pending, w.replaced = w.pending+r.PendingCents, w.replaced+r.ReplacedCents
		}
	}
	promised, err := q.NodePromises(ctx, allocsql.NodePromisesParams{PeriodID: p.ID, PeriodStart: p.start, PeriodEnd: p.end})
	if err != nil {
		return nil, err
	}
	for _, r := range promised {
		if n := byID[r.AllocationID]; n != nil {
			n.ownPromised = r.AmountCents
		}
	}
	now := today()
	total := p.end.Sub(p.start).Hours()/24 + 1
	elapsed := now.Sub(p.start).Hours()/24 + 1
	var calc func(n *Node)
	calc = func(n *Node) {
		own, used := n.ownTotals()
		n.SpentCents, n.OrdersCents, n.ApprovedCents, n.CommittedCents, n.PendingCents = own.spent, own.orders, own.budget, used, own.pending
		n.ForecastCents = max(n.ownForecast, used)
		if n.Kind == "element" && n.ownForecast == 0 && elapsed >= 1 && elapsed < total {
			n.ForecastCents = max(int64(float64(own.spent)*total/elapsed), used)
		}
		n.DistributedCents, n.PromisedCents = 0, n.ownPromised
		for _, c := range children[n.ID] {
			calc(c)
			n.DistributedCents += c.AllocatedCents
			n.SpentCents += c.SpentCents
			n.OrdersCents += c.OrdersCents
			n.ApprovedCents += c.ApprovedCents
			n.CommittedCents += c.CommittedCents
			n.PendingCents += c.PendingCents
			n.PromisedCents += c.PromisedCents
			n.ForecastCents += c.ForecastCents
		}
		n.ReserveCents = n.AllocatedCents - n.DistributedCents - used
		n.ResidualCents = n.AllocatedCents - n.CommittedCents
	}
	for _, n := range ordered {
		if n.ParentID == nil || byID[*n.ParentID] == nil {
			calc(n)
		}
	}
	return children, nil
}

// permissions: le unità che l'attore gestisce (responsabile) e se la ripartizione libera è attiva.
type actorScope struct {
	finance bool
	free    bool
	managed map[string]bool
}

func (s *Service) scope(ctx context.Context, tx pgx.Tx, a engine.Actor) (*actorScope, error) {
	st, err := GetBudgetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	sc := &actorScope{finance: a.Has("finance.write"), free: st.FreeAllocation, managed: map[string]bool{}}
	if a.MemberID == "" {
		return sc, nil
	}
	ids, err := allocsql.New(tx).ManagedOrgUnits(ctx, a.MemberID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		sc.managed[id] = true
	}
	return sc, nil
}

// canAllocateUnder: l'attore può creare o cambiare i figli del nodo n.
func (sc *actorScope) canAllocateUnder(n *Node) bool {
	if sc.finance {
		return true
	}
	return sc.free && n.Kind == "unit" && n.OrgUnitID != nil && sc.managed[*n.OrgUnitID]
}

// Tree restituisce i nodi del periodo visibili all'attore, in ordine di visita, con i numeri
// e i permessi di scrittura.
func (s *Service) Tree(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string) ([]*Node, error) {
	p, err := s.period(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	if p.Status == "planning" && !a.Has("finance.read") {
		return []*Node{}, nil // finché non è assegnata alle aree, la divisione è una bozza della finanza
	}
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
		return nil, err
	}
	ordered, _ := forest(nodes)
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	markNodePermissions(p, sc, ordered, byID)
	// Budget collegati ai nodi di un elemento.
	if err := s.attachBudgets(ctx, tx, p, ordered); err != nil {
		return nil, err
	}
	for _, n := range ordered {
		if n.Kind == "root" {
			out, err := s.outsideAreas(ctx, tx, p, n)
			if err != nil {
				return nil, err
			}
			n.addOutside(out)
		}
	}
	for _, n := range ordered {
		if n.Restricted {
			n.ElementID = nil // di chi è il nodo non si dice
		}
	}
	if ordered == nil {
		ordered = []*Node{}
	}
	return ordered, nil
}

// markNodePermissions segna su ogni nodo se l'attore può ripartire sotto di esso e modificarlo; in un periodo non scrivibile non segna nulla.
func markNodePermissions(p *Period, sc *actorScope, ordered []*Node, byID map[string]*Node) {
	writable := p.Status == "planning" || p.Status == "open" || (p.Status == "closing" && sc.finance)
	for _, n := range ordered {
		if !writable {
			continue
		}
		n.CanAllocate = (n.Kind == "root" || n.Kind == "unit") && sc.canAllocateUnder(n)
		if n.Kind == "root" {
			n.CanEdit = sc.finance
		} else if n.ParentID != nil && byID[*n.ParentID] != nil {
			n.CanEdit = sc.canAllocateUnder(byID[*n.ParentID])
		} else {
			n.CanEdit = sc.finance
		}
	}
}

func (s *Service) attachBudgets(ctx context.Context, tx pgx.Tx, p *Period, nodes []*Node) error {
	rows, err := allocsql.New(tx).NodeBudgets(ctx, allocsql.NodeBudgetsParams{PeriodID: p.ID, PeriodStart: p.start, PeriodEnd: p.end})
	if err != nil {
		return err
	}
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	for _, r := range rows {
		nb := NodeBudget{ID: r.ID, Kind: r.Kind, Version: int(r.Version), Status: r.Status, TotalCents: r.TotalCents, ElementKey: r.ElementKey,
			ElementTitle: r.ElementTitle, Restricted: r.Restricted}
		if nb.Status == "approved" && nb.Kind != "forecast" {
			nb.CommittedCents = nb.TotalCents
		}
		if n := byID[sqlval.Deref(r.AllocationID)]; n != nil {
			n.Budgets = append(n.Budgets, nb)
		}
	}
	return nil
}

func (s *Service) node(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (*Node, error) {
	periodID, err := allocsql.New(tx).AllocationPeriodID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	tree, err := s.Tree(ctx, tx, a, periodID)
	if err != nil {
		return nil, err
	}
	for _, n := range tree {
		if n.ID == id {
			return n, nil
		}
	}
	return nil, engine.ErrNotFound
}

// Node restituisce un nodo con i suoi numeri.
func (s *Service) Node(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (*Node, error) {
	return s.node(ctx, tx, a, id)
}

// ---------------------------------------------------------------------
// Movimenti
// ---------------------------------------------------------------------

// Movement è un movimento sullo stanziato di un nodo (ripartizione, trasferimento, chiusura del periodo), con il saldo dopo di esso.
// Le righe dello stesso gruppo hanno lo stesso BatchID.
type Movement struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	AmountCents  int64     `json:"amount_cents"`
	CounterpartI *string   `json:"counterpart_id"`
	Counterpart  *string   `json:"counterpart"`
	BatchID      string    `json:"batch_id"`
	ClosureID    *string   `json:"closure_id"`
	TransferID   *string   `json:"transfer_id"`
	ApprovalID   *string   `json:"approval_request_id"`
	Reason       string    `json:"reason"`
	By           *string   `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
	// BalanceCents: stanziato del nodo dopo il movimento.
	BalanceCents int64 `json:"balance_cents"`
}

// Movements è la storia di un nodo, dal più vecchio, con il saldo progressivo.
func (s *Service) Movements(ctx context.Context, tx pgx.Tx, id string) ([]Movement, error) {
	q := allocsql.New(tx)
	ok, err := q.AllocationExists(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrNotFound
	}
	rows, err := q.MovementList(ctx, allocsql.MovementListParams{AllocationID: id, HiddenLabel: engine.ConfLabel(ctx)})
	if err != nil {
		return nil, err
	}
	out := make([]Movement, 0, len(rows))
	for _, r := range rows {
		out = append(out, Movement{ID: r.ID, Kind: r.Kind, AmountCents: r.AmountCents, CounterpartI: r.CounterpartID, Counterpart: r.Counterpart,
			BatchID: r.BatchID, ClosureID: r.ClosureID, TransferID: r.TransferID, ApprovalID: r.ApprovalRequestID, Reason: r.Reason,
			By: r.CreatedBy, CreatedAt: r.CreatedAt, BalanceCents: r.BalanceCents})
	}
	return out, nil
}

type move struct {
	alloc, counterpart, closure, transfer, approval string
	kind                                            string
	amount                                          int64
	batch, reason                                   string
}

func (s *Service) addMove(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string, m move) error {
	if m.amount == 0 {
		return nil
	}
	return allocsql.New(tx).AddMovement(ctx, allocsql.AddMovementParams{ID: db.NewID(), PeriodID: periodID, AllocationID: m.alloc, Kind: m.kind,
		AmountCents: m.amount, CounterpartID: sqlval.OptionalString(m.counterpart), BatchID: m.batch, ClosureID: sqlval.OptionalString(m.closure),
		TransferID: sqlval.OptionalString(m.transfer), ApprovalRequestID: sqlval.OptionalString(m.approval), Reason: strings.TrimSpace(m.reason),
		CreatedBy: sqlval.OptionalString(a.MemberID)})
}

// verify controlla la regola dell'albero sui nodi toccati: importo non negativo, figli entro
// il nodo, nodo entro il padre. Gira dopo le scritture, con il periodo bloccato.
func (s *Service) verify(ctx context.Context, tx pgx.Tx, ids ...string) error {
	// Il controllo guarda l'intero albero, anche i nodi che chi scrive non vede (il padre del
	// suo nodo, per esempio): è un controllo di integrità, non una lettura per l'utente.
	return WithFinance(ctx, tx, func() error { return s.verifyAll(ctx, tx, ids...) })
}

func (s *Service) verifyAll(ctx context.Context, tx pgx.Tx, ids ...string) error {
	// I parametri dei messaggi tradotti restano mappe: ogni messaggio ha chiavi sue.
	seen := map[string]bool{}
	q := allocsql.New(tx)
	hidden := engine.ConfLabel(ctx)
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		node, err := q.VerifyNode(ctx, allocsql.VerifyNodeParams{ID: id, HiddenLabel: hidden})
		if err != nil {
			return err
		}
		label, amount, kids := node.Label, node.AmountCents, node.ChildrenCents
		if amount < 0 {
			return engine.InvalidParams("validation.finance.allocation_negative", "amount_cents", map[string]any{"label": label}, "il budget di «%s» non può andare sotto zero", label)
		}
		if kids > amount {
			return engine.InvalidParams("validation.finance.children_exceed", "amount_cents", map[string]any{"label": label, "children": money(kids), "amount": money(amount)}, "i reparti sotto «%s» riceverebbero %s, più del suo budget di %s", label, money(kids), money(amount))
		}
		if node.ParentID != nil {
			parent, err := q.VerifyParent(ctx, allocsql.VerifyParentParams{ID: *node.ParentID, HiddenLabel: hidden})
			if err != nil {
				return err
			}
			parentLabel, parentAmount, parentKids := parent.Label, parent.AmountCents, parent.ChildrenCents
			if parentKids > parentAmount {
				return engine.InvalidParams("validation.finance.reserve_exceeded", "amount_cents", map[string]any{"excess": money(parentKids - parentAmount), "label": parentLabel, "allocated": money(parentAmount), "split": money(parentKids)}, "a «%s» mancano %s: ha %s e ne darebbe %s. Riduci un'altra area oppure chiedi altri soldi",
					parentLabel, money(parentKids-parentAmount), money(parentAmount), money(parentKids))
			}
		}
	}
	return nil
}

// writablePeriod blocca il periodo e verifica che si possa scrivere: in pianificazione o
// aperto per chi ha i permessi; in chiusura solo per la finanza.
func (s *Service) writablePeriod(ctx context.Context, tx pgx.Tx, a engine.Actor, periodID string) (*Period, error) {
	p, err := s.lockPeriod(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	switch p.Status {
	case "planning", "open":
	case "closing":
		if !a.Has("finance.write") {
			return nil, engine.InvalidCode("validation.finance.period_closing_finance_only", "period_id", "il periodo è in chiusura: i budget li cambia solo la finanza")
		}
	default:
		return nil, engine.InvalidCode("validation.finance.period_closed", "period_id", "il periodo è chiuso")
	}
	return p, nil
}
