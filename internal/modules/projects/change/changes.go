package change

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/modules/projects/numbers"
	"regia/internal/modules/projects/plan"
)

// Change request.
//
// Quando una modifica del piano porta una milestone o la fine del progetto oltre la tolleranza
// in giorni, nasce da sola una change request: un elemento di tipo change_request figlio del
// progetto, con il piano proposto (la fotografia del piano in quel momento) e gli scostamenti.
// Il PM ne può aprire una anche a mano (per esempio quando è il budget a sforare). La change
// request passa dal motore delle approvazioni, come il cancello di fase: soggetto
// change_request sul progetto, politica «Change request» (di partenza decide lo sponsor).
// Approvata, il piano proposto diventa la nuova baseline; respinta, la baseline resta e il
// piano resta fuori tolleranza finché il PM non lo riporta dentro o ne apre un'altra.
// Una sola change request aperta (da inviare o in approvazione) per progetto.
//
// Se l'approvazione non può partire (nessuna politica, manca lo sponsor), la change request
// resta «da inviare» con il motivo, e il PM la invia quando ha sistemato.

// Deviation è uno scostamento oltre le tolleranze registrato nella change request. Kind è
// milestone o project (la fine del progetto), scope_added o scope_removed (voce aggiunta
// o tolta rispetto alla baseline), budget (costo oltre la tolleranza, in Pct); i titoli
// si leggono dal piano a chi può.
type Deviation struct {
	ItemID      string   `json:"id"`
	Kind        string   `json:"kind"`
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	BaselineEnd *string  `json:"baseline_end"`
	End         *string  `json:"end"`
	Days        int      `json:"days"`
	Pct         *float64 `json:"pct,omitempty"`
	Restricted  bool     `json:"restricted,omitempty"`
}

const (
	// DevScopeAdded è lo scostamento «voce aggiunta»: nel piano c'è una voce che la baseline non aveva.
	DevScopeAdded = "scope_added"
	// DevScopeRemoved è lo scostamento «voce tolta»: una voce della baseline non è più nel piano.
	DevScopeRemoved = "scope_removed"
	// DevBudget è lo scostamento «budget»: il costo del progetto supera la tolleranza sul budget della
	// baseline.
	DevBudget = "budget"
)

// Blocker è il motivo per cui l'approvazione non è partita (codice di errore e parametri).
type Blocker struct {
	Code string `json:"code"`
	// Chiavi e tipi dipendono dalla validazione del motore delle approvazioni.
	Params map[string]any `json:"params,omitempty"`
}

// DeviationsOf: milestone e fine del progetto oltre la tolleranza in giorni.
func DeviationsOf(p *core.Plan, n *numbers.Numbers) []Deviation {
	out := []Deviation{}
	byID := map[string]*core.Item{}
	for i := range p.Items {
		byID[p.Items[i].ID] = &p.Items[i]
	}
	for _, r := range n.OverTolerance {
		it := byID[r.ID]
		out = append(out, Deviation{ItemID: r.ID, Kind: core.TypeMilestone, BaselineEnd: it.BaselineEnd, End: it.End, Days: r.DaysLate})
	}
	if n.EndOverTolerance && n.VarianceDays != nil {
		out = append(out, Deviation{ItemID: p.Project.ID, Kind: "project", BaselineEnd: n.BaselineEnd, End: n.End, Days: *n.VarianceDays})
	}
	for _, r := range n.ScopeAdded {
		it := byID[r.ID]
		out = append(out, Deviation{ItemID: r.ID, Kind: DevScopeAdded, End: it.End})
	}
	for _, r := range n.ScopeRemoved {
		out = append(out, Deviation{ItemID: r.ID, Kind: DevScopeRemoved, BaselineEnd: r.Date})
	}
	return out
}

// BudgetDeviation: il costo del progetto oltre la tolleranza sul budget della baseline (nil se
// dentro, se manca un termine di confronto o se la baseline non ha budget).
func BudgetDeviation(p *core.Plan, cur *core.Budget) *Deviation {
	if p.Baseline == nil {
		return nil
	}
	pct := numbers.BudgetVariance(p.Baseline.Budget, cur)
	if pct == nil || *pct <= p.Tolerance.BudgetPct {
		return nil
	}
	return &Deviation{ItemID: p.Project.ID, Kind: DevBudget, Pct: pct}
}

// openChangeRequest dice se il progetto ha già una change request da inviare o in approvazione.
func openChangeRequest(ctx context.Context, tx pgx.Tx, projectID string) (bool, error) {
	return changesql.New(tx).HasOpenChange(ctx, projectID)
}

// CheckTolerances: dopo una modifica del piano, se una milestone o la fine del progetto sono
// oltre la tolleranza e non c'è già una change request aperta, ne apre una. Non fallisce mai
// per l'approvazione: se non parte, la change request resta da inviare.
func (s *Service) CheckTolerances(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) error {
	if has, err := changesql.New(tx).HasBaseline(ctx, projectID); err != nil || !has {
		return err
	}
	if open, err := openChangeRequest(ctx, tx, projectID); err != nil || open {
		return err
	}
	proj, err := s.Eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return err
	}
	p, err := s.LoadPlan(ctx, tx, proj)
	if err != nil {
		return err
	}
	n := numbers.ComputeNumbers(p, plan.Today())
	devs := DeviationsOf(p, &n)
	// Il budget cambia nel modulo della finanza (BudgetChanged) ma conta come le date.
	cur, err := s.BudgetSnapshot(ctx, tx, p)
	if err != nil {
		return err
	}
	if d := BudgetDeviation(p, cur); d != nil {
		devs = append(devs, *d)
	}
	if len(devs) == 0 {
		return nil
	}
	_, err = s.newChangeRequest(ctx, tx, actor, proj, p, "tolerance", "", "", devs, crAsk{})
	return err
}

// BudgetChanged: il budget in vigore di un elemento è cambiato (versione approvata, previsione
// pubblicata, trasferimento). Se l'elemento è un progetto, o una richiesta confluita in un progetto,
// la baseline di quel progetto prende il budget appena approvato, perché chi l'ha firmato ha già detto sì; poi si
// ricontrollano le tolleranze: una previsione oltre la tolleranza apre da sola la change request, come una
// milestone fuori tolleranza.
func (s *Service) BudgetChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) error {
	if ok, err := core.Installed(ctx, tx); err != nil || !ok {
		return err
	}
	ids, err := changesql.New(tx).AffectedProjects(ctx, changesql.AffectedProjectsParams{ID: elementID, Key: core.TypeProject})
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.rebaseBudget(ctx, tx, actor, id); err != nil {
			return err
		}
		if err := s.CheckTolerances(ctx, tx, core.SysActor(actor), id); err != nil {
			return err
		}
	}
	return nil
}

// rebaseBudget porta il budget approvato nella baseline del progetto. Se insieme ai soldi si firma una variazione la baseline
// nuova la scrive lei, con il piano che propone.
func (s *Service) rebaseBudget(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) error {
	q := changesql.New(tx)
	if has, err := q.HasBaseline(ctx, projectID); err != nil || !has {
		return err
	}
	if err := q.LockProject(ctx, projectID); err != nil {
		return err
	}
	if together, err := q.BudgetDecidedWithChange(ctx, projectID); err != nil || together {
		return err
	}
	proj, err := s.Eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return err
	}
	if proj.StateCategory == "done" || proj.StateCategory == "cancelled" {
		return nil
	}
	p, err := s.LoadPlan(ctx, tx, proj)
	if err != nil {
		return err
	}
	return s.RebaseBudget(ctx, tx, actor, p)
}
