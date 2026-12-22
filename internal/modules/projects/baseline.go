package projects

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// Baseline del piano.
//
// Una baseline è una fotografia immutabile del piano: date e stima di ogni voce, inviluppo del
// progetto e budget delle richieste confluite. Le tabelle non si modificano né si cancellano
// (un trigger lo impedisce); la baseline in vigore è quella con il numero più alto. La prima la
// fissa chi pianifica il progetto, le successive nascono solo da una change request approvata.

// BaselineItem è una voce come era nella baseline.
type BaselineItem struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Key        string   `json:"key"`
	Title      string   `json:"title"`
	PhaseID    *string  `json:"phase_id"`
	Phase      *string  `json:"phase"`
	Start      *string  `json:"start"`
	End        *string  `json:"end"`
	EffortDays *float64 `json:"estimate_effort_days"`
	Restricted bool     `json:"restricted,omitempty"`
}

// Baseline è una versione del piano.
type Baseline struct {
	BaselineHead
	Note          string `json:"note"`
	ChangeRequest *Ref   `json:"change_request"`
	// Budget: nil se l'attore non vede il budget del progetto.
	Budget *Budget        `json:"budget"`
	Items  []BaselineItem `json:"items,omitempty"`
	// Current: è la baseline in vigore.
	Current bool `json:"current"`
}

// Snapshot è il contenuto di una baseline (o del piano proposto da una change request).
type Snapshot struct {
	Start  *string        `json:"start"`
	End    *string        `json:"end"`
	Budget *Budget        `json:"budget"`
	Items  []BaselineItem `json:"items"`
}

// SnapshotOf fotografa il piano già caricato (senza limiti di visibilità: la baseline è del
// progetto, non di chi la fissa). Le voci annullate non entrano.
func SnapshotOf(p *Plan) Snapshot {
	sn := Snapshot{Items: []BaselineItem{}}
	phases := map[string]string{}
	for _, ph := range p.Phases {
		phases[ph.ID] = ph.Name
	}
	for _, it := range p.Items {
		if it.StateCategory == "cancelled" {
			continue
		}
		bi := BaselineItem{ID: it.ID, Kind: it.Kind, Key: it.Key, Title: it.Title, PhaseID: it.PhaseID, Start: it.Start, End: it.End, EffortDays: it.EffortDays}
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
func (s *Service) BudgetSnapshot(ctx context.Context, tx pgx.Tx, p *Plan) (*Budget, error) {
	if s.Budget == nil {
		return nil, nil
	}
	ids := make([]string, len(p.Project.Requests))
	for i, r := range p.Project.Requests {
		ids[i] = r.ID
	}
	b, err := s.Budget(ctx, tx, engine.Actor{Permissions: []string{"*"}}, p.Project.ID, ids)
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
	return id, int(number), audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.baseline", EntityType: TypeProject, EntityID: projectID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// loadBaseline legge la baseline in vigore del piano e le date delle voci in baseline.
func loadBaseline(ctx context.Context, tx pgx.Tx, p *Plan) error {
	q := changesql.New(tx)
	row, err := q.CurrentBaseline(ctx, p.Project.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	b := &BaselineHead{ID: row.ID, Number: int(row.Number), Start: DateStr(row.StartDate), End: DateStr(row.EndDate),
		CreatedAt: row.CreatedAt, CreatedBy: row.DisplayName}
	if row.Currency != nil {
		b.Budget = &Budget{Currency: *row.Currency, ApprovedCents: row.ApprovedCents, ForecastCents: row.ForecastCents}
	}
	p.Baseline = b
	rows, err := q.BaselineDates(ctx, b.ID)
	if err != nil {
		return err
	}
	type bd struct{ s, e *string }
	dates := map[string]bd{}
	for _, item := range rows {
		dates[item.ItemID] = bd{DateStr(item.StartDate), DateStr(item.EndDate)}
		if item.Kind == TypeWorkPackage || item.Kind == TypeMilestone {
			b.Scope = append(b.Scope, BaselineItem{ID: item.ItemID, Kind: item.Kind, Key: item.Key, Title: item.Title, End: DateStr(item.EndDate)})
		}
	}
	for i := range p.Items {
		it := &p.Items[i]
		if d, ok := dates[it.ID]; ok {
			it.InBaseline, it.BaselineStart, it.BaselineEnd = true, d.s, d.e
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

// computeItemVariance: scostamento della fine di ogni voce dalla baseline.
func computeItemVariance(p *Plan) {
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
	b := &Baseline{Note: row.Note, BaselineHead: BaselineHead{ID: row.ID, Number: int(row.Number), Start: DateStr(row.StartDate), End: DateStr(row.EndDate),
		CreatedAt: row.CreatedAt, CreatedBy: row.DisplayName}}
	r := s.Reader(actor)
	if row.ChangeRequestID != nil && row.Ref != nil {
		ref := &Ref{ID: *row.ChangeRequestID, Key: *row.Ref, Title: sqlval.Deref(row.Title)}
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
			b.Budget = &Budget{Currency: *row.Currency, ApprovedCents: row.ApprovedCents, ForecastCents: row.ForecastCents}
		}
	}
	if !withItems {
		return b, nil
	}
	items, err := q.BaselineItems(ctx, b.ID)
	if err != nil {
		return nil, err
	}
	b.Items = make([]BaselineItem, len(items))
	for i, item := range items {
		b.Items[i] = BaselineItem{ID: item.ItemID, Kind: item.Kind, Key: item.Key, Title: item.Title, PhaseID: item.PhaseID, Phase: item.PhaseName,
			Start: DateStr(item.StartDate), End: DateStr(item.EndDate), EffortDays: item.EstimateEffortDays}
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
	if s.Budget == nil {
		return false, nil
	}
	if actor.Has("finance.read") {
		return true, nil
	}
	if ok, err := CanPlan(ctx, tx, actor, proj.ID); err != nil || ok {
		return ok, err
	}
	if ok, err := engine.HasRole(ctx, tx, proj.ID, actor.MemberID, budgetRoles); err != nil || ok {
		return ok, err
	}
	q := changesql.New(tx)
	programID, err := q.ProjectProgram(ctx, proj.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	if programID != nil {
		if ok, err := engine.HasRole(ctx, tx, *programID, actor.MemberID, []string{"program_manager", "sponsor"}); err != nil || ok {
			return ok, err
		}
	}
	ids, err := q.ProjectRequests(ctx, proj.ID)
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		if ok, err := s.Eng.CanRead(ctx, tx, actor, id); err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}
