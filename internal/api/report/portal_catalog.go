package report

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
)

// Catalogo del portale: le voci con il loro modulo e l'instradamento (docs/development/portal-catalog.md).
func (s *Server) portalCatalogRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/portal/catalog", shared.InTenant(s.catalogConfig))
	mux.HandleFunc("POST /api/v1/portal/catalog", shared.InTenant(s.createCatalogEntry))
	mux.HandleFunc("PUT /api/v1/portal/catalog/order", shared.InTenant(s.reorderCatalog))
	mux.HandleFunc("PUT /api/v1/portal/catalog/{key}", shared.InTenant(s.updateCatalogEntry))
	mux.HandleFunc("POST /api/v1/portal/catalog/{key}/publish", shared.InTenant(s.publishCatalogEntry))
	mux.HandleFunc("DELETE /api/v1/portal/catalog/{key}/draft", shared.InTenant(s.discardPortalEntryDraft))
	mux.HandleFunc("POST /api/v1/portal/catalog/{key}/preview", shared.InTenant(s.previewCatalogEntry))
	mux.HandleFunc("POST /api/v1/portal/support/{ref}", shared.InTenant(s.portalSupport))
}

func (s *Server) catalogConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.CatalogConfig, error) {
		return s.Report.CatalogConfig(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) createCatalogEntry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.EntryInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*report.Entry, error) {
		return s.Report.CreateEntry(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) reorderCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Keys []string `json:"keys"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Report.ReorderEntries(r.Context(), tx, shared.ActorOf(r, p), in.Keys)
	})
}

func (s *Server) updateCatalogEntry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.EntryPatch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Entry, error) {
		return s.Report.UpdateEntry(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

func (s *Server) publishCatalogEntry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Entry, error) {
		return s.Report.PublishEntry(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

func (s *Server) discardPortalEntryDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Entry, error) {
		return s.Report.DiscardEntryDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

func (s *Server) previewCatalogEntry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.EntryForm
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.EntryPreview, error) {
		return s.Report.PreviewEntry(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

func (s *Server) portalSupport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Comment string `json:"comment"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (portalSupportResult, error) {
		key, err := s.Report.Support(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Comment)
		return portalSupportResult{Key: key}, err
	})
}
