package demand

import (
	"context"
	"net/http"
	"net/url"
	"time"

	pgx "github.com/jackc/pgx/v5"

	portfoliohttp "regia/internal/api/portfolio"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/portfolio"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
)

type reqApp = architecture.AppRef

func appIDs(a []reqApp) []string {
	ids := make([]string, len(a))
	for i, x := range a {
		ids[i] = x.ID
	}
	return ids
}

// requestApps: le applicazioni degli impatti della richiesta (quelle che l'attore può leggere).
func (s *Server) requestApps(ctx context.Context, tx pgx.Tx, requestID string) ([]reqApp, error) {
	return architecture.ApplicationsImpactedBy(ctx, tx, requestID)
}

// risksLinked: i rischi legati agli elementi indicati (con fascia del residuo), da una lettura sola del registro.
func (s *Server) risksLinked(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string, apps []reqApp) ([]sumRisk, error) {
	out := []sumRisk{}
	via := map[string]string{} // chiave del rischio -> elemento a cui è legato
	for _, id := range ids {
		el, err := s.Engine.Get(ctx, tx, actor, id)
		if err != nil {
			if ok, e := soft(err); e != nil {
				return nil, e
			} else if !ok {
				continue
			}
		}
		links, err := s.Engine.ElementLinks(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		for _, l := range links.Relations {
			if l.Type == risk.RiskType {
				if _, dup := via[l.Key]; !dup {
					via[l.Key] = el.Key
				}
			}
		}
	}
	if len(via) == 0 || s.Risk == nil {
		return out, nil
	}
	reg, err := s.Risk.Risks(ctx, tx, actor, risk.RiskFilter{Linked: true})
	if ok, e := soft(err); e != nil {
		return nil, e
	} else if !ok {
		return out, nil
	}
	for _, it := range reg.Items {
		v, ok := via[it.Key]
		if !ok || it.PhaseCategory == "done" || it.PhaseCategory == "cancelled" {
			continue
		}
		x := sumRisk{Key: it.Key, Title: it.Title, Phase: it.Phase, Via: v}
		if x.NoAccess, err = s.briefOnly(ctx, tx, actor, risk.RiskType, it.ID); err != nil {
			return nil, err
		}
		sc := it.Residual
		if sc == nil {
			sc = it.Inherent
		}
		if sc != nil {
			x.Band, x.Tone, x.Over = sc.BandName, sc.Tone, sc.Over
		}
		out = append(out, x)
	}
	return out, nil
}

// areaPeriod dà il periodo della graduatoria di area: quello della richiesta oppure quello in corso (il primo aperto o l'ultimo se nessuno è in corso).
func (s *Server) areaPeriod(ctx context.Context, tx pgx.Tx, periodID *string) string {
	period := ""
	if periodID != nil {
		period = *periodID
	} else if per, err := s.Finance.Periods(ctx, tx, ""); err == nil {
		today := time.Now().Format(time.DateOnly)
		var open, last string
		for _, pr := range per {
			if pr.Status != "closed" && pr.Start <= today && pr.End >= today {
				period = pr.ID
				break
			}
			if open == "" && (pr.Status == "open" || pr.Status == "closing") {
				open = pr.ID
			}
			last = pr.ID
		}
		if period == "" {
			period = open
		}
		if period == "" {
			period = last
		}
	}
	return period
}

// requestArea restringe la graduatoria all'area richiedente e al periodo (quello della richiesta oppure quello
// in corso) e legge lo stanziamento: è la stessa funzione della pagina Graduatoria con area e periodo scelti.
func (s *Server) requestArea(r *http.Request, p *auth.Principal, tx pgx.Tx, requestID, unitID string, periodID *string, estimate *int64) (*sumRankArea, error) {
	ctx := r.Context()
	period := s.areaPeriod(ctx, tx, periodID)
	r2 := r.Clone(ctx)
	r2.URL = &url.URL{Path: r.URL.Path, RawQuery: url.Values{"unit": {unitID}, "period": {period}}.Encode()}
	rk, err := (&portfoliohttp.Server{State: s.State}).RankingScoped(r2, p, tx, nil)
	if ok, e := soft(err); e != nil {
		return nil, e
	} else if !ok || rk.Scope == nil {
		return nil, nil
	}
	// Il budget dell'area è il residuo del nodo, da cui i budget approvati sono già stati tolti: la graduatoria si
	// ricalcola senza ricontarli (altrimenti «sotto la linea» confronta il cumulato intero con il residuo).
	if rk.Scope.HasAllocation && rk.BudgetCents != nil {
		res := rk.Scope.ResidualCents
		var rk2 *portfolio.Ranking
		err := portfoliohttp.SeeingAreas(r2, p, tx, func() (err error) {
			rk2, err = s.Portfolio.RankingFor(ctx, tx, shared.ActorOf(r2, p), &res, portfolio.RankFilter{UnitID: unitID, PeriodID: period, ResidualAllocationID: rk.Scope.AllocationID})
			return err
		})
		if err != nil {
			return nil, err
		}
		rk2.Scope, rk2.BudgetSource = rk.Scope, rk.BudgetSource
		rk = rk2
	}
	a := &sumRankArea{UnitID: unitID, Unit: rk.Scope.Unit, PeriodID: rk.Scope.PeriodID, Period: rk.Scope.Period, Total: len(rk.Items), Cut: rk.Cut,
		HasAllocation: rk.Scope.HasAllocation, Allocated: rk.Scope.AllocatedCents, Residual: rk.Scope.ResidualCents}
	for _, it := range rk.Items {
		if it.ID == requestID {
			a.Position, a.Funded, a.BudgetApproved = it.Position, it.Funded, it.BudgetApproved
			a.RequestedCents = it.EstimateCents
			if !it.BudgetApproved && it.EstimateCents != nil {
				a.BeforeCents = max(it.CumulativeCents-*it.EstimateCents, 0)
			}
		}
	}
	if a.Position == 0 {
		return nil, nil
	}
	if a.HasAllocation && estimate != nil {
		f := *estimate <= a.Residual
		a.FitsResidual = &f
	}
	return a, nil
}
