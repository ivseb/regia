package views

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/views"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

func viewerOf(p *auth.Principal) views.Viewer {
	return views.Viewer{MemberID: p.MemberID, Admin: p.Can(rbac.TenantAdmin)}
}

func (s *Server) viewsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/views", shared.InTenant(s.listViews))
	mux.HandleFunc("POST /api/v1/views", shared.InTenant(s.createView))
	mux.HandleFunc("GET /api/v1/views/favorites", shared.InTenant(s.favoriteViews))
	mux.HandleFunc("GET /api/v1/views/groups", shared.InTenant(s.viewGroups))
	mux.HandleFunc("PUT /api/v1/views/default", shared.InTenant(s.defaultView))
	mux.HandleFunc("GET /api/v1/views/{id}", shared.InTenant(s.getView))
	mux.HandleFunc("PATCH /api/v1/views/{id}", shared.InTenant(s.updateView))
	mux.HandleFunc("DELETE /api/v1/views/{id}", shared.InTenant(s.deleteView))
	mux.HandleFunc("POST /api/v1/views/{id}/duplicate", shared.InTenant(s.duplicateView))
	mux.HandleFunc("PUT /api/v1/views/{id}/favorite", shared.InTenant(s.favoriteView))
}

func (s *Server) auditView(r *http.Request, tx pgx.Tx, p *auth.Principal, action, id string) error {
	return audit.Append(r.Context(), tx, audit.Event{Action: action, EntityType: "view", EntityID: id,
		ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: shared.ClientIP(r)})
}

// itemsOut è l'involucro «items» delle liste.
type itemsOut[T any] struct {
	Items []T `json:"items"`
}

func (s *Server) listViews(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[views.View], error) {
		items, err := views.List(r.Context(), tx, viewerOf(p), r.URL.Query().Get("page"))
		return itemsOut[views.View]{Items: items}, err
	})
}

func (s *Server) getView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*views.View, error) {
		return views.Get(r.Context(), tx, viewerOf(p), r.PathValue("id"))
	})
}

func (s *Server) createView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in views.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*views.View, error) {
		v, err := views.Create(r.Context(), tx, viewerOf(p), in)
		if err != nil {
			return nil, err
		}
		return v, s.auditView(r, tx, p, "view.create", v.ID)
	})
}

func (s *Server) updateView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in views.Patch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*views.View, error) {
		v, err := views.Update(r.Context(), tx, viewerOf(p), r.PathValue("id"), in)
		if err != nil {
			return nil, err
		}
		return v, s.auditView(r, tx, p, "view.update", v.ID)
	})
}

func (s *Server) deleteView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		id := r.PathValue("id")
		if err := views.Delete(r.Context(), tx, viewerOf(p), id); err != nil {
			return nil, err
		}
		return nil, s.auditView(r, tx, p, "view.delete", id)
	})
}

func (s *Server) duplicateView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Name string `json:"name"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*views.View, error) {
		v, err := views.Duplicate(r.Context(), tx, viewerOf(p), r.PathValue("id"), in.Name)
		if err != nil {
			return nil, err
		}
		return v, s.auditView(r, tx, p, "view.create", v.ID)
	})
}

func (s *Server) favoriteView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Favorite bool `json:"favorite"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, views.SetFavorite(r.Context(), tx, viewerOf(p), r.PathValue("id"), in.Favorite)
	})
}

// defaultView: PUT /views/default {page, view_id (vuoto = nessuna), for: "me" | "tenant"}.
func (s *Server) defaultView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Page   string `json:"page"`
		ViewID string `json:"view_id"`
		For    string `json:"for"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		if err := views.SetDefault(r.Context(), tx, viewerOf(p), in.Page, in.ViewID, in.For == "tenant"); err != nil {
			return nil, err
		}
		return nil, s.auditView(r, tx, p, "view.default", in.ViewID)
	})
}

func (s *Server) viewGroups(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[views.Group], error) {
		items, err := views.ShareGroups(r.Context(), tx, viewerOf(p))
		return itemsOut[views.Group]{Items: items}, err
	})
}

func (s *Server) favoriteViews(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[views.Favorite], error) {
		items, err := views.Favorites(r.Context(), tx, s.Engine, shared.ActorOf(r, p), viewerOf(p))
		return itemsOut[views.Favorite]{Items: items}, err
	})
}
