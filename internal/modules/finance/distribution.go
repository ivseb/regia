package finance

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/db"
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

// DistInput è la richiesta di ripartire lo stanziato di un nodo ai figli, secondo Mode, con la motivazione.
type DistInput struct {
	Mode       string       `json:"mode"`
	TotalCents *int64       `json:"total_cents"` // da ripartire; predefinito: lo stanziato del nodo
	Targets    []DistTarget `json:"targets"`     // vuoto: i figli esistenti, o le unità sotto quella del nodo
	Reason     string       `json:"reason"`
}

// DistLine è una riga dell'anteprima di ripartizione: lo stanziato attuale e quello proposto, la differenza e gli avvisi, in centesimi.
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

// DistPreview è l'anteprima di una ripartizione: le righe, quanto resterebbe distribuito e di riserva dopo la conferma, e di quanto
// si supera il nodo. Valid dice se si può confermare.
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
	// I soldi già promessi a chi attinge direttamente dal nodo non si dividono.
	_, own := node.ownTotals()
	total := max(node.AllocatedCents-own, 0)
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
			if !c.Archived && ptrEq(c.OrgUnitID, t.OrgUnitID) && ptrEq(c.ElementID, t.ElementID) && ptrEq(blankNil(c.Nature), blankNil(t.Nature)) && ptrEq(c.FundingSourceID, blankNil(t.FundingSourceID)) {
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
	_, own := node.ownTotals()
	pv.ReserveAfter = node.AllocatedCents - pv.DistributedAfter - own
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
	p, err := s.writablePeriod(ctx, tx, a, periodID)
	if err != nil {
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
		if err := s.checkThreshold(ctx, tx, p, l.CurrentCents, l.DeltaCents); err != nil {
			return nil, err
		}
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
	if err := s.checkPromised(ctx, tx, touched...); err != nil {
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
