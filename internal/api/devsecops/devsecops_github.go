package devsecops

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"regia/internal/api/shared"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/platform/auth"
	"regia/internal/platform/secretbox"
)

// GithubInit collega GitHub al destinatario degli eventi configurato o, in sua assenza, al modulo DevSecOps disponibile.
func (s *Server) GithubInit(o shared.Options) {
	s.GitHub = o.GitHub
	if s.GitHub == nil && o.DB != nil {
		box := o.SecretBox
		if box == nil {
			box = secretbox.Random()
		}
		ing := o.DevSecOpsIngestor
		if ing == nil && s.DevSecOps != nil {
			ing = s.DevSecOps // il modulo devsecops (devsecops.go) è l'Ingestor del contratto
		}
		s.GitHub = ghconn.New(ghconn.Options{DB: o.DB, Box: box, Ingestor: ing, Dev: o.Dev, AllowPrivate: o.ConnectorAllowPrivate, Log: o.Log})
	}
}

func (s *Server) githubRoutes(mux *http.ServeMux) {
	const b = "/api/v1/devsecops/github"
	mux.HandleFunc("GET "+b+"/integrations", shared.AdminOnly(s.ghList))
	mux.HandleFunc("POST "+b+"/integrations", shared.AdminSession(s.ghCreate))
	mux.HandleFunc("GET "+b+"/integrations/{id}", shared.AdminOnly(s.ghGet))
	mux.HandleFunc("PATCH "+b+"/integrations/{id}", shared.AdminSession(s.ghUpdate))
	mux.HandleFunc("DELETE "+b+"/integrations/{id}", shared.AdminSession(s.ghDelete))
	mux.HandleFunc("POST "+b+"/integrations/{id}/test", shared.AdminSession(s.ghTest))
	mux.HandleFunc("POST "+b+"/integrations/{id}/webhook-secret", shared.AdminSession(s.ghWebhookSecret))
	mux.HandleFunc("GET "+b+"/integrations/{id}/repositories", shared.AdminOnly(s.ghRepos))
	mux.HandleFunc("POST "+b+"/integrations/{id}/discover", shared.AdminOnly(s.ghDiscover))
	mux.HandleFunc("PUT "+b+"/integrations/{id}/repositories/{repo}", shared.AdminSession(s.ghMapRepo))
	mux.HandleFunc("PUT "+b+"/integrations/{id}/repositories/{repo}/tag-filter", shared.AdminSession(s.ghTagFilter))
	mux.HandleFunc("PUT "+b+"/integrations/{id}/repositories/{repo}/bare-tags", shared.AdminSession(s.ghBareTags))
	mux.HandleFunc("POST "+b+"/integrations/{id}/repositories/accept", shared.AdminSession(s.ghAcceptSuggestions))
	mux.HandleFunc("POST "+b+"/integrations/{id}/sync", shared.AdminOnly(s.ghSync))
	mux.HandleFunc("GET "+b+"/integrations/{id}/runs", shared.AdminOnly(s.ghRuns))
	mux.HandleFunc("POST "+b+"/integrations/{id}/preview", shared.AdminOnly(s.ghPreview))
	// Webhook di GitHub: niente sessione né token, vale la firma HMAC.
	mux.HandleFunc("POST "+b+"/webhook/{integration}", s.ghWebhook)
	// GitHub App con un clic (devsecops_github_app.go).
	s.githubAppRoutes(mux)

	const p = "/api/v1/devsecops/pipeline-profiles"
	mux.HandleFunc("GET "+p, shared.AdminOnly(s.profList))
	mux.HandleFunc("POST "+p, shared.AdminSession(s.profCreate))
	mux.HandleFunc("POST "+p+"/import", shared.AdminSession(s.profImport))
	mux.HandleFunc("POST "+p+"/validate", shared.AdminOnly(s.profValidate))
	mux.HandleFunc("GET "+p+"/{id}", shared.AdminOnly(s.profGet))
	mux.HandleFunc("PUT "+p+"/{id}", shared.AdminSession(s.profUpdate))
	mux.HandleFunc("DELETE "+p+"/{id}", shared.AdminSession(s.profDelete))
	mux.HandleFunc("GET "+p+"/{id}/versions/{n}", shared.AdminOnly(s.profVersion))
	mux.HandleFunc("GET "+p+"/{id}/export", shared.AdminOnly(s.profExport))
}

func ghActor(r *http.Request, p *auth.Principal) ghconn.Actor {
	return ghconn.Actor{TenantID: p.TenantID, AccountID: p.AccountID, MemberID: p.MemberID, IP: shared.ClientIP(r)}
}

// ghError traduce gli errori del connettore in risposte.
func (s *Server) ghError(w http.ResponseWriter, r *http.Request, err error) {
	var ge *ghconn.Error
	if !errors.As(err, &ge) {
		s.Internal(w, r, err)
		return
	}
	body := shared.Problem{Status: ge.Status, Code: ge.Code, Detail: ge.Msg, Field: ge.Field}
	if len(ge.Problems) > 0 {
		ps := make([]map[string]string, 0, len(ge.Problems))
		for _, pr := range ge.Problems {
			ps = append(ps, map[string]string{"level": "error", "path": pr.Path, "message": pr.Message})
		}
		body.Problems = ps
	}
	shared.WriteProblemDetails(w, r, body)
}

// ghList elenca le integrazioni con GitHub configurate nell'organizzazione, con le opzioni che valgono per
// tutte le integrazioni di quel tipo.
func (s *Server) ghList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.GitHub.List(r.Context(), p.TenantID)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, storingConnectorsOut{AllowPrivate: s.GitHub.AllowPrivate(), BaseURL: s.Administration.BaseURL, Dev: s.GitHub.Dev(), Items: items, Storing: s.GitHub.Storing()})
}

// ghGet restituisce una integrazione con GitHub per identificativo.
func (s *Server) ghGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	it, err := s.GitHub.Get(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, it)
}

// ghCreate crea una integrazione con GitHub e ne restituisce l'identificativo.
func (s *Server) ghCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, err := s.GitHub.Create(r.Context(), ghActor(r, p), in)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, idOut{ID: id})
}

// ghUpdate modifica una integrazione con GitHub; risponde 204 senza corpo.
func (s *Server) ghUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.GitHub.Update(r.Context(), ghActor(r, p), r.PathValue("id"), in); err != nil {
		s.ghError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ghDelete elimina una integrazione con GitHub; risponde 204 senza corpo.
func (s *Server) ghDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.GitHub.Delete(r.Context(), ghActor(r, p), r.PathValue("id")); err != nil {
		s.ghError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ghTest prova la connessione di una integrazione con GitHub usando la configurazione salvata e restituisce
// l'esito.
func (s *Server) ghTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.GitHub.Test(r.Context(), ghActor(r, p), r.PathValue("id"))
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// ghWebhookSecret genera un nuovo segreto del webhook di GitHub per l'integrazione e lo restituisce una volta
// sola, senza metterlo in cache.
func (s *Server) ghWebhookSecret(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	secret, err := s.GitHub.GenerateWebhookSecret(r.Context(), ghActor(r, p), r.PathValue("id"))
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, secretOut{Secret: secret})
}

// ghRepos elenca i repository scoperti da una integrazione con GitHub, con lo stato dell'associazione alle
// applicazioni.
func (s *Server) ghRepos(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.GitHub.Repositories(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut{Items: items})
}

// ghDiscover legge da GitHub i repository e aggiorna le proposte di associazione alle applicazioni. Se GitHub
// risponde con un errore, lo restituisce come errore del servizio remoto.
func (s *Server) ghDiscover(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	res, err := s.GitHub.Discover(r.Context(), ghActor(r, p), r.PathValue("id"))
	if err != nil {
		var ge *ghconn.Error
		if !errors.As(err, &ge) {
			// Un errore di GitHub (credenziali, rete) va mostrato, non è un errore interno.
			s.ghError(w, r, &ghconn.Error{Status: http.StatusBadGateway, Code: "github.error", Msg: err.Error()})
			return
		}
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// ghMapRepo conferma, ignora o annulla l'associazione di il repository all'applicazione indicata.
func (s *Server) ghMapRepo(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.MapInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	repo, err := s.GitHub.MapRepository(r.Context(), ghActor(r, p), r.PathValue("id"), r.PathValue("repo"), in)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, repo)
}

// ghTagFilter salva lo schema dei tag che vale come rilascio per un repository (pilota home lab, difetto 5).
func (s *Server) ghTagFilter(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.TagFilterInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	res, err := s.GitHub.SetTagFilter(r.Context(), ghActor(r, p), r.PathValue("id"), r.PathValue("repo"), in)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// ghBareTags decide se in un repository anche i tag senza Release valgono come rilasci.
func (s *Server) ghBareTags(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.BareTagsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	res, err := s.GitHub.SetBareTags(r.Context(), ghActor(r, p), r.PathValue("id"), r.PathValue("repo"), in)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// ghAcceptSuggestions conferma in blocco le associazioni proposte per i repository indicati; restituisce
// quante ne ha confermate.
func (s *Server) ghAcceptSuggestions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	n, err := s.GitHub.AcceptSuggestions(r.Context(), ghActor(r, p), r.PathValue("id"), in.IDs)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, confirmedOut{Confirmed: n})
}

// ghSync avvia in background una sincronizzazione con GitHub e restituisce l'identificativo dell'esecuzione
// (202); con full=true rilegge tutto invece di proseguire dall'ultimo punto.
func (s *Server) ghSync(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	full := r.URL.Query().Get("full") == "true"
	run, err := s.GitHub.SyncNow(r.Context(), ghActor(r, p), r.PathValue("id"), full)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusAccepted, runOut{RunID: run})
}

// ghRuns elenca le ultime sincronizzazioni di una integrazione con GitHub.
func (s *Server) ghRuns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.GitHub.Runs(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut{Items: items})
}

// ghPreview prova un profilo di lettura su il repository senza salvare nulla e mostra che cosa Regia ne
// ricaverebbe.
func (s *Server) ghPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.PreviewInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	out, err := s.GitHub.Preview(r.Context(), ghActor(r, p), r.PathValue("id"), in)
	if err != nil {
		var ge *ghconn.Error
		if !errors.As(err, &ge) {
			s.ghError(w, r, &ghconn.Error{Status: http.StatusBadGateway, Code: "github.error", Msg: err.Error()})
			return
		}
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// ghWebhook riceve un evento dal webhook di GitHub. Non richiede sessione né token: vale la verifica del
// segreto del webhook. Risponde con l'esito della gestione dell'evento.
func (s *Server) ghWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, ghconn.MaxWebhookBody))
	if err != nil {
		shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", "corpo del webhook troppo grande")
		return
	}
	res := s.GitHub.HandleWebhook(r.Context(), r.PathValue("integration"), r.Header, body, true)
	shared.WriteWebhookResult(w, r, res.Status, res.Message, res)
}

// profList elenca i profili di lettura della pipeline dell'organizzazione, con i profili predefiniti e i campi
// che un profilo può leggere.
func (s *Server) profList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.GitHub.Profiles(r.Context(), p.TenantID)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, profilesOut{Format: profile.Format, GitOpsFields: profile.GitOpsFields, Items: items, Presets: profile.Presets(), RecordFields: profile.RecordFields})
}

// profGet restituisce un profilo di lettura della pipeline con l'elenco delle sue versioni.
func (s *Server) profGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	pr, versions, err := s.GitHub.GetProfile(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, profileOut{Profile: pr, Versions: versions})
}

// profVersion restituisce una versione precisa di un profilo di lettura della pipeline; il numero di versione
// parte da 1.
func (s *Server) profVersion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "numero di versione non valido")
		return
	}
	v, err := s.GitHub.GetProfileVersion(r.Context(), p.TenantID, r.PathValue("id"), n)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, v)
}

// profCreate crea un profilo di lettura della pipeline e ne restituisce l'identificativo.
func (s *Server) profCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.ProfileInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, err := s.GitHub.CreateProfile(r.Context(), ghActor(r, p), in)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, idOut{ID: id})
}

// profUpdate modifica un profilo di lettura della pipeline salvando una nuova versione; restituisce il numero
// della versione.
func (s *Server) profUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.ProfileInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	v, err := s.GitHub.UpdateProfile(r.Context(), ghActor(r, p), r.PathValue("id"), in)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, versionOut{Version: v})
}

// profDelete elimina un profilo di lettura della pipeline; risponde 204 senza corpo.
func (s *Server) profDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.GitHub.DeleteProfile(r.Context(), ghActor(r, p), r.PathValue("id")); err != nil {
		s.ghError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// profValidate controlla la definizione di un profilo senza salvarla e restituisce i problemi trovati.
func (s *Server) profValidate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Definition json.RawMessage `json:"definition"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	_, ps := ghconn.ValidateDefinition(in.Definition)
	if ps == nil {
		ps = []profile.Problem{}
	}
	shared.WriteJSON(w, http.StatusOK, validOut{Problems: ps, Valid: len(ps) == 0})
}

// profExport scarica un profilo di lettura della pipeline come documento JSON, nella versione corrente.
func (s *Server) profExport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ex, err := s.GitHub.ExportProfile(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	b, _ := json.MarshalIndent(ex, "", "  ")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="profilo-`+ex.Key+`-v`+strconv.Itoa(ex.Version)+`.json"`)
	_, _ = w.Write(append(b, '\n'))
}

// profImport importa un profilo di lettura della pipeline da un documento esportato in precedenza.
func (s *Server) profImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Document json.RawMessage `json:"document"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	res, err := s.GitHub.ImportProfile(r.Context(), ghActor(r, p), in.Document)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	status := http.StatusOK
	if res.Created {
		status = http.StatusCreated
	}
	shared.WriteJSON(w, status, res)
}
