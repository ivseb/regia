package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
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
// «Ripartisci»: anteprima e conferma
// ---------------------------------------------------------------------

// Modi di ripartizione.
const (
	DistEqual    = "equal"    // parti uguali
	DistPercent  = "percent"  // percentuali indicate
	DistPrevious = "previous" // come il periodo precedente
	DistRequests = "requests" // in proporzione alle richieste in graduatoria dell'area
)

// DistTarget è un destinatario: un figlio esistente (allocation_id) o un'unità o elemento
// da aggiungere come figlio.
type DistTarget struct {
	AllocationID    string   `json:"allocation_id"`
	OrgUnitID       *string  `json:"org_unit_id"`
	ElementID       *string  `json:"element_id"`
	Nature          *string  `json:"nature"`
	FundingSourceID *string  `json:"funding_source_id"`
	Percent         *float64 `json:"percent"`
}

type DistInput struct {
	Mode       string       `json:"mode"`
	TotalCents *int64       `json:"total_cents"` // da ripartire; predefinito: lo stanziato del nodo
	Targets    []DistTarget `json:"targets"`     // vuoto: i figli esistenti, o le unità sotto quella del nodo
	Reason     string       `json:"reason"`
}

type DistLine struct {
	AllocationID   *string  `json:"allocation_id"`
	OrgUnitID      *string  `json:"org_unit_id"`
	ElementID      *string  `json:"element_id"`
	Label          string   `json:"label"`
	New            bool     `json:"new"`
	CurrentCents   int64    `json:"current_cents"`
	ProposedCents  int64    `json:"proposed_cents"`
	DeltaCents     int64    `json:"delta_cents"`
	CommittedCents int64    `json:"committed_cents"`
	Percent        float64  `json:"percent"`
	WeightCents    int64    `json:"weight_cents,omitempty"` // modo requests: richieste in graduatoria dell'unità
	Warnings       []string `json:"warnings"`
	target         DistTarget
}

type DistPreview struct {
	NodeID           string     `json:"node_id"`
	Mode             string     `json:"mode"`
	TotalCents       int64      `json:"total_cents"`
	Lines            []DistLine `json:"lines"`
	AllocatedCents   int64      `json:"allocated_cents"`   // stanziato del nodo
	DistributedAfter int64      `json:"distributed_after"` // ripartito ai figli dopo la conferma
	ReserveAfter     int64      `json:"reserve_after"`     // riserva del nodo dopo la conferma
	ExceedsCents     int64      `json:"exceeds_cents"`     // superamento del nodo (0 = ok)
	Warnings         []string   `json:"warnings"`
	Valid            bool       `json:"valid"`
}

// splitProportional divide total in parti intere secondo i pesi (resto ai più grandi).
func splitProportional(total int64, w []float64) []int64 {
	sum := 0.0
	for _, x := range w {
		sum += x
	}
	out := make([]int64, len(w))
	if sum <= 0 || total <= 0 {
		return out
	}
	type rem struct {
		i int
		f float64
	}
	left := total
	rems := make([]rem, len(w))
	for i, x := range w {
		v := float64(total) * x / sum
		out[i] = int64(math.Floor(v))
		left -= out[i]
		rems[i] = rem{i, v - math.Floor(v)}
	}
	sort.SliceStable(rems, func(a, b int) bool { return rems[a].f > rems[b].f })
	for k := 0; left > 0 && k < len(rems); k++ {
		out[rems[k].i]++
		left--
	}
	return out
}

func (s *Service) previousPeriodID(ctx context.Context, tx pgx.Tx, p *Period) (*string, error) {
	id, err := budgetsql.New(tx).PreviousPeriodID(ctx, p.start)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &id, err
}

// planDistribution calcola l'anteprima: nessuna scrittura.
func (s *Service) planDistribution(ctx context.Context, tx pgx.Tx, a engine.Actor, nodeID string, in DistInput) (*DistPreview, *Node, error) {
	q := budgetsql.New(tx)
	ds, err := s.loadDistState(ctx, tx, q, nodeID)
	if err != nil {
		return nil, nil, err
	}
	node, children := ds.node, ds.children
	if node.Kind == "element" {
		return nil, nil, engine.InvalidCode("validation.finance.item_not_allocatable", "node", "un elemento non si ripartisce")
	}
	if in.Mode == "" {
		in.Mode = DistEqual
	}
	if in.Mode != DistEqual && in.Mode != DistPercent && in.Mode != DistPrevious && in.Mode != DistRequests {
		return nil, nil, engine.InvalidValue("mode", "modo non ammesso (equal, percent, previous, requests)")
	}
	total := node.AllocatedCents
	if in.TotalCents != nil {
		if *in.TotalCents < 0 {
			return nil, nil, engine.InvalidCode("validation.not_negative", "total_cents", "il totale non può essere negativo")
		}
		total = *in.TotalCents
	}
	targets, err := distTargetsOf(ctx, q, in, node, children)
	if err != nil {
		return nil, nil, err
	}
	pv := &DistPreview{NodeID: node.ID, Mode: in.Mode, TotalCents: total, AllocatedCents: node.AllocatedCents, Lines: []DistLine{}, Warnings: []string{}}
	var prevID *string
	if in.Mode == DistPrevious {
		if prevID, err = s.previousPeriodID(ctx, tx, ds.p); err != nil {
			return nil, nil, err
		}
		if prevID == nil {
			return nil, nil, engine.InvalidCode("validation.finance.mode_no_previous_period", "mode", "non c'è un periodo precedente")
		}
	}
	seen := map[string]bool{}
	weights := make([]float64, len(targets))
	for i, t := range targets {
		l, w, err := ds.distLine(ctx, in.Mode, t, seen)
		if err != nil {
			return nil, nil, err
		}
		weights[i] = w
		pv.Lines = append(pv.Lines, l)
	}
	if err := proposeDistribution(ctx, q, in.Mode, pv, weights, total, prevID); err != nil {
		return nil, nil, err
	}
	summarizeDistribution(pv, node, children)
	return pv, node, nil
}

// distState è il contesto (periodo, nodo da ripartire e suoi figli) su cui si costruisce l'anteprima di una ripartizione.
type distState struct {
	q        *budgetsql.Queries
	p        *Period
	node     *Node
	children map[string][]*Node
	byID     map[string]*Node
}

// loadDistState legge periodo e nodi del nodo da ripartire e calcola i numeri dell'albero.
func (s *Service) loadDistState(ctx context.Context, tx pgx.Tx, q *budgetsql.Queries, nodeID string) (*distState, error) {
	periodID, err := q.AllocationPeriodID(ctx, nodeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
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
	children, err := s.computeNumbers(ctx, tx, p, nodes)
	if err != nil {
		return nil, err
	}
	var node *Node
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
		if n.ID == nodeID {
			node = n
		}
	}
	if node == nil {
		return nil, engine.ErrNotFound
	}
	return &distState{q: q, p: p, node: node, children: children, byID: byID}, nil
}

// distTargetsOf elenca i destinatari: quelli indicati, altrimenti i figli non archiviati, altrimenti le unità sotto il nodo.
func distTargetsOf(ctx context.Context, q *budgetsql.Queries, in DistInput, node *Node, children map[string][]*Node) ([]DistTarget, error) {
	var err error
	targets := in.Targets
	if len(targets) == 0 {
		for _, c := range children[node.ID] {
			if !c.Archived {
				targets = append(targets, DistTarget{AllocationID: c.ID})
			}
		}
		if len(targets) == 0 {
			var ids []string
			if node.Kind == "root" {
				ids, err = q.RootUnitIDs(ctx)
			} else {
				ids, err = q.ChildUnitIDs(ctx, node.OrgUnitID)
			}
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				id := id
				targets = append(targets, DistTarget{OrgUnitID: &id})
			}
		}
	}
	if len(targets) == 0 {
		return nil, engine.InvalidCode("validation.finance.targets_none", "targets", "non ci sono destinatari: indica le unità o gli elementi a cui ripartire")
	}
	if len(targets) > 300 {
		return nil, engine.InvalidCode("validation.finance.targets_too_many", "targets", "al massimo 300 destinatari per volta")
	}
	return targets, nil
}

// resolveDistTarget trova il figlio esistente a cui corrisponde il destinatario (nil se è nuovo), completando il
// destinatario con i dati del figlio quando è indicato per id.
func (ds *distState) resolveDistTarget(t DistTarget) (*Node, DistTarget, error) {
	var existing *Node
	switch {
	case t.AllocationID != "":
		c := ds.byID[t.AllocationID]
		if c == nil || c.ParentID == nil || *c.ParentID != ds.node.ID {
			return nil, t, engine.InvalidCode("validation.finance.target_not_child", "targets", "il nodo %s non è un figlio di questo nodo", t.AllocationID)
		}
		existing = c
		t.OrgUnitID, t.ElementID, t.Nature, t.FundingSourceID = c.OrgUnitID, c.ElementID, c.Nature, c.FundingSourceID
	case (t.OrgUnitID == nil || *t.OrgUnitID == "") == (t.ElementID == nil || *t.ElementID == ""):
		return nil, t, engine.InvalidCode("validation.finance.target_unit_or_item", "targets", "ogni destinatario è un'unità oppure un elemento")
	default:
		for _, c := range ds.children[ds.node.ID] {
			if ptrEq(c.OrgUnitID, t.OrgUnitID) && ptrEq(c.ElementID, t.ElementID) && ptrEq(blankNil(c.Nature), blankNil(t.Nature)) && ptrEq(c.FundingSourceID, blankNil(t.FundingSourceID)) {
				existing = c
				break
			}
		}
	}
	return existing, t, nil
}

// distLine costruisce la riga di anteprima di un destinatario e il suo peso per il modo scelto; segnala i ripetuti con seen.
func (ds *distState) distLine(ctx context.Context, mode string, t DistTarget, seen map[string]bool) (DistLine, float64, error) {
	q := ds.q
	l := DistLine{Warnings: []string{}, target: t}
	existing, t, err := ds.resolveDistTarget(t)
	if err != nil {
		return l, 0, err
	}
	if t.AllocationID != "" {
		l.target = t
	}
	key := fmt.Sprint(t.OrgUnitID, t.ElementID, t.Nature, t.FundingSourceID)
	if seen[key] {
		return l, 0, engine.InvalidCode("validation.finance.target_repeated", "targets", "destinatario ripetuto")
	}
	seen[key] = true
	l.OrgUnitID, l.ElementID = t.OrgUnitID, t.ElementID
	if existing != nil {
		l.AllocationID, l.Label, l.CurrentCents, l.CommittedCents = &existing.ID, existing.Label, existing.AllocatedCents, existing.CommittedCents
	} else {
		l.New = true
		if t.OrgUnitID != nil {
			l.Label, _ = q.UnitName(ctx, *t.OrgUnitID)
		} else {
			l.Label, _ = q.VisibleElementLabel(ctx, *t.ElementID)
		}
		if l.Label == "" {
			return l, 0, engine.NotFound("targets", "", "destinatario inesistente")
		}
	}
	weight, err := distWeight(ctx, q, mode, t, &l)
	return l, weight, err
}

// distWeight dà il peso del destinatario nella ripartizione (uguale, percentuale o richieste in graduatoria).
func distWeight(ctx context.Context, q *budgetsql.Queries, mode string, t DistTarget, l *DistLine) (float64, error) {
	var err error
	switch mode {
	case DistEqual:
		return 1, nil
	case DistPercent:
		if t.Percent == nil || *t.Percent < 0 {
			return 0, engine.InvalidParams("validation.finance.target_percent_missing", "targets", map[string]any{"label": l.Label}, "«%s»: manca la percentuale", l.Label)
		}
		l.Percent = *t.Percent
		return *t.Percent, nil
	case DistRequests:
		if t.OrgUnitID == nil {
			return 0, engine.InvalidParams("validation.finance.target_ranking_between_units", "targets", map[string]any{"label": l.Label}, "«%s»: le richieste in graduatoria si ripartiscono tra unità", l.Label)
		}
		if l.WeightCents, err = q.RankedRequestsWeight(ctx, *t.OrgUnitID); err != nil {
			return 0, err
		}
		return float64(l.WeightCents), nil
	}
	return 0, nil
}

// proposeDistribution calcola la quota proposta di ogni riga secondo il modo, in centesimi interi con il resto ai più grandi.
func proposeDistribution(ctx context.Context, q *budgetsql.Queries, mode string, pv *DistPreview, weights []float64, total int64, prevID *string) error {
	var err error
	switch mode {
	case DistEqual:
		for i, v := range splitProportional(total, weights) {
			pv.Lines[i].ProposedCents = v
		}
	case DistPercent:
		sum := 0.0
		for _, w := range weights {
			sum += w
		}
		if sum > 100.0001 {
			return engine.InvalidParams("validation.finance.percent_over_100", "targets", map[string]any{"sum": fmt.Sprintf("%.2f", sum)}, "le percentuali sommano %.2f%%: al massimo 100%%", sum)
		}
		// La quota indicata di ogni destinatario, arrotondata; il resto resta di riserva.
		for i, w := range weights {
			pv.Lines[i].ProposedCents = int64(math.Round(float64(total) * w / 100))
		}
	case DistRequests:
		sum := 0.0
		for _, w := range weights {
			sum += w
		}
		if sum <= 0 {
			return engine.InvalidCode("validation.finance.ranking_none", "mode", "nessuna richiesta in graduatoria per queste unità")
		}
		for i, v := range splitProportional(total, weights) {
			pv.Lines[i].ProposedCents = v
			pv.Lines[i].Percent = math.Round(weights[i]*10000/sum) / 100
		}
	case DistPrevious:
		for i := range pv.Lines {
			l := &pv.Lines[i]
			if l.ProposedCents, err = q.PreviousPeriodAllocated(ctx, budgetsql.PreviousPeriodAllocatedParams{PeriodID: *prevID, OrgUnitID: l.OrgUnitID,
				ElementID: l.ElementID, Nature: blankNil(l.target.Nature), FundingSourceID: blankNil(l.target.FundingSourceID)}); err != nil {
				return err
			}
			if l.ProposedCents == 0 {
				l.Warnings = append(l.Warnings, "nel periodo precedente non aveva stanziamento")
			}
		}
	}
	return nil
}

// summarizeDistribution calcola differenze, avvisi e riserva dell'anteprima; gli altri figli (non destinatari) restano come sono.
func summarizeDistribution(pv *DistPreview, node *Node, children map[string][]*Node) {
	var others int64
	targeted := map[string]bool{}
	for i := range pv.Lines {
		l := &pv.Lines[i]
		l.DeltaCents = l.ProposedCents - l.CurrentCents
		if l.AllocationID != nil {
			targeted[*l.AllocationID] = true
		}
		if l.ProposedCents < l.CommittedCents && !l.New {
			l.Warnings = append(l.Warnings, fmt.Sprintf("sono già impegnati %s: lo stanziamento non può scendere sotto", money(l.CommittedCents)))
		}
		if l.AllocationID != nil {
			var inner int64
			for _, c := range children[*l.AllocationID] {
				inner += c.AllocatedCents
			}
			if l.ProposedCents < inner {
				l.Warnings = append(l.Warnings, fmt.Sprintf("il nodo ha già ripartito %s ai suoi figli", money(inner)))
			}
		}
		pv.DistributedAfter += l.ProposedCents
	}
	for _, c := range children[node.ID] {
		if !targeted[c.ID] {
			others += c.AllocatedCents
		}
	}
	pv.DistributedAfter += others
	pv.ReserveAfter = node.AllocatedCents - pv.DistributedAfter
	if pv.ReserveAfter < 0 {
		pv.ExceedsCents = -pv.ReserveAfter
		pv.Warnings = append(pv.Warnings, fmt.Sprintf("la ripartizione supera di %s lo stanziamento del nodo (%s)", money(pv.ExceedsCents), money(node.AllocatedCents)))
	}
	pv.Valid = pv.ExceedsCents == 0
	for i := range pv.Lines {
		for _, w := range pv.Lines[i].Warnings {
			if strings.Contains(w, "non può scendere") || strings.Contains(w, "già ripartito") {
				pv.Valid = false
			}
		}
	}
}

func blankNil(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	return p
}

func ptrEq(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// DistributePreview calcola la ripartizione senza scrivere nulla.
func (s *Service) DistributePreview(ctx context.Context, tx pgx.Tx, a engine.Actor, nodeID string, in DistInput) (*DistPreview, error) {
	pv, _, err := s.planDistribution(ctx, tx, a, nodeID, in)
	return pv, err
}

// Distribute applica la ripartizione: stessa logica dell'anteprima, ricalcolata con il periodo
// bloccato. Rifiuta ciò che l'anteprima segnala come non valido.
func (s *Service) Distribute(ctx context.Context, tx pgx.Tx, a engine.Actor, nodeID string, in DistInput) (*DistPreview, error) {
	periodID, err := budgetsql.New(tx).AllocationPeriodID(ctx, nodeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	if _, err := s.writablePeriod(ctx, tx, a, periodID); err != nil {
		return nil, err
	}
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	pv, node, err := s.planDistribution(ctx, tx, a, nodeID, in)
	if err != nil {
		return nil, err
	}
	if !sc.canAllocateUnder(node) {
		return nil, engine.ErrForbidden
	}
	if !pv.Valid {
		msg := strings.Join(pv.Warnings, "; ")
		for _, l := range pv.Lines {
			for _, w := range l.Warnings {
				msg += fmt.Sprintf("; %s: %s", l.Label, w)
			}
		}
		return nil, engine.InvalidValue("targets", "la ripartizione non è valida: %s", strings.TrimPrefix(msg, "; "))
	}
	batch := db.NewID()
	touched := []string{node.ID}
	for i := range pv.Lines {
		l := &pv.Lines[i]
		id := ""
		if l.New {
			t := l.target
			id, err = s.insertNode(ctx, tx, a, node, NodeInput{PeriodID: periodID, ParentID: node.ID, OrgUnitID: t.OrgUnitID, ElementID: t.ElementID,
				Nature: t.Nature, FundingSourceID: t.FundingSourceID})
			if err != nil {
				return nil, err
			}
			l.AllocationID = &id
		} else {
			id = *l.AllocationID
		}
		if l.DeltaCents == 0 {
			continue
		}
		kind := MoveAllocate
		if l.DeltaCents < 0 {
			kind = MoveAdjust
		}
		if err := s.addMove(ctx, tx, a, periodID, move{alloc: id, counterpart: node.ID, kind: kind, amount: l.DeltaCents, batch: batch,
			reason: firstNonEmpty(in.Reason, "Ripartizione ("+pv.Mode+")")}); err != nil {
			return nil, err
		}
		touched = append(touched, id)
	}
	if err := s.verify(ctx, tx, touched...); err != nil {
		return nil, err
	}
	if err := audTyped(ctx, tx, a, "budget.distribute", "budget_allocation", node.ID, struct {
		Mode             string `json:"mode"`
		Lines            int    `json:"lines"`
		DistributedCents int64  `json:"distributed_cents"`
		BatchID          string `json:"batch_id"`
	}{pv.Mode, len(pv.Lines), pv.DistributedAfter, batch}); err != nil {
		return nil, err
	}
	return pv, nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// ---------------------------------------------------------------------
// Fine periodo
// ---------------------------------------------------------------------

type ClosureLine struct {
	AllocationID   string   `json:"allocation_id"`
	Label          string   `json:"label"`
	Depth          int      `json:"depth"`
	Kind           string   `json:"kind"`
	Policy         string   `json:"policy"`        // return | carry | lapse
	PolicySource   string   `json:"policy_source"` // tenant | node
	AllocatedCents int64    `json:"allocated_cents"`
	CommittedCents int64    `json:"committed_cents"`
	RemainderCents int64    `json:"remainder_cents"` // non impegnato e non ripartito del nodo
	ReturnCents    int64    `json:"return_cents"`    // movimenti del nodo (anche per effetto dei discendenti)
	CarryCents     int64    `json:"carry_cents"`
	LapseCents     int64    `json:"lapse_cents"`
	Warnings       []string `json:"warnings"`
}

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
	Warnings       []string      `json:"warnings"`
	NeedsApproval  bool          `json:"needs_approval"` // c'è un riporto: va confermato in modo esplicito
	CanConfirm     bool          `json:"can_confirm"`
	// Interni: i movimenti da scrivere.
	moves []closureMove
}

type closureMove struct {
	alloc  string
	kind   string
	amount int64 // positivo: quanto esce dal nodo
}

// planClosure calcola cosa torna, cosa si riporta e cosa decade, nodo per nodo, dal basso.
func (s *Service) planClosure(ctx context.Context, tx pgx.Tx, p *Period, nodes []*Node, children map[string][]*Node) (*ClosurePreview, error) {
	st, err := GetBudgetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	pv := &ClosurePreview{PeriodID: p.ID, DefaultPolicy: st.EndPolicy, Lines: []ClosureLine{}, Warnings: []string{}}
	nx, err := budgetsql.New(tx).NextPeriod(ctx, p.start)
	if err == nil {
		pv.NextPeriodID, pv.NextPeriod = &nx.ID, &nx.Name
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	cp := newClosurePlanner(st.EndPolicy, pv, nodes, children)
	for _, n := range cp.ordered {
		if n.ParentID == nil || cp.byID[*n.ParentID] == nil {
			cp.post(n)
		}
	}
	cp.collectMoves()
	cp.collectLines()
	finishClosurePreview(pv, p)
	return pv, nil
}

// closurePlanner tiene lo stato del calcolo di chiusura: gli stanziamenti che si vanno riducendo, le righe
// dell'anteprima e i movimenti accumulati per nodo e tipo.
type closurePlanner struct {
	pv       *ClosurePreview
	children map[string][]*Node
	byID     map[string]*Node
	ordered  []*Node
	alloc    map[string]int64
	lines    map[string]*ClosureLine
	out      map[string]*closureMove // chiave alloc|kind
}

// newClosurePlanner prepara righe e stanziamenti di partenza di ogni nodo, con la politica di fine periodo effettiva.
func newClosurePlanner(defaultPolicy string, pv *ClosurePreview, nodes []*Node, children map[string][]*Node) *closurePlanner {
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	alloc := map[string]int64{}
	for _, n := range nodes {
		alloc[n.ID] = n.AllocatedCents
	}
	ordered, _ := forest(nodes)
	lines := map[string]*ClosureLine{}
	for _, n := range ordered {
		pol, src := defaultPolicy, "tenant"
		if n.EndPolicy != nil {
			pol, src = *n.EndPolicy, "node"
		}
		lines[n.ID] = &ClosureLine{AllocationID: n.ID, Label: n.Label, Depth: n.Depth, Kind: n.Kind, Policy: pol, PolicySource: src,
			AllocatedCents: n.AllocatedCents, CommittedCents: n.CommittedCents, Warnings: []string{}}
	}
	return &closurePlanner{pv: pv, children: children, byID: byID, ordered: ordered, alloc: alloc, lines: lines, out: map[string]*closureMove{}}
}

// add somma un movimento di chiusura al nodo per il tipo indicato.
func (cp *closurePlanner) add(id, kind string, v int64) {
	k := id + "|" + kind
	if cp.out[k] == nil {
		cp.out[k] = &closureMove{alloc: id, kind: kind}
	}
	cp.out[k].amount += v
}

// post visita il nodo dopo i suoi figli (dal basso) e decide che cosa del suo non impegnato torna, si riporta o decade.
func (cp *closurePlanner) post(n *Node) {
	var kids, kidsCommitted int64
	for _, c := range cp.children[n.ID] {
		cp.post(c)
		kids += cp.alloc[c.ID]
		kidsCommitted += c.CommittedCents
	}
	l := cp.lines[n.ID]
	own := cp.ownCommitted(n, l, kidsCommitted)
	rem := cp.alloc[n.ID] - kids - own
	if rem <= 0 {
		return
	}
	l.RemainderCents = rem
	cp.settle(n, l, rem)
}

// ownCommitted dice quanto è impegnato sul nodo stesso (non dai figli) e, per un elemento, segnala ordini aperti e sforamenti.
func (cp *closurePlanner) ownCommitted(n *Node, l *ClosureLine, kidsCommitted int64) int64 {
	var own int64
	if n.Kind != "element" {
		// I budget approvati che attingono direttamente da un'area (non da un figlio) sono impegnati sul nodo:
		// alla chiusura non tornano al padre, tornerebbe denaro già impegnato e il residuo diventerebbe negativo.
		own = max(n.CommittedCents-kidsCommitted, 0)
	}
	if n.Kind == "element" {
		own = n.CommittedCents
		if open := n.OrdersCents - n.SpentCents; open > 0 {
			l.Warnings = append(l.Warnings, fmt.Sprintf("ordini aperti per %s", money(open)))
			cp.pv.OpenCommitment++
		}
		if n.CommittedCents > n.AllocatedCents {
			l.Warnings = append(l.Warnings, fmt.Sprintf("impegnato oltre lo stanziamento di %s", money(n.CommittedCents-n.AllocatedCents)))
			cp.pv.OpenCommitment++
		}
	}
	return own
}

// settle applica la politica di fine periodo al non impegnato del nodo: ritorno al padre, riporto o decadenza.
func (cp *closurePlanner) settle(n *Node, l *ClosureLine, rem int64) {
	switch l.Policy {
	case "return":
		if n.Kind == "root" {
			return // il non impegnato della radice resta nel plafond del periodo
		}
		cp.alloc[n.ID] -= rem
		cp.add(n.ID, MoveReturn, rem)
	case "carry", "lapse":
		kind := MoveCarry
		if l.Policy == "lapse" {
			kind = MoveLapse
		}
		// Il denaro lascia il periodo: esce dal nodo e da tutti gli antenati, che altrimenti
		// resterebbero con uno stanziamento che nessuno può più usare.
		for x := n; x != nil; {
			cp.alloc[x.ID] -= rem
			cp.add(x.ID, kind, rem)
			if x.ParentID == nil || cp.byID[*x.ParentID] == nil {
				break
			}
			x = cp.byID[*x.ParentID]
		}
	}
}

// collectMoves riporta i movimenti accumulati sulle righe e nell'elenco dei movimenti da scrivere.
func (cp *closurePlanner) collectMoves() {
	pv := cp.pv
	for _, m := range cp.out {
		l := cp.lines[m.alloc]
		switch m.kind {
		case MoveReturn:
			l.ReturnCents += m.amount
			pv.ReturnCents += m.amount
		case MoveCarry:
			l.CarryCents += m.amount
		case MoveLapse:
			l.LapseCents += m.amount
		}
		pv.moves = append(pv.moves, *m)
	}
}

// collectLines calcola i totali di riporto e decadenza, ordina i movimenti e consegna le righe nell'ordine dell'albero.
func (cp *closurePlanner) collectLines() {
	pv := cp.pv
	// I totali di riporto e decadenza contano una volta il denaro (nella radice che lo contiene).
	for _, n := range cp.ordered {
		if n.Kind == "root" || n.ParentID == nil || cp.byID[*n.ParentID] == nil {
			pv.CarryCents += cp.lines[n.ID].CarryCents
			pv.LapseCents += cp.lines[n.ID].LapseCents
		}
	}
	for _, n := range cp.ordered {
		pv.Lines = append(pv.Lines, *cp.lines[n.ID])
	}
	sort.Slice(pv.moves, func(i, j int) bool {
		if pv.moves[i].alloc != pv.moves[j].alloc {
			return pv.moves[i].alloc < pv.moves[j].alloc
		}
		return pv.moves[i].kind < pv.moves[j].kind
	})
}

// finishClosurePreview decide se la chiusura va approvata e se si può confermare, con gli avvisi del caso.
func finishClosurePreview(pv *ClosurePreview, p *Period) {
	pv.NeedsApproval = pv.CarryCents > 0
	pv.CanConfirm = true
	if pv.CarryCents > 0 && pv.NextPeriodID == nil {
		pv.CanConfirm = false
		pv.Warnings = append(pv.Warnings, "c'è un importo da riportare ma non esiste il periodo successivo")
	}
	if pv.OpenCommitment > 0 {
		pv.Warnings = append(pv.Warnings, fmt.Sprintf("%d nodi hanno impegni aperti o sforamenti: la chiusura non li tocca", pv.OpenCommitment))
	}
	if p.Status == "planning" || p.Status == "closed" {
		pv.CanConfirm = false
		pv.Warnings = append(pv.Warnings, "il periodo deve essere aperto o in chiusura")
	}
}

// ClosePreview mostra nodo per nodo cosa tornerebbe, si riporterebbe o decadrebbe. Nessuna scrittura.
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
	children, err := s.computeNumbers(ctx, tx, p, nodes)
	if err != nil {
		return nil, err
	}
	return s.planClosure(ctx, tx, p, nodes, children)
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
	id, err = q.FindMirrorNode(ctx, budgetsql.FindMirrorNodeParams{PeriodID: next.ID, Kind: src.Kind, OrgUnitID: src.OrgUnitID,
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
		if err := q.InsertMirrorNode(ctx, budgetsql.InsertMirrorNodeParams{ID: id, PeriodID: next.ID, ParentID: &parent, Kind: src.Kind, OrgUnitID: src.OrgUnitID,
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
	children, err := s.computeNumbers(ctx, tx, p, nodes)
	if err != nil {
		return nil, err
	}
	pv, err := s.planClosure(ctx, tx, p, nodes, children)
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

// checkClosureConfirmable rifiuta la chiusura se l'anteprima ha avvisi bloccanti o se il riporto non è stato approvato.
func checkClosureConfirmable(pv *ClosurePreview, in CloseInput) error {
	if !pv.CanConfirm {
		return engine.InvalidParams("validation.finance.period_warnings", "period", map[string]any{"detail": strings.Join(pv.Warnings, "; ")}, "%s", strings.Join(pv.Warnings, "; "))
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
	c := Closure(row)
	return &c, err
}

// Closures elenca le chiusure di un periodo.
func (s *Service) Closures(ctx context.Context, tx pgx.Tx, periodID string) ([]Closure, error) {
	rows, err := budgetsql.New(tx).ClosuresOfPeriod(ctx, periodID)
	out := make([]Closure, len(rows))
	for i, r := range rows {
		out[i] = Closure(r)
	}
	return out, err
}

// UndoClose annulla l'ultima chiusura del periodo finché il periodo successivo non ha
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
	if next != nil {
		if err := s.checkNextPeriodUndoable(ctx, tx, q, *next); err != nil {
			return nil, err
		}
	}
	ms, err := q.ClosureMovements(ctx, &cid)
	if err != nil {
		return nil, err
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

// ---------------------------------------------------------------------
// Trasferimenti tra nodi
// ---------------------------------------------------------------------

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

type AllocTransferInput struct {
	FromID      string `json:"from_allocation_id"`
	ToID        string `json:"to_allocation_id"`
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
		return "", engine.NotFound("from_allocation_id", "", "nodo di partenza inesistente")
	}
	toPeriod, err := q.AllocationPeriodID(ctx, in.ToID)
	if err != nil {
		return "", engine.NotFound("to_allocation_id", "", "nodo di destinazione inesistente")
	}
	if periodID != toPeriod {
		return "", engine.InvalidCode("validation.finance.transfer_nodes_same_period", "to_allocation_id", "i nodi devono essere dello stesso periodo")
	}
	return periodID, nil
}

// CreateAllocTransfer chiede il trasferimento di un importo da un nodo a un altro dello stesso
// periodo. Lo approva il responsabile del nodo comune più vicino (subito, se è chi lo chiede e
// la ripartizione libera è attiva); sopra la soglia del tenant lo approva l'organo indicato.
func (s *Service) CreateAllocTransfer(ctx context.Context, tx pgx.Tx, a engine.Actor, in AllocTransferInput) (*AllocTransfer, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		return nil, engine.Required("reason", "serve una motivazione")
	}
	if in.AmountCents <= 0 {
		return nil, engine.InvalidCode("validation.finance.amount_not_positive", "amount_cents", "l'importo deve essere positivo")
	}
	if in.FromID == in.ToID {
		return nil, engine.InvalidCode("validation.finance.transfer_node_same", "to_allocation_id", "il nodo di destinazione deve essere diverso")
	}
	q := budgetsql.New(tx)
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
		reqID, err := s.ap.OpenSubjectRule(ctx, tx, a, anchor, subjectTrans, "Trasferimento di stanziamento", in.AmountCents, *rule)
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
			// Nessuno ha approvato: il responsabile dell'unità che cede lo viene a sapere.
			if err := s.notifyTransferDone(ctx, tx, a, from, to, in.AmountCents, in.Reason, ancestors(from, byID)); err != nil {
				return nil, err
			}
		}
	}
	return s.allocTransfer(ctx, tx, id)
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
		return nil, engine.InvalidCode("validation.finance.transfer_nodes_not_visible", "to_allocation_id", "i due nodi devono essere visibili a chi chiede il trasferimento: per spostare denaro tra aree diverse lo chiede la finanza")
	}
	if from.Kind == "root" || to.Kind == "root" {
		return nil, engine.InvalidCode("validation.finance.transfer_root", "from_allocation_id", "la radice non si trasferisce")
	}
	fromChain, toChain := ancestors(from, byID), ancestors(to, byID)
	lca := commonNode(fromChain, toChain)
	if lca == nil {
		return nil, engine.InvalidCode("validation.finance.transfer_no_common_node", "to_allocation_id", "i nodi non hanno un nodo in comune")
	}
	if lca.ID == from.ID || lca.ID == to.ID {
		return nil, engine.InvalidCode("validation.finance.transfer_ancestor", "to_allocation_id", "un nodo e quelli sotto di lui non si scambiano denaro con un trasferimento: usa la ripartizione")
	}
	if !sc.finance {
		managed := false
		for _, n := range fromChain {
			if n.OrgUnitID != nil && sc.managed[*n.OrgUnitID] {
				managed = true
			}
		}
		if !managed {
			return nil, engine.ErrForbidden
		}
	}
	pending, err := q.PendingAllocationOutflow(ctx, from.ID)
	if err != nil {
		return nil, err
	}
	avail := min(from.ReserveCents, from.ResidualCents) - pending
	if in.AmountCents > avail {
		return nil, engine.InvalidParams("validation.finance.transfer_available", "amount_cents", map[string]any{"label": from.Label, "amount": money(max(avail, 0))}, "«%s» ha disponibili %s (riserva e residuo, meno i trasferimenti in attesa)", from.Label, money(max(avail, 0)))
	}
	return &transferNodes{from: from, to: to, lca: lca, fromChain: fromChain, sc: sc, byID: byID}, nil
}

// transferApprover decide chi approva il trasferimento: l'organo sopra soglia, il responsabile del nodo comune, o nessuno
// (valso subito); noOwner dice che non c'è alcun responsabile né soglia.
func (s *Service) transferApprover(ctx context.Context, tx pgx.Tx, a engine.Actor, sc *actorScope, st BudgetSettings, in AllocTransferInput, lca *Node, byID map[string]*Node) (kind, approver string, rule *approval.Rule, noOwner bool, err error) {
	kind = "none"
	switch {
	case st.TransferThresholdCents != nil && in.AmountCents > *st.TransferThresholdCents:
		kind = "body"
		rule = &approval.Rule{Steps: []approval.Step{{Approvers: []approval.Approver{{Body: st.TransferBodyKind}}}}}
	default:
		approver, err = s.approverOf(ctx, tx, lca.chainFrom(byID))
		if err != nil {
			return kind, approver, rule, noOwner, err
		}
		switch {
		case approver == "":
			if !sc.finance {
				return kind, approver, rule, noOwner, engine.InvalidCode("validation.finance.transfer_no_approver", "approval", "nessun responsabile può approvare il trasferimento: chiedilo alla finanza")
			}
			noOwner = st.TransferThresholdCents == nil
		case approver == a.MemberID:
			if !sc.free && !sc.finance {
				return kind, approver, rule, noOwner, engine.InvalidCode("validation.finance.free_allocation_off", "approval", "la ripartizione libera è disattivata: serve l'approvazione della finanza")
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
	return withFinance(ctx, tx, func() error {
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
		return engine.NotFound("transfer", "", "i nodi del trasferimento non esistono più")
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
	return nil
}

// closeAllocTransfer applica l'esito di una richiesta di approvazione di un trasferimento di
// stanziamento. Restituisce false se la richiesta non è di questo tipo.
func (s *Service) closeAllocTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, outcome, comment string) (bool, error) {
	var id string
	// Chi decide (un organo, un responsabile) può non vedere i nodi: la richiesta si cerca con la visibilità della finanza.
	err := withFinance(ctx, tx, func() error {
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

// checkNextPeriodUndoable verifica che il periodo successivo a una chiusura non abbia ripartizioni né sia già in chiusura,
// altrimenti la chiusura non si annulla più; blocca il periodo prima di leggerlo.
func (s *Service) checkNextPeriodUndoable(ctx context.Context, tx pgx.Tx, q *budgetsql.Queries, next string) error {
	if _, err := s.lockPeriod(ctx, tx, next); err != nil {
		return err
	}
	n, err := q.CountAllocationMovements(ctx, next)
	if err != nil {
		return err
	}
	if n > 0 {
		return engine.InvalidCode("validation.finance.next_period_has_allocations", "status", "il periodo successivo ha già ripartizioni: la chiusura non si annulla più")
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
		mv := move{alloc: m.alloc, kind: m.kind, amount: -m.amount, batch: batch, closure: closureID,
			reason: map[string]string{MoveReturn: "Restituzione di fine periodo", MoveCarry: "Riporto al periodo successivo", MoveLapse: "Decadenza di fine periodo"}[m.kind]}
		if m.kind == MoveReturn {
			if n := byID[m.alloc]; n != nil && n.ParentID != nil {
				mv.counterpart = *n.ParentID
			}
		}
		if m.kind == MoveCarry {
			mid, err := s.mirror(ctx, tx, a, next, byID[m.alloc], byID, cache)
			if err != nil {
				return nil, err
			}
			mv.counterpart = mid
			if err := s.addMove(ctx, tx, a, next.ID, move{alloc: mid, counterpart: m.alloc, kind: MoveCarry, amount: m.amount, batch: batch, closure: closureID,
				reason: "Riporto dal periodo " + p.Name}); err != nil {
				return nil, err
			}
			touched = append(touched, mid)
		}
		if err := s.addMove(ctx, tx, a, p.ID, mv); err != nil {
			return nil, err
		}
		touched = append(touched, m.alloc)
	}
	return touched, nil
}
