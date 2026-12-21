package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Catalogo di architettura (asset logici, applicazioni, team) e analisi tecnica delle
// richieste (asset citati, impatti per applicazione).

// tenantJSON esegue fn nel tenant e risponde con il risultato in JSON.
func tenantJSON[T any](s *Server, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (T, error)) {
	var out T
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: readOnly}, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, status, out)
}

func (s *Server) listTeams(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q, limit, ids := searchParams(r)
		if restricted, search := portalNamesOnly(p, q, ids); restricted && !search {
			return map[string]any{"items": []any{}}, nil
		}
		items, err := s.arch.TeamsSearch(r.Context(), tx, likeEscape(q), limit, ids)
		if err == nil && portalOnly(p) {
			names := make([]nameOnly, len(items))
			for i, t := range items {
				names[i] = nameOnly{ID: t.ID, Name: t.Name}
			}
			return map[string]any{"items": names}, nil
		}
		return map[string]any{"items": items}, err
	})
}

func (s *Server) teamWriter(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if !architecture.CanManageTeams(actorOf(r, p)) {
			s.engineError(w, r, engine.ErrForbidden)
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
	if !decodeJSON(w, r, &in) {
		return
	}
	key := strings.ToUpper(strings.TrimSpace(in.BoardKey))
	model := strings.TrimSpace(in.BoardModel)
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		if model != "" && !slices.ContainsFunc(work.Models(), func(m work.BoardModel) bool { return m.Key == model }) {
			return nil, engine.InvalidValue("board_model", "modello di board %q inesistente", model)
		}
		if key != "" {
			if err := checkBoardKey(ctx, tx, key); err != nil {
				return nil, err
			}
		}
		id, err := s.arch.CreateTeam(ctx, tx, actorOf(r, p), in.TeamInput)
		if err != nil {
			return nil, err
		}
		// Work management: il team nuovo riceve subito il suo spazio di delivery (chiave scelta o proposta).
		spaceID, err := work.EnsureTeamSpace(ctx, tx, actorOf(r, p), work.SpaceInput{TeamID: id, Key: key})
		if err != nil {
			return nil, err
		}
		if model != "" {
			if err := s.work.ApplyModelToSpace(ctx, tx, spaceID, model); err != nil {
				return nil, err
			}
		}
		return map[string]string{"id": id, "delivery_space_id": spaceID}, nil
	})
}

func (s *Server) updateTeam(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.TeamInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.arch.UpdateTeam(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) listAssets(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.arch.Assets(r.Context(), tx)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) createAsset(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.AssetInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		id, err := s.arch.CreateAsset(r.Context(), tx, actorOf(r, p), in)
		return map[string]string{"id": id}, err
	})
}

func (s *Server) addComponent(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		ApplicationID string `json:"application_id"`
		Relation      string `json:"relation"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.arch.AddComponent(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.ApplicationID, in.Relation)
	})
}

func (s *Server) removeComponent(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.arch.RemoveComponent(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("app"))
	})
}

func (s *Server) listApplications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q, limit, ids := searchParams(r)
		fetch := limit
		if limit > 0 {
			fetch++
		}
		_, offset := pageParams(r)
		items, err := s.arch.ApplicationsPage(r.Context(), tx, q, fetch, ids, offset)
		more := limit > 0 && len(items) > limit
		if more {
			items = items[:limit]
		}
		if err == nil && portalOnly(p) {
			// Al richiedente l'applicazione serve solo per indicarla: nome e codice, non criticità, dati e team.
			names := make([]nameOnly, len(items))
			for i, a := range items {
				names[i] = nameOnly{ID: a.ID, Key: a.Key, Code: a.Code, Name: a.Name}
			}
			return map[string]any{"items": names, "more": more}, nil
		}
		return map[string]any{"items": items, "more": more}, err
	})
}

func (s *Server) createApplication(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.ApplicationInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*architecture.Application, error) {
		return s.arch.CreateApplication(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) updateApplication(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.ApplicationInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Application, error) {
		return s.arch.UpdateApplication(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) importApplications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		CSV string `json:"csv"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	dry := r.URL.Query().Get("dry_run") == "true"
	var rep *architecture.ImportReport
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		rep, err = s.arch.ImportApplications(r.Context(), tx, actorOf(r, p), in.CSV, dry)
		return err
	})
	if err != nil && !(errors.Is(err, architecture.ErrDryRun) && rep != nil) {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) analysis(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*architecture.Analysis, error) {
		return s.arch.Analysis(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) citeAsset(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		AssetID string `json:"asset_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.arch.CiteAsset(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.AssetID)
	})
}

func (s *Server) unciteAsset(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.arch.UnciteAsset(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), r.PathValue("asset"))
	})
}

func (s *Server) createImpact(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.ImpactInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*architecture.Impact, error) {
		return s.arch.CreateImpact(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

// reorderImpacts scrive l'ordine di priorità delle aree toccate della richiesta (architecture/impacts_order.go).
func (s *Server) reorderImpacts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Analysis, error) {
		return s.arch.ReorderImpacts(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.IDs)
	})
}

func (s *Server) updateImpact(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.ImpactInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Impact, error) {
		return s.arch.UpdateImpact(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}
