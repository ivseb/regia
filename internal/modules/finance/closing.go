package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Fine periodo
// ---------------------------------------------------------------------

// ClosureLine è l'effetto della chiusura su un nodo: la politica applicata (return, carry o lapse) e da dove viene (organizzazione o nodo),
// il non impegnato e non ripartito che ne risulta e quanto va restituito, riportato o decade, in centesimi.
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
