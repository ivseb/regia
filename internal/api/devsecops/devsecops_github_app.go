package devsecops

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
	"net/url"

	"regia/internal/api/shared"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/platform/auth"
)

const githubConfigPage = "/settings/integrations/github"

func (s *Server) githubAppRoutes(mux *http.ServeMux) {
	const b = "/api/v1/devsecops/github"
	mux.HandleFunc("POST "+b+"/app-manifest", shared.AdminSession(s.ghManifestStart))
	mux.HandleFunc("GET "+b+"/app-manifest/start", shared.AdminSession(s.ghManifestPage))
	mux.HandleFunc("GET "+b+"/app-manifest/callback", shared.AdminSession(s.ghManifestCallback))
	mux.HandleFunc("GET "+b+"/app-manifest/setup", shared.AdminSession(s.ghManifestSetup))
	mux.HandleFunc("DELETE "+b+"/integrations/{id}/actions-app", shared.AdminSession(s.ghRemoveActionsApp))
}

// ghManifestStart prepara la creazione guidata di una GitHub App per Regia e restituisce l'indirizzo della
// pagina che manda il manifest a GitHub.
func (s *Server) ghManifestStart(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.ManifestInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	out, err := s.GitHub.StartManifest(r.Context(), ghActor(r, p), s.PublicBase(r), in)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

var manifestPage = template.Must(template.New("manifest").Parse(`<!doctype html>
<html lang="it"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Regia · GitHub App</title>
<style nonce="{{.Nonce}}">body{font:16px/1.5 system-ui,sans-serif;max-width:36rem;margin:12vh auto;padding:0 1.25rem;color:#1d2125}
button{font:inherit;font-weight:600;padding:.6rem 1.1rem;border:0;border-radius:6px;background:#1d4ed8;color:#fff;cursor:pointer}
p{margin:0 0 1rem}.muted{color:#5b6470;font-size:14px}</style></head>
<body><form id="manifest" method="post" action="{{.Action}}">
<input type="hidden" name="manifest" value="{{.Manifest}}">
<p>Regia ha preparato la GitHub App <strong>{{.Name}}</strong>. Su GitHub controlla il nome e i permessi, poi premi <strong>Create GitHub App</strong>: GitHub ti riporterà qui.</p>
<p><button type="submit">Continua su GitHub</button></p>
<p class="muted">Se la pagina non si apre da sola, premi il pulsante.</p>
</form>
<script nonce="{{.Nonce}}">document.getElementById("manifest").submit()</script>
</body></html>`))

// ghManifestPage manda il manifest a GitHub: una pagina con il modulo (la politica dei
// contenuti di Regia non permette di inviare moduli fuori dall'origine, qui sì, solo verso
// GitHub).
func (s *Server) ghManifestPage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	action, manifest, name, err := s.GitHub.ManifestPage(ghActor(r, p), r.URL.Query().Get("state"))
	if err != nil {
		s.ghBackToConfig(w, r, "", err)
		return
	}
	u, err := url.Parse(action)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	nb := make([]byte, 18)
	_, _ = rand.Read(nb)
	nonce := base64.RawStdEncoding.EncodeToString(nb)
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'nonce-"+nonce+"'; script-src 'nonce-"+nonce+"'; form-action "+
		u.Scheme+"://"+u.Host+"; base-uri 'none'; frame-ancestors 'none'")
	_ = manifestPage.Execute(w, map[string]string{"Action": action, "Manifest": string(manifest), "Name": name, "Nonce": nonce})
}

// ghBackToConfig torna alla pagina di configurazione, con l'esito.
func (s *Server) ghBackToConfig(w http.ResponseWriter, r *http.Request, integrationID string, err error) {
	q := url.Values{}
	if integrationID != "" {
		q.Set("integration", integrationID)
	}
	if err != nil {
		var ge *ghconn.Error
		if !errors.As(err, &ge) {
			s.Log.Error("github app", "err", err)
		}
		q.Set("app", "error")
		q.Set("reason", err.Error())
	}
	http.Redirect(w, r, githubConfigPage+"?"+q.Encode(), http.StatusSeeOther)
}

// ghManifestCallback completa la creazione della GitHub App: scambia il codice restituito da GitHub, salva le
// credenziali nell'integrazione e rimanda alla pagina di installazione su GitHub.
func (s *Server) ghManifestCallback(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	install, id, err := s.GitHub.CompleteManifest(r.Context(), ghActor(r, p), q.Get("state"), q.Get("code"))
	if err != nil {
		s.ghBackToConfig(w, r, id, err)
		return
	}
	http.Redirect(w, r, install, http.StatusSeeOther)
}

// ghManifestSetup registra l'installazione della GitHub App al ritorno da GitHub e rimanda alla pagina di
// configurazione con l'esito.
func (s *Server) ghManifestSetup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	id, kind, err := s.GitHub.CompleteInstall(r.Context(), ghActor(r, p), q.Get("state"), q.Get("installation_id"))
	if err != nil {
		s.ghBackToConfig(w, r, "", err)
		return
	}
	v := url.Values{"integration": {id}, "app": {"installed"}, "kind": {kind}}
	http.Redirect(w, r, githubConfigPage+"?"+v.Encode(), http.StatusSeeOther)
}

// ghRemoveActionsApp scollega la App «azioni» da una integrazione GitHub; la App resta su GitHub e va
// disinstallata là. Risponde 204 senza corpo.
func (s *Server) ghRemoveActionsApp(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.GitHub.RemoveActionsApp(r.Context(), ghActor(r, p), r.PathValue("id")); err != nil {
		s.ghError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
