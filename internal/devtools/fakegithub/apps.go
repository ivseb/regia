//go:build devtools

package fakegithub

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"strconv"
	"strings"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
)

// App create con il manifest (https://docs.github.com/apps/sharing-github-apps/registering-a-github-app-from-a-manifest):
// la persona conferma su GitHub, GitHub rimanda a Regia con un codice, Regia lo scambia per
// App ID, chiave privata e segreto del webhook (POST /app-manifests/{code}/conversions, senza
// autenticazione). Qui ManifestCode fa la parte della persona e InstallApp l'installazione.

// ExtraApp è una App creata con il manifest.
type ExtraApp struct {
	ID, Slug, Name string
	Key            *rsa.PrivateKey
	Permissions    map[string]string
	Events         []string
	HookURL        string
	WebhookSecret  string
	// InstallationID è vuoto finché la App non è installata.
	InstallationID string
	Manifest       map[string]any
	converted      bool
}

// ManifestCode registra la App descritta dal manifest (come se la persona avesse confermato su
// GitHub) e restituisce il codice monouso da scambiare.
func (s *Server) ManifestCode(manifest []byte) (string, error) {
	var m struct {
		Name               string            `json:"name"`
		DefaultPermissions map[string]string `json:"default_permissions"`
		DefaultEvents      []string          `json:"default_events"`
		Hook               struct {
			URL string `json:"url"`
		} `json:"hook_attributes"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		return "", err
	}
	var raw map[string]any
	_ = json.Unmarshal(manifest, &raw)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := strconv.FormatInt(s.id(), 10)
	slug := strings.ToLower(strings.NewReplacer(" ", "-", "(", "", ")", "", "·", "").Replace(m.Name))
	a := &ExtraApp{ID: id, Slug: slug, Name: m.Name, Key: key, Permissions: m.DefaultPermissions, Events: m.DefaultEvents,
		HookURL: m.Hook.URL, WebhookSecret: "whsec-finto-" + id, Manifest: raw}
	s.extra[id] = a
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	code := hex.EncodeToString(b)
	s.codes[code] = id
	return code, nil
}

// InstallApp installa una App creata con il manifest e restituisce l'installation ID.
func (s *Server) InstallApp(appID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.extra[appID]
	if a == nil {
		return ""
	}
	if a.InstallationID == "" {
		a.InstallationID = strconv.FormatInt(s.id(), 10)
	}
	return a.InstallationID
}

// ExtraApp restituisce una App creata con il manifest (nil se non c'è).
func (s *Server) ExtraApp(id string) *ExtraApp {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.extra[id]
}

// jwtApp riconosce la App che firma il JWT della richiesta.
func (s *Server) jwtApp(r *http.Request) (string, bool) {
	tok := bearer(r)
	if iss, err := ghapi.VerifyAppJWT(tok, &s.Key.PublicKey, s.Now()); err == nil && iss == s.AppID {
		return s.AppID, true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, a := range s.extra {
		if iss, err := ghapi.VerifyAppJWT(tok, &a.Key.PublicKey, s.Now()); err == nil && iss == id {
			return id, true
		}
	}
	return "", false
}

// installationOf dice se l'installazione è della App e con quali permessi.
func (s *Server) installationOf(appID, inst string) (map[string]string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if appID == s.AppID {
		return s.Permissions, inst == s.InstallationID
	}
	a := s.extra[appID]
	if a == nil || a.InstallationID == "" || a.InstallationID != inst {
		return nil, false
	}
	return a.Permissions, true
}

func (s *Server) manifestConversion(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	id, ok := s.codes[r.PathValue("code")]
	delete(s.codes, r.PathValue("code"))
	a := s.extra[id]
	if ok && a != nil {
		a.converted = true
	}
	s.mu.Unlock()
	if !ok || a == nil {
		jsonError(w, http.StatusNotFound, "Not Found")
		return
	}
	n, _ := strconv.ParseInt(a.ID, 10, 64)
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(a.Key)}))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"id": n, "slug": a.Slug, "name": a.Name, "pem": keyPEM, "webhook_secret": a.WebhookSecret,
		"client_id": "Iv1.finto" + a.ID, "client_secret": "segreto-client-finto", "html_url": origin(r) + "/apps/" + a.Slug,
		"owner": map[string]any{"login": "esempio", "type": "Organization"}, "permissions": a.Permissions})
}

// Dispatch è un avvio di workflow ricevuto (workflow_dispatch).
type Dispatch struct {
	Repo, Workflow, Ref string
	Inputs              map[string]string
}

// Dispatches restituisce gli avvii ricevuti.
func (s *Server) Dispatches() []Dispatch {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Dispatch(nil), s.dispatches...)
}

// dispatch: POST /actions/workflows/{wf}/dispatches, con «Actions» in scrittura.
func (s *Server) dispatch(w http.ResponseWriter, r *http.Request) {
	if !s.mayWrite(w, r, "actions") {
		return
	}
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	var in struct {
		Ref    string            `json:"ref"`
		Inputs map[string]string `json:"inputs"`
	}
	if !readBody(w, r, &in) {
		return
	}
	s.mu.Lock()
	s.dispatches = append(s.dispatches, Dispatch{Repo: rp.Owner + "/" + rp.Name, Workflow: r.PathValue("wf"), Ref: in.Ref, Inputs: in.Inputs})
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
