package devsecops

import (
	"errors"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github"
	"regia/internal/platform/auth"
)

func sourceModules(r *http.Request, tx pgx.Tx) (bool, error) {
	off, err := shared.OffModules(r.Context(), tx)
	if err != nil {
		return false, err
	}
	if off["architecture"] || off["devsecops"] {
		return false, engine.ErrForbidden
	}
	return !off["discovery"], nil
}

// sourceCandidates cerca i repository GitHub da collegare a un'applicazione come fonte; con scope=readers
// cerca invece le persone e i gruppi a cui delegare la lettura. I risultati sono limitati e `more` indica se
// ce ne sono altri.
func (s *Server) sourceCandidates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		available, err := sourceModules(r, tx)
		if err != nil {
			return nil, err
		}
		if r.URL.Query().Get("scope") == "readers" {
			if !available {
				return nil, engine.ErrForbidden
			}
			people, x := github.ReaderCandidates(r.Context(), tx, r.URL.Query().Get("q"))
			return moreOut{Items: people[:min(len(people), 20)], More: len(people) > 20}, x
		}
		rows, err := github.SourceCandidates(r.Context(), tx, r.URL.Query().Get("q"))
		return moreOut{Items: rows[:min(len(rows), 30)], More: len(rows) > 30}, err
	})
}

// applicationSources legge (GET) o modifica (PUT) le fonti di codice collegate a un'applicazione e le persone
// che le possono leggere. Serve una sessione di una persona; la modifica di fonti e lettori richiede che il
// collegamento a GitHub sia disponibile.
func (s *Server) applicationSources(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in github.SourceChange
	read := r.Method == http.MethodGet
	if !read && !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, read, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if s.GitHub == nil || p.SessionID == "" || p.TokenID != "" || p.AuthMethod == "oauth" || p.MemberType != "standard" {
			return nil, engine.ErrForbidden
		}
		available, err := sourceModules(r, tx)
		if err != nil {
			return nil, err
		}
		actor := shared.ActorOf(r, p)
		ctx := r.Context()
		app, err := s.Engine.Get(ctx, tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if !read {
			if (in.Enabled || in.Readers != nil) && !available {
				return nil, engine.ErrForbidden
			}
			in.PreserveAccess = !available && !in.Remove
			err = s.GitHub.ChangeSource(ctx, tx, actor, ghActor(r, p), app.ID, in)
			var ghErr *github.Error
			if errors.As(err, &ghErr) {
				return nil, engine.ErrConflict
			}
			if err != nil {
				return nil, err
			}
		}
		catalog, err := github.ApplicationSources(ctx, tx, actor, app.ID)
		if !available {
			catalog.Readers = nil
		}
		return sourcesOut{Configure: catalog.Configure, Discovery: available, Edit: catalog.Edit, Items: catalog.Items, Readers: catalog.Readers}, err
	})
}
