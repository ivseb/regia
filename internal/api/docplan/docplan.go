package docplan

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/docplan"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// PlandocInit registra il piano documentale prima del ricalcolo delle fasi perché i documenti obbligatori possono impedire di rimuovere una fase.
func (s *Server) PlandocInit() {
	if s.Engine == nil || s.Knowledge == nil || s.Projects == nil {
		return
	}
	s.DocumentPlan = docplan.Register(s.Engine, s.Knowledge, s.Projects)
	// Fasi del modello secondo i dati del progetto: dopo i documenti, perché una fase con documenti richiesti resta.
	s.Engine.OnFieldsChanged(s.Projects.FieldsChanged)
}

func (s *Server) plandocRoutes(mux *http.ServeMux) {
	b := "/api/v1/projects"
	mux.HandleFunc("GET "+b+"/document-plan", shared.InTenant(s.docPlanConfig))
	mux.HandleFunc("GET "+b+"/document-plan/export", shared.InTenant(s.docPlanConfig))
	mux.HandleFunc("GET "+b+"/document-plan/history", shared.InTenant(s.docPlanHistory))
	mux.HandleFunc("POST "+b+"/document-plan/preview", shared.InTenant(s.docPlanPreview))
	mux.HandleFunc("PUT "+b+"/document-plan", shared.InTenant(s.docPlanSave))
	mux.HandleFunc("POST "+b+"/document-plan/import", shared.InTenant(s.docPlanSave))
	mux.HandleFunc("GET "+b+"/document-plan/pages/{key}/print", shared.InTenant(s.docPlanPrint))
	mux.HandleFunc("GET "+b+"/{ref}/document-plan", shared.InTenant(s.docPlanProject))
	mux.HandleFunc("POST "+b+"/{ref}/document-plan/recalc", shared.InTenant(s.docPlanRecalc))
	mux.HandleFunc("GET "+b+"/{ref}/document-plan/dossier", shared.InTenant(s.docPlanDossier))
	mux.HandleFunc("POST /api/v1/deliverables/{id}/complete", shared.InTenant(s.docPlanComplete))
	mux.HandleFunc("POST /api/v1/deliverables/{id}/remind", shared.InTenant(s.docPlanRemind))
	mux.HandleFunc("PUT /api/v1/deliverables/{id}/author", shared.InTenant(s.docPlanAuthor))
	mux.HandleFunc("GET /api/v1/plan-templates", shared.InTenant(s.planTemplates))
	mux.HandleFunc("PUT /api/v1/plan-templates/{key}", shared.InTenant(s.savePlanTemplate))
}

// itemsResponse avvolge un elenco nella chiave «items».
type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

// remindResponse è la scheda aggiornata dopo un sollecito, con l'esito: già sollecitato nelle ultime 24 ore e quanti avvisi sono partiti.
type remindResponse struct {
	View    *docplan.View `json:"view"`
	Already bool          `json:"already"`
	Sent    int           `json:"sent"`
}

// docPlanConfig restituisce il piano documentale di riferimento dell'organizzazione (fasi, documenti richiesti e regole); la stessa funzione serve anche l'esportazione.
func (s *Server) docPlanConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*docplan.Package, error) {
		return s.DocumentPlan.Config(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// docPlanHistory elenca le versioni salvate del piano documentale, dalla più recente.
func (s *Server) docPlanHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsResponse[docplan.Version], error) {
		items, err := s.DocumentPlan.History(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[docplan.Version]{Items: items}, err
	})
}

// docPlanPreview: «cosa cambia se salvi», senza scrivere.
func (s *Server) docPlanPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in docplan.Package
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*docplan.Preview, error) {
		return s.DocumentPlan.Preview(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// docPlanSave salva il piano documentale dell'organizzazione e risponde con il piano salvato; la stessa funzione serve anche l'importazione.
func (s *Server) docPlanSave(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in docplan.Package
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*docplan.Package, error) {
		return s.DocumentPlan.Save(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// docPlanProject restituisce la scheda del piano documentale di un progetto, con lo stato di ogni documento richiesto.
func (s *Server) docPlanProject(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*docplan.View, error) {
		return s.DocumentPlan.ProjectView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// docPlanRecalc ricalcola il piano documentale di un progetto e risponde con la scheda aggiornata.
func (s *Server) docPlanRecalc(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*docplan.View, error) {
		return s.DocumentPlan.Recalc(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// docPlanDossier restituisce il fascicolo dei documenti di un progetto.
func (s *Server) docPlanDossier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*docplan.Dossier, error) {
		return s.DocumentPlan.Dossier(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// docPlanPrint restituisce la pagina di stampa del documento indicato dalla chiave.
func (s *Server) docPlanPrint(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*docplan.Doc, error) {
		return s.DocumentPlan.PagePrint(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// docPlanAuthor cambia l'autore di un documento del piano, una persona (member_id) o un gruppo (group_id), e risponde con la scheda aggiornata.
// Lo può fare chi pianifica il progetto.
func (s *Server) docPlanAuthor(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID string `json:"member_id"`
		GroupID  string `json:"group_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*docplan.View, error) {
		return s.DocumentPlan.ChangeAuthor(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.MemberID, in.GroupID)
	})
}

// docPlanComplete segna come completato un documento del piano senza approvatore: il deliverable passa ad «accettato».
// Lo fa l'autore, e la pagina deve avere almeno una versione scritta dopo quella del modello.
func (s *Server) docPlanComplete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*docplan.View, error) {
		return s.DocumentPlan.Complete(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// docPlanRemind sollecita l'autore di un documento del piano; risponde con la scheda aggiornata e dice se era già stato sollecitato.
func (s *Server) docPlanRemind(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (remindResponse, error) {
		v, already, sent, err := s.DocumentPlan.Remind(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return remindResponse{View: v, Already: already, Sent: sent}, err
	})
}

// planTemplates elenca i modelli di piano: prima quelli di sistema, poi quelli dell'organizzazione.
func (s *Server) planTemplates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.PlanTemplates(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[projects.PlanTemplate]{Items: items}, err
	})
}

// savePlanTemplate crea o modifica un modello di piano dell'organizzazione, indicato dalla chiave nel percorso; serve amministrare l'organizzazione.
// I modelli di sistema non si cambiano; un modello archiviato non si offre più per i progetti nuovi, ma quelli già creati con lui restano come sono.
func (s *Server) savePlanTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PlanTemplate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	in.Key = r.PathValue("key")
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.PlanTemplate, error) {
		return s.Projects.SavePlanTemplate(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}
