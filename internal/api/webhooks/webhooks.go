package webhooks

import (
	"net/http"

	"regia/internal/api/shared"
	"regia/internal/engine/webhooks"
	"regia/internal/platform/auth"
)

// WebhookRoutes riserva le modifiche e gli invii a una sessione amministrativa, compresi i tentativi di riconsegna.
func (s *Server) WebhookRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/webhooks", shared.AdminOnly(s.listWebhooks))
	mux.HandleFunc("POST /api/v1/admin/webhooks", shared.AdminSession(s.createWebhook))
	mux.HandleFunc("PATCH /api/v1/admin/webhooks/{id}", shared.AdminSession(s.updateWebhook))
	mux.HandleFunc("DELETE /api/v1/admin/webhooks/{id}", shared.AdminSession(s.deleteWebhook))
	mux.HandleFunc("POST /api/v1/admin/webhooks/{id}/secret", shared.AdminSession(s.rotateWebhookSecret))
	mux.HandleFunc("POST /api/v1/admin/webhooks/{id}/ping", shared.AdminSession(s.pingWebhook))
	mux.HandleFunc("GET /api/v1/admin/webhooks/{id}/deliveries", shared.AdminOnly(s.webhookDeliveries))
	mux.HandleFunc("POST /api/v1/admin/webhook-deliveries/{id}/redeliver", shared.AdminSession(s.redeliverWebhook))
}

func hookActor(r *http.Request, p *auth.Principal) webhooks.Actor {
	return webhooks.Actor{TenantID: p.TenantID, AccountID: p.AccountID, MemberID: p.MemberID, IP: shared.ClientIP(r)}
}

// listWebhooks elenca i webhook dell'organizzazione con lo stato delle ultime consegne, gli eventi disponibili e la versione del formato; riservato a chi amministra.
func (s *Server) listWebhooks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Administration.Hooks.List(r.Context(), p.TenantID)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, listResponse{AllowPrivate: s.Administration.Hooks.AllowPrivate(), Events: webhooks.Events, Items: items, Version: webhooks.Version})
}

// createWebhook crea un webhook e restituisce il segreto di firma, che si vede una sola volta.
// Serve una sessione amministrativa.
func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in webhooks.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, secret, err := s.Administration.Hooks.Create(r.Context(), hookActor(r, p), in)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusCreated, createdResponse{ID: id, Secret: secret})
}

// updateWebhook modifica un webhook; il segreto resta quello di prima.
func (s *Server) updateWebhook(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in webhooks.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Hooks.Update(r.Context(), hookActor(r, p), r.PathValue("id"), in); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteWebhook cancella un webhook e le sue consegne.
func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Hooks.Delete(r.Context(), hookActor(r, p), r.PathValue("id")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// rotateWebhookSecret genera un nuovo segreto di firma per un webhook e lo restituisce una sola volta; il vecchio smette di valere subito.
func (s *Server) rotateWebhookSecret(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	secret, err := s.Administration.Hooks.RotateSecret(r.Context(), hookActor(r, p), r.PathValue("id"))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, secretResponse{Secret: secret})
}

// pingWebhook accoda un evento di prova per un webhook e restituisce l'identificativo della consegna (risposta 202).
func (s *Server) pingWebhook(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id, err := s.Administration.Hooks.Ping(r.Context(), hookActor(r, p), r.PathValue("id"))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusAccepted, deliveryIDResponse{DeliveryID: id})
}

// webhookDeliveries elenca le ultime consegne di un webhook, al massimo 100.
func (s *Server) webhookDeliveries(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Administration.Hooks.Deliveries(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, deliveriesResponse{Items: items})
}

// redeliverWebhook crea una nuova consegna con lo stesso corpo e lo stesso identificativo evento di una consegna precedente (risposta 202).
func (s *Server) redeliverWebhook(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id, err := s.Administration.Hooks.Redeliver(r.Context(), hookActor(r, p), r.PathValue("id"))
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusAccepted, deliveryIDResponse{DeliveryID: id})
}
