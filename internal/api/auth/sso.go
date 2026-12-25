package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

const (
	oidcCookie     = "regia_oidc"
	oidcCookiePath = "/api/v1/auth/oidc"
	oidcFlowTTL    = 10 * time.Minute
)

// oidcConfig dice se l'accesso unico (OIDC) è configurato, con che nome e se l'accesso con password è ancora ammesso.
// Non richiede di essere autenticati.
func (s *Server) oidcConfig(w http.ResponseWriter, r *http.Request) {
	out := oidcConfigBody{Enabled: s.OIDC != nil, PasswordLogin: !s.Auth.PasswordLoginDisabled()}
	if s.OIDC != nil {
		out.Name = s.OIDC.Name()
	}
	out.Setup = s.Setup != nil && s.Setup.Available(r.Context(), s.DB)
	shared.WriteJSON(w, http.StatusOK, out)
}

// oidcState è il contenuto del cookie temporaneo, firmato con HMAC: lega la risposta
// dell'IdP al browser che ha avviato il flusso.
type oidcState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Next     string `json:"r"`
	Expires  int64  `json:"e"`
	// Tenant e Member: chi amministra sta provando l'accesso aziendale. Il giro non apre una sessione.
	Tenant string `json:"t,omitempty"`
	Member string `json:"m,omitempty"`
}

func (s *Server) sealState(st oidcState) (string, error) {
	b, err := json.Marshal(st)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(b)
	m := hmac.New(sha256.New, s.StateKey)
	m.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil)), nil
}

func (s *Server) openState(v string) (oidcState, bool) {
	var st oidcState
	payload, sig, ok := strings.Cut(v, ".")
	if !ok {
		return st, false
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return st, false
	}
	m := hmac.New(sha256.New, s.StateKey)
	m.Write([]byte(payload))
	if !hmac.Equal(got, m.Sum(nil)) {
		return st, false
	}
	b, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(b, &st) != nil || time.Now().Unix() > st.Expires || st.State == "" {
		return oidcState{}, false
	}
	return st, true
}

func randomString() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// safeNext accetta solo percorsi interni dell'interfaccia: niente URL assoluti,
// "//host" o "/\host" (che i browser trattano come altri siti), niente API.
func safeNext(n string) string {
	if n == "" || !strings.HasPrefix(n, "/") || strings.HasPrefix(n, "//") || strings.ContainsAny(n, "\\\r\n\t") {
		return "/"
	}
	u, err := url.Parse(n)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" || u.User != nil || strings.HasPrefix(u.Path, "/api/") {
		return "/"
	}
	return n
}

// oidcStart avvia l'accesso unico e reindirizza (302) al provider di identità.
// Il parametro `next` indica dove tornare dopo l'accesso; risponde 404 se l'accesso unico non è configurato.
func (s *Server) oidcStart(w http.ResponseWriter, r *http.Request) {
	if s.OIDC == nil {
		shared.WriteProblem(w, r, http.StatusNotFound, "auth.oidc_disabled", "accesso unico non configurato")
		return
	}
	s.oidcRedirect(w, r, oidcState{Next: safeNext(r.URL.Query().Get("next"))}, func(code string) { s.oidcFail(w, r, code) })
}

// oidcRedirect completa lo stato del giro, lo firma nel cookie e manda al provider di identità.
func (s *Server) oidcRedirect(w http.ResponseWriter, r *http.Request, st oidcState, fail func(code string)) {
	st.State, st.Nonce, st.Verifier = randomString(), randomString(), auth.NewPKCEVerifier()
	st.Expires = time.Now().Add(oidcFlowTTL).Unix()
	target, err := s.OIDC.AuthURL(r.Context(), st.State, st.Nonce, st.Verifier)
	if err != nil {
		s.Log.Warn("oidc: avvio non riuscito", "error", err, "request_id", shared.RequestID(r.Context()))
		fail("unavailable")
		return
	}
	v, err := s.sealState(st)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: oidcCookie, Value: v, Path: oidcCookiePath, HttpOnly: true, Secure: !s.Dev,
		SameSite: http.SameSiteLaxMode, MaxAge: int(oidcFlowTTL.Seconds())})
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusFound)
}

// oidcCallback completa l'accesso unico: verifica la risposta del provider, apre la sessione e reindirizza alla pagina richiesta.
// Non richiede di essere autenticati; in caso di errore reindirizza a `/?sso_error=` con il motivo.
func (s *Server) oidcCallback(w http.ResponseWriter, r *http.Request) {
	if s.OIDC == nil {
		shared.WriteProblem(w, r, http.StatusNotFound, "auth.oidc_disabled", "accesso unico non configurato")
		return
	}
	// Il cookie del flusso vale una volta sola.
	http.SetCookie(w, &http.Cookie{Name: oidcCookie, Value: "", Path: oidcCookiePath, MaxAge: -1, HttpOnly: true, Secure: !s.Dev, SameSite: http.SameSiteLaxMode})
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	c, err := r.Cookie(oidcCookie)
	if err != nil {
		s.oidcFail(w, r, "state")
		return
	}
	st, ok := s.openState(c.Value)
	if !ok || !hmac.Equal([]byte(q.Get("state")), []byte(st.State)) {
		s.oidcFail(w, r, "state")
		return
	}
	id, problem := s.oidcIdentity(r, st)
	if st.Member != "" {
		s.oidcTestDone(w, r, st, id, problem)
		return
	}
	if problem != "" {
		s.oidcFail(w, r, problem)
		return
	}
	token, err := s.Auth.LoginOIDC(r.Context(), id, shared.ClientIP(r), r.UserAgent())
	switch {
	case errors.Is(err, auth.ErrNoSession):
		s.oidcFail(w, r, "mfa_required")
		return
	case errors.Is(err, auth.ErrOIDCUnknownAccount):
		s.oidcFail(w, r, "unknown_account")
		return
	case errors.Is(err, auth.ErrOIDCEmailNotVerified):
		s.oidcFail(w, r, "email_unverified")
		return
	case errors.Is(err, auth.ErrOIDCAlreadyLinked):
		s.oidcFail(w, r, "already_linked")
		return
	case err != nil:
		s.Log.Error("oidc: login", "error", err, "request_id", shared.RequestID(r.Context()))
		s.oidcFail(w, r, "failed")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: shared.SessionCookie, Value: token, Path: "/",
		HttpOnly: true, Secure: !s.Dev, SameSite: http.SameSiteLaxMode,
		MaxAge: int(s.SessionTTL.Seconds()),
	})
	http.Redirect(w, r, st.Next, http.StatusSeeOther)
}

// oidcIdentity legge la risposta del provider: l'identità, oppure il codice di ciò che non è andato.
func (s *Server) oidcIdentity(r *http.Request, st oidcState) (*auth.Identity, string) {
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		s.Log.Info("oidc: accesso annullato dal provider", "error", e, "request_id", shared.RequestID(r.Context()))
		return nil, "denied"
	}
	id, err := s.OIDC.Exchange(r.Context(), q.Get("code"), st.Verifier, st.Nonce)
	if err != nil {
		s.Log.Warn("oidc: risposta rifiutata", "error", err, "request_id", shared.RequestID(r.Context()))
		if errors.Is(err, auth.ErrOIDCUnavailable) {
			return nil, "unavailable"
		}
		return nil, "invalid"
	}
	return id, ""
}

// oidcFail torna alla pagina di accesso con un codice che l'interfaccia traduce in un messaggio.
func (s *Server) oidcFail(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, "/?sso_error="+code, http.StatusSeeOther)
}

// account restituisce l'account della persona che chiama: dati personali, metodo di accesso, identità collegate e ultimo accesso.
func (s *Server) account(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	info, err := s.Auth.AccountInfo(r.Context(), p.AccountID)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	out := accountBody{
		AccountID: p.AccountID, Email: p.Email, DisplayName: p.DisplayName,
		IsPlatformAdmin: p.IsPlatformAdmin, Method: p.AuthMethod,
		HasPassword: info.HasPassword, Identities: info.Identities, LastLoginAt: info.LastLoginAt,
		PasswordLogin: !s.Auth.PasswordLoginDisabled(),
	}
	if s.OIDC != nil {
		out.OIDCName = s.OIDC.Name()
	}
	for i := range p.Tenants {
		if p.Tenants[i].TenantID == p.TenantID {
			out.Tenant = &p.Tenants[i]
		}
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// listTokens elenca i token di accesso personali della persona che chiama, con gli ambiti disponibili e la durata predefinita e massima in giorni.
func (s *Server) listTokens(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Auth.ListTokens(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, tokenListBody{Items: items, Scopes: auth.TokenScopes(p),
		DefaultDays: auth.DefaultTokenTTL, MaxDays: auth.MaxTokenTTL})
}

// createToken crea un token di accesso personale con nome, durata (`expires_in_days`) e ambiti.
// Il token in chiaro è restituito una sola volta; dati non validi danno 422.
func (s *Server) createToken(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Name          string   `json:"name"`
		ExpiresInDays int      `json:"expires_in_days"`
		Scopes        []string `json:"scopes"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	secret, t, err := s.Auth.CreateToken(r.Context(), p, in.Name, in.ExpiresInDays, in.Scopes, shared.ClientIP(r))
	var ie *auth.TokenInputError
	if errors.As(err, &ie) {
		shared.ProblemField(w, r, http.StatusUnprocessableEntity, "validation", ie.Msg, ie.Field)
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusCreated, tokenCreatedBody{Token: secret, Item: t})
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// revokeToken revoca un token di accesso personale.
// Risponde 404 se il token non esiste.
func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id := r.PathValue("id")
	if !uuidRe.MatchString(id) {
		shared.WriteProblem(w, r, http.StatusNotFound, "api_token.not_found", auth.ErrTokenNotFound.Error())
		return
	}
	err := s.Auth.RevokeToken(r.Context(), p, id, shared.ClientIP(r))
	if errors.Is(err, auth.ErrTokenNotFound) {
		shared.WriteProblem(w, r, http.StatusNotFound, "api_token.not_found", err.Error())
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
