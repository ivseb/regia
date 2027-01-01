package projects

import (
	"context"
	"errors"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/finance/funds"
	"regia/internal/modules/projects/core"
	"regia/internal/platform/auth"
)

// I soldi di un progetto anno per anno e le rate con cui arrivano (modules/finance/funds). Li vede chi vede il budget del
// progetto e chi segue il fondo che lo paga.
func (s *Server) projectMoneyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/projects/{ref}/money", shared.InTenant(s.projectMoney))
	mux.HandleFunc("PUT /api/v1/projects/{ref}/money/{year}", shared.InTenant(s.saveInstallments))
	mux.HandleFunc("POST /api/v1/projects/{ref}/money/{year}/release", shared.InTenant(s.releaseInstallment))
}

// installmentsInput sono i nuovi importi delle rate di un anno.
type installmentsInput struct {
	Installments []funds.InstallmentInput `json:"installments"`
}

// releaseInput dice quale rata si sblocca.
type releaseInput struct {
	Position int `json:"position"`
}

// projectMoneyView sono i soldi del progetto e, per chi può sbloccarli, ciò che legge prima di farlo.
type projectMoneyView struct {
	*funds.ProjectMoney
	Check *core.ReleaseCheck `json:"check,omitempty"`
}

// moneyView aggiunge ai soldi il confronto con il piano.
func (s *Server) moneyView(ctx context.Context, tx pgx.Tx, el *engine.Element, m *funds.ProjectMoney, err error) (*projectMoneyView, error) {
	if err != nil {
		return nil, err
	}
	out := &projectMoneyView{ProjectMoney: m}
	if m.CanRelease {
		out.Check, err = s.Projects.BeforeRelease(ctx, tx, el)
	}
	return out, err
}

// moneyOf trova il progetto e controlla che chi guarda ne possa vedere i soldi.
func (s *Server) moneyOf(r *http.Request, tx pgx.Tx, p *auth.Principal) (*funds.Service, funds.Project, *engine.Element, error) {
	actor, service := shared.ActorOf(r, p), funds.New(s.Finance)
	el, err := s.Projects.Project(r.Context(), tx, actor, r.PathValue("ref"))
	if err != nil {
		return nil, funds.Project{}, nil, err
	}
	out := funds.Project{ID: el.ID, Title: el.Title, Open: el.StateCategory != "done" && el.StateCategory != "cancelled"}
	seen, err := s.Projects.GetTranches(r.Context(), tx, actor, el.ID)
	if err != nil || seen.CanSee {
		return service, out, el, err
	}
	if ok, err := service.Follows(r.Context(), tx, actor, el.ID); err != nil || ok {
		return service, out, el, err
	}
	return nil, out, el, engine.ErrForbidden
}

// projectMoney restituisce chi paga il progetto, i soldi assegnati, promessi, sbloccati e spesi per ogni anno e le rate. Chi vede
// il progetto ma non i suoi importi riceve una risposta senza importi.
func (s *Server) projectMoney(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projectMoneyView, error) {
		service, proj, el, err := s.moneyOf(r, tx, p)
		if errors.Is(err, engine.ErrForbidden) && proj.ID != "" {
			return &projectMoneyView{ProjectMoney: &funds.ProjectMoney{Payers: []string{}, Years: []funds.MoneyYear{}}}, nil
		}
		if err != nil {
			return nil, err
		}
		m, err := service.Money(r.Context(), tx, shared.ActorOf(r, p), proj.ID, proj.Open)
		return s.moneyView(r.Context(), tx, el, m, err)
	})
}

// saveInstallments cambia gli importi delle rate non ancora sbloccate di un anno. Solo chi governa il budget o segue il fondo.
func (s *Server) saveInstallments(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in installmentsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projectMoneyView, error) {
		service, proj, el, err := s.moneyOf(r, tx, p)
		if err != nil {
			return nil, err
		}
		m, err := service.SaveInstallments(r.Context(), tx, shared.ActorOf(r, p), proj, r.PathValue("year"), in.Installments)
		return s.moneyView(r.Context(), tx, el, m, err)
	})
}

// releaseInstallment sblocca la prossima rata di un anno: da qui il progetto può usare quei soldi.
func (s *Server) releaseInstallment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in releaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projectMoneyView, error) {
		service, proj, el, err := s.moneyOf(r, tx, p)
		if err != nil {
			return nil, err
		}
		m, err := service.Release(r.Context(), tx, shared.ActorOf(r, p), proj, r.PathValue("year"), in.Position)
		return s.moneyView(r.Context(), tx, el, m, err)
	})
}
