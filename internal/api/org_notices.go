package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/auth"
)

// Avvisi dell'organizzazione (docs/sviluppo/avvisi-organizzazione.md): regole «quando una richiesta
// entra in una fase, avvisa un gruppo». Le configura il responsabile del processo o l'amministratore;
// i permessi li decide il motore (CanConfigure su processes/process/<chiave>).
//
//	GET    /api/v1/org-notification-rules?process=   le regole (di un processo, o tutte) con processi, fasi e liste di scelta
//	POST   /api/v1/org-notification-rules            crea {process, event, stage, when, recipients, email, message, enabled}
//	PUT    /api/v1/org-notification-rules/{id}       sostituisce i campi (il processo resta)
//	DELETE /api/v1/org-notification-rules/{id}       cancella
func (s *Server) noticesOrgRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/org-notification-rules", inTenant(s.listOrgRules))
	mux.HandleFunc("POST /api/v1/org-notification-rules", inTenant(s.createOrgRule))
	mux.HandleFunc("PUT /api/v1/org-notification-rules/{id}", inTenant(s.updateOrgRule))
	mux.HandleFunc("DELETE /api/v1/org-notification-rules/{id}", inTenant(s.deleteOrgRule))
}

func (s *Server) listOrgRules(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.OrgRuleList, error) {
		return s.eng.ListOrgRules(r.Context(), tx, actorOf(r, p), r.URL.Query().Get("process"))
	})
}

func (s *Server) createOrgRule(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.OrgRuleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.OrgRule, error) {
		return s.eng.CreateOrgRule(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) updateOrgRule(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.OrgRuleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.OrgRule, error) {
		return s.eng.UpdateOrgRule(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) deleteOrgRule(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, s.eng.DeleteOrgRule(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}
