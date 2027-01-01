package demand

import (
	"context"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	portfoliohttp "regia/internal/api/portfolio"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
)

// summaryRank aggiunge posizione, linea di taglio, budget e stanziamento dell'area: le stesse funzioni della pagina Graduatoria.
func (s *Server) summaryRank(r *http.Request, p *auth.Principal, tx pgx.Tx, el *engine.Element, dv *demand.View, out *requestSummaryOut) error {
	rk, err := (&portfoliohttp.Server{State: s.State}).RankingScoped(r, p, tx, nil)
	if ok, err2 := soft(err); err2 != nil {
		return err2
	} else if ok {
		out.Rank = &sumRank{Total: len(rk.Items), Cut: rk.Cut, BudgetCents: rk.BudgetCents, Campaign: rk.Campaign}
		for _, it := range rk.Items {
			if it.ID != el.ID {
				continue
			}
			out.Rank.InRanking, out.Rank.Position, out.Rank.Funded, out.Rank.Pinned = true, it.Position, it.Funded, it.Pinned
			out.Rank.EstimateCents, out.Rank.Cumulative, out.Rank.ValuePerCost, out.Rank.Mandatory = it.EstimateCents, it.CumulativeCents, it.ValuePerCost, it.IsMandatory
			out.Rank.Race = it.Race
			out.Score = &sumScore{Value: it.Score, Version: it.ScoreVersion, Stale: it.ScoreStale}
		}
		if rk.Scorecard != nil && out.Score != nil {
			out.Score.Scorecard = rk.Scorecard.Name
		}
		if out.Rank.InRanking && dv.RequestingUnitID != nil {
			area, err := s.requestArea(r, p, tx, el.ID, *dv.RequestingUnitID, dv.BudgetPeriodID, out.Rank.EstimateCents)
			if err != nil {
				return err
			}
			out.Rank.Area = area
		}
	}
	return nil
}

// summaryReviews aggiunge le valutazioni (questionari) aperte della richiesta, con le prime cinque, e la voce che manca se ce ne sono di aperte.
func (s *Server) summaryReviews(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, closed bool, out *requestSummaryOut) error {
	er, err := s.Reviews.ForElement(ctx, tx, actor, el.ID)
	if ok, err2 := soft(err); err2 != nil {
		return err2
	} else if ok {
		rv := &sumReviews{Items: []sumReview{}}
		for _, it := range er.Items {
			if it.Superseded {
				continue
			}
			rv.Total++
			if it.StateCategory == "done" || it.StateCategory == "cancelled" || it.Stage == "concluded" || it.Stage == "cancelled" {
				continue
			}
			rv.Open++
			if it.Mandatory {
				rv.Mandatory++
			}
			if len(rv.Items) < 5 {
				x := sumReview{Key: it.Key, Title: it.Title, Type: it.TypeName, Team: it.Team, Stage: it.Stage, Mandatory: it.Mandatory, Missing: it.RequiredMissing, LateDays: it.LateDays}
				if it.Application != nil {
					x.Impact = *it.Application
				}
				rv.Items = append(rv.Items, x)
			}
		}
		out.Reviews = rv
		if rv.Open > 0 && !closed {
			teams := []string{}
			for _, it := range rv.Items {
				if it.Team != "" && !slices.Contains(teams, it.Team) {
					teams = append(teams, it.Team)
				}
			}
			out.Missing = append(out.Missing, SummaryAction{Kind: "reviews", Count: rv.Open, Who: strings.Join(teams, ", "), Tab: "assessments"})
		}
	}
	return nil
}

// summaryRequirements aggiunge la copertura dei requisiti, la stessa che pilota i gate; con il progetto che porta avanti la richiesta i requisiti stanno nel progetto.
func (s *Server) summaryRequirements(ctx context.Context, tx pgx.Tx, el *engine.Element, led bool, out *requestSummaryOut) error {
	if led {
		// i requisiti stanno nella scheda «Requisiti» del progetto
	} else if sum, _, err := s.Requirements.Coverage(ctx, tx, el); err == nil {
		rq := &sumRequirements{Total: sum.Total, Open: sum.Open, ToVerify: sum.ToVerify, Verified: sum.Verified, Waived: sum.Waived,
			Expired: sum.ExpiredExceptions, Ready: sum.Ready, Top: []sumReq{}}
		for _, m := range sum.Missing {
			if m.Status == "proposed" {
				rq.Accept++
			}
			if len(rq.Top) < 5 {
				rq.Top = append(rq.Top, sumReq{Key: m.Key, Title: m.Title, Status: m.Status, Application: m.Application})
			}
		}
		// «Aperti» comprende quelli da accettare: si mostrano separati.
		rq.Open -= rq.Accept
		out.Requirements = rq
		if rq.Accept > 0 {
			out.Missing = append(out.Missing, SummaryAction{Kind: "req_accept", Count: rq.Accept, Tab: "requirements"})
		}
		if rq.Open > 0 {
			out.Missing = append(out.Missing, SummaryAction{Kind: "req_open", Count: rq.Open, Tab: "requirements"})
		}
		if rq.ToVerify > 0 {
			out.Missing = append(out.Missing, SummaryAction{Kind: "req_verify", Count: rq.ToVerify, Tab: "requirements"})
		}
	} else if _, e := soft(err); e != nil {
		return e
	}
	return nil
}

// summaryRisks aggiunge gli impatti e i rischi della richiesta e delle applicazioni toccate dai suoi impatti.
func (s *Server) summaryRisks(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, off map[string]bool, out *requestSummaryOut) error {
	apps, err := s.requestApps(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	out.Impacts = len(apps)
	if !off["grc"] {
		if out.Risks, err = s.risksLinked(ctx, tx, actor, append([]string{el.ID}, appIDs(apps)...), apps); err != nil {
			return err
		}
		for _, rk := range out.Risks {
			if rk.Over {
				out.Missing = append(out.Missing, SummaryAction{Kind: "risk_over", Detail: rk.Key + " " + rk.Title, Tab: ""})
				break
			}
		}
	}
	return nil
}

// summaryBlocked aggiunge i blocchi del motore sul passaggio in avanti che la sintesi non copre già; se il passaggio aspetta solo il progetto non è una cosa che manca qui.
func (s *Server) summaryBlocked(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, out *requestSummaryOut) error {
	if tr, err := s.Engine.Available(ctx, tx, actor, el); err == nil {
		for _, t := range tr {
			if !t.Forward {
				continue
			}
			// Il passaggio aspetta solo il progetto nato dalla richiesta: non è una cosa che manca qui, e «Cosa
			// faccio adesso» lo dice già («aspetta il progetto», request_path.go). Con altri blocchi restano tutti.
			if waits, err := s.onlyWaitsProject(ctx, tx, el, t); err != nil {
				return err
			} else if waits {
				break
			}
			out.Missing = append(out.Missing, blockedActions(t)...)
			break
		}
	}
	return nil
}

// blockedActions trasforma ogni cancello non superato del passaggio in una voce «bloccato», con la scheda che lo risolve.
func blockedActions(t engine.TransitionView) []SummaryAction {
	var missing []SummaryAction
	for _, g := range t.Gates {
		if g.Passed {
			continue
		}
		a := SummaryAction{Kind: "blocked", Detail: g.Message, Step: t.Label, Remedy: g.Remedy}
		// Un motivo che nomina già la fase d'arrivo («per passare a «Triage» compila…») si legge da
		// solo: il nome del pulsante davanti lo ripeterebbe («Per «Prendi in carico»: per passare a…»).
		if namesPhase(g.Message, t.To) {
			a.Step = ""
		}
		switch {
		case g.Remedy != nil && g.Remedy.Kind == "tab":
			a.Tab = g.Remedy.Target
		case g.Remedy != nil && (g.Remedy.Kind == "field" || g.Remedy.Kind == "estimate"):
			a.Tab = "details"
		case g.Remedy == nil && (g.Key == "required_fields" || g.Key == "outcome_fields"):
			a.Tab = "details"
		}
		missing = append(missing, a)
	}
	return missing
}

// onlyWaitsProject: i controlli non superati del passaggio dipendono tutti dal progetto della richiesta (rimedio
// «project»: che sia partito, o che sia chiuso) e quel progetto c'è ed è aperto.
func (s *Server) onlyWaitsProject(ctx context.Context, tx pgx.Tx, el *engine.Element, t engine.TransitionView) (bool, error) {
	failing := 0
	for _, g := range t.Gates {
		if g.Passed {
			continue
		}
		if g.Remedy == nil || g.Remedy.Kind != "project" {
			return false, nil
		}
		failing++
	}
	if failing == 0 {
		return false, nil
	}
	p, err := s.openProjectOf(ctx, tx, el.ID)
	return p != nil, err
}

// namesPhase: il motivo di un blocco cita la fase d'arrivo tra le virgolette basse («Triage»).
func namesPhase(message, phase string) bool {
	return phase != "" && strings.Contains(strings.ToLower(message), "«"+strings.ToLower(phase)+"»")
}
