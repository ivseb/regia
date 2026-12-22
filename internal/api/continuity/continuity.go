package continuity

import (
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/continuity"
	"regia/internal/platform/auth"
)

// ContinuityInit registra il modulo sul motore e collega le evidenze della conformità.
func (s *Server) ContinuityInit(o shared.Options) {
	if o.Engine == nil {
		return
	}
	s.Continuity = continuity.Register(o.Engine)
	s.Continuity.UseGRC(s.GRC)
}

// itemsResponse avvolge un elenco nella chiave «items».
type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

func (s *Server) continuityRoutes(mux *http.ServeMux) {
	const base = "/api/v1/continuity"
	mux.HandleFunc("GET "+base+"/settings", shared.InTenant(s.contSettings))
	mux.HandleFunc("PUT "+base+"/settings", shared.InTenant(s.contSaveSettings))
	mux.HandleFunc("GET "+base+"/settings/versions", shared.InTenant(s.contSettingsVersions))
	mux.HandleFunc("POST "+base+"/setup", shared.InTenant(s.contSetup))
	mux.HandleFunc("GET "+base+"/overview", shared.InTenant(s.contOverview))
	mux.HandleFunc("GET "+base+"/bia", shared.InTenant(s.contBIAList))
	mux.HandleFunc("POST "+base+"/bia", shared.InTenant(s.contCreateBIA))
	mux.HandleFunc("GET "+base+"/bia/{ref}", shared.InTenant(s.contBIA))
	mux.HandleFunc("PUT "+base+"/bia/{ref}", shared.InTenant(s.contUpdateBIA))
	mux.HandleFunc("POST "+base+"/bia/{ref}/approve", shared.InTenant(s.contApproveBIA))
	mux.HandleFunc("GET "+base+"/applications/{ref}", shared.InTenant(s.contApplication))
	mux.HandleFunc("GET "+base+"/capabilities/{ref}", shared.InTenant(s.contCapability))
	mux.HandleFunc("GET "+base+"/graph", shared.InTenant(s.contGraph))
	mux.HandleFunc("GET "+base+"/plans", shared.InTenant(s.contPlans))
	mux.HandleFunc("POST "+base+"/plans", shared.InTenant(s.contLinkPlan))
	mux.HandleFunc("DELETE "+base+"/plans", shared.InTenant(s.contUnlinkPlan))
	mux.HandleFunc("GET "+base+"/tests", shared.InTenant(s.contTests))
	mux.HandleFunc("POST "+base+"/tests", shared.InTenant(s.contCreateTest))
	mux.HandleFunc("GET "+base+"/tests/{ref}", shared.InTenant(s.contTest))
	mux.HandleFunc("PUT "+base+"/tests/{ref}", shared.InTenant(s.contUpdateTest))
}

func (s *Server) contSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.SettingsView, error) {
		return s.Continuity.Settings(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) contSaveSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.SettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*continuity.SettingsView, error) {
		return s.Continuity.SaveSettings(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) contSettingsVersions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Continuity.SettingsVersions(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[continuity.SettingsVersion]{Items: items}, err
	})
}

func (s *Server) contSetup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]bool, error) {
		return s.Continuity.Setup(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) contOverview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := continuity.OverviewFilter{Capability: q.Get("capability"), Team: q.Get("team"), Code: q.Get("code")}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.Overview, error) {
		return s.Continuity.Overview(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), f)
	})
}

func (s *Server) contBIAList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.BIAListView, error) {
		return s.Continuity.BIAList(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) contCreateBIA(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.BIAInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*continuity.BIAView, error) {
		return s.Continuity.CreateBIA(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) contBIA(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.BIAView, error) {
		return s.Continuity.BIA(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) contUpdateBIA(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.BIAUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*continuity.BIAView, error) {
		return s.Continuity.UpdateBIA(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) contApproveBIA(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.ApproveInput
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*continuity.BIAView, error) {
		return s.Continuity.ApproveBIA(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) contApplication(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.AppView, error) {
		return s.Continuity.Application(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) contCapability(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.CapView, error) {
		return s.Continuity.Capability(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) contGraph(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.GraphView, error) {
		return s.Continuity.Graph(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) contPlans(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Continuity.Plans(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[continuity.PlanRef]{Items: items}, err
	})
}

func (s *Server) contLinkPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.PlanInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*continuity.PlanRef, error) {
		return s.Continuity.LinkPlan(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) contUnlinkPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	in := continuity.PlanInput{Page: r.URL.Query().Get("page"), Target: r.URL.Query().Get("target")}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Continuity.UnlinkPlan(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) contTests(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.TestPlan, error) {
		return s.Continuity.TestsPlan(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), year)
	})
}

func (s *Server) contCreateTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.TestInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*continuity.TestView, error) {
		return s.Continuity.CreateTest(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) contTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.TestView, error) {
		return s.Continuity.Test(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) contUpdateTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.TestUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*continuity.TestView, error) {
		return s.Continuity.UpdateTest(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}
