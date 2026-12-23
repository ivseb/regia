package posture

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connect"
	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/platform/sqlval"
)

// SecurityPosture compone la sintesi della sicurezza per il filtro.
func (s *Service) SecurityPosture(ctx context.Context, tx pgx.Tx, actor engine.Actor, f Filter) (*Overview, error) {
	if f.Days <= 0 || f.Days > maxDays {
		f.Days = defaultDays
	}
	all, err := s.load(ctx, tx, actor, f)
	if err != nil {
		return nil, err
	}
	leads, err := posturesql.New(tx).LeadsTeams(ctx, sqlval.OptionalString(actor.MemberID))
	if err != nil {
		return nil, err
	}
	out := &Overview{At: s.NowUTC(), Days: f.Days, Total: len(all), Secures: secures(actor), Leads: leads, Silent: []Silent{}, Deadlines: []Deadline{}, Mine: []Application{}}
	out.AreaOptions, out.SupplierOptions = options(all)
	kept := make([]Application, 0, len(all))
	for _, a := range all {
		if a.Important {
			out.Important++
		}
		if !a.rated {
			out.Unrated++
		}
		if f.keep(a) {
			kept = append(kept, a)
		}
	}
	out.Applications = len(kept)
	g, err := s.wholeGraph(ctx, tx, actor, f, all)
	if err != nil {
		return nil, err
	}
	inScope := newScope(kept)
	out.Reach = g.solve(func(a *ReachApp) bool { return inScope.byID[a.Application.ID] != nil }).Counts
	b := &builder{s: s, q: posturesql.New(tx), tx: tx, actor: actor, f: f, sc: inScope, out: out, now: out.At}
	for _, step := range []func(context.Context) error{b.asks, b.exploited, b.installs, b.waivers, b.closures, b.coverage, b.trend, b.decided, b.silent, b.deadlines} {
		if err := step(ctx); err != nil {
			return nil, err
		}
	}
	b.areas()
	return out, nil
}

// builder tiene ciò che i passi della sintesi condividono.
type builder struct {
	s     *Service
	q     *posturesql.Queries
	tx    pgx.Tx
	actor engine.Actor
	f     Filter
	sc    *scope
	out   *Overview
	now   time.Time

	byKey   map[askKey]*Ask
	perArea map[string]*AreaRow
}

func (b *builder) since() time.Time { return b.now.AddDate(0, 0, -b.f.Days) }

func (b *builder) exploited(ctx context.Context) error {
	rows, err := b.q.ExploitedProblems(ctx, b.sc.ids)
	if err != nil {
		return err
	}
	b.out.Exploited = []Exploited{}
	at := map[string]int{}
	for _, r := range rows {
		i, ok := at[r.ApplicationID]
		if !ok {
			i = len(b.out.Exploited)
			at[r.ApplicationID] = i
			b.out.Exploited = append(b.out.Exploited, Exploited{Application: *b.sc.byID[r.ApplicationID], Problems: []Problem{},
				Ask: b.byKey[askKey{AskExploited, r.ApplicationID}]})
		}
		e := &b.out.Exploited[i]
		p := Problem{CVE: r.Cve, Package: r.Package, Summary: r.Summary, FixedIn: r.FixedIn, FirstSeen: moment(r.FirstSeen), DueAt: moment(r.DueAt),
			Findings: r.FindingIds, Services: r.Services, Waiver: r.PendingException, Ransomware: r.Ransomware}
		e.Problems = append(e.Problems, p)
		if p.DueAt != nil && (e.DueAt == nil || p.DueAt.Before(*e.DueAt)) {
			e.DueAt = p.DueAt
			e.Late = p.DueAt.Before(b.now)
		}
	}
	// Prima ciò che è raggiungibile da Internet, poi la scadenza più vicina.
	slices.SortStableFunc(b.out.Exploited, func(x, y Exploited) int {
		if x.Application.Exposed != y.Application.Exposed {
			if x.Application.Exposed {
				return -1
			}
			return 1
		}
		return compareDue(x.DueAt, y.DueAt)
	})
	before, err := b.q.ExploitedBefore(ctx, posturesql.ExploitedBeforeParams{Ids: b.sc.ids, At: stamp(b.since())})
	b.out.ExploitedBefore = int(before)
	return err
}

func compareDue(x, y *time.Time) int {
	switch {
	case x == nil && y == nil:
		return 0
	case x == nil:
		return 1
	case y == nil:
		return -1
	}
	return x.Compare(*y)
}

func (b *builder) installs(ctx context.Context) error {
	active, err := b.q.ProductionGateActive(ctx)
	if err != nil {
		return err
	}
	b.out.GateActive, b.out.Unapproved = active, []Install{}
	// Il doppio del periodo: la seconda metà serve a dire quante erano prima.
	rows, err := b.q.UnapprovedInstalls(ctx, posturesql.UnapprovedInstallsParams{Since: stamp(b.now.AddDate(0, 0, -2*b.f.Days)), Ids: b.sc.ids})
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.StartedAt.Before(b.since()) {
			b.out.UnapprovedBefore++
			continue
		}
		ask := b.byKey[askKey{AskRelease, r.ID}]
		b.out.Unapproved = append(b.out.Unapproved, Install{ID: r.ID, Application: *b.sc.byID[r.ApplicationID], Service: r.Service, Version: r.Version,
			Environment: r.Environment, At: r.StartedAt, Asked: r.Asked, Reasons: r.Reasons, Ask: ask, Seen: ask != nil && ask.ClosedAt != nil})
	}
	return nil
}

// deadlines conta i problemi in scadenza delle applicazioni di chi guarda.
func (b *builder) deadlines(ctx context.Context) error {
	if !b.f.Mine {
		return nil
	}
	b.out.Mine = append(b.out.Mine, b.sc.apps...)
	rows, err := b.q.ProblemsWithDeadline(ctx, posturesql.ProblemsWithDeadlineParams{Now: stamp(b.now), Until: stamp(b.now.AddDate(0, 0, b.f.Days)), Ids: b.sc.ids})
	if err != nil {
		return err
	}
	for _, r := range rows {
		b.out.Deadlines = append(b.out.Deadlines, Deadline{Application: *b.sc.byID[r.ApplicationID], Late: int(r.Late), Soon: int(r.Soon), DueAt: moment(r.DueAt)})
	}
	return nil
}

func (b *builder) trend(ctx context.Context) error {
	rome := location()
	n := b.now.In(rome)
	first := time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, rome).AddDate(0, 1-trendMonths, 0)
	rows, err := b.q.OnTimeByMonth(ctx, posturesql.OnTimeByMonthParams{Ids: b.sc.ids, Since: stamp(first), Now: stamp(b.now)})
	if err != nil {
		return err
	}
	b.out.Trend = make([]Month, trendMonths)
	at := map[string]int{}
	for i := range b.out.Trend {
		m := first.AddDate(0, i, 0).Format("2006-01")
		b.out.Trend[i].Month, at[m] = m, i
	}
	inPeriod := b.since().In(rome).Format("2006-01")
	for _, r := range rows {
		if i, ok := at[r.Month]; ok {
			b.out.Trend[i].Due += int(r.Due)
			b.out.Trend[i].OnTime += int(r.OnTime)
		}
		if r.Month >= inPeriod {
			row := b.area(*b.sc.byID[r.ApplicationID])
			row.Due += int(r.Due)
			row.OnTime += int(r.OnTime)
		}
	}
	return nil
}

func (b *builder) decided(ctx context.Context) error {
	rows, err := b.q.DecidedWaivers(ctx, posturesql.DecidedWaiversParams{Ids: b.sc.ids, Since: stamp(b.since())})
	if err != nil {
		return err
	}
	b.out.Decided = []Decided{}
	for _, r := range rows {
		b.out.Decided = append(b.out.Decided, Decided{Key: waiverKey(r.Number), Application: b.sc.byID[r.ApplicationID].Title, Reason: r.Reason,
			Until: r.Until.Format(time.DateOnly), Accepted: r.Status != "rejected", By: r.DecidedBy, At: r.DecidedAt.Time, Comment: r.Comment})
	}
	return nil
}

// silent dice quali collegamenti sono fermi: senza, un «nessun problema» potrebbe voler dire «nessun dato». Riguarda
// tutta l'organizzazione, quindi lo vede solo chi lavora da sicurezza.
func (b *builder) silent(ctx context.Context) error {
	if !secures(b.actor) || b.f.Mine {
		return nil
	}
	rows, err := b.q.SilentSources(ctx, stamp(b.now.AddDate(0, 0, -silentDays)))
	if err != nil {
		return err
	}
	for _, r := range rows {
		b.out.Silent = append(b.out.Silent, Silent{ID: r.ID, Name: r.Name, Kind: r.Kind, At: moment(r.LastAt), Failed: r.Status == "error"})
	}
	b.out.Stopped, err = connect.StoppedApplications(ctx, b.tx, b.now)
	return err
}

func (b *builder) area(a Application) *AreaRow {
	if b.perArea == nil {
		b.perArea = map[string]*AreaRow{}
	}
	r := b.perArea[a.AreaID]
	if r == nil {
		r = &AreaRow{ID: a.AreaID, Name: a.Area}
		b.perArea[a.AreaID] = r
	}
	return r
}

// areas conta per area ciò che la sintesi ha già raccolto.
func (b *builder) areas() {
	for _, a := range b.sc.apps {
		b.area(a).Applications++
	}
	for _, e := range b.out.Exploited {
		b.area(e.Application).Exploited++
	}
	for _, i := range b.out.Unapproved {
		if !i.Seen {
			b.area(i.Application).Unapproved++
		}
	}
	for _, w := range b.out.Waivers {
		b.area(w.Application).Waivers++
	}
	for _, c := range b.out.Coverage {
		if !c.Complete {
			b.area(c.Application).Uncovered++
		}
	}
	b.out.Areas = []AreaRow{}
	for _, r := range b.perArea {
		b.out.Areas = append(b.out.Areas, *r)
	}
	slices.SortFunc(b.out.Areas, func(x, y AreaRow) int {
		if d := (y.Exploited + y.Unapproved) - (x.Exploited + x.Unapproved); d != 0 {
			return d
		}
		return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	})
}

func location() *time.Location {
	if l, err := time.LoadLocation("Europe/Rome"); err == nil {
		return l
	}
	return time.UTC
}
