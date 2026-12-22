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

// contSettings restituisce la configurazione della continuità operativa dell'organizzazione.
func (s *Server) contSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.SettingsView, error) {
		return s.Continuity.Settings(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

// contSaveSettings salva una nuova versione della configurazione della continuità operativa. Serve `continuity.admin`.
func (s *Server) contSaveSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.SettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*continuity.SettingsView, error) {
		return s.Continuity.SaveSettings(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// contSettingsVersions elenca le versioni della configurazione della continuità operativa, dalla più recente.
func (s *Server) contSettingsVersions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Continuity.SettingsVersions(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[continuity.SettingsVersion]{Items: items}, err
	})
}

// contSetup prepara il modulo di continuità operativa in un'organizzazione esistente. Serve `continuity.admin` o `tenant.admin`.
func (s *Server) contSetup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]bool, error) {
		return s.Continuity.Setup(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

// contOverview calcola le incoerenze di continuità dell'organizzazione; si restringe con `capability`, `team` e `code`.
func (s *Server) contOverview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := continuity.OverviewFilter{Capability: q.Get("capability"), Team: q.Get("team"), Code: q.Get("code")}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.Overview, error) {
		return s.Continuity.Overview(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), f)
	})
}

// contBIAList elenca le capability, in albero, con la loro analisi d'impatto (BIA).
func (s *Server) contBIAList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.BIAListView, error) {
		return s.Continuity.BIAList(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// contCreateBIA avvia l'analisi d'impatto (BIA) di una capability. Serve `continuity.write`.
func (s *Server) contCreateBIA(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.BIAInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*continuity.BIAView, error) {
		return s.Continuity.CreateBIA(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// contBIA restituisce il dettaglio di un'analisi d'impatto (BIA).
func (s *Server) contBIA(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.BIAView, error) {
		return s.Continuity.BIA(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// contUpdateBIA modifica un'analisi d'impatto (BIA) in bozza. Serve `continuity.write`.
func (s *Server) contUpdateBIA(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.BIAUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*continuity.BIAView, error) {
		return s.Continuity.UpdateBIA(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// contApproveBIA approva un'analisi d'impatto (BIA) in revisione e ne congela la versione. Serve `continuity.approve`.
func (s *Server) contApproveBIA(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.ApproveInput
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*continuity.BIAView, error) {
		return s.Continuity.ApproveBIA(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// contApplication restituisce la continuità di un'applicazione.
func (s *Server) contApplication(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.AppView, error) {
		return s.Continuity.Application(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// contCapability restituisce la continuità di una capability.
func (s *Server) contCapability(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.CapView, error) {
		return s.Continuity.Capability(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// contGraph restituisce i dati del livello «Continuità» della mappa.
func (s *Server) contGraph(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.GraphView, error) {
		return s.Continuity.Graph(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// contPlans elenca tutti i piani di continuità collegati.
func (s *Server) contPlans(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Continuity.Plans(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[continuity.PlanRef]{Items: items}, err
	})
}

// contLinkPlan collega una pagina della Knowledge come piano di continuità di un oggetto. Serve `continuity.write`.
func (s *Server) contLinkPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.PlanInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*continuity.PlanRef, error) {
		return s.Continuity.LinkPlan(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// contUnlinkPlan scollega un piano di continuità da un oggetto; `page` e `target` stanno nella query. Serve `continuity.write`.
func (s *Server) contUnlinkPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	in := continuity.PlanInput{Page: r.URL.Query().Get("page"), Target: r.URL.Query().Get("target")}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Continuity.UnlinkPlan(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// contTests restituisce il piano annuale dei test di resilienza (`year`): le funzioni critiche e ogni oggetto con un test nell'anno, con l'ultimo eseguito.
func (s *Server) contTests(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.TestPlan, error) {
		return s.Continuity.TestsPlan(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), year)
	})
}

// contCreateTest pianifica un test di resilienza. Serve `continuity.write`.
func (s *Server) contCreateTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.TestInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*continuity.TestView, error) {
		return s.Continuity.CreateTest(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// contTest restituisce il dettaglio di un test di resilienza.
func (s *Server) contTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*continuity.TestView, error) {
		return s.Continuity.Test(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// contUpdateTest modifica un test di resilienza; un test chiuso o annullato non cambia più. Serve `continuity.write`.
func (s *Server) contUpdateTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in continuity.TestUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*continuity.TestView, error) {
		return s.Continuity.UpdateTest(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}
