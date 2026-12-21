package elements

import (
	"encoding/json"
	"errors"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) fieldsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/fields", shared.InTenant(s.listFields))
	mux.HandleFunc("POST /api/v1/fields", shared.InTenant(s.createField))
	mux.HandleFunc("GET /api/v1/fields/catalog", shared.InTenant(s.fieldsCatalog))
	mux.HandleFunc("GET /api/v1/fields/export", shared.InTenant(s.exportFields))
	mux.HandleFunc("POST /api/v1/fields/import", shared.InTenant(s.importFields))
	mux.HandleFunc("GET /api/v1/fields/{ref}", shared.InTenant(s.getField))
	mux.HandleFunc("PATCH /api/v1/fields/{ref}", shared.InTenant(s.updateField))
	mux.HandleFunc("DELETE /api/v1/fields/{ref}", shared.InTenant(s.deleteField))
	mux.HandleFunc("PUT /api/v1/fields/{ref}/options", shared.InTenant(s.saveFieldOptions))
	mux.HandleFunc("PUT /api/v1/fields/{ref}/types/{type}", shared.InTenant(s.associateField))
	mux.HandleFunc("DELETE /api/v1/fields/{ref}/types/{type}", shared.InTenant(s.dissociateField))
	mux.HandleFunc("PUT /api/v1/types/{key}/fields/order", shared.InTenant(s.reorderTypeFields))
	mux.HandleFunc("GET /api/v1/types/{key}/fields", shared.InTenant(s.typeFields))
	mux.HandleFunc("GET /api/v1/elements/{ref}/links", shared.InTenant(s.elementLinks))
	mux.HandleFunc("GET /api/v1/groups", shared.InTenant(s.listGroups))
	s.blocksRoutes(mux) // blocchi per fase dei campi (blocks.go)
	s.linksRoutes(mux)  // collegamenti dalla scheda (item_links.go)
}

func (s *Server) listFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Engine.ListFields(r.Context(), tx, shared.ActorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) fieldsCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.FieldCatalog, error) {
		return s.Engine.FieldsCatalog(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) getField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.GetField(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) createField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.FieldInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.CreateField(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) updateField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.FieldInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.UpdateField(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) deleteField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Engine.DeleteField(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) saveFieldOptions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Options []engine.OptionInput `json:"options"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.SaveOptions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Options)
	})
}

func (s *Server) associateField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.AssocInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.AssociateField(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("type"), in)
	})
}

func (s *Server) dissociateField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.DissociateField(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("type"))
	})
}

func (s *Server) reorderTypeFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Fields []string `json:"fields"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Engine.ReorderTypeFields(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Fields)
	})
}

func (s *Server) exportFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out *engine.FieldsBundle
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.ExportFields(r.Context(), tx, shared.ActorOf(r, p))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="fields.json"`)
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}

// errFieldsDryRun annulla la transazione dell'import di prova dopo aver calcolato l'esito.
var errFieldsDryRun = errors.New("import di prova")

func (s *Server) importFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var raw json.RawMessage
	if !shared.DecodeJSON(w, r, &raw) {
		return
	}
	b, err := engine.ParseFieldsBundle(raw)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	dry := r.URL.Query().Get("dry_run") == "true"
	var rep *engine.ImportReport
	err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		if rep, err = s.Engine.ImportFields(r.Context(), tx, shared.ActorOf(r, p), b); err != nil {
			return err
		}
		if dry {
			return errFieldsDryRun
		}
		return nil
	})
	if err != nil && !errors.Is(err, errFieldsDryRun) {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"report": rep, "dry_run": dry})
}

func (s *Server) typeFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Engine.TypeFields(r.Context(), tx, r.PathValue("key"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) elementLinks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.Links, error) {
		actor := shared.ActorOf(r, p)
		el, err := s.Engine.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return s.Engine.ElementLinks(r.Context(), tx, actor, el)
	})
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q, limit, ids := shared.SearchParams(r)
		if restricted, search := shared.PortalNamesOnly(p, q, ids); restricted && !search {
			return map[string]any{"items": []any{}}, nil
		}
		items, err := admin.SearchGroups(r.Context(), tx, shared.LikeEscape(q), ids, limit)
		return map[string]any{"items": items}, err
	})
}
