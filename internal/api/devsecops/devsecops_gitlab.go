package devsecops

import (
	"errors"
	"io"
	"net/http"

	"regia/internal/api/shared"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	glconn "regia/internal/modules/devsecops/connectors/gitlab"
	"regia/internal/platform/auth"
	"regia/internal/platform/secretbox"
)

// GitlabInit riusa il connettore GitLab fornito o ne crea uno che inoltra gli eventi al destinatario configurato o al modulo DevSecOps.
func (s *Server) GitlabInit(o shared.Options) {
	s.GitLab = o.GitLab
	if s.GitLab == nil && o.DB != nil {
		box := o.SecretBox
		if box == nil {
			box = secretbox.Random()
		}
		ing := o.DevSecOpsIngestor
		if ing == nil && s.DevSecOps != nil {
			ing = s.DevSecOps
		}
		s.GitLab = glconn.New(glconn.Options{DB: o.DB, Box: box, Ingestor: ing, Dev: o.Dev, AllowPrivate: o.ConnectorAllowPrivate, Log: o.Log})
	}
}

func (s *Server) gitlabRoutes(mux *http.ServeMux) {
	const b = "/api/v1/devsecops/gitlab"
	mux.HandleFunc("GET "+b+"/integrations", shared.AdminOnly(s.glList))
	mux.HandleFunc("POST "+b+"/integrations", shared.AdminSession(s.glCreate))
	mux.HandleFunc("GET "+b+"/integrations/{id}", shared.AdminOnly(s.glGet))
	mux.HandleFunc("PATCH "+b+"/integrations/{id}", shared.AdminSession(s.glUpdate))
	mux.HandleFunc("DELETE "+b+"/integrations/{id}", shared.AdminSession(s.glDelete))
	mux.HandleFunc("POST "+b+"/integrations/{id}/test", shared.AdminSession(s.glTest))
	mux.HandleFunc("POST "+b+"/integrations/{id}/webhook-secret", shared.AdminSession(s.glWebhookSecret))
	mux.HandleFunc("GET "+b+"/integrations/{id}/projects", shared.AdminOnly(s.glProjects))
	mux.HandleFunc("POST "+b+"/integrations/{id}/discover", shared.AdminOnly(s.glDiscover))
	mux.HandleFunc("PUT "+b+"/integrations/{id}/projects/{project}", shared.AdminSession(s.glMapProject))
	mux.HandleFunc("POST "+b+"/integrations/{id}/projects/accept", shared.AdminSession(s.glAccept))
	mux.HandleFunc("POST "+b+"/integrations/{id}/sync", shared.AdminOnly(s.glSync))
	mux.HandleFunc("GET "+b+"/integrations/{id}/runs", shared.AdminOnly(s.glRuns))
	mux.HandleFunc("POST "+b+"/integrations/{id}/preview", shared.AdminOnly(s.glPreview))
	mux.HandleFunc("GET "+b+"/presets", shared.AdminOnly(s.glPresets))
	// Webhook di GitLab: niente sessione né token API, vale X-Gitlab-Token.
	mux.HandleFunc("POST "+b+"/webhook/{integration}", s.glWebhook)
}

func glActor(r *http.Request, p *auth.Principal) glconn.Actor {
	return glconn.Actor{TenantID: p.TenantID, AccountID: p.AccountID, MemberID: p.MemberID, IP: shared.ClientIP(r)}
}

// glError traduce gli errori del connettore in risposte (stessa forma di quelli di GitHub).
func (s *Server) glError(w http.ResponseWriter, r *http.Request, err error) { s.ghError(w, r, err) }

// glRemote mostra come errore del servizio remoto (non interno) ciò che GitLab ha risposto.
func (s *Server) glRemote(w http.ResponseWriter, r *http.Request, err error) {
	var ge *ghconn.Error
	if !errors.As(err, &ge) {
		s.ghError(w, r, &ghconn.Error{Status: http.StatusBadGateway, Code: "gitlab.error", Msg: err.Error()})
		return
	}
	s.ghError(w, r, err)
}

// glList elenca le integrazioni con GitLab configurate nell'organizzazione, con le opzioni che valgono per
// tutte le integrazioni di quel tipo.
func (s *Server) glList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.GitLab.List(r.Context(), p.TenantID)
	if err != nil {
		s.glError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, storingConnectorsOut{AllowPrivate: s.GitLab.AllowPrivate(), BaseURL: s.Administration.BaseURL, Dev: s.GitLab.Dev(), Items: items, Storing: s.GitLab.Storing()})
}

// glGet restituisce una integrazione con GitLab per identificativo.
func (s *Server) glGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	it, err := s.GitLab.Get(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.glError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, it)
}

// glCreate crea una integrazione con GitLab e ne restituisce l'identificativo.
func (s *Server) glCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in glconn.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, err := s.GitLab.Create(r.Context(), glActor(r, p), in)
	if err != nil {
		s.glError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, idOut{ID: id})
}

// glUpdate modifica una integrazione con GitLab; risponde 204 senza corpo.
func (s *Server) glUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in glconn.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.GitLab.Update(r.Context(), glActor(r, p), r.PathValue("id"), in); err != nil {
		s.glError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// glDelete elimina una integrazione con GitLab; risponde 204 senza corpo.
func (s *Server) glDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.GitLab.Delete(r.Context(), glActor(r, p), r.PathValue("id")); err != nil {
		s.glError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// glTest prova la connessione di una integrazione con GitLab usando la configurazione salvata e restituisce
// l'esito.
func (s *Server) glTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.GitLab.Test(r.Context(), glActor(r, p), r.PathValue("id"))
	if err != nil {
		s.glError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// glWebhookSecret genera un nuovo segreto del webhook di GitLab per l'integrazione e lo restituisce una volta
// sola, senza metterlo in cache.
func (s *Server) glWebhookSecret(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	secret, err := s.GitLab.GenerateWebhookSecret(r.Context(), glActor(r, p), r.PathValue("id"))
	if err != nil {
		s.glError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, secretOut{Secret: secret})
}

// glProjects elenca i progetti scoperti da una integrazione con GitLab, con lo stato dell'associazione alle
// applicazioni.
func (s *Server) glProjects(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.GitLab.Projects(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.glError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut{Items: items})
}

// glDiscover legge da GitLab i progetti e aggiorna le proposte di associazione alle applicazioni. Se GitLab
// risponde con un errore, lo restituisce come errore del servizio remoto.
func (s *Server) glDiscover(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.GitLab.Discover(r.Context(), glActor(r, p), r.PathValue("id"))
	if err != nil {
		s.glRemote(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// glMapProject conferma, ignora o annulla l'associazione di il progetto all'applicazione indicata.
func (s *Server) glMapProject(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in glconn.MapInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	pr, err := s.GitLab.MapProject(r.Context(), glActor(r, p), r.PathValue("id"), r.PathValue("project"), in)
	if err != nil {
		s.glError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, pr)
}

// glAccept conferma in blocco le associazioni proposte per i progetti indicati; restituisce quante ne ha
// confermate.
func (s *Server) glAccept(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	n, err := s.GitLab.AcceptSuggestions(r.Context(), glActor(r, p), r.PathValue("id"), in.IDs)
	if err != nil {
		s.glError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, confirmedOut{Confirmed: n})
}

// glSync avvia in background una sincronizzazione con GitLab e restituisce l'identificativo dell'esecuzione
// (202); con full=true rilegge tutto invece di proseguire dall'ultimo punto.
func (s *Server) glSync(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	run, err := s.GitLab.SyncNow(r.Context(), glActor(r, p), r.PathValue("id"), r.URL.Query().Get("full") == "true")
	if err != nil {
		s.glError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusAccepted, runOut{RunID: run})
}

// glRuns elenca le ultime sincronizzazioni di una integrazione con GitLab.
func (s *Server) glRuns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.GitLab.Runs(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.glError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut{Items: items})
}

// glPreview prova un profilo di lettura su il progetto senza salvare nulla e mostra che cosa Regia ne
// ricaverebbe.
func (s *Server) glPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in glconn.PreviewInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	out, err := s.GitLab.Preview(r.Context(), glActor(r, p), r.PathValue("id"), in)
	if err != nil {
		s.glRemote(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// glPresets elenca i profili predefiniti di lettura per GitLab.
func (s *Server) glPresets(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.WriteJSON(w, http.StatusOK, presetsOut{Presets: glconn.Presets()})
}

// glWebhook riceve un evento dal webhook di GitLab. Non richiede sessione né token: vale la verifica del
// segreto del webhook. Risponde con l'esito della gestione dell'evento.
func (s *Server) glWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, glconn.MaxWebhookBody))
	if err != nil {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", "corpo del webhook troppo grande")
		return
	}
	res := s.GitLab.HandleWebhook(r.Context(), r.PathValue("integration"), r.Header, body, true)
	shared.WriteWebhookResult(w, r, res.Status, res.Message, res)
}
