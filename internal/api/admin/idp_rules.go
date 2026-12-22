package admin

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/identityrules"
	"regia/internal/platform/auth"
)

func (s *Server) idpRuleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/idp/rules", shared.AdminOnly(s.idpRules))
	mux.HandleFunc("POST /api/v1/admin/idp/rules/preview", shared.AdminSession(s.idpRulePreview))
	mux.HandleFunc("POST /api/v1/admin/idp/rules", shared.AdminSession(s.idpRuleCreate))
	mux.HandleFunc("DELETE /api/v1/admin/idp/rules/{id}", shared.AdminSession(s.idpRuleDelete))
	mux.HandleFunc("GET /api/v1/admin/idp/unplaced", shared.AdminOnly(s.idpUnplaced))
	mux.HandleFunc("POST /api/v1/admin/idp/unplaced/locate", shared.AdminSession(s.idpLocate))
	mux.HandleFunc("POST /api/v1/assignments/{id}/confirm", shared.InTenant(s.confirmAssignment))
}

// idpRules elenca le regole che assegnano ruoli in base ai dati dell'identity provider, con i ruoli assegnabili.
func (s *Server) idpRules(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (idpRulesResponse, error) {
		items, err := identityrules.List(r.Context(), tx)
		if err != nil {
			return idpRulesResponse{}, err
		}
		roles, err := identityrules.RoleOptions(r.Context(), tx)
		return idpRulesResponse{Items: items, Roles: roles}, err
	})
}

// idpRulePreview conta chi riceverebbe il ruolo dalla regola indicata, senza salvare nulla.
func (s *Server) idpRulePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in identityrules.RuleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*identityrules.Preview, error) {
		return identityrules.PreviewRule(r.Context(), tx, in)
	})
}

// idpRuleCreate crea una regola di assegnazione dei ruoli e ricalcola le persone del gruppo dell'identity provider.
// Serve essere amministratore dell'organizzazione.
func (s *Server) idpRuleCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in identityrules.RuleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (map[string]string, error) {
		id, err := identityrules.Create(r.Context(), tx, shared.ActorOf(r, p), in)
		return map[string]string{"id": id}, err
	})
}

// idpRuleDelete elimina una regola di assegnazione: gli incarichi che dava cadono, e solo quelli.
// Serve essere amministratore dell'organizzazione.
func (s *Server) idpRuleDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, identityrules.Delete(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// idpUnplaced elenca i reparti dell'identity provider non ancora collocati in un'unità, raggruppati per valore.
func (s *Server) idpUnplaced(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (unplacedResponse, error) {
		items, err := identityrules.UnplacedQueue(r.Context(), tx)
		return unplacedResponse{Items: items}, err
	})
}

// idpLocate collega un reparto a un'unità e ricolloca le persone che lo portano; restituisce quante sono.
// Serve essere amministratore dell'organizzazione.
func (s *Server) idpLocate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Value  string `json:"value"`
		UnitID string `json:"unit_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]int, error) {
		n, err := identityrules.Locate(r.Context(), tx, shared.ActorOf(r, p), in.Value, in.UnitID)
		return map[string]int{"people": n}, err
	})
}

// confirmAssignment conferma un incarico in scadenza di conferma: la scadenza viene tolta e l'incarico resta.
// Può farlo chi amministra o il responsabile dell'unità dell'incarico.
func (s *Server) confirmAssignment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, identityrules.Confirm(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}
