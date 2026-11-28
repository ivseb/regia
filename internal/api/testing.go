package api

import (
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
)

// Gestione dei test (docs/sviluppo/test-management.md): piano dei test con casi, passi,
// cartelle e copertura. Modulo «testing».
//
//	POST   /api/v1/testing/setup                     prepara il modulo in un tenant esistente
//	GET    /api/v1/testing/spaces                    spazi con il piano dei test
//	GET    /api/v1/testing/plan?space=&folder=&deep=&q=&kind=&state=&limit=&offset=
//	POST   /api/v1/testing/folders                   nuova cartella
//	PUT    /api/v1/testing/folders/{id}              rinomina o sposta
//	DELETE /api/v1/testing/folders/{id}              cancella una cartella vuota
//	POST   /api/v1/testing/cases                     nuovo caso di test
//	GET    /api/v1/testing/cases/{ref}               dettaglio con i passi
//	PUT    /api/v1/testing/cases/{ref}               passi, precondizioni, cartella, tipo, applicazione
//	GET    /api/v1/testing/cases/{ref}/versions      versioni dei passi
//	POST   /api/v1/testing/cases/{ref}/verifies      collega un elemento verificato {"target"}
//	DELETE /api/v1/testing/cases/{ref}/verifies?target=
//	GET    /api/v1/testing/coverage/{ref}            casi che verificano un elemento

func (s *Server) testingInit(o Options) {
	if o.Engine == nil {
		return
	}
	s.tm = testmgmt.Register(o.Engine)
}

func (s *Server) testingRoutes(mux *http.ServeMux) {
	const base = "/api/v1/testing"
	mux.HandleFunc("POST "+base+"/setup", inTenant(s.tmSetup))
	mux.HandleFunc("GET "+base+"/spaces", inTenant(s.tmSpaces))
	mux.HandleFunc("GET "+base+"/plan", inTenant(s.tmPlan))
	mux.HandleFunc("POST "+base+"/folders", inTenant(s.tmCreateFolder))
	mux.HandleFunc("PUT "+base+"/folders/{id}", inTenant(s.tmUpdateFolder))
	mux.HandleFunc("DELETE "+base+"/folders/{id}", inTenant(s.tmDeleteFolder))
	mux.HandleFunc("POST "+base+"/cases", inTenant(s.tmCreateCase))
	mux.HandleFunc("GET "+base+"/cases/{ref}", inTenant(s.tmCase))
	mux.HandleFunc("PUT "+base+"/cases/{ref}", inTenant(s.tmUpdateCase))
	mux.HandleFunc("GET "+base+"/cases/{ref}/versions", inTenant(s.tmVersions))
	mux.HandleFunc("POST "+base+"/cases/{ref}/verifies", inTenant(s.tmLink))
	mux.HandleFunc("DELETE "+base+"/cases/{ref}/verifies", inTenant(s.tmUnlink))
	mux.HandleFunc("GET "+base+"/coverage/{ref}", inTenant(s.tmCoverage))
}

func (s *Server) tmSetup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]bool, error) {
		return s.tm.Setup(langCtx(r.Context(), tx, p), tx, actorOf(r, p))
	})
}

func (s *Server) tmSpaces(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.tm.Spaces(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) tmPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	f := testmgmt.PlanFilter{Space: q.Get("space"), Folder: q.Get("folder"), Deep: q.Get("deep") == "true", Q: q.Get("q"),
		Kind: q.Get("kind"), State: q.Get("state"), Limit: limit, Offset: offset}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Plan, error) {
		return s.tm.Plan(r.Context(), tx, actorOf(r, p), f)
	})
}

func (s *Server) tmCreateFolder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.FolderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.Folder, error) {
		return s.tm.CreateFolder(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) tmUpdateFolder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.FolderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Folder, error) {
		return s.tm.UpdateFolder(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) tmDeleteFolder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.tm.DeleteFolder(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) tmCreateCase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.CaseInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.CaseView, error) {
		return s.tm.CreateCase(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) tmCase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Non in sola lettura: un caso nato da «Nuovo elemento» riceve qui la sua estensione vuota.
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CaseView, error) {
		return s.tm.Case(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) tmUpdateCase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.CaseUpdate
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*testmgmt.CaseView, error) {
		return s.tm.UpdateCase(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) tmVersions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.tm.Versions(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) tmLink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Target string `json:"target"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*testmgmt.Cover, error) {
		return s.tm.Link(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), in.Target)
	})
}

func (s *Server) tmUnlink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.tm.Unlink(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("target"))
	})
}

func (s *Server) tmCoverage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*testmgmt.Coverage, error) {
		return s.tm.CoverageOf(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}
