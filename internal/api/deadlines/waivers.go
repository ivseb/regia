package deadlines

import (
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	governancehttp "regia/internal/api/governance"
	requirementshttp "regia/internal/api/requirements"
	"regia/internal/api/shared"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/platform/auth"
)

func (s *Server) waiversRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/waiver-classes", shared.InTenant(s.waiverClasses))
	mux.HandleFunc("POST /api/v1/waiver-classes", shared.InTenant(s.createWaiverClass))
	mux.HandleFunc("PATCH /api/v1/waiver-classes/{id}", shared.InTenant(s.updateWaiverClass))
	mux.HandleFunc("POST /api/v1/requirements/exceptions/{ref}/renew", shared.InTenant(s.renewException))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/exceptions/{id}/renew", shared.InTenant(s.vulnRenewException))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/plan-steps/{id}/done", shared.InTenant(s.vulnPlanStepDone))
	mux.HandleFunc("GET /api/v1/deadlines", shared.InTenant(s.deadlinesQueue))
	mux.HandleFunc("GET /api/v1/governance/bodies/{id}/to-ratify", shared.InTenant((&governancehttp.Server{State: s.State}).BodyToRatify))
}

// classesOut è la risposta dell'elenco delle classi di deroga, con i tipi di scadenza tra cui sceglierle.
type classesOut struct {
	Items []deadlines.Class `json:"items"`
	Kinds []kindOut         `json:"kinds"`
}

type kindOut struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

func (s *Server) waiverClasses(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		list, err := deadlines.ListClasses(r.Context(), tx, r.URL.Query().Get("archived") == "1")
		kinds := []kindOut{}
		for _, k := range deadlines.Kinds() {
			kinds = append(kinds, kindOut{Kind: k.Kind, Label: k.Label})
		}
		return classesOut{Items: list, Kinds: kinds}, err
	})
}

func (s *Server) createWaiverClass(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in deadlines.ClassInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*deadlines.Class, error) {
		return deadlines.CreateClass(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) updateWaiverClass(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in deadlines.ClassInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*deadlines.Class, error) {
		return deadlines.UpdateClass(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) renewException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.RenewInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	requirementshttp.ReqJSON(&requirementshttp.Server{State: s.State}, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*requirements.ExceptionView, error) {
		return s.Requirements.RenewException(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) vulnRenewException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.RenewInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.RenewException(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) vulnPlanStepDone(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.StepDoneInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.CompleteStep(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// deadlinesQueue: GET /api/v1/deadlines?within=90&kind=&body=&status=
func (s *Server) deadlinesQueue(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	within, _ := strconv.Atoi(q.Get("within"))
	f := deadlines.Filter{Today: s.Requirements.Now(), Within: within, Kind: q.Get("kind"), Body: q.Get("body"), Status: q.Get("status")}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return deadlines.List(r.Context(), tx, shared.ActorOf(r, p), f)
	})
}
