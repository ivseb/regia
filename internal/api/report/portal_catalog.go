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

// catalogConfig restituisce il catalogo del portale per la configurazione, con le scelte possibili (tipi, campi standard, ruoli, team, gruppi, priorità).
// Serve un permesso di configurazione dell'area portale.
func (s *Server) catalogConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.CatalogConfig, error) {
		return s.Report.CatalogConfig(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// createCatalogEntry aggiunge una voce al catalogo del portale, con il modulo di sempre per il suo tipo.
func (s *Server) createCatalogEntry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.EntryInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*report.Entry, error) {
		return s.Report.CreateEntry(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// reorderCatalog imposta l'ordine delle voci del catalogo del portale, secondo l'elenco di chiavi.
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

// updateCatalogEntry modifica una voce del catalogo del portale: i campi presenti cambiano nome, descrizione, categoria, icona, stato o gruppo.
// Un nuovo modulo va in bozza e resta invisibile al richiedente finché non si pubblica la voce.
func (s *Server) updateCatalogEntry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.EntryPatch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Entry, error) {
		return s.Report.UpdateEntry(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

// publishCatalogEntry rende pubblico il modulo in bozza di una voce del catalogo del portale.
func (s *Server) publishCatalogEntry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Entry, error) {
		return s.Report.PublishEntry(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// discardPortalEntryDraft scarta le modifiche non pubblicate di una voce del catalogo del portale.
func (s *Server) discardPortalEntryDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Entry, error) {
		return s.Report.DiscardEntryDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// previewCatalogEntry mostra la voce come la vedrebbe il richiedente con il modulo indicato, senza salvarlo né pubblicarlo.
func (s *Server) previewCatalogEntry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.EntryForm
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.EntryPreview, error) {
		return s.Report.PreviewEntry(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

// portalSupport aggiunge la persona come richiedente di una richiesta simile già aperta, con un commento, e restituisce la chiave della richiesta.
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
