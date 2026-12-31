package finance

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/finance/funds"
	"regia/internal/platform/auth"
)

// Fondi per i progetti, periodi di sblocco e soldi promessi (modules/finance/funds). Sono facoltativi: senza, i budget li
// pagano le aree e i progetti hanno subito tutto l'approvato.
func (s *Server) fundRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/budget/periods/{id}/funds", shared.InTenant(shared.InternalOnly(s.periodFunds)))
	mux.HandleFunc("POST /api/v1/budget/funds", shared.InTenant(s.createFund))
	mux.HandleFunc("PUT /api/v1/budget/funds/{id}", shared.InTenant(s.updateFund))
	mux.HandleFunc("DELETE /api/v1/budget/funds/{id}", shared.InTenant(s.archiveFund))
	mux.HandleFunc("PUT /api/v1/budget/fiscal-years/{id}/release-periods", shared.InTenant(s.saveReleasePeriods))
	mux.HandleFunc("POST /api/v1/budget/promises/{id}/confirm", shared.InTenant(s.confirmPromise))
	mux.HandleFunc("POST /api/v1/budget/promises/{id}/remove", shared.InTenant(s.removePromise))
	mux.HandleFunc("POST /api/v1/budget/promises/{id}/restore", shared.InTenant(s.restorePromise))
}

func (s *Server) funds() *funds.Service { return funds.New(s.Finance) }

// createdFund è la risposta alla creazione di un fondo.
type createdFund struct {
	ID string `json:"id"`
}

// releasePeriodsInput sono gli intervalli di un esercizio in cui i progetti ricevono una rata.
type releasePeriodsInput struct {
	Periods []funds.ReleasePeriod `json:"periods"`
}

// removePromiseInput dice perché si tolgono i soldi promessi.
type removePromiseInput struct {
	Note string `json:"note"`
}

// periodFunds restituisce i fondi per i progetti in un periodo, i periodi di sblocco e i soldi promessi per il suo esercizio.
func (s *Server) periodFunds(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*funds.Overview, error) {
		return s.funds().Overview(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// createFund crea un fondo per i progetti; i soldi ci si mettono dividendo l'anno.
func (s *Server) createFund(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in funds.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (createdFund, error) {
		id, err := s.funds().Create(r.Context(), tx, shared.ActorOf(r, p), in)
		return createdFund{ID: id}, err
	})
}

// updateFund cambia nome, chi lo segue, chi decide e la soglia di un fondo.
func (s *Server) updateFund(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in funds.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.fundChange(w, r, p, func(tx pgx.Tx) error {
		return s.funds().Update(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// archiveFund toglie un fondo senza soldi, promesse o gare in corso.
func (s *Server) archiveFund(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.fundChange(w, r, p, func(tx pgx.Tx) error {
		return s.funds().Archive(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// saveReleasePeriods riscrive gli intervalli di un esercizio in cui i progetti ricevono una rata; un elenco vuoto toglie le rate.
func (s *Server) saveReleasePeriods(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in releasePeriodsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*funds.ReleasePlan, error) {
		return s.funds().SavePeriods(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Periods)
	})
}

// confirmPromise conferma i soldi promessi a un lavoro per il suo anno: diventano budget approvato.
func (s *Server) confirmPromise(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.fundChange(w, r, p, func(tx pgx.Tx) error {
		return s.funds().Confirm(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// removePromise toglie i soldi promessi a un lavoro e avvisa chi lo segue.
func (s *Server) removePromise(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in removePromiseInput
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.fundChange(w, r, p, func(tx pgx.Tx) error {
		return s.funds().Remove(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

// restorePromise rimette una promessa tolta: torna da confermare.
func (s *Server) restorePromise(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.fundChange(w, r, p, func(tx pgx.Tx) error {
		return s.funds().Restore(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) fundChange(w http.ResponseWriter, r *http.Request, p *auth.Principal, change func(tx pgx.Tx) error) {
	BudgetJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) { return struct{}{}, change(tx) })
}
