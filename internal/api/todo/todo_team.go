package todo

import (
	"context"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/architecture"
	"regia/internal/modules/todo"
)

// teamImpacts: gli impatti di cui l'attore è referente del team (sull'impatto, del team o membro del team)
// e che aspettano una stima o una decisione del team. Con full anche passaggi disponibili e capacità.
func (s *Server) teamImpacts(ctx context.Context, tx pgx.Tx, actor engine.Actor, full bool) ([]todoImpact, error) {
	involved, err := todo.MemberHasImpacts(ctx, tx, actor.MemberID)
	if err != nil || !involved {
		return []todoImpact{}, err
	}
	t, err := engine.LoadType(ctx, tx, architecture.ImpactType)
	if err != nil {
		return []todoImpact{}, err
	}
	// Prima dell'accettazione il team deve ancora stimare, accettare il perimetro o rimandarlo all'analisi.
	out, err := todo.TeamImpactRows(ctx, tx, actor.MemberID, engine.BeforeMeaning(t.States, engine.MeaningAccepted))
	if err != nil || !full || len(out) == 0 {
		return out, err
	}
	if err := s.fillImpactTransitions(ctx, tx, actor, out); err != nil {
		return nil, err
	}
	s.fillImpactCapacity(ctx, tx, actor, out)
	return out, nil
}

// fillImpactTransitions aggiunge a ogni impatto i passaggi disponibili e chi può correggere la stima.
func (s *Server) fillImpactTransitions(ctx context.Context, tx pgx.Tx, actor engine.Actor, out []todoImpact) error {
	// Passaggi disponibili, e chi può correggere la stima.
	for i := range out {
		el, err := s.Engine.Get(ctx, tx, actor, out[i].ID)
		if err != nil {
			continue
		}
		tr, err := s.Engine.Available(ctx, tx, actor, el)
		if err != nil {
			return err
		}
		for _, t := range tr {
			out[i].Transitions = append(out[i].Transitions, todoTransition{To: t.To, Label: t.Label, Forward: t.Forward, CommentRequired: t.CommentRequired, Blocked: t.Blocked})
		}
		ok := actor.Has("element.write")
		if !ok {
			if ok, err = engine.HasRole(ctx, tx, out[i].ID, actor.MemberID, []string{"team_lead", "technical_analyst"}); err != nil {
				return err
			}
		}
		out[i].CanEstimate = ok
	}
	return nil
}

// fillImpactCapacity aggiunge la capacità libera del team nelle settimane dell'impatto; se il piano non si legge le righe restano senza.
func (s *Server) fillImpactCapacity(ctx context.Context, tx pgx.Tx, actor engine.Actor, out []todoImpact) {
	// Capacità libera del team nelle settimane dell'impatto.
	if actor.Has("element.read") {
		today := time.Now().UTC()
		from, to := today.Format(time.DateOnly), today.AddDate(0, 0, 28).Format(time.DateOnly)
		for _, i := range out {
			if i.From != nil && *i.From < from {
				from = *i.From
			}
			if i.To != nil && *i.To > to {
				to = *i.To
			}
		}
		if to > time.Now().UTC().AddDate(2, 0, 0).Format(time.DateOnly) {
			to = time.Now().UTC().AddDate(2, 0, 0).Format(time.DateOnly)
		}
		loads, err := s.Planning.Load(ctx, tx, actor, from, to)
		if err == nil {
			byTeam := map[string][]struct {
				week      string
				cap, load float64
			}{}
			for _, tl := range loads {
				for _, wk := range tl.Weeks {
					byTeam[tl.ID] = append(byTeam[tl.ID], struct {
						week      string
						cap, load float64
					}{wk.Week, wk.Capacity, wk.Load})
				}
			}
			for k := range out {
				i := &out[k]
				if i.TeamID == nil {
					continue
				}
				a, b := today.Format(time.DateOnly), today.AddDate(0, 0, 28).Format(time.DateOnly)
				if i.From != nil {
					a = *i.From
				}
				if i.To != nil {
					b = *i.To
				}
				var capD, loadD float64
				n := 0
				for _, wk := range byTeam[*i.TeamID] {
					// La settimana (lunedì) tocca l'intervallo [a, b]?
					wkEnd := weekEnd(wk.week)
					if wkEnd < a || wk.week > b {
						continue
					}
					capD += wk.cap
					loadD += wk.load
					n++
				}
				if n > 0 {
					free := capD - loadD
					i.CapacityDays, i.LoadDays, i.FreeDays, i.Weeks = &capD, &loadD, &free, n
				}
			}
		}
	}
}

// weekEnd è la domenica della settimana che inizia il lunedì indicato (AAAA-MM-GG).
func weekEnd(monday string) string {
	t, err := time.Parse(time.DateOnly, monday)
	if err != nil {
		return monday
	}
	return t.AddDate(0, 0, 6).Format(time.DateOnly)
}

// timeWeeks: le settimane da inviare (con ore registrate e non ancora inviate; la corrente dal venerdì)
// e quelle inviate da altri che l'attore deve approvare.
func (s *Server) timeWeeks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoWeek, error) {
	out := []todoWeek{}
	st, err := s.Work.TimeSettings(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if st.RequireApproval && actor.MemberID != "" {
		now := time.Now()
		monday := now.AddDate(0, 0, -((int(now.Weekday()) + 6) % 7)).Format(time.DateOnly)
		weeks, err := todo.UnsubmittedWeeks(ctx, tx, actor.MemberID, monday)
		if err != nil {
			return nil, err
		}
		for _, w := range weeks {
			// La settimana in corso si invia dal venerdì.
			if w.Week == monday && now.Weekday() != time.Friday && now.Weekday() != time.Saturday && now.Weekday() != time.Sunday {
				continue
			}
			w.Kind = "submit"
			out = append(out, w)
		}
	}
	pend, err := s.Work.PendingWeeks(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for _, pw := range pend {
		days, err := todo.WeekDayMinutes(ctx, tx, pw.MemberID, pw.Week)
		if err != nil {
			return nil, err
		}
		w := todoWeek{Kind: "approve", Week: pw.Week, Minutes: pw.Minutes, MemberID: pw.MemberID, Member: pw.Member, Days: days}
		if pw.Correction != nil {
			w.Kind, w.Reason = "correction", *pw.Correction
		}
		out = append(out, w)
	}
	return out, nil
}

func unreadMentions(ctx context.Context, tx pgx.Tx, memberID string) ([]notify.Item, error) {
	out := []notify.Item{}
	var cursor string
	// Le notifiche arrivano per data: si leggono finché non bastano cento menzioni (o finiscono).
	for page := 0; page < 5 && len(out) < todoLimit; page++ {
		pg, err := notify.List(ctx, tx, memberID, true, 200, cursor)
		if err != nil {
			return nil, err
		}
		for _, it := range pg.Items {
			if it.Kind == notify.KindMention {
				out = append(out, it)
			}
		}
		if pg.Next == "" {
			break
		}
		cursor = pg.Next
	}
	return out, nil
}
