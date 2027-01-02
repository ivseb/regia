package oversight

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/oversightsql"
)

// timesMonths è il periodo su cui si misurano i tempi.
const timesMonths = 3

// answers raccoglie le risposte di un team, o di chi compila.
type answers struct {
	days, limits []int
	types        map[string]int
	inTime       int
}

func (a *answers) add(typeKey string, days, limit int, late bool) {
	if a.types == nil {
		a.types = map[string]int{}
	}
	a.types[typeKey]++
	a.days = append(a.days, max(0, days))
	if limit > 0 {
		a.limits = append(a.limits, limit)
	}
	if !late {
		a.inTime++
	}
}

func (a *answers) row(team string) TeamTime {
	t := TeamTime{Team: team, Median: median(a.days), Answers: len(a.days), InTime: a.inTime}
	if len(a.limits) > 0 {
		t.Limit = median(a.limits)
	}
	for _, k := range slices.Sorted(maps.Keys(a.types)) {
		if t.Type == "" || a.types[k] > a.types[t.Type] {
			t.Type = k
		}
	}
	return t
}

// OversightTimes misura quanto ci mettono i team a rispondere e quanto restano i progetti in ogni fase, negli ultimi mesi.
// Solo team e fasi: nessun nome di persona.
func (s *Service) OversightTimes(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Times, error) {
	if !Allowed(actor) {
		return nil, engine.ErrForbidden
	}
	now := time.Now()
	c, since := newClock(ctx, tx, now), now.AddDate(0, -timesMonths, 0)
	out := &Times{Months: timesMonths, Teams: []TeamTime{}, Phases: []PhaseTime{}}
	var err error
	if out.Teams, err = teamTimes(ctx, tx, c, since); err != nil {
		return nil, err
	}
	out.Phases, err = s.phaseTimes(ctx, tx, actor, c, since)
	return out, err
}

// teamTimes misura le risposte dei team e, in ultima riga, i questionari compilati.
func teamTimes(ctx context.Context, tx pgx.Tx, c clock, since time.Time) ([]TeamTime, error) {
	q := oversightsql.New(tx)
	answered, err := q.AnsweredReviews(ctx, since)
	if err != nil {
		return nil, err
	}
	compiled, err := q.CompiledReviews(ctx, since)
	if err != nil {
		return nil, err
	}
	teams := map[string]*answers{}
	for _, x := range answered {
		if x.Team == "" || x.SubmittedAt == nil || x.DecidedAt == nil {
			continue
		}
		if teams[x.Team] == nil {
			teams[x.Team] = &answers{}
		}
		late := x.DueOn != nil && c.between(*x.DueOn, *x.DecidedAt) > 0
		teams[x.Team].add(x.TypeKey, c.between(*x.SubmittedAt, *x.DecidedAt)-int(x.PausedDays), int(x.SlaDays), late)
	}
	out := make([]TeamTime, 0, len(teams)+1)
	for name, a := range teams {
		out = append(out, a.row(name))
	}
	slices.SortFunc(out, func(a, b TeamTime) int { return cmp.Or(b.Median-a.Median, cmp.Compare(a.Team, b.Team)) })
	var own answers
	for _, x := range compiled {
		if x.SubmittedAt == nil {
			continue
		}
		limit := 0
		if x.CompileDays != nil {
			limit = int(*x.CompileDays)
		}
		own.add(x.TypeKey, c.between(x.CreatedAt, *x.SubmittedAt), limit, x.CompileDueOn != nil && c.between(*x.CompileDueOn, *x.SubmittedAt) > 0)
	}
	if len(own.days) > 0 {
		t := own.row("")
		t.Coordinator = true
		out = append(out, t)
	}
	return out, nil
}

// phaseKey è una fase di un processo; senza processo vale il solo nome.
type phaseKey struct{ process, phase string }

// phaseTimes misura le permanenze concluse nel periodo e i progetti che adesso sono oltre il massimo. Il massimo è quello
// della versione più recente con cui lavora almeno un progetto.
func (s *Service) phaseTimes(ctx context.Context, tx pgx.Tx, actor engine.Actor, c clock, since time.Time) ([]PhaseTime, error) {
	q := oversightsql.New(tx)
	projects, err := q.TimedProjects(ctx, oversightsql.TimedProjectsParams{TypeKey: core.TypeProject, Since: since})
	if err != nil {
		return nil, err
	}
	ids, versions := make([]string, 0, len(projects)), []string{}
	for _, p := range projects {
		ids = append(ids, p.ID)
		if p.ProcessVersionID != nil && !slices.Contains(versions, *p.ProcessVersionID) {
			versions = append(versions, *p.ProcessVersionID)
		}
	}
	defs, err := q.ProcessPhases(ctx, versions)
	if err != nil {
		return nil, err
	}
	readable, err := s.Eng.CanReadMany(ctx, tx, actor, ids)
	if err != nil {
		return nil, err
	}
	passages, err := q.Passages(ctx, ids)
	if err != nil {
		return nil, err
	}
	moves := map[string][]oversightsql.PassagesRow{}
	for _, p := range passages {
		moves[p.ProjectID] = append(moves[p.ProjectID], p)
	}
	t := newPhaseTable(defs)
	for _, p := range projects {
		t.measure(c, p, moves[p.ID], since, readable[p.ID])
	}
	// Una fase senza massimo da cui nessuno è ancora uscito non ha niente da dire.
	return slices.DeleteFunc(t.rows, func(x PhaseTime) bool { return x.Median == nil && x.MaxDays == 0 }), nil
}

// phaseTable è la tabella delle fasi mentre si riempie.
type phaseTable struct {
	rows    []PhaseTime
	index   map[phaseKey]int
	process map[string]string // versione → processo
	stays   map[int][]int
}

func newPhaseTable(defs []oversightsql.ProcessPhasesRow) *phaseTable {
	t := &phaseTable{rows: []PhaseTime{}, index: map[phaseKey]int{}, process: map[string]string{}, stays: map[int][]int{}}
	latest, several := map[string]int32{}, map[string]bool{}
	for _, d := range defs {
		t.process[d.VersionID] = d.ProcessID
		latest[d.ProcessID], several[d.ProcessID] = max(latest[d.ProcessID], d.Number), true
	}
	for _, d := range defs {
		if d.Number != latest[d.ProcessID] {
			continue
		}
		row := PhaseTime{Phase: d.Phase, MaxDays: int(d.MaxDays), Over: []string{}}
		if len(several) > 1 {
			row.Process = d.Process
		}
		t.index[phaseKey{d.ProcessID, strings.ToLower(d.Phase)}] = len(t.rows)
		t.rows = append(t.rows, row)
	}
	return t
}

// measure aggiunge un progetto: le fasi lasciate nel periodo e quella in cui è adesso, se è oltre il massimo.
func (t *phaseTable) measure(c clock, p oversightsql.TimedProjectsRow, moves []oversightsql.PassagesRow, since time.Time, readable bool) {
	process := ""
	if p.ProcessVersionID != nil {
		process = t.process[*p.ProcessVersionID]
	}
	at := func(phase string) int {
		if i, ok := t.index[phaseKey{process, strings.ToLower(phase)}]; ok {
			return i
		}
		return -1
	}
	entered := p.CreatedAt
	for _, m := range moves {
		if i := at(m.FromPhase); i >= 0 && !m.CreatedAt.Before(since) {
			t.stays[i] = append(t.stays[i], c.between(entered, m.CreatedAt))
			mid := median(t.stays[i])
			t.rows[i].Median = &mid
		}
		entered = m.CreatedAt
	}
	if i := at(p.State); i >= 0 && p.Open && readable && t.rows[i].MaxDays > 0 && c.since(entered) > t.rows[i].MaxDays {
		t.rows[i].Over = append(t.rows[i].Over, p.Title)
	}
}

// median è il valore di mezzo, arrotondato al giorno intero.
func median(days []int) int {
	if len(days) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(days))
	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid]
	}
	return (s[mid-1] + s[mid] + 1) / 2
}
