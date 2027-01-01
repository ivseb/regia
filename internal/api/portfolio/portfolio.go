package portfolio

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"
	"time"

	pgx "github.com/jackc/pgx/v5"

	financehttp "regia/internal/api/finance"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/portfolio"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// portfolioError aggiunge ai casi comuni gli errori di validazione della scorecard.
func (s *Server) portfolioError(w http.ResponseWriter, r *http.Request, err error) {
	var inv *portfolio.InvalidDefinition
	if errors.As(err, &inv) {
		shared.WriteProblemDetails(w, r, shared.Problem{Status: http.StatusUnprocessableEntity, Detail: inv.Error(), Code: "scorecard.invalid", Problems: inv.Problems})
		return
	}
	s.EngineError(w, r, err)
}

// listScorecards elenca le scorecard di valutazione delle richieste.
func (s *Server) listScorecards(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Portfolio.Scorecards(r.Context(), tx, shared.ActorOf(r, p))
		return scorecardList{Items: items}, err
	})
}

// getScorecard restituisce una scorecard per chiave, con la versione corrente e l'eventuale bozza.
func (s *Server) getScorecard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*portfolio.Scorecard, error) {
		return s.Portfolio.Scorecard(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// saveScorecardDraft crea o sostituisce la bozza di una scorecard; con una chiave nuova crea una nuova scorecard per il tipo indicato.
// La definizione non valida è respinta con l'elenco dei problemi.
func (s *Server) saveScorecardDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Definition portfolio.Definition `json:"definition"`
		Type       string               `json:"type"`
		Notes      string               `json:"notes"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *portfolio.Scorecard
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Portfolio.SaveDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Definition, in.Type, in.Notes)
		return err
	})
	if err != nil {
		s.portfolioError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// discardScorecardDraft scarta la bozza di una scorecard.
func (s *Server) discardScorecardDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Portfolio.DiscardDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// publishScorecard pubblica la bozza di una scorecard: diventa la versione corrente e la precedente passa a «precedente».
// I punteggi già dati restano legati alla loro versione.
func (s *Server) publishScorecard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Notes string `json:"notes"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *portfolio.Scorecard
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Portfolio.Publish(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Notes)
		return err
	})
	if err != nil {
		s.portfolioError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// getEvaluation restituisce la valutazione di una richiesta: scorecard, punteggio corrente, proposte e storia.
func (s *Server) getEvaluation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*portfolio.Evaluation, error) {
		return s.Portfolio.Evaluation(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// scoreRequest registra una nuova valutazione di una richiesta e ne aggiorna il punteggio corrente.
// Se la richiesta è in approvazione o chiusa la valutazione non si cambia.
func (s *Server) scoreRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in portfolio.ScoreInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*portfolio.Result, error) {
		// In approvazione (o chiusa) la valutazione non si cambia.
		if err := s.Engine.CheckEditableByID(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref")); err != nil {
			return nil, err
		}
		return s.Portfolio.Score(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// BudgetParam legge ?budget_cents= (simulazione di un budget diverso da quello salvato).
func BudgetParam(w http.ResponseWriter, r *http.Request) (*int64, bool) {
	v := r.URL.Query().Get("budget_cents")
	if v == "" {
		return nil, true
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "budget_cents deve essere un intero non negativo")
		return nil, false
	}
	return &n, true
}

// RankingScoped calcola la graduatoria, ristretta a ?unit= e ?period= se presenti. Con un'area e un periodo
// il budget è il residuo dello stanziamento dell'area: lo vedono chi guida l'area, la finanza e chi governa il
// portafoglio (SeeingAreas); senza stanziamento
// visibile non c'è un budget con cui confrontarla. ?budget_cents= ha la precedenza (simulazione). Con una campagna aperta o
// chiusa chi entra lo dice la campagna.
func (s *Server) RankingScoped(r *http.Request, p *auth.Principal, tx pgx.Tx, budget *int64) (*portfolio.Ranking, error) {
	return s.RankingScopedIn(r, p, tx, budget, "")
}

// RankingScopedIn è rankingScoped con il budget che è il residuo di un esercizio (plafond proposto, non ancora
// collegato): le richieste con un budget già approvato in quell'esercizio sono «dentro» e non entrano nel cumulato.
func (s *Server) RankingScopedIn(r *http.Request, p *auth.Principal, tx pgx.Tx, budget *int64, residualFY string) (rk *portfolio.Ranking, err error) {
	err = SeeingAreas(r, p, tx, func() error {
		if rk, err = s.rankingIn(r, p, tx, budget, residualFY); err != nil || r.URL.Query().Get("budget_cents") != "" {
			return err
		}
		return s.DemandCampaigns.FollowRanking(r.Context(), tx, shared.ActorOf(r, p), rk)
	})
	return rk, err
}

func (s *Server) rankingIn(r *http.Request, p *auth.Principal, tx pgx.Tx, budget *int64, residualFY string) (*portfolio.Ranking, error) {
	ctx := r.Context()
	f := portfolio.RankFilter{UnitID: r.URL.Query().Get("unit"), PeriodID: r.URL.Query().Get("period"), ResidualFiscalYearID: residualFY}
	var sc *portfolio.Scope
	if f.UnitID != "" {
		name, err := portfolio.UnitName(ctx, tx, f.UnitID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, engine.NotFound("unit", "unit", "unità inesistente")
			}
			return nil, err
		}
		sc = &portfolio.Scope{UnitID: f.UnitID, Unit: name, PeriodID: f.PeriodID}
		if f.PeriodID != "" {
			per, err := s.Finance.Periods(ctx, tx, "")
			if err != nil {
				return nil, err
			}
			for _, pr := range per {
				if pr.ID == f.PeriodID {
					sc.Period = pr.Name
				}
			}
			id, err := portfolio.AllocationOf(ctx, tx, f.PeriodID, f.UnitID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
			if err == nil {
				if n, err := s.Finance.Node(ctx, tx, shared.ActorOf(r, p), id); err == nil {
					sc.HasAllocation, sc.AllocationID, sc.AllocatedCents, sc.ResidualCents = true, n.ID, n.AllocatedCents, max(n.ResidualCents, 0)
					sc.OverCents, sc.PendingCents = max(-n.ResidualCents, 0), n.PendingCents
					if budget == nil {
						b := sc.ResidualCents
						budget = &b
						f.ResidualAllocationID = n.ID
					}
				} else if !errors.Is(err, engine.ErrNotFound) {
					return nil, err
				}
			}
		}
	}
	f.NoBudget = sc != nil && budget == nil
	rk, err := s.Portfolio.RankingFor(ctx, tx, shared.ActorOf(r, p), budget, f)
	if err != nil {
		return nil, err
	}
	if sc != nil {
		rk.Scope = sc
		if sc.HasAllocation && r.URL.Query().Get("budget_cents") == "" {
			rk.BudgetSource = portfolio.BudgetSource{Kind: "allocation", FiscalYear: sc.Period}
		}
	}
	return rk, nil
}

// getRanking restituisce la graduatoria delle richieste, ristretta con i parametri unit e period; budget_cents simula un budget diverso da quello salvato.
func (s *Server) getRanking(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	budget, ok := BudgetParam(w, r)
	if !ok {
		return
	}
	financehttp.BudgetJSON(&financehttp.Server{State: s.State}, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*portfolio.Ranking, error) {
		return s.RankingScoped(r, p, tx, budget)
	})
}

// rankingCSV esporta la graduatoria in CSV, con gli stessi parametri di getRanking.
func (s *Server) rankingCSV(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	budget, ok := BudgetParam(w, r)
	if !ok {
		return
	}
	var buf bytes.Buffer
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Finance: p.Can(rbac.FinanceRead), Member: p.MemberID}, func(tx pgx.Tx) error {
		rk, err := s.RankingScoped(r, p, tx, budget)
		if err != nil {
			return err
		}
		return rk.WriteCSV(&buf)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="graduatoria-`+time.Now().Format(time.DateOnly)+`.csv"`)
	_, _ = w.Write(buf.Bytes())
}

// updatePortfolioSettings salva le impostazioni della graduatoria; serve il permesso di amministrazione del portafoglio.
func (s *Server) updatePortfolioSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in portfolio.SettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (portfolio.Settings, error) {
		return s.Portfolio.UpdateSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// moveInRanking forza la posizione di una richiesta in graduatoria; la motivazione è obbligatoria e resta nella storia della richiesta.
// Se gli obblighi normativi stanno in testa, la richiesta si sposta solo dentro il proprio gruppo.
// Con unit e period la posizione è quella nella graduatoria ristretta con gli stessi parametri di getRanking; la risposta è la graduatoria completa.
func (s *Server) moveInRanking(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in portfolio.MoveInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	f := portfolio.RankFilter{UnitID: r.URL.Query().Get("unit"), PeriodID: r.URL.Query().Get("period")}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*portfolio.Ranking, error) {
		return s.Portfolio.Move(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), f, in)
	})
}
