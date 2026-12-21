package architecture

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	setuphttp "regia/internal/api/setup"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) listTeams(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q, limit, ids := shared.SearchParams(r)
		if restricted, search := shared.PortalNamesOnly(p, q, ids); restricted && !search {
			return map[string]any{"items": []any{}}, nil
		}
		items, err := s.Architecture.TeamsSearch(r.Context(), tx, shared.LikeEscape(q), limit, ids)
		if err == nil && shared.PortalOnly(p) {
			names := make([]shared.NameOnly, len(items))
			for i, t := range items {
				names[i] = shared.NameOnly{ID: t.ID, Name: t.Name}
			}
			return map[string]any{"items": names}, nil
		}
		return map[string]any{"items": items}, err
	})
}

func (s *Server) teamWriter(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return shared.InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if !architecture.CanManageTeams(shared.ActorOf(r, p)) {
			s.EngineError(w, r, engine.ErrForbidden)
			return
		}
		h(w, r, p)
	})
}

func (s *Server) createTeam(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		architecture.TeamInput
		// Board del team (pilota home lab, difetto 7): chiave scelta (vuota = proposta dal nome)
		// e modello (scrum, kanban, supporto; vuoto = board predefinita).
		BoardKey   string `json:"board_key"`
		BoardModel string `json:"board_model"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	key := strings.ToUpper(strings.TrimSpace(in.BoardKey))
	model := strings.TrimSpace(in.BoardModel)
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		if model != "" && !slices.ContainsFunc(work.Models(), func(m work.BoardModel) bool { return m.Key == model }) {
			return nil, engine.InvalidValue("board_model", "modello di board %q inesistente", model)
		}
		if key != "" {
			if err := setuphttp.CheckBoardKey(ctx, tx, key); err != nil {
				return nil, err
			}
		}
		id, err := s.Architecture.CreateTeam(ctx, tx, shared.ActorOf(r, p), in.TeamInput)
		if err != nil {
			return nil, err
		}
		// Work management: il team nuovo riceve subito il suo spazio di delivery (chiave scelta o proposta).
		spaceID, err := work.EnsureTeamSpace(ctx, tx, shared.ActorOf(r, p), work.SpaceInput{TeamID: id, Key: key})
		if err != nil {
			return nil, err
		}
		if model != "" {
			if err := s.Work.ApplyModelToSpace(ctx, tx, spaceID, model); err != nil {
				return nil, err
			}
		}
		return map[string]string{"id": id, "delivery_space_id": spaceID}, nil
	})
}

func (s *Server) updateTeam(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.TeamInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.UpdateTeam(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) listAssets(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Architecture.Assets(r.Context(), tx)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) createAsset(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.AssetInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		id, err := s.Architecture.CreateAsset(r.Context(), tx, shared.ActorOf(r, p), in)
		return map[string]string{"id": id}, err
	})
}

func (s *Server) addComponent(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		ApplicationID string `json:"application_id"`
		Relation      string `json:"relation"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.AddComponent(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.ApplicationID, in.Relation)
	})
}

func (s *Server) removeComponent(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.RemoveComponent(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("app"))
	})
}

func (s *Server) listApplications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q, limit, ids := shared.SearchParams(r)
		fetch := limit
		if limit > 0 {
			fetch++
		}
		_, offset := shared.PageParams(r)
		items, err := s.Architecture.ApplicationsPage(r.Context(), tx, q, fetch, ids, offset)
		more := limit > 0 && len(items) > limit
		if more {
			items = items[:limit]
		}
		if err == nil && shared.PortalOnly(p) {
			// Al richiedente l'applicazione serve solo per indicarla: nome e codice, non criticità, dati e team.
			names := make([]shared.NameOnly, len(items))
			for i, a := range items {
				names[i] = shared.NameOnly{ID: a.ID, Key: a.Key, Code: a.Code, Name: a.Name}
			}
			return map[string]any{"items": names, "more": more}, nil
		}
		return map[string]any{"items": items, "more": more}, err
	})
}

func (s *Server) createApplication(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.ApplicationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*architecture.Application, error) {
		return s.Architecture.CreateApplication(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) updateApplication(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.ApplicationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Application, error) {
		return s.Architecture.UpdateApplication(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) importApplications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		CSV string `json:"csv"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	dry := r.URL.Query().Get("dry_run") == "true"
	var rep *architecture.ImportReport
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		rep, err = s.Architecture.ImportApplications(r.Context(), tx, shared.ActorOf(r, p), in.CSV, dry)
		return err
	})
	if err != nil && !(errors.Is(err, architecture.ErrDryRun) && rep != nil) {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, rep)
}

func (s *Server) analysis(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*architecture.Analysis, error) {
		return s.Architecture.Analysis(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) citeAsset(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		AssetID string `json:"asset_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.CiteAsset(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.AssetID)
	})
}

func (s *Server) unciteAsset(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.UnciteAsset(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("asset"))
	})
}

func (s *Server) createImpact(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.ImpactInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*architecture.Impact, error) {
		return s.Architecture.CreateImpact(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// reorderImpacts scrive l'ordine di priorità delle aree toccate della richiesta (architecture/impacts_order.go).
func (s *Server) reorderImpacts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Analysis, error) {
		return s.Architecture.ReorderImpacts(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.IDs)
	})
}

func (s *Server) updateImpact(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.ImpactInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Impact, error) {
		return s.Architecture.UpdateImpact(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}
