package api

import (
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/deadlines"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/governance"
	"regia/internal/modules/requirements"
	"regia/internal/platform/auth"
)

// Deroghe ed eccezioni uniformi (C12): classi, rinnovi, piani di rimedio, coda unica delle scadenze, ratifica.

func (s *Server) derogheRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/waiver-classes", inTenant(s.waiverClasses))
	mux.HandleFunc("POST /api/v1/waiver-classes", inTenant(s.createWaiverClass))
	mux.HandleFunc("PATCH /api/v1/waiver-classes/{id}", inTenant(s.updateWaiverClass))
	mux.HandleFunc("POST /api/v1/requirements/exceptions/{ref}/renew", inTenant(s.renewException))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/exceptions/{id}/renew", inTenant(s.vulnRenewException))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/plan-steps/{id}/done", inTenant(s.vulnPlanStepDone))
	mux.HandleFunc("GET /api/v1/deadlines", inTenant(s.deadlinesQueue))
	mux.HandleFunc("GET /api/v1/governance/bodies/{id}/to-ratify", inTenant(s.bodyToRatify))
}

func (s *Server) waiverClasses(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		list, err := deadlines.ListClasses(r.Context(), tx, r.URL.Query().Get("archived") == "1")
		kinds := []map[string]string{}
		for _, k := range deadlines.Kinds() {
			kinds = append(kinds, map[string]string{"kind": k.Kind, "label": k.Label})
		}
		return map[string]any{"items": list, "kinds": kinds}, err
	})
}

func (s *Server) createWaiverClass(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in deadlines.ClassInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*deadlines.Class, error) {
		return deadlines.CreateClass(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) updateWaiverClass(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in deadlines.ClassInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*deadlines.Class, error) {
		return deadlines.UpdateClass(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) renewException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.RenewInput
	if !decodeJSON(w, r, &in) {
		return
	}
	reqJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*requirements.ExceptionView, error) {
		return s.req.RenewException(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) vulnRenewException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.RenewInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.dso.RenewException(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) vulnPlanStepDone(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.StepDoneInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.CompleteStep(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

// deadlinesQueue: GET /api/v1/deadlines?within=90&kind=&body=&status=
func (s *Server) deadlinesQueue(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	within, _ := strconv.Atoi(q.Get("within"))
	f := deadlines.Filter{Today: s.req.Now(), Within: within, Kind: q.Get("kind"), Body: q.Get("body"), Status: q.Get("status")}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return deadlines.List(r.Context(), tx, actorOf(r, p), f)
	})
}

// bodyToRatify: le decisioni prese dall'organo fuori seduta e non ancora ratificate (sola lettura).
func (s *Server) bodyToRatify(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if cabPath(r) {
			if err := requireCAB(r.Context(), tx, r.PathValue("id"), true); err != nil {
				return nil, err
			}
		}
		a := actorOf(r, p)
		if _, err := s.gov.Bodies(r.Context(), tx, a, true); err != nil {
			return nil, err
		}
		all, err := governance.OffSessionToRatify(r.Context(), tx, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		// Qui si guarda soltanto: un elemento che chi legge non può aprire non si nomina. Nell'ordine del giorno della
		// seduta entra comunque, perché va ratificato (governance/agenda.go).
		items := []governance.RatifyItem{}
		for _, it := range all {
			if cabPath(r) {
				var cabItem bool
				if err := tx.QueryRow(r.Context(), `select exists(select 1 from elements e join element_types t on t.id=e.type_id and t.tenant_id=e.tenant_id where e.id=$1 and e.deleted_at is null and t.key in ('change','change_model'))`, it.ElementID).Scan(&cabItem); err != nil {
					return nil, err
				}
				if !cabItem {
					continue
				}
			}
			ok, err := s.eng.CanRead(r.Context(), tx, a, it.ElementID)
			if err != nil {
				return nil, err
			}
			if ok {
				items = append(items, it)
			}
		}
		return map[string]any{"items": items}, nil
	})
}
