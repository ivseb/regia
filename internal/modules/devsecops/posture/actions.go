package posture

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/platform/sqlval"
)

// Actions raccoglie ciò che è stato chiesto sulle applicazioni che chi guarda può vedere: a chi tocca adesso, che cosa
// manca e com'è finito.
func (s *Service) Actions(ctx context.Context, tx pgx.Tx, actor engine.Actor, f Filter) (*Actions, error) {
	shown, err := s.load(ctx, tx, actor, f)
	if err != nil {
		return nil, err
	}
	b := &builder{s: s, q: posturesql.New(tx), tx: tx, actor: actor, f: f, sc: newScope(shown), out: &Overview{}, now: s.NowUTC()}
	out := &Actions{At: b.now, Secures: secures(actor)}
	if out.Asks, err = b.followed(ctx); err != nil {
		return nil, err
	}
	for _, step := range []func(context.Context) error{b.asks, b.waivers, b.closures} {
		if err := step(ctx); err != nil {
			return nil, err
		}
	}
	out.Waivers = slices.DeleteFunc(b.out.Waivers, func(w Waiver) bool { return !w.Pending })
	out.Closures = b.out.Closures
	if out.Decided, err = b.finished(ctx); err != nil {
		return nil, err
	}
	out.Runs, err = b.runs(ctx)
	return out, err
}

// followed sono le richieste della sicurezza, con quanto ne resta da fare.
func (b *builder) followed(ctx context.Context) ([]Action, error) {
	list, err := listAsks(ctx, b.q, b.sc.ids, b.now)
	if err != nil {
		return nil, err
	}
	since := b.now.AddDate(0, 0, -recentDays)
	// Una versione può essere stata vista senza che nessuno chiedesse niente: non è una richiesta.
	list = slices.DeleteFunc(list, func(a *Ask) bool { return a.AskedAt == nil || (a.ClosedAt != nil && a.ClosedAt.Before(since)) })
	open := []string{}
	for _, a := range list {
		if a.ClosedAt == nil {
			open = append(open, a.Application)
		}
	}
	there, err := loadStanding(ctx, b.q, open)
	if err != nil {
		return nil, err
	}
	mine, err := b.q.ApplicationsIAnswerFor(ctx, posturesql.ApplicationsIAnswerForParams{Ids: b.sc.ids, MemberID: sqlval.OptionalString(b.actor.MemberID)})
	if err != nil {
		return nil, err
	}
	out := make([]Action, 0, len(list))
	for _, a := range list {
		x := Action{Ask: *a, Application: *b.sc.byID[a.Application], ByYou: a.askedBy != "" && a.askedBy == b.actor.MemberID, Owns: slices.Contains(mine, a.Application),
			About: a.about, Fixes: a.fixes(), Total: len(a.problems), Where: []string{}}
		x.State, x.Waits = a.state(b.now)
		x.Yours = (x.Waits == WaitsSecurity && secures(b.actor)) || (x.Waits == WaitsOwner && x.Owns)
		x.Late = x.State != StateClosed && a.Due != "" && a.Due < b.s.Today().Format(time.DateOnly)
		if x.State != StateClosed && a.fixable() {
			left := there.left(a.Application, a.problems)
			x.Left, x.Where = left.count, left.where
			if x.Total == 0 {
				x.Total = x.Left
			}
		}
		out = append(out, x)
	}
	slices.SortStableFunc(out, compareActions)
	return out, nil
}

// compareActions mette prima ciò che scade prima; in fondo ciò che è finito, dal più recente.
func compareActions(x, y Action) int {
	if xc, yc := x.ClosedAt != nil, y.ClosedAt != nil; xc || yc {
		if xc && yc {
			return y.ClosedAt.Compare(*x.ClosedAt)
		}
		return compareBool(xc, yc)
	}
	return cmp.Or(cmp.Compare(cmp.Or(x.Due, "9"), cmp.Or(y.Due, "9")), x.AskedAt.Compare(*y.AskedAt))
}

func (a *Ask) fixes() []Fix {
	list := make([]ReachProblem, len(a.problems))
	for i, p := range a.problems {
		list[i] = ReachProblem{CVE: p.CVE, Package: p.Package, FixedIn: p.FixedIn, Summary: p.Summary, Kev: p.Kev}
	}
	return fixesOf(list)
}

// fixable: si chiude quando un controllo la conferma. Le altre sono domande: si chiudono quando la risposta è stata letta.
func (a *Ask) fixable() bool {
	return a.Kind == AskExploited || a.Kind == AskReach || a.Kind == AskControl
}

// state dice a che punto è la richiesta e a chi tocca.
func (a *Ask) state(now time.Time) (state, waits string) {
	switch {
	case a.ClosedAt != nil:
		return StateClosed, ""
	case a.Wanted != "":
		return StateTime, WaitsSecurity
	case a.AnsweredAt != nil:
		return StateAnswered, WaitsSecurity
	case a.DoneAt != nil && a.DoneAt.Before(now.AddDate(0, 0, -unconfirmedDays)):
		return StateUnconfirmed, WaitsSecurity
	case a.DoneAt != nil:
		return StateDone, WaitsCheck
	case a.FoundAt != nil:
		return StateBack, WaitsOwner
	case a.TakenAt != nil:
		return StateTaken, WaitsOwner
	}
	return StateSent, WaitsOwner
}

// isYou dice se la persona è chi guarda; chi non è una persona dell'organizzazione non ha fatto niente.
func (b *builder) isYou(member string) bool { return member != "" && member == b.actor.MemberID }

func (b *builder) finished(ctx context.Context) ([]WaiverOutcome, error) {
	rows, err := b.q.FinishedWaivers(ctx, posturesql.FinishedWaiversParams{Ids: b.sc.ids, Since: stamp(b.now.AddDate(0, 0, -recentDays))})
	if err != nil {
		return nil, err
	}
	out := make([]WaiverOutcome, len(rows))
	for i, r := range rows {
		out[i] = WaiverOutcome{ID: r.ID, Key: waiverKey(r.Number), Application: *b.sc.byID[r.ApplicationID], Accepted: r.Status == "approved", Until: r.Until.Format(time.DateOnly),
			Packages: r.Packages, RequestedBy: r.RequestedBy, ByYou: b.isYou(r.RequestedByID), RequestedAt: r.RequestedAt, DecidedAt: moment(r.DecidedAt)}
	}
	return out, nil
}

func (b *builder) runs(ctx context.Context) ([]Run, error) {
	rows, err := b.q.Runs(ctx, posturesql.RunsParams{Ids: b.sc.ids, Since: stamp(b.now.AddDate(0, 0, -recentDays))})
	if err != nil {
		return nil, err
	}
	out := make([]Run, len(rows))
	for i, r := range rows {
		out[i] = Run{ID: r.ID, Kind: r.Kind, Application: *b.sc.byID[r.ApplicationID], Service: r.Service, Package: r.Package, Environment: r.Environment, Status: r.Status,
			Reason: r.Reason, URL: r.RunUrl, RequestedBy: r.RequestedBy, ByYou: b.isYou(r.RequestedByID), At: r.CreatedAt, FinishedAt: r.FinishedAt}
	}
	return out, nil
}
