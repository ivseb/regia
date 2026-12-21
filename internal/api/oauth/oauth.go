package oauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

func (s *Server) oauthRoutes(mux *http.ServeMux) {
	s.OauthRate = shared.NewOAuthLimiter()
	mux.HandleFunc("GET "+shared.OauthWellKnownResource, s.oauthResourceMeta)
	mux.HandleFunc("GET "+shared.OauthWellKnownResource+shared.MCPPath, s.oauthResourceMeta)
	mux.HandleFunc("GET "+shared.OauthWellKnownServer, s.oauthServerMeta)
	mux.HandleFunc("OPTIONS /.well-known/", oauthPreflight)
	mux.HandleFunc("GET "+shared.OauthAuthorizePath, s.oauthAuthorize)
	mux.HandleFunc("POST "+shared.OauthRegisterPath, s.oauthRegister)
	mux.HandleFunc("POST "+shared.OauthTokenPath, s.oauthToken)
	mux.HandleFunc("POST "+shared.OauthRevokePath, s.oauthRevoke)
	mux.HandleFunc("OPTIONS /oauth/", oauthPreflight)
	// Pagina del consenso: con la sessione web (sotto /api/v1/auth: niente eventi in diretta).
	mux.HandleFunc("GET /api/v1/auth/oauth/requests/{id}", shared.Session(s.oauthRequestView))
	mux.HandleFunc("POST /api/v1/auth/oauth/requests/{id}", shared.Personal(s.oauthDecide))
	// App collegate della persona (nel profilo, accanto ai token personali).
	mux.HandleFunc("GET /api/v1/me/oauth-grants", shared.SessionTenant(s.oauthMyGrants))
	mux.HandleFunc("DELETE /api/v1/me/oauth-grants/{id}", shared.PersonalTenant(s.oauthRevokeMyGrant))
	// Organizzazione: interruttore e app collegate di tutti (chi amministra).
	mux.HandleFunc("GET /api/v1/ai/mcp-oauth", shared.AdminOnly(s.oauthTenantView))
	mux.HandleFunc("PUT /api/v1/ai/mcp-oauth", shared.AdminSession(s.oauthTenantSet))
	mux.HandleFunc("DELETE /api/v1/ai/mcp-oauth/grants/{id}", shared.AdminSession(s.oauthTenantRevoke))
	// Istanza: interruttori e client registrati (superamministratore).
	mux.HandleFunc("GET /api/v1/platform/oauth", s.PlatformAdmin(s.oauthPlatformView))
	mux.HandleFunc("PUT /api/v1/platform/oauth", s.PlatformAdmin(s.oauthPlatformSet))
	mux.HandleFunc("POST /api/v1/platform/oauth/clients/{id}/revoke", s.PlatformAdmin(s.oauthPlatformRevoke))
}

// canonicalResource accetta come risorsa l'indirizzo del server MCP o quello dell'istanza
// (la sola risorsa protetta con OAuth è il server MCP) e la restituisce in forma canonica.
func (s *Server) canonicalResource(r *http.Request, raw string) (string, bool) {
	if raw == "" {
		return s.McpResource(r), true
	}
	raw = strings.TrimSuffix(raw, "/")
	base := s.PublicBase(r)
	if strings.EqualFold(raw, base) || strings.EqualFold(raw, s.McpResource(r)) {
		return s.McpResource(r), true
	}
	return "", false
}

func corsOpen(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Expose-Headers", "WWW-Authenticate")
}

func oauthPreflight(w http.ResponseWriter, r *http.Request) {
	corsOpen(w)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, MCP-Protocol-Version")
	w.Header().Set("Access-Control-Max-Age", "600")
	w.WriteHeader(http.StatusNoContent)
}

// oauthJSON scrive una risposta del protocollo: JSON, mai in cache.
func oauthJSON(w http.ResponseWriter, status int, v any) {
	corsOpen(w)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// oauthFail scrive un errore del protocollo (RFC 6749 §5.2).
func oauthFail(w http.ResponseWriter, status int, code, desc string) {
	oauthJSON(w, status, map[string]string{"error": code, "error_description": desc})
}

func (s *Server) oauthError(w http.ResponseWriter, r *http.Request, err error) {
	var oe *auth.OAuthError
	switch {
	case errors.As(err, &oe):
		if oe.Code == "invalid_client" {
			w.Header().Set("WWW-Authenticate", `Basic realm="regia"`)
		}
		oauthFail(w, oe.Status, oe.Code, oe.Desc)
	case errors.Is(err, auth.ErrOAuthOff):
		oauthFail(w, http.StatusForbidden, "access_denied", err.Error())
	default:
		s.Log.Error("oauth", "request_id", shared.RequestID(r.Context()))
		oauthFail(w, http.StatusInternalServerError, "server_error", "errore interno")
	}
}

// oauthOn: con l'OAuth spento nell'istanza i metadati non esistono (404).
func (s *Server) oauthOn(w http.ResponseWriter, r *http.Request) (auth.OAuthSettings, bool) {
	st, err := s.Auth.OAuthSettings(r.Context())
	if err != nil {
		s.oauthError(w, r, err)
		return st, false
	}
	if !st.Enabled {
		corsOpen(w)
		shared.WriteProblem(w, r, http.StatusNotFound, "oauth.disabled", auth.ErrOAuthOff.Error())
		return st, false
	}
	return st, true
}

// oauthResourceMeta: metadati della risorsa protetta (RFC 9728). All'indirizzo con il percorso del
// server MCP la risorsa è il server MCP; a quello senza percorso è l'istanza (§3.3).
func (s *Server) oauthResourceMeta(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.oauthOn(w, r); !ok {
		return
	}
	base := s.PublicBase(r)
	resource := s.McpResource(r)
	if r.URL.Path == shared.OauthWellKnownResource {
		resource = base
	}
	oauthJSON(w, http.StatusOK, map[string]any{
		"resource":                 resource,
		"authorization_servers":    []string{base},
		"scopes_supported":         auth.OAuthScopes,
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Regia",
	})
}

// oauthServerMeta: metadati dell'authorization server (RFC 8414). Senza registrazione dinamica
// manca registration_endpoint.
func (s *Server) oauthServerMeta(w http.ResponseWriter, r *http.Request) {
	st, ok := s.oauthOn(w, r)
	if !ok {
		return
	}
	base := s.PublicBase(r)
	out := map[string]any{
		"issuer":                                         base,
		"authorization_endpoint":                         base + shared.OauthAuthorizePath,
		"token_endpoint":                                 base + shared.OauthTokenPath,
		"revocation_endpoint":                            base + shared.OauthRevokePath,
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"revocation_endpoint_auth_methods_supported":     []string{"none"},
		"scopes_supported":                               auth.OAuthScopes,
		"authorization_response_iss_parameter_supported": true,
	}
	if st.RegistrationEnabled {
		out["registration_endpoint"] = base + shared.OauthRegisterPath
	}
	oauthJSON(w, http.StatusOK, out)
}

func (s *Server) oauthRegister(w http.ResponseWriter, r *http.Request) {
	ip := shared.ClientIP(r)
	if !s.OauthRate.Allow("register|"+ip.String(), 10, time.Hour) {
		w.Header().Set("Retry-After", "3600")
		oauthFail(w, http.StatusTooManyRequests, "temporarily_unavailable", "troppe registrazioni da questo indirizzo: riprova più tardi")
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		oauthFail(w, http.StatusBadRequest, "invalid_client_metadata", "serve Content-Type: application/json")
		return
	}
	var in struct {
		RedirectURIs            []string `json:"redirect_uris"`
		ClientName              string   `json:"client_name"`
		ClientURI               string   `json:"client_uri"`
		GrantTypes              []string `json:"grant_types"`
		ResponseTypes           []string `json:"response_types"`
		TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
		Scope                   string   `json:"scope"`
		SoftwareID              string   `json:"software_id"`
		SoftwareVersion         string   `json:"software_version"`
	}
	// I campi sconosciuti si ignorano (RFC 7591 §2).
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, shared.MaxOAuthForm)).Decode(&in); err != nil {
		oauthFail(w, http.StatusBadRequest, "invalid_client_metadata", "JSON non valido")
		return
	}
	c, err := s.Auth.RegisterOAuthClient(r.Context(), auth.OAuthClientInput{Name: in.ClientName, ClientURI: in.ClientURI, SoftwareID: in.SoftwareID,
		SoftwareVersion: in.SoftwareVersion, RedirectURIs: in.RedirectURIs, GrantTypes: in.GrantTypes, ResponseTypes: in.ResponseTypes,
		TokenEndpointAuthMethod: in.TokenEndpointAuthMethod, Scope: in.Scope}, ip)
	if err != nil {
		s.oauthError(w, r, err)
		return
	}
	out := map[string]any{
		"client_id":                  c.ID,
		"client_id_issued_at":        c.CreatedAt.Unix(),
		"client_name":                c.Name,
		"redirect_uris":              c.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
		"scope":                      strings.Join(auth.OAuthScopes, " "),
	}
	if c.ClientURI != "" {
		out["client_uri"] = c.ClientURI
	}
	oauthJSON(w, http.StatusCreated, out)
}

// oauthPage manda alla pagina del consenso con un errore che non si può restituire al client
// (client sconosciuto, redirect_uri non registrato, OAuth spento): niente redirect al client.
func oauthPage(w http.ResponseWriter, r *http.Request, code string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, shared.OauthConsentPage+"?error="+url.QueryEscape(code), http.StatusSeeOther)
}

// oauthRedirectURL aggiunge i parametri della risposta al redirect_uri registrato.
func oauthRedirectURL(redirect string, params map[string]string) string {
	u, err := url.Parse(redirect)
	if err != nil {
		return redirect
	}
	q := u.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func (s *Server) oauthAuthorize(w http.ResponseWriter, r *http.Request) {
	ip := shared.ClientIP(r)
	if !s.OauthRate.Allow("authorize|"+ip.String(), 60, 10*time.Minute) {
		oauthPage(w, r, "too_many")
		return
	}
	st, err := s.Auth.OAuthSettings(r.Context())
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	if !st.Enabled {
		oauthPage(w, r, "disabled")
		return
	}
	q := r.URL.Query()
	client, err := s.Auth.OAuthClientByID(r.Context(), q.Get("client_id"))
	if errors.Is(err, auth.ErrOAuthNotFound) || (err == nil && client.RevokedAt != nil) {
		oauthPage(w, r, "client")
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	redirect := q.Get("redirect_uri")
	if redirect == "" && len(client.RedirectURIs) == 1 {
		redirect = client.RedirectURIs[0]
	}
	registered := false
	for _, u := range client.RedirectURIs {
		if u == redirect { // confronto esatto: niente prefissi, niente porte diverse
			registered = true
		}
	}
	if !registered {
		oauthPage(w, r, "redirect")
		return
	}
	state := q.Get("state")
	// Una richiesta non valida non torna al client: con la registrazione dinamica ogni client è
	// sconosciuto, e un ritorno automatico farebbe di Regia un open redirector (RFC 9700 §4.11.2).
	// La pagina dice il motivo; al client si torna solo dopo una scelta della persona.
	fail := func(code string) {
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, shared.OauthConsentPage+"?error=invalid_request&reason="+url.QueryEscape(code), http.StatusSeeOther)
	}
	switch {
	case q.Get("response_type") != "code":
		fail("unsupported_response_type")
		return
	case q.Get("code_challenge_method") != "S256" || !auth.ValidCodeChallenge(q.Get("code_challenge")):
		fail("pkce")
		return
	case len(state) > 500:
		fail("invalid_request")
		return
	case !auth.ValidOAuthScope(q.Get("scope")):
		fail("invalid_scope")
		return
	}
	resource, ok := s.canonicalResource(r, q.Get("resource"))
	if !ok {
		fail("invalid_target")
		return
	}
	id, err := s.Auth.NewOAuthRequest(r.Context(), auth.OAuthAuthorizeInput{ClientID: client.ID, RedirectURI: redirect, State: state,
		CodeChallenge: q.Get("code_challenge"), Scope: q.Get("scope"), Resource: resource}, ip)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, shared.OauthConsentPage+"?request="+id, http.StatusFound)
}

// consentCSRF lega il modulo del consenso alla richiesta e alla sessione: solo la pagina che ha
// letto la richiesta (stessa origine) conosce il valore.
func (s *Server) consentCSRF(requestID, sessionID string) string {
	m := hmac.New(sha256.New, s.StateKey)
	m.Write([]byte("oauth-consent\x00" + requestID + "\x00" + sessionID))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Server) oauthRequestError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, auth.ErrOAuthNotFound):
		shared.WriteProblem(w, r, http.StatusNotFound, "oauth.request_not_found", "richiesta di collegamento inesistente o scaduta: ricomincia dall'app")
	case errors.Is(err, auth.ErrOAuthOff):
		shared.WriteProblem(w, r, http.StatusForbidden, "oauth.disabled", err.Error())
	case errors.Is(err, auth.ErrOAuthTenantUnavailable):
		shared.WriteProblem(w, r, http.StatusConflict, "oauth.tenant_unavailable", err.Error())
	default:
		var oe *auth.OAuthError
		if errors.As(err, &oe) {
			if oe.Code == "too_many_grants" {
				shared.WriteProblem(w, r, oe.Status, "oauth.too_many_grants", oe.Desc)
			} else {
				shared.WriteProblem(w, r, oe.Status, "oauth.invalid_request", oe.Desc)
			}
			return
		}
		s.Internal(w, r, err)
	}
}

func (s *Server) oauthRequestView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	req, err := s.Auth.OAuthRequest(r.Context(), r.PathValue("id"), p.AccountID)
	if err != nil {
		s.oauthRequestError(w, r, err)
		return
	}
	orgs, err := s.Auth.OAuthTenantChoices(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	ru, _ := url.Parse(req.RedirectURI)
	host := ru.Hostname()
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, map[string]any{
		"client": map[string]any{"id": req.Client.ID, "name": req.Client.Name, "client_uri": req.Client.ClientURI,
			"software_id": req.Client.SoftwareID, "registered_at": req.Client.CreatedAt},
		"redirect_uri":        req.RedirectURI,
		"redirect_host":       ru.Host,
		"redirect_loopback":   host == "localhost" || shared.IsLoopbackIP(host),
		"write_requested":     req.WriteRequested,
		"read_only_requested": req.ReadOnlyRequested,
		"organizations":       orgs,
		"active_tenant_id":    p.TenantID,
		"account_email":       p.Email,
		"expires_at":          req.ExpiresAt,
		"csrf":                s.consentCSRF(req.ID, p.SessionID),
	})
}

func (s *Server) oauthDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		CSRF     string `json:"csrf"`
		Approve  bool   `json:"approve"`
		TenantID string `json:"tenant_id"`
		ReadOnly bool   `json:"read_only"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if !s.OauthRate.Allow("consent|"+p.AccountID, 30, 10*time.Minute) {
		shared.WriteProblem(w, r, http.StatusTooManyRequests, "auth.rate_limited", "troppi tentativi: riprova tra qualche minuto")
		return
	}
	id := r.PathValue("id")
	if !hmac.Equal([]byte(in.CSRF), []byte(s.consentCSRF(id, p.SessionID))) {
		shared.WriteProblem(w, r, http.StatusForbidden, "oauth.csrf", "modulo del consenso non valido: ricarica la pagina")
		return
	}
	res, err := s.Auth.DecideOAuthRequest(r.Context(), p, id, auth.OAuthDecision{Approve: in.Approve, TenantID: in.TenantID, ReadOnly: in.ReadOnly}, shared.ClientIP(r))
	if err != nil {
		s.oauthRequestError(w, r, err)
		return
	}
	params := map[string]string{"state": res.State, "iss": s.PublicBase(r)}
	if res.Error != "" {
		params["error"] = res.Error
		params["error_description"] = "la persona non ha dato il consenso"
	} else {
		params["code"] = res.Code
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusOK, map[string]any{"redirect": oauthRedirectURL(res.RedirectURI, params)})
}

// oauthForm legge il corpo application/x-www-form-urlencoded e il client_id (anche da Basic).
func oauthForm(w http.ResponseWriter, r *http.Request) (url.Values, string, bool) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		oauthFail(w, http.StatusBadRequest, "invalid_request", "serve Content-Type: application/x-www-form-urlencoded")
		return nil, "", false
	}
	r.Body = http.MaxBytesReader(w, r.Body, shared.MaxOAuthForm)
	if err := r.ParseForm(); err != nil {
		oauthFail(w, http.StatusBadRequest, "invalid_request", "corpo non valido")
		return nil, "", false
	}
	f := r.PostForm
	clientID := f.Get("client_id")
	if u, _, ok := r.BasicAuth(); ok && u != "" {
		if dec, err := url.QueryUnescape(u); err == nil {
			u = dec
		}
		if clientID != "" && clientID != u {
			oauthFail(w, http.StatusBadRequest, "invalid_request", "client_id diversi nel corpo e nell'intestazione")
			return nil, "", false
		}
		clientID = u
	}
	return f, clientID, true
}

func (s *Server) oauthToken(w http.ResponseWriter, r *http.Request) {
	if !s.OauthRate.Allow("token|"+shared.ClientIP(r).String(), 60, time.Minute) {
		w.Header().Set("Retry-After", "60")
		oauthFail(w, http.StatusTooManyRequests, "temporarily_unavailable", "troppe richieste: riprova tra un minuto")
		return
	}
	f, clientID, ok := oauthForm(w, r)
	if !ok {
		return
	}
	st, err := s.Auth.OAuthSettings(r.Context())
	if err != nil {
		s.oauthError(w, r, err)
		return
	}
	if !st.Enabled {
		s.oauthError(w, r, auth.ErrOAuthOff)
		return
	}
	if clientID == "" {
		w.Header().Set("WWW-Authenticate", `Basic realm="regia"`)
		oauthFail(w, http.StatusUnauthorized, "invalid_client", "manca client_id")
		return
	}
	resource := ""
	if raw := f.Get("resource"); raw != "" {
		var ok bool
		if resource, ok = s.canonicalResource(r, raw); !ok {
			oauthFail(w, http.StatusBadRequest, "invalid_target", "risorsa sconosciuta: l'unica risorsa è il server MCP")
			return
		}
	}
	var toks *auth.OAuthTokens
	switch f.Get("grant_type") {
	case "authorization_code":
		toks, err = s.Auth.ExchangeOAuthCode(r.Context(), auth.OAuthCodeExchange{ClientID: clientID, Code: f.Get("code"), RedirectURI: f.Get("redirect_uri"),
			Verifier: f.Get("code_verifier"), Resource: resource, IP: shared.ClientIP(r)})
	case "refresh_token":
		toks, err = s.Auth.RefreshOAuth(r.Context(), auth.OAuthRefreshInput{ClientID: clientID, RefreshToken: f.Get("refresh_token"), Resource: resource,
			Scope: f.Get("scope"), IP: shared.ClientIP(r)})
	default:
		oauthFail(w, http.StatusBadRequest, "unsupported_grant_type", "grant_type ammessi: authorization_code e refresh_token")
		return
	}
	if err != nil {
		s.oauthError(w, r, err)
		return
	}
	oauthJSON(w, http.StatusOK, map[string]any{"access_token": toks.AccessToken, "token_type": "Bearer", "expires_in": toks.ExpiresIn,
		"refresh_token": toks.RefreshToken, "scope": toks.Scope})
}

func (s *Server) oauthRevoke(w http.ResponseWriter, r *http.Request) {
	if !s.OauthRate.Allow("revoke|"+shared.ClientIP(r).String(), 60, time.Minute) {
		w.Header().Set("Retry-After", "60")
		oauthFail(w, http.StatusTooManyRequests, "temporarily_unavailable", "troppe richieste: riprova tra un minuto")
		return
	}
	f, clientID, ok := oauthForm(w, r)
	if !ok {
		return
	}
	if f.Get("token") == "" {
		oauthFail(w, http.StatusBadRequest, "invalid_request", "manca token")
		return
	}
	if err := s.Auth.RevokeOAuthToken(r.Context(), f.Get("token"), clientID, shared.ClientIP(r)); err != nil {
		s.oauthError(w, r, err)
		return
	}
	corsOpen(w)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

func (s *Server) oauthMyGrants(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Auth.ListOAuthGrants(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	mcpOn, oauthOn, err := s.Auth.TenantOAuthEnabled(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	st, err := s.Auth.OAuthSettings(r.Context())
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "available": mcpOn && oauthOn && st.Enabled, "mcp_url": s.McpResource(r)})
}

func (s *Server) oauthRevokeGrant(w http.ResponseWriter, r *http.Request, p *auth.Principal, admin bool) {
	err := s.Auth.RevokeOAuthGrant(r.Context(), p, r.PathValue("id"), admin, shared.ClientIP(r))
	if errors.Is(err, auth.ErrOAuthNotFound) {
		shared.WriteProblem(w, r, http.StatusNotFound, "oauth.grant_not_found", "app collegata inesistente o già scollegata")
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) oauthRevokeMyGrant(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.oauthRevokeGrant(w, r, p, false)
}

func (s *Server) oauthTenantRevoke(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.oauthRevokeGrant(w, r, p, true)
}

func (s *Server) oauthTenantView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	mcpOn, oauthOn, err := s.Auth.TenantOAuthEnabled(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	st, err := s.Auth.OAuthSettings(r.Context())
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	grants, err := s.Auth.ListTenantOAuthGrants(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"enabled": oauthOn, "mcp_enabled": mcpOn,
		"instance": map[string]any{"enabled": st.Enabled, "registration_enabled": st.RegistrationEnabled}, "grants": grants})
}

func (s *Server) oauthTenantSet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Auth.SetTenantOAuth(r.Context(), p, in.Enabled, shared.ClientIP(r)); err != nil {
		s.Internal(w, r, err)
		return
	}
	s.oauthTenantView(w, r, p)
}

func (s *Server) oauthPlatformView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	st, err := s.Auth.OAuthSettings(r.Context())
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	clients, err := s.Auth.ListOAuthClients(r.Context())
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"settings": st, "clients": clients, "max_clients": auth.MaxOAuthClients,
		"issuer": s.PublicBase(r), "base_url_set": s.Administration.BaseURL != ""})
}

func (s *Server) oauthPlatformSet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Enabled             bool `json:"enabled"`
		RegistrationEnabled bool `json:"registration_enabled"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if _, err := s.Auth.SetOAuthSettings(r.Context(), p, in.Enabled, in.RegistrationEnabled, shared.ClientIP(r)); err != nil {
		s.Internal(w, r, err)
		return
	}
	s.oauthPlatformView(w, r, p)
}

func (s *Server) oauthPlatformRevoke(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	err := s.Auth.RevokeOAuthClient(r.Context(), p, r.PathValue("id"), shared.ClientIP(r))
	if errors.Is(err, auth.ErrOAuthNotFound) {
		shared.WriteProblem(w, r, http.StatusNotFound, "oauth.client_not_found", "client inesistente o già revocato")
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
