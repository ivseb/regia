package reorg

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/reorg"
	"regia/internal/platform/auth"
)

func (s *Server) reorgRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/org/reorgs", shared.InTenant(s.listReorgs))
	mux.HandleFunc("POST /api/v1/org/reorgs", shared.InTenant(s.createReorg))
	mux.HandleFunc("PUT /api/v1/org/reorgs/{id}", shared.InTenant(s.updateReorg))
	mux.HandleFunc("GET /api/v1/org/reorgs/{id}/preview", shared.InTenant(s.previewReorg))
	mux.HandleFunc("POST /api/v1/org/reorgs/{id}/schedule", shared.InTenant(s.scheduleReorg))
	mux.HandleFunc("POST /api/v1/org/reorgs/{id}/cancel", shared.InTenant(s.cancelReorg))
	mux.HandleFunc("GET /api/v1/elements/{id}/viewers-at", shared.InTenant(s.elementViewersAt))
}

// listReorgs elenca le riorganizzazioni dell'organizzazione, le più recenti prima, con i loro spostamenti.
func (s *Server) listReorgs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (reorgList, error) {
		items, err := reorg.List(r.Context(), tx, shared.ActorOf(r, p))
		return reorgList{Items: items}, err
	})
}

// createReorg crea la bozza di una riorganizzazione; le unità coinvolte devono esistere e non essere chiuse.
func (s *Server) createReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.saveReorg(w, r, p, "", http.StatusCreated)
}

// updateReorg riscrive la bozza di una riorganizzazione; le unità coinvolte devono esistere e non essere chiuse.
func (s *Server) updateReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.saveReorg(w, r, p, r.PathValue("id"), http.StatusOK)
}

func (s *Server) saveReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal, id string, status int) {
	var in reorg.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, status, func(tx pgx.Tx) (savedReorg, error) {
		id, err := reorg.Save(r.Context(), tx, shared.ActorOf(r, p), id, in)
		return savedReorg{ID: id}, err
	})
}

// previewReorg mostra l'effetto di una riorganizzazione applicando gli spostamenti e annullandoli subito, senza lasciare nulla.
func (s *Server) previewReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reorg.PreviewResult, error) {
		return reorg.Preview(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// scheduleReorg programma una bozza dopo averla provata: alla data di efficacia la applica il giro periodico, e se la data è già arrivata la applica subito.
// Risponde con lo stato risultante.
func (s *Server) scheduleReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (scheduledReorg, error) {
		st, err := reorg.Schedule(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return scheduledReorg{Status: st}, err
	})
}

// cancelReorg annulla una bozza o una riorganizzazione programmata e non ancora applicata.
func (s *Server) cancelReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, reorg.Cancel(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// elementViewersAt ricostruisce chi poteva vedere un elemento alla fine del giorno indicato (parametro at), dalla storia di incarichi, appartenenze, albero e unità responsabile.
// Lo chiede chi amministra o chi rivede gli accessi; restano come oggi i membri dei gruppi, chi ha segnalato o ha in carico l'oggetto e il pubblico di un oggetto riservato.
func (s *Server) elementViewersAt(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reorg.History, error) {
		return reorg.WhoCouldSee(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.URL.Query().Get("at"))
	})
}
