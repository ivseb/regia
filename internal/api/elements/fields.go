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

// listFields elenca i campi personalizzati.
func (s *Server) listFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (fieldListResponse, error) {
		items, err := s.Engine.ListFields(r.Context(), tx, shared.ActorOf(r, p))
		return fieldListResponse{Items: items}, err
	})
}

// fieldsCatalog restituisce i riferimenti per l'editor dei campi.
// Serve il permesso di amministrare i campi.
func (s *Server) fieldsCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.FieldCatalog, error) {
		return s.Engine.FieldsCatalog(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// getField restituisce la configurazione di un campo personalizzato.
func (s *Server) getField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.GetField(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// createField crea un campo personalizzato.
func (s *Server) createField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.FieldInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.CreateField(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// updateField modifica un campo personalizzato.
func (s *Server) updateField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.FieldInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.UpdateField(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// deleteField elimina un campo personalizzato.
func (s *Server) deleteField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Engine.DeleteField(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// saveFieldOptions salva l'elenco delle opzioni di un campo, nell'ordine dato.
// Le opzioni tolte si eliminano se nessun elemento le usa, altrimenti si archiviano e i valori restano leggibili.
func (s *Server) saveFieldOptions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in saveOptionsRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.SaveOptions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Options)
	})
}

// associateField associa un campo a un tipo di elemento.
func (s *Server) associateField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.AssocInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.AssociateField(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("type"), in)
	})
}

// dissociateField toglie l'associazione di un campo a un tipo di elemento.
func (s *Server) dissociateField(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.FieldConfig, error) {
		return s.Engine.DissociateField(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("type"))
	})
}

// reorderTypeFields imposta l'ordine dei campi di un tipo di elemento.
func (s *Server) reorderTypeFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reorderFieldsRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Engine.ReorderTypeFields(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in.Fields)
	})
}

// exportFields scarica i campi personalizzati come pacchetto JSON (`fields.json`).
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

// importFields importa un pacchetto di campi personalizzati.
// Con `dry_run=true` restituisce il rapporto senza salvare nulla.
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
	shared.WriteJSON(w, http.StatusOK, importFieldsResponse{Report: rep, DryRun: dry})
}

// typeFields elenca i campi di un tipo per i moduli di creazione, senza quelli archiviati.
func (s *Server) typeFields(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (typeFieldsResponse, error) {
		items, err := s.Engine.TypeFields(r.Context(), tx, r.PathValue("key"))
		return typeFieldsResponse{Items: items}, err
	})
}

// elementLinks restituisce genitore, figli (al massimo 200) e relazioni di un elemento nei due versi.
// Chi non può leggere gli elementi (richiedente del portale) vede solo ciò che potrebbe aprire.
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

// listGroups elenca i gruppi, con ricerca testuale.
// Con `ids` restringe l'elenco alle voci indicate; il portale restituisce un elenco vuoto senza ricerca.
func (s *Server) listGroups(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (groupListResponse, error) {
		q, limit, ids := shared.SearchParams(r)
		if restricted, search := shared.PortalNamesOnly(p, q, ids); restricted && !search {
			return groupListResponse{Items: []admin.GroupRef{}}, nil
		}
		items, err := admin.SearchGroups(r.Context(), tx, shared.LikeEscape(q), ids, limit)
		return groupListResponse{Items: items}, err
	})
}
