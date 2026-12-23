package charts

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/reportsql"
)

// Chart calcola un grafico sulle richieste aperte che la persona può aprire.
func (s *Service) Chart(ctx context.Context, tx pgx.Tx, actor engine.Actor, spec Spec) (*Data, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	c, err := s.Clock(ctx, tx)
	if err != nil {
		return nil, err
	}
	q := reportsql.New(tx)
	ids, err := q.OpenRequestIDs(ctx)
	if err != nil {
		return nil, err
	}
	if ids, err = s.Eng.VisibleElementIDs(ctx, tx, actor, ids); err != nil {
		return nil, err
	}
	rows, err := q.ChartRequests(ctx, reportsql.ChartRequestsParams{Timezone: c.Loc.String(), WithTeams: spec.By == ByTeam, Ids: ids})
	if err != nil {
		return nil, err
	}
	var phases []string
	if spec.By == ByPhase {
		t, err := engine.LoadType(ctx, tx, core.RequestType)
		if err != nil {
			return nil, err
		}
		for _, st := range t.States {
			phases = append(phases, st.Name)
		}
	}
	return summarize(rows, spec, phases, c.Today), nil
}

// tally somma le voci di un gruppo.
type tally struct {
	label        string
	count, cents int64
	days         int64
}

func (t *tally) add(r reportsql.ChartRequestsRow) {
	t.count++
	t.cents += r.BudgetCents
	t.days += int64(r.AgeDays)
}

func (t *tally) value(measure string) float64 {
	switch {
	case measure == MeasureBudget:
		return float64(t.cents)
	case measure == MeasureAge && t.count > 0:
		return math.Round(float64(t.days) / float64(t.count))
	case measure == MeasureAge:
		return 0
	}
	return float64(t.count)
}

// groupOf dice in quale gruppo cade una riga; i mesi troppo vecchi stanno insieme.
func groupOf(r reportsql.ChartRequestsRow, by, firstMonth string) (key, label string) {
	switch by {
	case ByPhase:
		return r.Phase, r.Phase
	case ByTeam:
		return r.TeamID, r.TeamName
	case ByUnit:
		return r.UnitID, r.UnitName
	}
	if r.Month < firstMonth {
		return EarlierMonths, ""
	}
	return r.Month, ""
}

// summarize raggruppa le righe già limitate a ciò che la persona vede. Una richiesta che tocca più team
// ha più righe: conta in ognuno dei suoi team e una volta sola nel totale.
func summarize(rows []reportsql.ChartRequestsRow, spec Spec, phases []string, today time.Time) *Data {
	d := &Data{Groups: []Group{}, Items: []Item{}, Filters: unitOptions(rows)}
	groups := map[string]*tally{}
	total := &tally{}
	seen, listed := map[string]bool{}, map[string]bool{}
	first := MonthStart(today)
	for _, r := range rows {
		if spec.Filter != "" && r.UnitID != spec.Filter {
			continue
		}
		key, label := groupOf(r, spec.By, first)
		g := groups[key]
		if g == nil {
			g = &tally{label: label}
			groups[key] = g
		}
		g.add(r)
		if seen[r.ID] {
			d.Overlap = true
		} else {
			seen[r.ID] = true
			total.add(r)
		}
		if (!spec.Picked || key == spec.Pick) && !listed[r.ID] {
			listed[r.ID] = true
			d.Items = append(d.Items, itemOf(r, spec))
		}
	}
	d.Total, d.Count, d.ItemCount = total.value(spec.Measure), int(total.count), len(d.Items)
	for key, g := range groups {
		d.Groups = append(d.Groups, Group{Key: key, Label: g.label, Value: g.value(spec.Measure), Count: int(g.count)})
	}
	d.Groups = sortGroups(d.Groups, spec.By, phases, today)
	slices.SortStableFunc(d.Items, func(a, b Item) int { return cmp.Compare(b.Value, a.Value) })
	d.Items = d.Items[:min(len(d.Items), MaxItems)]
	return d
}

// itemOf è la richiesta nell'elenco: il valore è il suo budget o da quanti giorni è aperta; la nota dice
// la fase, o l'unità quando si raggruppa già per fase.
func itemOf(r reportsql.ChartRequestsRow, spec Spec) Item {
	it := Item{ID: r.ID, Ref: r.Ref, Title: r.Title, Note: r.Phase, Value: float64(r.AgeDays)}
	if spec.By == ByPhase {
		it.Note = r.UnitName
	}
	if spec.Measure == MeasureBudget {
		it.Value = float64(r.BudgetCents)
	}
	return it
}

// unitOptions sono le unità che hanno richieste aperte, per nome: le sole scelte utili del filtro.
func unitOptions(rows []reportsql.ChartRequestsRow) []Option {
	out := []Option{}
	seen := map[string]bool{"": true}
	for _, r := range rows {
		if !seen[r.UnitID] {
			seen[r.UnitID] = true
			out = append(out, Option{Key: r.UnitID, Label: r.UnitName})
		}
	}
	slices.SortFunc(out, func(a, b Option) int { return cmp.Compare(a.Label, b.Label) })
	return out
}

// sortGroups mette le fasi nell'ordine del processo, i mesi nel tempo e il resto dal valore più alto.
func sortGroups(groups []Group, by string, phases []string, today time.Time) []Group {
	switch by {
	case ByMonth:
		return FillMonths(groups, today)
	case ByPhase:
		pos := func(g Group) int {
			if i := slices.Index(phases, g.Key); i >= 0 {
				return i
			}
			return len(phases)
		}
		slices.SortFunc(groups, func(a, b Group) int { return cmp.Or(pos(a)-pos(b), cmp.Compare(a.Label, b.Label)) })
		return groups
	}
	slices.SortFunc(groups, func(a, b Group) int { return cmp.Or(cmp.Compare(b.Value, a.Value), cmp.Compare(a.Label, b.Label)) })
	return groups
}
