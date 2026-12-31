package finance

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Operazioni sui nodi
// ---------------------------------------------------------------------

// RootInput crea la radice (plafond) di un periodo.
type RootInput struct {
	PeriodID    string `json:"period_id"`
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

// EnsureRoot crea la radice del periodo se manca e, se indicato, ne imposta il plafond.
func (s *Service) EnsureRoot(ctx context.Context, tx pgx.Tx, a engine.Actor, in RootInput) (*Node, error) {
	if err := requireWrite(a); err != nil {
		return nil, err
	}
	if in.AmountCents < 0 {
		return nil, engine.InvalidCode("validation.not_negative", "amount_cents", "l'importo non può essere negativo")
	}
	p, err := s.writablePeriod(ctx, tx, a, in.PeriodID)
	if err != nil {
		return nil, err
	}
	q := allocsql.New(tx)
	id, err := q.RootAllocation(ctx, p.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		id = db.NewID()
		if err := q.AddRootAllocation(ctx, allocsql.AddRootAllocationParams{ID: id, PeriodID: p.ID, Name: "Plafond " + p.Name, CreatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
			return nil, err
		}
		if err := allocAudit(ctx, tx, a, "budget.root.create", "budget_allocation", id, periodIDAudit{PeriodID: p.ID}); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if in.AmountCents > 0 || in.Reason != "" {
		if _, err := s.setAmount(ctx, tx, a, id, in.AmountCents, in.Reason); err != nil {
			return nil, err
		}
	}
	return s.node(ctx, tx, a, id)
}

// NodeInput crea un nodo con il suo stanziamento iniziale.
type NodeInput struct {
	PeriodID        string  `json:"period_id"`
	ParentID        string  `json:"parent_id"`
	OrgUnitID       *string `json:"org_unit_id"`
	ElementID       *string `json:"element_id"`
	FundID          *string `json:"-"`      // i fondi si creano con il loro nome, non da qui
	Nature          *string `json:"nature"` // capex | opex
	FundingSourceID *string `json:"funding_source_id"`
	CostCategoryID  *string `json:"cost_category_id"`
	AmountCents     int64   `json:"amount_cents"`
	Note            string  `json:"note"`
	Reason          string  `json:"reason"`
}

func (s *Service) allocated(ctx context.Context, tx pgx.Tx, id string) (int64, error) {
	return allocsql.New(tx).AllocatedSum(ctx, id)
}

// parentFor carica il padre e verifica che l'attore possa ripartire sotto di lui.
func (s *Service) parentFor(ctx context.Context, tx pgx.Tx, a engine.Actor, sc *actorScope, id, periodID string) (*Node, error) {
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n.ID == id {
			if n.Kind == "element" || n.Kind == "fund" {
				return nil, engine.InvalidCode("validation.finance.item_not_allocatable", "parent_id", "il budget di una richiesta o di un progetto non si divide ancora")
			}
			if !sc.canAllocateUnder(n) {
				return nil, engine.ErrForbidden
			}
			return n, nil
		}
	}
	if !sc.finance {
		return nil, engine.ErrForbidden // il padre c'è ma chi scrive non lo vede: non gli compete
	}
	return nil, engine.NotFound("parent_id", "", "l'area sopra non ha un budget in questo periodo")
}

// CreateNode crea un nodo sotto un padre e ci mette lo stanziamento iniziale (ripartizione dal padre).
func (s *Service) CreateNode(ctx context.Context, tx pgx.Tx, a engine.Actor, in NodeInput) (*Node, error) {
	if in.AmountCents < 0 {
		return nil, engine.InvalidCode("validation.not_negative", "amount_cents", "l'importo non può essere negativo")
	}
	if (in.OrgUnitID == nil || *in.OrgUnitID == "") == (in.ElementID == nil || *in.ElementID == "") {
		return nil, engine.Required("org_unit_id", "indica un'unità oppure un elemento")
	}
	if in.Nature != nil && *in.Nature != "" && *in.Nature != "capex" && *in.Nature != "opex" {
		return nil, engine.InvalidValue("nature", "natura non ammessa (capex, opex)")
	}
	if _, err := s.writablePeriod(ctx, tx, a, in.PeriodID); err != nil {
		return nil, err
	}
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	parent, err := s.parentFor(ctx, tx, a, sc, in.ParentID, in.PeriodID)
	if err != nil {
		return nil, err
	}
	id, err := s.insertNode(ctx, tx, a, parent, in)
	if err != nil {
		return nil, err
	}
	batch := db.NewID()
	if err := s.addMove(ctx, tx, a, in.PeriodID, move{alloc: id, counterpart: parent.ID, kind: MoveAllocate, amount: in.AmountCents, batch: batch, reason: in.Reason}); err != nil {
		return nil, err
	}
	if err := s.verify(ctx, tx, id, parent.ID); err != nil {
		return nil, err
	}
	if err := s.checkPromised(ctx, tx, parent.ID); err != nil {
		return nil, err
	}
	if err := allocAudit(ctx, tx, a, "budget.node.create", "budget_allocation", id, nodeCreateAudit{PeriodID: in.PeriodID, ParentID: parent.ID,
		OrgUnitID: in.OrgUnitID, ElementID: in.ElementID, AmountCents: in.AmountCents}); err != nil {
		return nil, err
	}
	return s.node(ctx, tx, a, id)
}

// insertNode scrive il nodo (senza movimenti) controllando che il destinatario sia coerente
// con l'organizzazione: un'unità si ripartisce sotto la radice o sotto una sua unità superiore.
func (s *Service) insertNode(ctx context.Context, tx pgx.Tx, a engine.Actor, parent *Node, in NodeInput) (string, error) {
	kind := "unit"
	var unit, el *string
	q := allocsql.New(tx)
	if in.FundID != nil {
		kind = "fund"
	} else if in.ElementID != nil && *in.ElementID != "" {
		kind = "element"
		el = in.ElementID
		ok, err := q.ElementAllocatable(ctx, *in.ElementID)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", engine.NotFound("element_id", "element", "elemento inesistente")
		}
	} else {
		unit = in.OrgUnitID
		archived, err := q.OrgUnitArchived(ctx, *in.OrgUnitID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", engine.NotFound("org_unit_id", "unit", "unità inesistente")
			}
			return "", err
		}
		if archived {
			return "", engine.InvalidCode("validation.finance.unit_archived", "org_unit_id", "l'unità è archiviata")
		}
		if parent.Kind == "unit" {
			below, err := q.OrgUnitBelow(ctx, allocsql.OrgUnitBelowParams{ParentUnit: *parent.OrgUnitID, Unit: *in.OrgUnitID})
			if err != nil {
				return "", err
			}
			if !below {
				return "", engine.InvalidParams("validation.finance.unit_not_under", "org_unit_id", map[string]any{"label": parent.Label}, "l'unità non sta sotto «%s» nell'organizzazione", parent.Label)
			}
		}
	}
	if id, err := s.restoreNode(ctx, tx, a, q, parent, unit, el, in); err != nil || id != "" {
		return id, err
	}
	id := db.NewID()
	err := q.AddAllocation(ctx, allocsql.AddAllocationParams{ID: id, PeriodID: in.PeriodID, ParentID: &parent.ID, Kind: kind, OrgUnitID: unit, ElementID: el,
		Nature: presentOrNil(in.Nature), FundingSourceID: presentOrNil(in.FundingSourceID), CostCategoryID: presentOrNil(in.CostCategoryID),
		Note: strings.TrimSpace(in.Note), FundID: in.FundID, CreatedBy: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		if isUnique(err) {
			return "", engine.Duplicate("org_unit_id", "quest'area ha già un budget in questo periodo")
		}
		if strings.Contains(err.Error(), "23503") {
			return "", engine.NotFound("funding_source_id", "", "fonte o categoria inesistente")
		}
		return "", err
	}
	return id, nil
}

// restoreNode rimette nell'albero il nodo che era stato tolto per lo stesso destinatario, natura e fonte; vuoto se non
// ce n'è. Senza, un'area tolta per sbaglio non si poteva più aggiungere: la riga di prima occupa ancora il suo posto.
func (s *Service) restoreNode(ctx context.Context, tx pgx.Tx, a engine.Actor, q *allocsql.Queries, parent *Node, unit, el *string, in NodeInput) (string, error) {
	id, err := q.ArchivedAllocation(ctx, allocsql.ArchivedAllocationParams{PeriodID: in.PeriodID, ParentID: &parent.ID, OrgUnitID: unit, ElementID: el, FundID: in.FundID,
		Nature: presentOrNil(in.Nature), FundingSourceID: presentOrNil(in.FundingSourceID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if err := q.RestoreAllocation(ctx, allocsql.RestoreAllocationParams{ID: id, Note: strings.TrimSpace(in.Note), CostCategoryID: presentOrNil(in.CostCategoryID)}); err != nil {
		return "", err
	}
	return id, allocAudit(ctx, tx, a, "budget.node.restore", "budget_allocation", id, nil)
}

// errParams compone i valori di un messaggio d'errore da coppie nome, testo.
func errParams(pairs ...string) map[string]any {
	out := map[string]any{}
	for i := 0; i+1 < len(pairs); i += 2 {
		out[pairs[i]] = pairs[i+1]
	}
	return out
}

// checkPromised rifiuta una modifica che lascia un nodo senza i soldi già promessi: ripartito ai figli e budget
// approvati che attingono direttamente da lui devono stare nel suo importo. Si chiama solo sui nodi a cui la modifica
// toglie disponibilità, così un'area già in rosso si può sempre rimettere a posto aumentandola.
func (s *Service) checkPromised(ctx context.Context, tx pgx.Tx, ids ...string) error {
	return WithFinance(ctx, tx, func() error {
		q := allocsql.New(tx)
		for _, id := range ids {
			own, err := q.OwnApprovedSum(ctx, id)
			if err != nil {
				return err
			}
			if own == 0 {
				continue
			}
			n, err := q.VerifyNode(ctx, allocsql.VerifyNodeParams{ID: id, HiddenLabel: engine.ConfLabel(ctx)})
			if err != nil {
				return err
			}
			if missing := own + n.ChildrenCents - n.AmountCents; missing > 0 {
				return engine.InvalidParams("validation.finance.approved_exceeded", "amount_cents",
					errParams("label", n.Label, "approved", money(own), "missing", money(missing)),
					"«%s» ha già %s approvati a richieste e progetti: ne mancherebbero %s", n.Label, money(own), money(missing))
			}
		}
		return nil
	})
}

// checkThreshold rifiuta di togliere a mano, a periodo aperto, più della soglia a un nodo che ha già dei soldi: togliere
// qui e dare là è uno spostamento, e sopra la soglia lo decide l'organo. In pianificazione si divide liberamente.
func (s *Service) checkThreshold(ctx context.Context, tx pgx.Tx, p *Period, cur, delta int64) error {
	if p.Status == "planning" || delta >= 0 || cur <= 0 {
		return nil
	}
	st, err := GetBudgetSettings(ctx, tx)
	if err != nil {
		return err
	}
	if t := st.TransferThresholdCents; t != nil && -delta > *t {
		return engine.InvalidParams("validation.finance.over_threshold", "amount_cents", errParams("threshold", money(*t)),
			"a budget assegnato si tolgono al massimo %s per volta. Per spostare di più usa «Porta qui altri soldi» nell'area che li riceve: decide chi approva gli spostamenti", money(*t))
	}
	return nil
}

// SetAmount cambia lo stanziamento di un nodo con un movimento di rettifica (o iniziale per la
// radice) di pari differenza. Chi non è finanza lo fa solo sui figli di un'unità che gestisce.
func (s *Service) SetAmount(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, amount int64, reason string) (*Node, error) {
	if _, err := s.setAmount(ctx, tx, a, id, amount, reason); err != nil {
		return nil, err
	}
	return s.node(ctx, tx, a, id)
}

func (s *Service) setAmount(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, amount int64, reason string) (int64, error) {
	if amount < 0 {
		return 0, engine.InvalidCode("validation.not_negative", "amount_cents", "l'importo non può essere negativo")
	}
	head, err := allocsql.New(tx).AllocationHead(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, engine.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	periodID, kind, parentID := head.PeriodID, head.Kind, head.ParentID
	p, err := s.writablePeriod(ctx, tx, a, periodID)
	if err != nil {
		return 0, err
	}
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return 0, err
	}
	var parent *Node
	if kind == "root" {
		if !sc.finance {
			return 0, engine.ErrForbidden
		}
	} else {
		if parent, err = s.parentFor(ctx, tx, a, sc, *parentID, periodID); err != nil {
			return 0, err
		}
	}
	cur, err := s.allocated(ctx, tx, id)
	if err != nil {
		return 0, err
	}
	delta := amount - cur
	if delta == 0 {
		return 0, nil
	}
	if delta < 0 && kind == "element" {
		// Non si ritira ciò che è già impegnato.
		if err := s.checkCommittedFloor(ctx, tx, p, periodID, id, amount); err != nil {
			return 0, err
		}
	}
	if kind != "root" {
		if err := s.checkThreshold(ctx, tx, p, cur, delta); err != nil {
			return 0, err
		}
	}
	mk, cp, err := s.amountMoveKind(ctx, tx, kind, id, parent, cur, delta)
	if err != nil {
		return 0, err
	}
	if err := s.addMove(ctx, tx, a, periodID, move{alloc: id, counterpart: cp, kind: mk, amount: delta, batch: db.NewID(), reason: reason}); err != nil {
		return 0, err
	}
	toCheck := []string{id}
	if parentID != nil {
		toCheck = append(toCheck, *parentID)
	}
	if err := s.verify(ctx, tx, toCheck...); err != nil {
		return 0, err
	}
	// Chi perde disponibilità: il nodo se l'importo scende, il padre se sale.
	loser := id
	if delta > 0 && parentID != nil {
		loser = *parentID
	}
	if err := s.checkPromised(ctx, tx, loser); err != nil {
		return 0, err
	}
	if kind == "root" {
		if err := s.syncEnvelope(ctx, tx, p.FiscalYearID); err != nil {
			return 0, err
		}
	}
	return delta, allocAudit(ctx, tx, a, "budget.node.amount", "budget_allocation", id, nodeAmountAudit{FromCents: cur, ToCents: amount, Kind: mk})
}

// amountMoveKind sceglie il tipo di movimento (iniziale, assegnazione o rettifica) e la controparte per il cambio di importo di un nodo.
func (s *Service) amountMoveKind(ctx context.Context, tx pgx.Tx, kind, id string, parent *Node, cur, delta int64) (string, string, error) {
	mk, cp := MoveAdjust, ""
	if kind == "root" {
		n, err := allocsql.New(tx).AllocationMovementCount(ctx, id)
		if err != nil {
			return "", "", err
		}
		if n == 0 {
			mk = MoveInitial
		}
	} else {
		cp = parent.ID
		if cur == 0 && delta > 0 {
			mk = MoveAllocate
		}
	}
	return mk, cp, nil
}

// checkCommittedFloor impedisce di portare lo stanziamento di un elemento sotto ciò che è già impegnato.
func (s *Service) checkCommittedFloor(ctx context.Context, tx pgx.Tx, p *Period, periodID, id string, amount int64) error {
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return err
	}
	if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
		return err
	}
	for _, n := range nodes {
		if n.ID == id && amount < n.CommittedCents {
			return engine.InvalidParams("validation.finance.committed_floor", "amount_cents", map[string]any{"amount": money(n.CommittedCents)}, "%s sono già approvati o spesi: il budget non può scendere sotto questa cifra", money(n.CommittedCents))
		}
	}
	return nil
}

// syncEnvelope tiene il vecchio plafond dell'esercizio (envelope_cents, usato dalla
// graduatoria) uguale alla somma delle radici dei suoi periodi.
func (s *Service) syncEnvelope(ctx context.Context, tx pgx.Tx, fyID string) error {
	return allocsql.New(tx).SyncEnvelope(ctx, fyID)
}

// NodePatch cambia i dati di un nodo che non sono importi.
type NodePatch struct {
	EndPolicy      *string `json:"end_policy"` // "" = come il tenant
	Note           *string `json:"note"`
	Archived       *bool   `json:"archived"`
	Nature         *string `json:"nature"` // capex | opex | "" = non distinta
	CostCategoryID *string `json:"cost_category_id"`
}

// PatchNode cambia politica di fine periodo, nota, archiviazione o categoria di costo di un nodo, in un periodo ancora scrivibile.
// Chi non è della finanza può agire solo sui nodi sotto un padre su cui può ripartire e non può toccare la politica di fine periodo.
// L'archiviazione è rifiutata se il nodo non è archiviabile.
func (s *Service) PatchNode(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in NodePatch) (*Node, error) {
	q := allocsql.New(tx)
	parent, err := q.AllocationParent(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	periodID, parentID := parent.PeriodID, parent.ParentID
	if _, err := s.writablePeriod(ctx, tx, a, periodID); err != nil {
		return nil, err
	}
	sc, err := s.scope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	if !sc.finance {
		if parentID == nil {
			return nil, engine.ErrForbidden
		}
		if _, err := s.parentFor(ctx, tx, a, sc, *parentID, periodID); err != nil {
			return nil, err
		}
		if in.EndPolicy != nil {
			return nil, engine.ErrForbidden // la politica di fine periodo la decide la finanza
		}
	}
	if in.EndPolicy != nil && *in.EndPolicy != "" && !endPolicies[*in.EndPolicy] {
		return nil, engine.InvalidValue("end_policy", "valore non ammesso (return, carry, lapse)")
	}
	if in.Nature != nil && *in.Nature != "" && *in.Nature != "capex" && *in.Nature != "opex" {
		return nil, engine.InvalidValue("nature", "natura non ammessa (capex, opex)")
	}
	if in.Archived != nil && *in.Archived {
		if err := s.checkArchivable(ctx, tx, a, q, id); err != nil {
			return nil, err
		}
	}
	patch, fields := nodePatchParams(id, in)
	if fields > 0 {
		if err := q.PatchAllocation(ctx, patch); err != nil {
			switch {
			case isUnique(err):
				return nil, engine.Duplicate("nature", "c'è già una riga per questo destinatario con questo tipo di spesa")
			case strings.Contains(err.Error(), "23503"):
				return nil, engine.NotFound("cost_category_id", "", "categoria inesistente")
			}
			return nil, err
		}
		if err := allocAudit(ctx, tx, a, "budget.node.update", "budget_allocation", id, nodeFieldsAudit{Fields: fields}); err != nil {
			return nil, err
		}
	}
	return s.node(ctx, tx, a, id)
}

// checkArchivable rifiuta l'archiviazione di un nodo che è radice, ha ancora importi, figli o budget collegati.
func (s *Service) checkArchivable(ctx context.Context, tx pgx.Tx, a engine.Actor, q *allocsql.Queries, id string) error {
	n, err := s.node(ctx, tx, a, id)
	if err != nil {
		return err
	}
	usage, err := q.AllocationUsage(ctx, id)
	if err != nil {
		return err
	}
	kids, budgets := usage.Children, usage.Budgets
	switch {
	case n.Kind == "root":
		return engine.InvalidCode("validation.finance.root_not_archivable", "archived", "la radice non si archivia")
	case n.AllocatedCents != 0:
		return engine.InvalidParams("validation.finance.node_has_allocated", "archived", map[string]any{"amount": money(n.AllocatedCents)}, "l'area ha ancora %s: porta il suo budget a zero prima di archiviarla", money(n.AllocatedCents))
	case kids > 0:
		return engine.InvalidParams("validation.finance.node_has_children", "archived", map[string]any{"n": kids}, "archivia prima le aree sotto: sono %d", kids)
	case budgets > 0:
		return engine.InvalidCode("validation.finance.node_has_budgets", "archived", "ci sono richieste o progetti che usano i soldi di quest'area")
	}
	return nil
}

// nodePatchParams traduce i campi presenti nella richiesta nei parametri di modifica e conta quanti sono.
func nodePatchParams(id string, in NodePatch) (allocsql.PatchAllocationParams, int) {
	patch := allocsql.PatchAllocationParams{ID: id}
	fields := 0
	if in.EndPolicy != nil {
		patch.SetEndPolicy, patch.EndPolicy = true, presentOrNil(in.EndPolicy)
		fields++
	}
	if in.Note != nil {
		patch.SetNote, patch.Note = true, strings.TrimSpace(*in.Note)
		fields++
	}
	if in.Archived != nil {
		patch.SetArchived, patch.Archived = true, *in.Archived
		fields++
	}
	if in.Nature != nil {
		patch.SetNature, patch.Nature = true, presentOrNil(in.Nature)
		fields++
	}
	if in.CostCategoryID != nil {
		patch.SetCostCategory, patch.CostCategoryID = true, presentOrNil(in.CostCategoryID)
		fields++
	}
	return patch, fields
}
