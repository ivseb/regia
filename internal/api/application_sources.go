package api

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github"
	"regia/internal/platform/auth"
)

func sourceModules(r *http.Request, tx pgx.Tx) (bool, error) {
	off, err := offModules(r.Context(), tx)
	if err != nil {
		return false, err
	}
	if off["architecture"] || off["devsecops"] {
		return false, engine.ErrForbidden
	}
	return !off["discovery"], nil
}

func (s *Server) sourceCandidates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if _, err := sourceModules(r, tx); err != nil {
			return nil, err
		}
		rows, err := github.SourceCandidates(r.Context(), tx, r.URL.Query().Get("q"))
		return map[string]any{"items": rows[:min(len(rows), 30)], "more": len(rows) > 30}, err
	})
}

func (s *Server) applicationSources(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in github.SourceChange
	read := r.Method == http.MethodGet
	if !read && !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, read, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.gh == nil || p.SessionID == "" || p.TokenID != "" || p.AuthMethod == "oauth" || p.MemberType != "standard" {
			return nil, engine.ErrForbidden
		}
		available, err := sourceModules(r, tx)
		if err != nil {
			return nil, err
		}
		actor := actorOf(r, p)
		ctx := r.Context()
		app, err := s.eng.Get(ctx, tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if !read {
			if in.Enabled && !available {
				return nil, engine.ErrForbidden
			}
			err = s.gh.ChangeSource(ctx, tx, actor, ghActor(r, p), app.ID, in)
			var ghErr *github.Error
			if errors.As(err, &ghErr) {
				return nil, engine.ErrConflict
			}
			if err != nil {
				return nil, err
			}
		}
		catalog, err := github.ApplicationSources(ctx, tx, actor, app.ID)
		return map[string]any{"items": catalog.Items, "configure": catalog.Configure, "edit": catalog.Edit, "discovery": available}, err
	})
}
