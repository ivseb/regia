package oversight

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/oversightsql"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// point è l'ultima fotografia presa: quando, e come stava ogni progetto.
type point struct {
	taken  time.Time
	states map[string]string
}

func latestPoint(ctx context.Context, tx pgx.Tx) (point, error) {
	row, err := oversightsql.New(tx).LatestPoint(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return point{}, nil
	}
	if err != nil {
		return point{}, err
	}
	p := point{taken: row.TakenAt, states: map[string]string{}}
	return p, json.Unmarshal(row.States, &p.states)
}

// Oversight compone il governo dei progetti aperti che la persona può leggere.
func (s *Service) Oversight(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Overview, error) {
	if !Allowed(actor) {
		return nil, engine.ErrForbidden
	}
	records, err := s.openRecords(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	pt, err := latestPoint(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &Overview{Projects: []Project{}, Waits: []Wait{}, Skips: []Skip{}, Missing: []Missing{}, CanAct: mayAct(actor), CanMark: mayMark(actor)}
	if !pt.taken.IsZero() {
		since := pt.taken.Format(time.RFC3339)
		out.Since = &since
	}
	c := newClock(ctx, tx, time.Now())
	for _, r := range records {
		steps, waits := r.steps(c), r.waits(c)
		out.Projects = append(out.Projects, r.project(c, pt, steps, waits))
		out.Waits = append(out.Waits, waits...)
		out.Missing = append(out.Missing, r.missing(steps)...)
	}
	sortOverview(out)
	if err := markReminded(ctx, tx, out.Waits, records); err != nil {
		return nil, err
	}
	out.Skips, err = skips(ctx, tx, records)
	return out, err
}

// openRecords legge i progetti aperti.
func (s *Service) openRecords(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]*record, error) {
	hidden, err := s.Eng.HiddenSpaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if hidden == nil {
		hidden = []string{}
	}
	size := int64(maxProjects)
	rows, err := projectsql.New(tx).ListIDs(ctx, projectsql.ListIDsParams{Hidden: hidden, PageSize: &size})
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	return s.load(ctx, tx, actor, ids)
}

// project riassume un progetto.
func (r *record) project(c clock, pt point, steps []placed, waits []Wait) Project {
	p := Project{ID: r.el.ID, Key: r.el.Key, Title: r.el.Title, Coordinators: r.coordinators(), Departments: r.units, Phase: r.el.State, Counts: count(steps)}
	if p.Departments == nil {
		p.Departments = []Named{}
	}
	p.Days, _ = r.stayNow(c)
	if r.at >= 0 {
		p.MaxDays = r.phases[r.at].MaxDays
	}
	p.State, p.Reasons = r.judge(c, steps, waits)
	p.Change = change(pt, r.el.ID, r.el, p.State)
	if p.State == Regular {
		p.Next = r.upcoming(waits)
	}
	return p
}

// missing sono i passi dovuti che nessuno ha fatto. Le risposte e le decisioni attese stanno fra le attese.
func (r *record) missing(steps []placed) []Missing {
	var out []Missing
	for _, s := range steps {
		if s.Status == Missed && slices.Contains([]string{"gate", "document", "report", "role"}, s.Kind) {
			out = append(out, Missing{ProjectID: r.el.ID, Step: s.Step})
		}
	}
	return out
}

// sortOverview mette per primi i progetti e le attese più urgenti.
func sortOverview(o *Overview) {
	slices.SortStableFunc(o.Projects, func(a, b Project) int {
		return cmp.Or(severity[b.State]-severity[a.State], (b.Days-b.MaxDays)*min(b.MaxDays, 1)-(a.Days-a.MaxDays)*min(a.MaxDays, 1), cmp.Compare(a.Title, b.Title))
	})
	slices.SortStableFunc(o.Waits, func(a, b Wait) int {
		return cmp.Or(b.Late-a.Late, b.Days-a.Days, cmp.Compare(a.What, b.What))
	})
}

// skips sono i passi saltati con un motivo: passaggi fatti con qualcosa di aperto, approvazioni del piano tolte e interventi
// d'ufficio, dal più recente, con chi li ha già riletti.
func skips(ctx context.Context, tx pgx.Tx, records []*record) ([]Skip, error) {
	out, ids := []Skip{}, make([]string, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.el.ID)
		for _, p := range r.passages {
			if p.Forced {
				out = append(out, Skip{Kind: "passage", ID: strconv.FormatInt(p.ID, 10), ProjectID: r.el.ID, What: p.ToPhase, Detail: p.OpenChecks, Date: p.CreatedAt.Format(time.RFC3339), Who: p.Who, Reason: p.Comment})
			}
		}
		for _, g := range r.gates {
			if g.Waiver != "" {
				k := Skip{Kind: "waiver", ID: g.ID, ProjectID: r.el.ID, What: g.Name, Detail: []string{}, Who: g.RequestedBy, Reason: g.Waiver}
				if g.RequestedAt != nil {
					k.Date = g.RequestedAt.Format(time.RFC3339)
				}
				out = append(out, k)
			}
		}
	}
	q := oversightsql.New(tx)
	rows, err := q.ByAdmin(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, x := range rows {
		out = append(out, Skip{Kind: "by_admin", ID: x.ID, ProjectID: x.ProjectID, What: x.Action, Detail: []string{x.Title}, Date: x.CreatedAt.Format(time.RFC3339), Who: x.Who, Reason: x.Reason})
	}
	reads, err := q.Reads(ctx)
	if err != nil {
		return nil, err
	}
	at := map[[2]string]string{}
	for _, x := range reads {
		at[[2]string{x.Kind, x.ItemID}] = x.ReadAt.Format(time.RFC3339)
	}
	for i := range out {
		if when, ok := at[[2]string{out[i].Kind, out[i].ID}]; ok {
			out[i].ReadAt = &when
		}
	}
	slices.SortStableFunc(out, func(a, b Skip) int { return cmp.Compare(b.Date, a.Date) })
	return out, nil
}

// FollowedPath è il percorso seguito da un progetto, fase per fase, dall'ultima.
func (s *Service) FollowedPath(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Path, error) {
	if !Allowed(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	records, err := s.load(ctx, tx, actor, []string{el.ID})
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, engine.ErrNotFound
	}
	r := records[0]
	steps := r.steps(newClock(ctx, tx, time.Now()))
	return &Path{ID: el.ID, Key: el.Key, Title: el.Title, Counts: count(steps), Groups: r.groups(steps)}, nil
}

// groups raccoglie i passi per fase, dall'ultima alla prima, poi quelli del piano.
func (r *record) groups(steps []placed) []StepGroup {
	out := []StepGroup{}
	pick := func(g StepGroup, in func(placed) bool) {
		for _, s := range steps {
			if in(s) {
				if s.Late == 0 {
					s.People = nil
				}
				g.Steps = append(g.Steps, s.Step)
			}
		}
		if len(g.Steps) > 0 {
			out = append(out, g)
		}
	}
	for i := len(r.phases) - 1; i >= 0; i-- {
		pick(StepGroup{Kind: groupPhase, Name: r.phases[i].Name, Current: i == r.at}, func(s placed) bool { return s.group == groupPhase && s.phase == i })
	}
	pick(StepGroup{Kind: groupPhase, Name: r.el.State, Current: true}, func(s placed) bool { return s.group == groupPhase && s.phase < 0 })
	pick(StepGroup{Kind: groupPlan}, func(s placed) bool { return s.group == groupPlan })
	pick(StepGroup{Kind: groupDocuments}, func(s placed) bool { return s.group == groupDocuments })
	return out
}

// TakeOversightPoint fotografa lo stato dei progetti: da qui si conta che cosa è cambiato.
func (s *Service) TakeOversightPoint(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	if !mayMark(actor) {
		return engine.ErrForbidden
	}
	o, err := s.Oversight(ctx, tx, actor)
	if err != nil {
		return err
	}
	states := make(map[string]string, len(o.Projects))
	for _, p := range o.Projects {
		states[p.ID] = p.State
	}
	raw, err := json.Marshal(states)
	if err != nil {
		return err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "projects.oversight.point", EntityType: core.TypeProject, EntityID: "",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, pointAudit{Projects: len(states)}); err != nil {
		return err
	}
	q := oversightsql.New(tx)
	if err := q.InsertPoint(ctx, oversightsql.InsertPointParams{MemberID: sqlval.OptionalString(actor.MemberID), States: raw}); err != nil {
		return err
	}
	return q.PrunePoints(ctx)
}

// MarkSkipRead segna che chi governa ha riletto un passo saltato; la voce dev'essere fra quelle che vede.
func (s *Service) MarkSkipRead(ctx context.Context, tx pgx.Tx, actor engine.Actor, kind, id string) error {
	if !mayAct(actor) {
		return engine.ErrForbidden
	}
	records, err := s.openRecords(ctx, tx, actor)
	if err != nil {
		return err
	}
	list, err := skips(ctx, tx, records)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(k Skip) bool { return k.Kind == kind && k.ID == id })
	if i < 0 {
		return engine.ErrNotFound
	}
	if list[i].ReadAt != nil {
		return nil
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "projects.oversight.read", EntityType: core.TypeProject, EntityID: list[i].ProjectID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, readAudit{Kind: kind, Item: id}); err != nil {
		return err
	}
	_, err = oversightsql.New(tx).MarkRead(ctx, oversightsql.MarkReadParams{Kind: kind, ItemID: id, MemberID: sqlval.OptionalString(actor.MemberID)})
	return err
}

type pointAudit struct {
	Projects int `json:"projects"`
}

type readAudit struct {
	Kind string `json:"kind"`
	Item string `json:"item"`
}
