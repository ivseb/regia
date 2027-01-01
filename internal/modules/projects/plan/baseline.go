package plan

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// Baseline è una versione del piano.
type Baseline struct {
	core.BaselineHead
	Note          string    `json:"note"`
	ChangeRequest *core.Ref `json:"change_request"`
	// Budget: nil se l'attore non vede il budget del progetto.
	Budget *core.Budget        `json:"budget"`
	Items  []core.BaselineItem `json:"items,omitempty"`
	// Current: è la baseline in vigore.
	Current bool `json:"current"`
	// FromBudget: è nata da un budget approvato, con le stesse voci e le stesse date di quella prima.
	FromBudget bool `json:"from_budget"`
}

// Snapshot è il contenuto di una baseline (o del piano proposto da una change request).
type Snapshot struct {
	Start  *string             `json:"start"`
	End    *string             `json:"end"`
	Budget *core.Budget        `json:"budget"`
	Items  []core.BaselineItem `json:"items"`
}

// SnapshotOf fotografa il piano già caricato (senza limiti di visibilità: la baseline è del
// progetto, non di chi la fissa). Le voci annullate non entrano.
func SnapshotOf(p *core.Plan) Snapshot {
	sn := Snapshot{Items: []core.BaselineItem{}}
	phases := map[string]string{}
	for _, ph := range p.Phases {
		phases[ph.ID] = ph.Name
	}
	for _, it := range p.Items {
		if it.StateCategory == "cancelled" {
			continue
		}
		bi := core.BaselineItem{ID: it.ID, Kind: it.Kind, Key: it.Key, Title: it.Title, PhaseID: it.PhaseID, Start: it.Start, End: it.End, EffortDays: it.EffortDays}
		if it.PhaseID != nil {
			if n, ok := phases[*it.PhaseID]; ok {
				bi.Phase = &n
			}
		}
		sn.Items = append(sn.Items, bi)
		if it.Start != nil && (sn.Start == nil || *it.Start < *sn.Start) {
			sn.Start = it.Start
		}
		if it.End != nil && (sn.End == nil || *it.End > *sn.End) {
			sn.End = it.End
		}
	}
	return sn
}

// BudgetSnapshot legge il budget aggregato delle richieste del progetto, senza i limiti
// dell'attore: entra nella baseline così com'è.
func (s *Service) BudgetSnapshot(ctx context.Context, tx pgx.Tx, p *core.Plan) (*core.Budget, error) {
	if s.Budget == nil {
		return nil, nil
	}
	budgets, err := s.Budget(ctx, tx, engine.Actor{Permissions: []string{"*"}}, map[string][]string{p.Project.ID: p.Project.BudgetRequestIDs()})
	b := budgets[p.Project.ID]
	if b != nil {
		b.Budgets = nil // la baseline tiene solo gli importi
	}
	return b, err
}

// WriteBaseline scrive la nuova baseline (numero successivo) e aggiorna la data di baseline
// delle milestone. crID è la change request approvata da cui nasce ("" per la prima).
func WriteBaseline(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, crID, note string, sn Snapshot) (string, int, error) {
	q := changesql.New(tx)
	number, err := q.NextNumber(ctx, projectID)
	if err != nil {
		return "", 0, err
	}
	params := changesql.CreateBaselineParams{
		ProjectID: projectID, Number: number, Note: strings.TrimSpace(note), ChangeRequestID: sqlval.OptionalString(crID),
		StartDate: sn.Start, EndDate: sn.End, CreatedBy: sqlval.OptionalString(actor.MemberID),
	}
	if sn.Budget != nil {
		params.Currency = &sn.Budget.Currency
		params.ApprovedCents, params.ForecastCents = sn.Budget.ApprovedCents, sn.Budget.ForecastCents
	}
	id, err := q.CreateBaseline(ctx, params)
	if err != nil {
		return "", 0, err
	}
	for _, it := range sn.Items {
		if err := q.AddBaselineItem(ctx, changesql.AddBaselineItemParams{
			BaselineID: id, ItemID: it.ID, Kind: it.Kind, Key: it.Key, Title: it.Title, PhaseID: it.PhaseID,
			PhaseName: it.Phase, StartDate: it.Start, EndDate: it.End, EffortDays: it.EffortDays,
		}); err != nil {
			return "", 0, err
		}
	}
	if err := q.UpdateMilestones(ctx, changesql.UpdateMilestonesParams{BaselineID: id, ProjectID: &projectID}); err != nil {
		return "", 0, err
	}
	activity := struct {
		Number int32 `json:"number"`
	}{Number: number}
	if err := engine.AddActivity(ctx, tx, projectID, actor.MemberID, "plan", "baseline", activity, nil); err != nil {
		return "", 0, err
	}
	payload := struct {
		BaselineID      string `json:"baseline_id"`
		Number          int32  `json:"number"`
		ChangeRequestID string `json:"change_request_id"`
		Items           int    `json:"items"`
	}{BaselineID: id, Number: number, ChangeRequestID: crID, Items: len(sn.Items)}
	return id, int(number), audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.baseline", EntityType: core.TypeProject, EntityID: projectID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// loadBaseline legge la baseline in vigore del piano e le date delle voci in baseline.
func loadBaseline(ctx context.Context, tx pgx.Tx, ps *plans) error {
	q := changesql.New(tx)
	current, err := q.CurrentBaselines(ctx, ps.ids)
	if err != nil || len(current) == 0 {
		return err
	}
	heads := make(map[string]*core.BaselineHead, len(current))
	var ids []string
	for _, row := range current {
		b := &core.BaselineHead{ID: row.ID, Number: int(row.Number), Start: gates.DateStr(row.StartDate), End: gates.DateStr(row.EndDate),
			CreatedAt: row.CreatedAt, CreatedBy: row.DisplayName}
		if row.Currency != nil {
			b.Budget = &core.Budget{Currency: *row.Currency, ApprovedCents: row.ApprovedCents, ForecastCents: row.ForecastCents}
		}
		ps.byID[row.ProjectID].Baseline, heads[b.ID] = b, b
		ids = append(ids, b.ID)
	}
	rows, err := q.BaselineDates(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		b := heads[r.BaselineID]
		if r.Kind == core.TypeWorkPackage || r.Kind == core.TypeMilestone {
			b.Scope = append(b.Scope, core.BaselineItem{ID: r.ItemID, Kind: r.Kind, Key: r.Key, Title: r.Title, End: gates.DateStr(r.EndDate)})
		}
		if it := ps.items[r.ItemID]; it != nil {
			it.InBaseline, it.BaselineStart, it.BaselineEnd = true, gates.DateStr(r.StartDate), gates.DateStr(r.EndDate)
		}
	}
	return nil
}

// Shift è lo scostamento in giorni lavorativi tra la data di baseline e quella prevista:
// positivo se la prevista è più tardi.
func Shift(base, cur time.Time) int {
	switch {
	case cur.After(base):
		return calendar.Workdays(base.AddDate(0, 0, 1), cur)
	case cur.Before(base):
		return -calendar.Workdays(cur.AddDate(0, 0, 1), base)
	}
	return 0
}

// ComputeItemVariance calcola lo scostamento della fine di ogni voce dalla baseline.
func ComputeItemVariance(p *core.Plan) {
	for i := range p.Items {
		it := &p.Items[i]
		b, e := Parse(it.BaselineEnd), Parse(it.End)
		if b == nil || e == nil {
			continue
		}
		d := Shift(*b, *e)
		it.VarianceDays = &d
	}
}

// CreateBaseline fissa la prima baseline del piano. Le successive nascono da una change request
// approvata: qui si rifiutano, tranne a chi amministra l'organizzazione (d'ufficio, con la motivazione).
func (s *Service) CreateBaseline(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*Baseline, error) {
	proj, err := s.planProject(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	// Una sola richiesta alla volta: la riga del progetto fa da serratura.
	q := changesql.New(tx)
	if err := q.LockProject(ctx, proj.ID); err != nil {
		return nil, err
	}
	last, err := q.LastNumber(ctx, proj.ID)
	if err != nil {
		return nil, err
	}
	number := int(last)
	if number > 0 {
		// Chi amministra l'organizzazione fissa d'ufficio una nuova baseline senza change request, con la
		// motivazione nella nota (engine/by_admin.go).
		if !engine.ActsAsAdmin(actor) {
			return nil, BaselineLocked(proj, number)
		}
		// Extra aggiunge al registro i dettagli specifici dell'azione amministrativa.
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "projects.rebaseline", ElementID: proj.ID,
			InPlaceOf: "una change request approvata", Reason: note, NeedReason: true, Extra: map[string]any{"after": number}}); err != nil {
			return nil, err
		}
	}
	p, err := s.LoadPlan(ctx, tx, proj)
	if err != nil {
		return nil, err
	}
	sn := SnapshotOf(p)
	if len(sn.Items) == 0 {
		return nil, engine.InvalidCode("validation.projects.baseline_empty", "baseline", "il piano è vuoto: aggiungi almeno una voce prima di fissare la baseline")
	}
	if sn.Budget, err = s.BudgetSnapshot(ctx, tx, p); err != nil {
		return nil, err
	}
	id, _, err := WriteBaseline(ctx, tx, actor, proj.ID, "", note, sn)
	if err != nil {
		return nil, err
	}
	return s.baseline(ctx, tx, actor, proj, id)
}

// BaselineLocked è il blocco del piano dopo la baseline, con lo stesso linguaggio dei campi bloccati per
// fase (engine/fields_blocks.go): date e stime della baseline non si cambiano a mano, e il rimedio è
// una change request (approvata, il piano proposto diventa la baseline successiva).
func BaselineLocked(proj *engine.Element, number int) error {
	// Il catalogo degli errori richiede parametri eterogenei, diversi per ogni messaggio.
	return engine.InvalidParams("validation.projects.baseline_exists", "baseline",
		map[string]any{"number": number, "key": proj.Key, "remedy": "change_request"},
		"date e stime di %s sono fissate dalla baseline %d: per cambiarle serve una change request, che approvata diventa la baseline successiva",
		proj.Key, number)
}

// Baselines elenca le baseline del progetto, dalla più recente, senza le voci.
func (s *Service) Baselines(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]Baseline, error) {
	proj, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	ids, err := changesql.New(tx).Baselines(ctx, proj.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Baseline, 0, len(ids))
	for i, id := range ids {
		b, err := s.readBaseline(ctx, tx, actor, proj, id, false)
		if err != nil {
			return nil, err
		}
		b.Current = i == 0
		out = append(out, *b)
	}
	return out, nil
}

// GetBaseline restituisce una baseline con le sue voci.
func (s *Service) GetBaseline(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Baseline, error) {
	projectID, err := changesql.New(tx).BaselineProject(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	proj, err := s.Project(ctx, tx, actor, projectID)
	if err != nil {
		return nil, err
	}
	return s.baseline(ctx, tx, actor, proj, id)
}

func (s *Service) baseline(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, id string) (*Baseline, error) {
	b, err := s.readBaseline(ctx, tx, actor, proj, id, true)
	if err != nil {
		return nil, err
	}
	b.Current, err = changesql.New(tx).IsCurrent(ctx, changesql.IsCurrentParams{ProjectID: proj.ID, Number: int32(b.Number)})
	return b, err
}

// readBaseline legge la baseline con i limiti di visibilità dell'attore: le voci che non può
// leggere perdono titolo e fase, il budget compare solo a chi vede quello del progetto.
func (s *Service) readBaseline(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, id string, withItems bool) (*Baseline, error) {
	q := changesql.New(tx)
	row, err := q.GetBaseline(ctx, changesql.GetBaselineParams{BaselineID: id, ProjectID: proj.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	b := &Baseline{Note: row.Note, FromBudget: row.FromBudget, BaselineHead: core.BaselineHead{ID: row.ID, Number: int(row.Number), Start: gates.DateStr(row.StartDate), End: gates.DateStr(row.EndDate),
		CreatedAt: row.CreatedAt, CreatedBy: row.DisplayName}}
	r := s.Reader(actor)
	if row.ChangeRequestID != nil && row.Ref != nil {
		ref := &core.Ref{ID: *row.ChangeRequestID, Key: *row.Ref, Title: sqlval.Deref(row.Title)}
		if ok, err := r.Can(ctx, tx, *row.ChangeRequestID); err != nil {
			return nil, err
		} else if !ok {
			ref.Title = ""
		}
		b.ChangeRequest = ref
	}
	if row.Currency != nil {
		if ok, err := s.BudgetVisible(ctx, tx, actor, proj); err != nil {
			return nil, err
		} else if ok {
			b.Budget = &core.Budget{Currency: *row.Currency, ApprovedCents: row.ApprovedCents, ForecastCents: row.ForecastCents}
		}
	}
	if !withItems {
		return b, nil
	}
	items, err := q.BaselineItems(ctx, b.ID)
	if err != nil {
		return nil, err
	}
	b.Items = make([]core.BaselineItem, len(items))
	for i, item := range items {
		b.Items[i] = core.BaselineItem{ID: item.ItemID, Kind: item.Kind, Key: item.Key, Title: item.Title, PhaseID: item.PhaseID, Phase: item.PhaseName,
			Start: gates.DateStr(item.StartDate), End: gates.DateStr(item.EndDate), EffortDays: item.EstimateEffortDays}
		it := &b.Items[i]
		ok, err := r.Can(ctx, tx, it.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			it.Restricted, it.Title = true, ""
		}
	}
	return b, nil
}

// BudgetVisibleTo dice se l'attore vede il budget del progetto (lo usa lo status report).
func (s *Service) BudgetVisibleTo(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	return s.BudgetVisible(ctx, tx, actor, &engine.Element{ID: projectID})
}

// budgetRoles vedono il budget del progetto oltre a chi lo pianifica (projects.md §5): sponsor,
// business owner, PMO, program manager e responsabile operations. Il team e il contatto del
// fornitore no.
var budgetRoles = []string{"sponsor", "business_owner", "pmo", "program_manager", "operations_manager"}

// BudgetVisible: l'attore vede il budget del progetto se ha finance.read, se pianifica il progetto,
// se ha sul progetto (o sul suo programma) uno dei ruoli che lo vedono, oppure se legge una delle
// richieste confluite (lo stesso criterio dei totali della richiesta, che sono aggregati).
func (s *Service) BudgetVisible(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element) (bool, error) {
	ids, err := s.BudgetVisibleAmong(ctx, tx, actor, []string{proj.ID})
	return len(ids) > 0, err
}

// BudgetVisibleAmong restituisce i progetti dell'elenco di cui l'attore vede il budget, con le regole di BudgetVisible.
func (s *Service) BudgetVisibleAmong(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) ([]string, error) {
	if s.Budget == nil {
		return nil, nil
	}
	if actor.Has("finance.read") {
		return ids, nil
	}
	out, err := core.PlannedBy(ctx, tx, actor, ids)
	if err != nil {
		return nil, err
	}
	for _, more := range []func(context.Context, pgx.Tx, engine.Actor, []string) ([]string, error){budgetByRole, budgetByProgram, s.budgetByRequest} {
		left := core.Without(ids, out)
		if len(left) == 0 {
			break
		}
		found, err := more(ctx, tx, actor, left)
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
	}
	return out, nil
}

func budgetByRole(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) ([]string, error) {
	return engine.HasRoleAmong(ctx, tx, ids, actor.MemberID, budgetRoles)
}

func budgetByProgram(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) ([]string, error) {
	rows, err := changesql.New(tx).ProjectPrograms(ctx, ids)
	if err != nil {
		return nil, err
	}
	programs := make([]string, len(rows))
	for i, r := range rows {
		programs[i] = r.ProgramID
	}
	held, err := engine.HasRoleAmong(ctx, tx, programs, actor.MemberID, []string{"program_manager", "sponsor"})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range rows {
		if slices.Contains(held, r.ProgramID) {
			out = append(out, r.ProjectID)
		}
	}
	return out, nil
}

func (s *Service) budgetByRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) ([]string, error) {
	rows, err := changesql.New(tx).BudgetRequests(ctx, ids)
	if err != nil {
		return nil, err
	}
	requests := make([]string, len(rows))
	for i, r := range rows {
		requests[i] = r.RequestID
	}
	readable, err := s.Eng.CanReadMany(ctx, tx, actor, requests)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range rows {
		if readable[r.RequestID] && !slices.Contains(out, r.ProjectID) {
			out = append(out, r.ProjectID)
		}
	}
	return out, nil
}
