package assignments

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/assignments"
	"regia/internal/platform/auth"
	"regia/internal/platform/separation"
)

func (s *Server) assignmentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/org/units/{id}/assignments", shared.InTenant(s.unitAssignments))
	mux.HandleFunc("POST /api/v1/org/units/{id}/assignments", shared.InTenant(s.assignOnUnit))
	mux.HandleFunc("POST /api/v1/org/units/{id}/assignments/preview", shared.InTenant(s.previewAssignment))
	mux.HandleFunc("POST /api/v1/assignments/{id}/revoke", shared.InTenant(s.revokeAssignment))
	mux.HandleFunc("GET /api/v1/members/{id}/assignments", shared.InTenant(s.memberAssignments))
	mux.HandleFunc("GET /api/v1/elements/{id}/sharing", shared.InTenant(s.elementSharing))
	mux.HandleFunc("PUT /api/v1/elements/{id}/shares/{unit}", shared.InTenant(s.shareElement))
	mux.HandleFunc("DELETE /api/v1/elements/{id}/shares/{unit}", shared.InTenant(s.unshareElement))
	mux.HandleFunc("PUT /api/v1/elements/{id}/unit", shared.InTenant(s.setElementUnit))
}

// assignedOut è la risposta alla creazione di un incarico: identificativo e avvisi di separazione dei compiti.
type assignedOut struct {
	ID       string               `json:"id"`
	Warnings []separation.Warning `json:"warnings"`
}

type memberAssignmentsOut struct {
	Items []assignments.Assignment `json:"items"`
}

type unitAssignmentsOut struct {
	Items []assignments.Assignment `json:"items"`
	// Roles sono i ruoli che chi legge può assegnare sull'unità: vuoto, niente pulsante.
	Roles []assignments.RoleOption `json:"roles"`
}

func (s *Server) unitAssignments(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	a := shared.ActorOf(r, p)
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*unitAssignmentsOut, error) {
		items, err := assignments.ForUnit(r.Context(), tx, a, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		roles, err := assignments.AssignableRoles(r.Context(), tx, a, r.PathValue("id"))
		return &unitAssignmentsOut{Items: items, Roles: roles}, err
	})
}

func (s *Server) assignOnUnit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in assignments.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*assignedOut, error) {
		id, warnings, err := assignments.Assign(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
		return &assignedOut{ID: id, Warnings: warnings}, err
	})
}

// previewAssignment dice, prima del salvataggio, se l'incarico metterebbe insieme ruoli incompatibili.
func (s *Server) previewAssignment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in assignments.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*assignments.Check, error) {
		return assignments.Preview(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) revokeAssignment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, assignments.Revoke(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

func (s *Server) memberAssignments(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*memberAssignmentsOut, error) {
		items, err := assignments.ForMember(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return &memberAssignmentsOut{Items: items}, err
	})
}

func (s *Server) elementSharing(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*assignments.Sharing, error) {
		return assignments.SharingOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) shareElement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in assignments.ShareInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, assignments.SetShare(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("unit"), in)
	})
}

func (s *Server) unshareElement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, assignments.RemoveShare(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("unit"))
	})
}

func (s *Server) setElementUnit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		UnitID string `json:"unit_id"`
		Reason string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, assignments.SetUnit(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.UnitID, in.Reason)
	})
}
