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

// listTeams elenca i team, con ricerca testuale.
// Con `ids` restringe l'elenco alle voci indicate; il portale restituisce solo id e nome.
func (s *Server) listTeams(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q, limit, ids := shared.SearchParams(r)
		if restricted, search := shared.PortalNamesOnly(p, q, ids); restricted && !search {
			return itemsResponse[any]{Items: []any{}}, nil
		}
		items, err := s.Architecture.TeamsSearch(r.Context(), tx, shared.LikeEscape(q), limit, ids)
		if err == nil && shared.PortalOnly(p) {
			names := make([]shared.NameOnly, len(items))
			for i, t := range items {
				names[i] = shared.NameOnly{ID: t.ID, Name: t.Name}
			}
			return itemsResponse[shared.NameOnly]{Items: names}, nil
		}
		return itemsResponse[architecture.Team]{Items: items}, err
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

// createTeam crea un team insieme al suo spazio di delivery.
// Si può scegliere la chiave e il modello della board dello spazio; senza chiave la propone dal nome. Serve il permesso di gestire i team.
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
		return teamCreatedResponse{ID: id, DeliverySpaceID: spaceID}, nil
	})
}

// updateTeam modifica i dati di un team.
// Serve il permesso di gestire i team.
func (s *Server) updateTeam(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.TeamInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.UpdateTeam(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// listAssets elenca gli asset dell'architettura.
func (s *Server) listAssets(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Architecture.Assets(r.Context(), tx)
		return itemsResponse[architecture.Asset]{Items: items}, err
	})
}

// createAsset crea un asset dell'architettura e ne restituisce l'id.
func (s *Server) createAsset(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.AssetInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		id, err := s.Architecture.CreateAsset(r.Context(), tx, shared.ActorOf(r, p), in)
		return idResponse{ID: id}, err
	})
}

// addComponent aggiunge un'applicazione come componente di un asset, con il tipo di relazione.
func (s *Server) addComponent(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in addComponentInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.AddComponent(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.ApplicationID, in.Relation)
	})
}

// removeComponent toglie un'applicazione dai componenti di un asset.
func (s *Server) removeComponent(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.RemoveComponent(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("app"))
	})
}

// listApplications elenca le applicazioni, con ricerca testuale e paginazione.
// Con `ids` restringe l'elenco alle voci indicate; il portale restituisce solo id e nome.
func (s *Server) listApplications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q, limit, ids := shared.SearchParams(r)
		fetch := limit
		if limit > 0 {
			fetch++
		}
		_, offset := shared.PageParams(r)
		// Chi usa solo il portale non legge team e descrizione: non deve poterli indovinare cercandoli.
		details := r.URL.Query().Get("details") == "true" && !shared.PortalOnly(p)
		items, err := s.Architecture.ApplicationsPage(r.Context(), tx, architecture.ApplicationQuery{
			Q: shared.LikeEscape(q), Details: details, IDs: ids, Limit: fetch, Offset: offset})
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
			return pageResponse[shared.NameOnly]{Items: names, More: more}, nil
		}
		return pageResponse[architecture.Application]{Items: items, More: more}, err
	})
}

// createApplication crea un'applicazione nel catalogo.
func (s *Server) createApplication(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.ApplicationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*architecture.Application, error) {
		return s.Architecture.CreateApplication(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// updateApplication modifica i dati di un'applicazione; i campi non indicati restano come sono.
func (s *Server) updateApplication(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.ApplicationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Application, error) {
		return s.Architecture.UpdateApplication(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// importApplications importa applicazioni da un testo CSV.
// Con `dry_run=true` restituisce il rapporto dell'importazione senza salvare nulla.
func (s *Server) importApplications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in importCSVInput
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

// analysis restituisce l'analisi di architettura di una richiesta di demand: asset citati e impatti.
func (s *Server) analysis(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*architecture.Analysis, error) {
		return s.Architecture.Analysis(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// citeAsset cita un asset nell'analisi di una richiesta di demand.
func (s *Server) citeAsset(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in citeAssetInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.CiteAsset(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.AssetID)
	})
}

// unciteAsset toglie dall'analisi di una richiesta di demand un asset citato.
func (s *Server) unciteAsset(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.UnciteAsset(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("asset"))
	})
}

// createImpact registra un impatto di architettura su una richiesta di demand.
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
	var in reorderImpactsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Analysis, error) {
		return s.Architecture.ReorderImpacts(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.IDs)
	})
}

// updateImpact modifica un impatto di architettura.
func (s *Server) updateImpact(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.ImpactInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Impact, error) {
		return s.Architecture.UpdateImpact(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}
