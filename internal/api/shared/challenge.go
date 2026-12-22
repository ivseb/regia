package shared

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"regia/internal/platform/auth"
)

// OauthWellKnownResource indica il percorso dei metadati OAuth della risorsa protetta, esposti anche con il suffisso del server MCP.
const (
	OauthWellKnownResource = "/.well-known/oauth-protected-resource"
	OauthWellKnownServer   = "/.well-known/oauth-authorization-server"
	OauthAuthorizePath     = "/oauth/authorize"
	OauthTokenPath         = "/oauth/token"
	OauthRegisterPath      = "/oauth/register"
	OauthRevokePath        = "/oauth/revoke"
	// oauthConsentPage è la pagina del consenso dell'interfaccia.
	OauthConsentPage = "/authorize"
	MaxOAuthForm     = 16 << 10
)

// oauthPublic dice se la richiesta va a un endpoint OAuth senza cookie (token, registrazione,
// revoca): niente principal, niente controllo dell'origine, CORS aperto.
func oauthPublic(r *http.Request) bool {
	switch r.URL.Path {
	case OauthTokenPath, OauthRegisterPath, OauthRevokePath:
		return true
	}
	return false
}

// PublicBase è l'indirizzo pubblico dell'istanza: REGIA_BASE_URL se c'è, altrimenti quello della
// richiesta (https, tranne in sviluppo o verso il loopback senza TLS). In produzione va impostato
// REGIA_BASE_URL: issuer e risorsa non devono dipendere dall'intestazione Host.
func (s *State) PublicBase(r *http.Request) string {
	if s.Administration.BaseURL != "" {
		return s.Administration.BaseURL
	}
	scheme := "https"
	host := r.Host
	name := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		name = h
	}
	name = strings.Trim(name, "[]")
	if r.TLS == nil && (s.Dev || name == "localhost" || strings.HasSuffix(name, ".localhost") || IsLoopbackIP(name)) {
		scheme = "http"
	}
	return scheme + "://" + host
}

// IsLoopbackIP riconosce gli indirizzi IP di loopback senza risolvere i nomi degli host.
func IsLoopbackIP(h string) bool {
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// McpResource è l'indirizzo canonico del server MCP: la risorsa (audience) dei token OAuth.
func (s *State) McpResource(r *http.Request) string { return s.PublicBase(r) + MCPPath }

// McpChallenge è l'intestazione WWW-Authenticate del server MCP senza un token valido: con
// l'OAuth acceso indica i metadati della risorsa protetta (RFC 9728 §5.1).
func (s *State) McpChallenge(r *http.Request, errCode string) string {
	st, err := s.Auth.OAuthSettings(r.Context())
	if err != nil || !st.Enabled {
		if errCode != "" {
			return `Bearer realm="regia", error="` + errCode + `"`
		}
		return `Bearer realm="regia"`
	}
	v := `Bearer resource_metadata="` + s.PublicBase(r) + OauthWellKnownResource + MCPPath + `", scope="` + strings.Join(auth.OAuthScopes, " ") + `"`
	if errCode != "" {
		v += `, error="` + errCode + `"`
	}
	return v
}

type oauthLimiter struct {
	mu   sync.Mutex
	hits map[string]*oauthBucket
	last time.Time
}

type oauthBucket struct {
	n     int
	until time.Time
}

// NewOAuthLimiter prepara i contatori in memoria con cui il server limita i tentativi sugli endpoint OAuth.
func NewOAuthLimiter() *oauthLimiter { return &oauthLimiter{hits: map[string]*oauthBucket{}} }

// Allow conta ogni tentativo nella finestra aperta dal primo accesso alla chiave e lo consente entro il limite.
func (l *oauthLimiter) Allow(key string, max int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.last) > time.Minute {
		for k, b := range l.hits {
			if now.After(b.until) {
				delete(l.hits, k)
			}
		}
		l.last = now
	}
	b := l.hits[key]
	if b == nil || now.After(b.until) {
		b = &oauthBucket{until: now.Add(window)}
		l.hits[key] = b
	}
	b.n++
	return b.n <= max
}
