package devsecops

import (
	"errors"
	"io"
	"net/http"

	"regia/internal/api/shared"
	gtconn "regia/internal/modules/devsecops/connectors/gitea"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/platform/auth"
	"regia/internal/platform/secretbox"
)

// GiteaInit configura il connettore Gitea usando il modulo DevSecOps come destinatario degli eventi se manca un destinatario esplicito.
func (s *Server) GiteaInit(o shared.Options) {
	s.Gitea = o.Gitea
	if s.Gitea == nil && o.DB != nil {
		box := o.SecretBox
		if box == nil {
			box = secretbox.Random()
		}
		ing := o.DevSecOpsIngestor
		if ing == nil && s.DevSecOps != nil {
			ing = s.DevSecOps
		}
		s.Gitea = gtconn.New(gtconn.Options{DB: o.DB, Box: box, Ingestor: ing, Dev: o.Dev, AllowPrivate: o.ConnectorAllowPrivate, Log: o.Log})
	}
}

func (s *Server) giteaRoutes(mux *http.ServeMux) {
	const b = "/api/v1/devsecops/gitea"
	mux.HandleFunc("GET "+b+"/integrations", shared.AdminOnly(s.gtList))
	mux.HandleFunc("POST "+b+"/integrations", shared.AdminSession(s.gtCreate))
	mux.HandleFunc("GET "+b+"/integrations/{id}", shared.AdminOnly(s.gtGet))
	mux.HandleFunc("PATCH "+b+"/integrations/{id}", shared.AdminSession(s.gtUpdate))
	mux.HandleFunc("DELETE "+b+"/integrations/{id}", shared.AdminSession(s.gtDelete))
	mux.HandleFunc("POST "+b+"/integrations/{id}/test", shared.AdminSession(s.gtTest))
	mux.HandleFunc("POST "+b+"/integrations/{id}/webhook-secret", shared.AdminSession(s.gtWebhookSecret))
	// «repositories» come nel connettore GitHub; «repos» resta come alias per i client già scritti.
	for _, seg := range []string{"repositories", "repos"} {
		mux.HandleFunc("GET "+b+"/integrations/{id}/"+seg, shared.AdminOnly(s.gtRepos))
		mux.HandleFunc("PUT "+b+"/integrations/{id}/"+seg+"/{repo}", shared.AdminSession(s.gtMapRepo))
		mux.HandleFunc("POST "+b+"/integrations/{id}/"+seg+"/accept", shared.AdminSession(s.gtAccept))
	}
	mux.HandleFunc("PUT "+b+"/integrations/{id}/repositories/{repo}/tag-filter", shared.AdminSession(s.gtTagFilter))
	mux.HandleFunc("POST "+b+"/integrations/{id}/discover", shared.AdminOnly(s.gtDiscover))
	mux.HandleFunc("POST "+b+"/integrations/{id}/sync", shared.AdminOnly(s.gtSync))
	mux.HandleFunc("GET "+b+"/integrations/{id}/runs", shared.AdminOnly(s.gtRuns))
	mux.HandleFunc("POST "+b+"/integrations/{id}/preview", shared.AdminOnly(s.gtPreview))
	mux.HandleFunc("GET "+b+"/presets", shared.AdminOnly(s.gtPresets))
	// Webhook di Gitea: niente sessione né token API, vale la firma X-Gitea-Signature.
	mux.HandleFunc("POST "+b+"/webhook/{integration}", s.gtWebhook)
}

func gtActor(r *http.Request, p *auth.Principal) gtconn.Actor {
	return gtconn.Actor{TenantID: p.TenantID, AccountID: p.AccountID, MemberID: p.MemberID, IP: shared.ClientIP(r)}
}

// gtError traduce gli errori del connettore in risposte (stessa forma di quelli di GitHub).
func (s *Server) gtError(w http.ResponseWriter, r *http.Request, err error) { s.ghError(w, r, err) }

// gtRemote mostra come errore del servizio remoto (non interno) ciò che Gitea ha risposto.
func (s *Server) gtRemote(w http.ResponseWriter, r *http.Request, err error) {
	var ge *ghconn.Error
	if !errors.As(err, &ge) {
		s.ghError(w, r, &ghconn.Error{Status: http.StatusBadGateway, Code: "gitea.error", Msg: err.Error()})
		return
	}
	s.ghError(w, r, err)
}

func (s *Server) gtList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Gitea.List(r.Context(), p.TenantID)
	if err != nil {
		s.gtError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "allow_private": s.Gitea.AllowPrivate(), "dev": s.Gitea.Dev(),
		"storing": s.Gitea.Storing(), "base_url": s.Administration.BaseURL})
}

func (s *Server) gtGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	it, err := s.Gitea.Get(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.gtError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, it)
}

func (s *Server) gtCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in gtconn.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, err := s.Gitea.Create(r.Context(), gtActor(r, p), in)
	if err != nil {
		s.gtError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) gtUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in gtconn.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Gitea.Update(r.Context(), gtActor(r, p), r.PathValue("id"), in); err != nil {
		s.gtError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) gtDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Gitea.Delete(r.Context(), gtActor(r, p), r.PathValue("id")); err != nil {
		s.gtError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) gtTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.Gitea.Test(r.Context(), gtActor(r, p), r.PathValue("id"))
	if err != nil {
		s.gtError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

func (s *Server) gtWebhookSecret(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	secret, err := s.Gitea.GenerateWebhookSecret(r.Context(), gtActor(r, p), r.PathValue("id"))
	if err != nil {
		s.gtError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, map[string]any{"secret": secret})
}

func (s *Server) gtRepos(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Gitea.Repos(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.gtError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) gtDiscover(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.Gitea.Discover(r.Context(), gtActor(r, p), r.PathValue("id"))
	if err != nil {
		s.gtRemote(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

func (s *Server) gtMapRepo(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in gtconn.MapInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	pr, err := s.Gitea.MapRepo(r.Context(), gtActor(r, p), r.PathValue("id"), r.PathValue("repo"), in)
	if err != nil {
		s.gtError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, pr)
}

// gtTagFilter salva lo schema dei tag che vale come rilascio per un repository (pilota home lab, difetto 5).
func (s *Server) gtTagFilter(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.TagFilterInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	res, err := s.Gitea.SetTagFilter(r.Context(), gtActor(r, p), r.PathValue("id"), r.PathValue("repo"), in)
	if err != nil {
		s.gtError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

func (s *Server) gtAccept(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	n, err := s.Gitea.AcceptSuggestions(r.Context(), gtActor(r, p), r.PathValue("id"), in.IDs)
	if err != nil {
		s.gtError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"confirmed": n})
}

func (s *Server) gtSync(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	run, err := s.Gitea.SyncNow(r.Context(), gtActor(r, p), r.PathValue("id"), r.URL.Query().Get("full") == "true")
	if err != nil {
		s.gtError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusAccepted, map[string]any{"run_id": run})
}

func (s *Server) gtRuns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Gitea.Runs(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.gtError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) gtPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in gtconn.PreviewInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	out, err := s.Gitea.Preview(r.Context(), gtActor(r, p), r.PathValue("id"), in)
	if err != nil {
		s.gtRemote(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) gtPresets(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.WriteJSON(w, http.StatusOK, map[string]any{"presets": gtconn.Presets()})
}

func (s *Server) gtWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, gtconn.MaxWebhookBody))
	if err != nil {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", "corpo del webhook troppo grande")
		return
	}
	res := s.Gitea.HandleWebhook(r.Context(), r.PathValue("integration"), r.Header, body, true)
	shared.WriteWebhookResult(w, r, res.Status, res.Message, res)
}
