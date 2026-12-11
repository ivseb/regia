package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/pianodoc"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// Piano documentale dei progetti (migrazioni 0311 e 0312, docs/sviluppo/progetti.md) e modelli di piano.
//
//	GET  /api/v1/projects/document-plan                       righe e impostazioni (element.read)
//	GET  /api/v1/projects/document-plan/export                lo stesso, come pacchetto JSON regia.document-plan/v1
//	PUT  /api/v1/projects/document-plan                       sostituisce il piano (tenant.admin); le righe mancanti si archiviano
//	POST /api/v1/projects/document-plan/import                come PUT: importa un pacchetto esportato
//	GET  /api/v1/projects/document-plan/pages/{key}/print     documento per la stampa: versione che vale, approvatori, impronta
//	GET  /api/v1/projects/{ref}/document-plan                 documenti richiesti al progetto, con l'avviso della variante di processo
//	POST /api/v1/deliverables/{id}/remind                      sollecita l'autore di un documento (chi pianifica il progetto)
//	POST /api/v1/projects/{ref}/document-plan/recalc          ricalcola i documenti richiesti (chi pianifica il progetto)
//	GET  /api/v1/projects/{ref}/document-plan/dossier         fascicolo: documenti, stato, versione, approvatori, impronta, testi
//	POST /api/v1/deliverables/{id}/complete                   l'autore completa un documento senza approvatore
//	PUT  /api/v1/deliverables/{id}/author                     cambia l'autore (persona o gruppo) finché il documento non è approvato
//	GET  /api/v1/plan-templates                      modelli di piano (di sistema e dell'organizzazione)
//	PUT  /api/v1/plan-templates/{key}                crea o modifica un modello dell'organizzazione (tenant.admin)

func (s *Server) pianodocInit() {
	if s.eng == nil || s.kb == nil || s.proj == nil {
		return
	}
	s.pdoc = pianodoc.Register(s.eng, s.kb, s.proj)
	// Fasi del modello secondo i dati del progetto: dopo i documenti, perché una fase con documenti richiesti resta.
	s.eng.OnFieldsChanged(s.proj.FieldsChanged)
}

func (s *Server) pianodocRoutes(mux *http.ServeMux) {
	b := "/api/v1/projects"
	mux.HandleFunc("GET "+b+"/document-plan", inTenant(s.docPlanConfig))
	mux.HandleFunc("GET "+b+"/document-plan/export", inTenant(s.docPlanConfig))
	mux.HandleFunc("GET "+b+"/document-plan/history", inTenant(s.docPlanHistory))
	mux.HandleFunc("POST "+b+"/document-plan/preview", inTenant(s.docPlanPreview))
	mux.HandleFunc("PUT "+b+"/document-plan", inTenant(s.docPlanSave))
	mux.HandleFunc("POST "+b+"/document-plan/import", inTenant(s.docPlanSave))
	mux.HandleFunc("GET "+b+"/document-plan/pages/{key}/print", inTenant(s.docPlanPrint))
	mux.HandleFunc("GET "+b+"/{ref}/document-plan", inTenant(s.docPlanProject))
	mux.HandleFunc("POST "+b+"/{ref}/document-plan/recalc", inTenant(s.docPlanRecalc))
	mux.HandleFunc("GET "+b+"/{ref}/document-plan/dossier", inTenant(s.docPlanDossier))
	mux.HandleFunc("POST /api/v1/deliverables/{id}/complete", inTenant(s.docPlanComplete))
	mux.HandleFunc("POST /api/v1/deliverables/{id}/remind", inTenant(s.docPlanRemind))
	mux.HandleFunc("PUT /api/v1/deliverables/{id}/author", inTenant(s.docPlanAuthor))
	mux.HandleFunc("GET /api/v1/plan-templates", inTenant(s.planTemplates))
	mux.HandleFunc("PUT /api/v1/plan-templates/{key}", inTenant(s.savePlanTemplate))
}

func (s *Server) docPlanConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*pianodoc.Package, error) {
		return s.pdoc.Config(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) docPlanHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		items, err := s.pdoc.History(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

// docPlanPreview: «cosa cambia se salvi», senza scrivere.
func (s *Server) docPlanPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in pianodoc.Package
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*pianodoc.Preview, error) {
		return s.pdoc.Preview(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) docPlanSave(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in pianodoc.Package
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*pianodoc.Package, error) {
		return s.pdoc.Save(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) docPlanProject(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*pianodoc.View, error) {
		return s.pdoc.ProjectView(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) docPlanRecalc(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*pianodoc.View, error) {
		return s.pdoc.Recalc(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) docPlanDossier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*pianodoc.Dossier, error) {
		return s.pdoc.Dossier(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) docPlanPrint(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*pianodoc.Doc, error) {
		return s.pdoc.PagePrint(r.Context(), tx, actorOf(r, p), r.PathValue("key"))
	})
}

// docPlanAuthor: «Cambia autore» (chi pianifica il progetto); risponde con la scheda aggiornata.
func (s *Server) docPlanAuthor(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID string `json:"member_id"`
		GroupID  string `json:"group_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*pianodoc.View, error) {
		return s.pdoc.ChangeAuthor(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.MemberID, in.GroupID)
	})
}

func (s *Server) docPlanComplete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*pianodoc.View, error) {
		return s.pdoc.Complete(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

// docPlanRemind: «Sollecita» l'autore di un documento del piano; risponde con la scheda e se era già stato sollecitato.
func (s *Server) docPlanRemind(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		v, already, sent, err := s.pdoc.Remind(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		return map[string]any{"view": v, "already": already, "sent": sent}, err
	})
}

func (s *Server) planTemplates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.proj.PlanTemplates(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) savePlanTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PlanTemplate
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Key = r.PathValue("key")
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.PlanTemplate, error) {
		return s.proj.SavePlanTemplate(r.Context(), tx, actorOf(r, p), in)
	})
}
