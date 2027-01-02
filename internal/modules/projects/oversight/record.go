package oversight

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/oversightsql"
	"regia/internal/modules/projects/numbers"
)

// Ruoli di chi compila una valutazione (modulo reviews).
var compileRoles = []string{"review_owner", "review_compiler"}

// record è ciò che si sa di un progetto, così com'è nel database: il resto del pacchetto lo interpreta senza altre letture.
type record struct {
	el      *engine.Element
	flow    *engine.Flow
	phases  []engine.Phase // solo quelle sul percorso
	at      int            // indice della fase attuale in phases; -1 fuori dal percorso
	next    *engine.Passage
	numbers *numbers.Numbers

	passages  []oversightsql.PassagesRow
	reviews   []oversightsql.ReviewsRow
	approvals []oversightsql.ApprovalsRow
	gates     []oversightsql.PlanGatesRow
	documents []oversightsql.DocumentsRow
	report    *oversightsql.ReportsRow
	holders   []oversightsql.HoldersRow
	units     []Named
	// planners: i ruoli che coordinano un progetto; roles: i nomi dei ruoli per chiave.
	planners []string
	roles    map[string]string
}

// phaseIndex cerca una fase sul percorso; -1 se non c'è o è fuori percorso.
func (r *record) phaseIndex(name string) int {
	return slices.IndexFunc(r.phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, name) })
}

// enteredAt è il momento in cui il progetto è entrato nella fase in cui è adesso.
func (r *record) enteredAt() time.Time {
	if n := len(r.passages); n > 0 {
		return r.passages[n-1].CreatedAt
	}
	return r.el.CreatedAt
}

// phaseAt è la fase del percorso in cui stava il progetto a un certo momento (quella attuale se il momento è dopo l'ultimo
// passaggio); -1 se era fuori percorso.
func (r *record) phaseAt(when time.Time) int {
	for _, p := range r.passages {
		if when.Before(p.CreatedAt) {
			return r.phaseIndex(p.FromPhase)
		}
	}
	return r.at
}

// coordinators sono le persone e i gruppi che coordinano il progetto.
func (r *record) coordinators() []Named {
	out := []Named{}
	for _, h := range r.holders {
		if h.Name != "" && slices.Contains(r.planners, h.RoleKey) && !slices.ContainsFunc(out, func(n Named) bool { return n.ID == h.HolderID }) {
			out = append(out, Named{ID: h.HolderID, Name: h.Name})
		}
	}
	return out
}

// isCoordinator dice se uno dei nomi è di chi coordina il progetto.
func (r *record) isCoordinator(names []string) bool {
	return slices.ContainsFunc(r.coordinators(), func(n Named) bool { return slices.Contains(names, n.Name) })
}

// load legge i progetti e tutto ciò che serve a giudicarli. I progetti che la persona non può leggere restano fuori.
func (s *Service) load(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) ([]*record, error) {
	heads, err := s.ReadableProjects(ctx, tx, actor, ids)
	if err != nil || len(heads) == 0 {
		return nil, err
	}
	plans, err := s.numbers.LoadPlans(ctx, tx, heads)
	if err != nil {
		return nil, err
	}
	nums, err := s.numbers.NumbersOfEach(ctx, tx, actor, plans, true)
	if err != nil {
		return nil, err
	}
	planners, err := engine.RolesWith(ctx, tx, engine.CapPlans)
	if err != nil {
		return nil, err
	}
	planners = append(planners, core.ManagerRole(core.TypeProject))
	names, err := roleNames(ctx, tx)
	if err != nil {
		return nil, err
	}
	shared := engine.WithSharedReads(ctx)
	out, byID, visible := make([]*record, 0, len(heads)), map[string]*record{}, make([]string, 0, len(heads))
	for i, h := range heads {
		r, err := s.newRecord(shared, tx, h.ID)
		if err != nil {
			return nil, err
		}
		r.numbers, r.planners, r.roles = nums[i], planners, names
		out, byID[h.ID], visible = append(out, r), r, append(visible, h.ID)
	}
	return out, fill(ctx, tx, visible, byID)
}

func roleNames(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := oversightsql.New(tx).RoleNames(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Key] = r.Name
	}
	return out, nil
}

// newRecord legge il progetto, il suo percorso e i controlli del prossimo passaggio.
func (s *Service) newRecord(ctx context.Context, tx pgx.Tx, id string) (*record, error) {
	el, err := s.Eng.Get(ctx, tx, engine.SystemReader, id)
	if err != nil {
		return nil, err
	}
	r := &record{el: el, at: -1}
	if r.flow, err = s.Eng.FlowOf(ctx, tx, el); err != nil {
		return nil, err
	}
	if r.flow.W != nil {
		for _, p := range r.flow.W.Phases {
			if !p.OffPath {
				r.phases = append(r.phases, p)
			}
		}
		if r.next, err = s.Eng.NextPassage(ctx, tx, el, r.flow); err != nil {
			return nil, err
		}
	}
	// Senza un processo con le fasi il percorso sono gli stati del tipo, che non hanno limiti.
	if len(r.phases) == 0 {
		for _, st := range r.flow.States {
			if !st.OffPath {
				r.phases = append(r.phases, engine.Phase{Name: st.Name, Category: st.Category})
			}
		}
	}
	r.at = r.phaseIndex(el.State)
	return r, nil
}

// fill distribuisce sui progetti le righe lette in blocco.
func fill(ctx context.Context, tx pgx.Tx, ids []string, byID map[string]*record) error {
	q := oversightsql.New(tx)
	passages, err := q.Passages(ctx, ids)
	if err != nil {
		return err
	}
	for _, x := range passages {
		byID[x.ProjectID].passages = append(byID[x.ProjectID].passages, x)
	}
	reviews, err := q.Reviews(ctx, oversightsql.ReviewsParams{ProjectIds: ids, CompileRoles: compileRoles})
	if err != nil {
		return err
	}
	for _, x := range reviews {
		byID[x.ProjectID].reviews = append(byID[x.ProjectID].reviews, x)
	}
	approvals, err := q.Approvals(ctx, ids)
	if err != nil {
		return err
	}
	for _, x := range approvals {
		byID[x.ProjectID].approvals = append(byID[x.ProjectID].approvals, x)
	}
	return fillPlan(ctx, q, ids, byID)
}

// fillPlan aggiunge ciò che viene dal piano e dalle persone: cancelli, documenti, report, ruoli e reparti.
func fillPlan(ctx context.Context, q *oversightsql.Queries, ids []string, byID map[string]*record) error {
	gates, err := q.PlanGates(ctx, ids)
	if err != nil {
		return err
	}
	for _, x := range gates {
		byID[x.ProjectID].gates = append(byID[x.ProjectID].gates, x)
	}
	documents, err := q.Documents(ctx, ids)
	if err != nil {
		return err
	}
	for _, x := range documents {
		byID[x.ProjectID].documents = append(byID[x.ProjectID].documents, x)
	}
	reports, err := q.Reports(ctx, ids)
	if err != nil {
		return err
	}
	for _, x := range reports {
		byID[x.ProjectID].report = &x
	}
	holders, err := q.Holders(ctx, ids)
	if err != nil {
		return err
	}
	for _, x := range holders {
		byID[x.ProjectID].holders = append(byID[x.ProjectID].holders, x)
	}
	units, err := q.Departments(ctx, ids)
	if err != nil {
		return err
	}
	for _, x := range units {
		byID[x.ProjectID].units = append(byID[x.ProjectID].units, Named{ID: x.ID, Name: x.Name})
	}
	return nil
}
