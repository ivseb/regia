package status

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/planning"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/calendar"
)

var ragRank = map[string]int{"green": 0, "amber": 1, "red": 2}

func worst(v ...string) string {
	out := "green"
	for _, x := range v {
		if ragRank[x] > ragRank[out] {
			out = x
		}
	}
	return out
}

// Round1 arrotonda a un decimale, come si mostrano le percentuali dei report.
func Round1(v float64) float64 { return math.Round(v*10) / 10 }

// snapshot raccoglie i dati della richiesta alla data asOf.
func (s *Service) snapshot(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, asOf time.Time) (*core.Snapshot, error) {
	if el.TypeKey == core.ProjectType {
		return s.projectSnapshot(ctx, tx, actor, el, asOf)
	}
	sn := &core.Snapshot{AsOf: core.Day(asOf), Phase: el.State, ReviewsLate: []core.LateReview{}, ImpactsBlocked: []core.BlockedImpact{}}
	// --- Tempi: il piano della richiesta (Gantt).
	plan, err := s.Plan.GetPlan(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	rq := plan.Request
	sn.Schedule = core.ScheduleData{Start: rq.Start, End: rq.End, DesiredDate: rq.DesiredDate, Deadline: rq.RegulatoryDeadline, Late: []core.TaskRef{}}
	fillScheduleProgress(sn, plan.Tasks, asOf)

	// --- Costi: i totali aggregati della richiesta ed earned value.
	tot, err := s.Fin.RequestTotals(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	sn.Cost = core.CostData{Currency: tot.Currency, ApprovedCents: tot.ApprovedCents, ActualCents: tot.ActualCents,
		CommittedCents: tot.CommittedCents, ForecastCents: tot.ForecastCents, ConsumptionPct: tot.ConsumptionPct}
	if sn.Cost.ConsumptionPct != nil {
		v := Round1(*sn.Cost.ConsumptionPct)
		sn.Cost.ConsumptionPct = &v
	}
	if err := fillEarnedValue(ctx, tx, el.ID, asOf, &sn.Cost); err != nil {
		return nil, err
	}

	// --- Valutazioni in ritardo (della richiesta e dei suoi impatti).
	if sn.ReviewsLate, err = lateReviews(ctx, tx, el.ID, asOf); err != nil {
		return nil, err
	}

	// --- Impatti bloccati: attendono un impatto in ritardo, hanno una valutazione
	// obbligatoria in ritardo o un esito negativo.
	if sn.ImpactsBlocked, err = blockedImpacts(ctx, tx, el.ID, asOf); err != nil {
		return nil, err
	}

	sn.Suggested = suggest(sn, asOf)
	return sn, nil
}

// projectSnapshot costruisce l'istantanea di un progetto con il fornitore di dati dedicato e ne normalizza le liste.
func (s *Service) projectSnapshot(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, asOf time.Time) (*core.Snapshot, error) {
	if s.ProjectSnapshot == nil {
		return nil, engine.ErrNotFound
	}
	sn, err := s.ProjectSnapshot(ctx, tx, actor, el, asOf)
	if err != nil {
		return nil, err
	}
	sn.AsOf, sn.Phase = core.Day(asOf), el.State
	if sn.ReviewsLate == nil {
		sn.ReviewsLate = []core.LateReview{}
	}
	if sn.ImpactsBlocked == nil {
		sn.ImpactsBlocked = []core.BlockedImpact{}
	}
	if sn.Schedule.Late == nil {
		sn.Schedule.Late = []core.TaskRef{}
	}
	sn.Suggested = suggestProject(sn, asOf)
	return sn, nil

}

// fillScheduleProgress conta gli impatti e calcola l'avanzamento pianificato e reale pesato sull'impegno.
func fillScheduleProgress(sn *core.Snapshot, tasks []planning.Task, asOf time.Time) {
	var plannedW, actualW, totalW float64
	for _, t := range tasks {
		if t.StateCategory == "cancelled" {
			continue
		}
		sn.Schedule.Tasks++
		done := t.StateCategory == "done"
		if done {
			sn.Schedule.TasksDone++
		}
		var st, en time.Time
		dated := t.Start != nil && t.End != nil
		if dated {
			sn.Schedule.TasksScheduled++
			st, _ = calendar.Parse(*t.Start)
			en, _ = calendar.Parse(*t.End)
		}
		w := 1.0
		if t.EffortDays != nil && *t.EffortDays > 0 {
			w = *t.EffortDays
		} else if dated {
			w = math.Max(float64(calendar.Workdays(st, en)), 1)
		}
		totalW += w
		if done {
			actualW += w
		}
		if dated {
			switch {
			case asOf.After(en):
				plannedW += w
				if !done {
					sn.Schedule.TasksLate++
					sn.Schedule.Late = append(sn.Schedule.Late, core.TaskRef{Key: t.Key, Application: t.Application, Team: t.Team, End: t.End})
				}
			case !asOf.Before(st):
				all := math.Max(float64(calendar.Workdays(st, en)), 1)
				plannedW += w * math.Min(float64(calendar.Workdays(st, asOf))/all, 1)
			}
		}
	}
	if totalW > 0 {
		p, a := Round1(plannedW*100/totalW), Round1(actualW*100/totalW)
		sn.Schedule.PlannedPct, sn.Schedule.ActualPct = &p, &a
	}
}

// suggest propone i semafori dai dati. Le soglie sono volutamente semplici e dette nei
// motivi: il PM vede perché e corregge.
func suggest(sn *core.Snapshot, asOf time.Time) core.Suggested {
	g := core.Suggested{Reasons: map[string][]string{}}
	add := func(dim, why string) { g.Reasons[dim] = append(g.Reasons[dim], why) }
	sc := sn.Schedule
	parse := func(p *string) *time.Time {
		if p == nil {
			return nil
		}
		t, err := calendar.Parse(*p)
		if err != nil {
			return nil
		}
		return &t
	}
	end, deadline, desired := parse(sc.End), parse(sc.Deadline), parse(sc.DesiredDate)

	g.Schedule = suggestSchedule(sc, end, deadline, desired, add)
	g.Cost = suggestCost(sn, add)
	g.Risk = suggestRisk(sn, g.Schedule, deadline, asOf, add)

	// Perimetro: non si deduce dai dati; resta da confermare.
	g.Scope = "green"
	add("scope", "nessun dato sul perimetro: da confermare")

	g.Overall = worst(g.Schedule, g.Cost, g.Risk, g.Scope)
	return g
}

// suggestSchedule propone il semaforo dei tempi da scostamento, scadenze e date mancanti.
func suggestSchedule(sc core.ScheduleData, end, deadline, desired *time.Time, add func(dim, why string)) string {
	sched := "green"
	gap := 0.0
	if sc.PlannedPct != nil && sc.ActualPct != nil {
		gap = *sc.PlannedPct - *sc.ActualPct
	}
	switch {
	case end != nil && deadline != nil && end.After(*deadline):
		sched = "red"
		add("schedule", fmt.Sprintf("la fine pianificata (%s) supera la scadenza normativa (%s)", It(*end), It(*deadline)))
	case gap > 25:
		sched = "red"
		add("schedule", fmt.Sprintf("avanzamento %.0f%% contro %.0f%% atteso", *sc.ActualPct, *sc.PlannedPct))
	}
	if sched != "red" {
		switch {
		case sc.TasksLate > 0:
			sched = "amber"
			add("schedule", fmt.Sprintf("%d %s oltre la fine pianificata", sc.TasksLate, plural(sc.TasksLate, "impatto", "impatti")))
		case gap > 10:
			sched = "amber"
			add("schedule", fmt.Sprintf("avanzamento %.0f%% contro %.0f%% atteso", *sc.ActualPct, *sc.PlannedPct))
		case end != nil && desired != nil && end.After(*desired):
			sched = "amber"
			add("schedule", fmt.Sprintf("la fine pianificata (%s) supera la data desiderata (%s)", It(*end), It(*desired)))
		case sc.Tasks > sc.TasksScheduled:
			sched = "amber"
			add("schedule", fmt.Sprintf("%d %s ancora senza date", sc.Tasks-sc.TasksScheduled, plural(sc.Tasks-sc.TasksScheduled, "impatto", "impatti")))
		}
	}
	return sched
}

// suggestRisk propone il semaforo dei rischi da valutazioni in ritardo, impatti bloccati e scadenza normativa.
func suggestRisk(sn *core.Snapshot, schedule string, deadline *time.Time, asOf time.Time, add func(dim, why string)) string {
	risk := "green"
	mandatoryLate := 0
	for _, r := range sn.ReviewsLate {
		if r.Mandatory {
			mandatoryLate++
		}
	}
	negative := 0
	for _, b := range sn.ImpactsBlocked {
		if strings.HasPrefix(b.Reason, "esito negativo") {
			negative++
		}
	}
	soon := deadline != nil && !deadline.After(asOf.AddDate(0, 0, 30))
	switch {
	case mandatoryLate > 0:
		risk = "red"
		add("risk", fmt.Sprintf("%d %s obbligatorie in ritardo", mandatoryLate, plural(mandatoryLate, "valutazione", "valutazioni")))
	case negative > 0:
		risk = "red"
		add("risk", fmt.Sprintf("%d %s con esito negativo", negative, plural(negative, "impatto", "impatti")))
	case soon && schedule != "green":
		risk = "red"
		add("risk", fmt.Sprintf("scadenza normativa vicina (%s) con i tempi non in linea", It(*deadline)))
	case len(sn.ReviewsLate) > 0:
		risk = "amber"
		add("risk", fmt.Sprintf("%d %s in ritardo", len(sn.ReviewsLate), plural(len(sn.ReviewsLate), "valutazione", "valutazioni")))
	case len(sn.ImpactsBlocked) > 0:
		risk = "amber"
		add("risk", fmt.Sprintf("%d %s bloccati", len(sn.ImpactsBlocked), plural(len(sn.ImpactsBlocked), "impatto", "impatti")))
	}
	if len(sn.ImpactsBlocked) > 0 && risk == "red" && mandatoryLate == 0 && negative == 0 {
		add("risk", fmt.Sprintf("%d %s bloccati", len(sn.ImpactsBlocked), plural(len(sn.ImpactsBlocked), "impatto", "impatti")))
	}
	return risk
}

// suggestCost propone il semaforo dei costi dagli aggregati e dall'earned value (richiesta e progetto).
func suggestCost(sn *core.Snapshot, add func(dim, why string)) string {
	if cost := suggestCostRed(sn.Cost, add); cost != "" {
		return cost
	}
	if cost := suggestCostAmber(sn.Cost, sn.Schedule, add); cost != "" {
		return cost
	}
	return "green"
}

// suggestCostRed riconosce gli scostamenti di costo gravi; stringa vuota se non ce ne sono.
func suggestCostRed(c core.CostData, add func(dim, why string)) string {
	switch {
	case c.CPI != nil && *c.CPI < 0.9:
		add("cost", fmt.Sprintf("CPI %.2f: si spende più del valore prodotto", *c.CPI))
	case c.ConsumptionPct != nil && *c.ConsumptionPct > 100:
		add("cost", fmt.Sprintf("consumo del budget al %.0f%%", *c.ConsumptionPct))
	case c.ApprovedCents != nil && *c.ApprovedCents > 0 && c.ActualCents+c.CommittedCents > *c.ApprovedCents:
		add("cost", fmt.Sprintf("speso e impegnato al %.0f%% del budget approvato", float64(c.ActualCents+c.CommittedCents)*100/float64(*c.ApprovedCents)))
	case c.ApprovedCents != nil && c.ForecastCents != nil && float64(*c.ForecastCents) > float64(*c.ApprovedCents)*1.1:
		add("cost", "la previsione a finire supera il budget di oltre il 10%")
	default:
		return ""
	}
	return "red"
}

// suggestCostAmber riconosce i segnali di attenzione sui costi, valutati solo se non c'è un rosso.
func suggestCostAmber(c core.CostData, sc core.ScheduleData, add func(dim, why string)) string {
	switch {
	case c.CPI != nil && *c.CPI < 0.97:
		add("cost", fmt.Sprintf("CPI %.2f", *c.CPI))
	case c.ApprovedCents == nil && c.ActualCents > 0:
		add("cost", "costi registrati senza un budget approvato")
	case c.ApprovedCents != nil && c.ForecastCents != nil && *c.ForecastCents > *c.ApprovedCents:
		add("cost", "la previsione a finire supera il budget")
	case c.ConsumptionPct != nil && sc.ActualPct != nil && *c.ConsumptionPct > 80 && *c.ConsumptionPct > *sc.ActualPct+15:
		add("cost", fmt.Sprintf("consumo del budget al %.0f%% con il %.0f%% del lavoro completato", *c.ConsumptionPct, *sc.ActualPct))
	default:
		return ""
	}
	return "amber"
}

// It scrive una data come GG/MM/AAAA nei testi precompilati.
func It(t time.Time) string { return t.Format("02/01/2006") }

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// prefillText scrive la bozza delle sezioni dai dati: il PM la corregge.
func (s *Service) prefillText(ctx context.Context, tx pgx.Tx, el *engine.Element, sn *core.Snapshot, from, to time.Time, freq string) (core.Sections, error) {
	if sn.Project != nil {
		return s.prefillProjectText(ctx, tx, el, sn, from, to, freq)
	}
	var sec core.Sections
	var b strings.Builder
	fmt.Fprintf(&b, "Fase «%s».", sn.Phase)
	if sn.Schedule.ActualPct != nil {
		fmt.Fprintf(&b, " Lavoro completato %.0f%% (atteso %.0f%%).", *sn.Schedule.ActualPct, *sn.Schedule.PlannedPct)
	}
	if sn.Cost.ConsumptionPct != nil {
		fmt.Fprintf(&b, " Consumo del budget %.0f%%.", *sn.Cost.ConsumptionPct)
	}
	sec.Summary = b.String()

	// Fatte nel periodo: impatti rilasciati e cambi di fase della richiesta.
	b.Reset()
	q := reportsql.New(tx)
	lines, err := q.RequestDoneLines(ctx, reportsql.RequestDoneLinesParams{RequestID: el.ID, FromAt: &from, ToAt: new(to.AddDate(0, 0, 1))})
	if err != nil {
		return sec, err
	}
	sec.Done = strings.Join(lines, "\n")

	// Prossime: impatti aperti che iniziano o finiscono nel prossimo periodo.
	next := core.AddPeriod(to, freq)
	if lines, err = q.RequestNextLines(ctx, reportsql.RequestNextLinesParams{RequestID: el.ID, FromAt: &to, ToAt: &next}); err != nil {
		return sec, err
	}
	sec.Next = strings.Join(lines, "\n")

	// Rischi e problemi: ciò che i dati segnalano.
	var risks []string
	for _, t := range sn.Schedule.Late {
		end := ""
		if t.End != nil {
			if d, err := calendar.Parse(*t.End); err == nil {
				end = " (fine prevista " + It(d) + ")"
			}
		}
		risks = append(risks, "- "+t.Key+" "+t.Application+": in ritardo"+end)
	}
	for _, r := range sn.ReviewsLate {
		risks = append(risks, fmt.Sprintf("- valutazione %s (%s) in ritardo di %d giorni lavorativi", r.Key, r.Team, r.LateDays))
	}
	for _, b := range sn.ImpactsBlocked {
		risks = append(risks, "- "+b.Key+" "+b.Application+": "+b.Reason)
	}
	sort.Strings(risks)
	sec.Risks = strings.Join(risks, "\n")
	return sec, nil
}
