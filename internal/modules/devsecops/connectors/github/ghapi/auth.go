package ghapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// TokenCache conserva i token di installazione fino a poco prima della scadenza.
type TokenCache struct {
	mu     sync.Mutex
	m      map[string]cachedToken
	issued int
}

type cachedToken struct {
	token string
	exp   time.Time
}

// NewTokenCache crea una cache vuota, condivisa dalle integrazioni di un servizio.
func NewTokenCache() *TokenCache { return &TokenCache{m: map[string]cachedToken{}} }

// Issued è il numero di token chiesti a GitHub (per i test della cache).
func (t *TokenCache) Issued() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.issued
}

// Forget toglie dalla cache i token di un'integrazione (credenziali cambiate).
func (t *TokenCache) Forget(prefix string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k := range t.m {
		if strings.HasPrefix(k, prefix+"|") {
			delete(t.m, k)
		}
	}
}

func (c *Client) cacheKey() string {
	h := sha256.Sum256([]byte(c.base.String() + "\x00" + c.o.Auth.AppID + "\x00" + c.o.Auth.InstallationID + "\x00" + c.o.Auth.PrivateKeyPEM))
	return c.o.CacheKey + "|" + hex.EncodeToString(h[:8])
}

// installationToken restituisce un token valido almeno altri 5 minuti.
func (c *Client) installationToken(ctx context.Context, refresh bool) (string, error) {
	key := c.cacheKey()
	now := c.o.Now()
	tc := c.o.Tokens
	tc.mu.Lock()
	if t, ok := tc.m[key]; ok && !refresh && t.exp.After(now.Add(5*time.Minute)) {
		tc.mu.Unlock()
		return t.token, nil
	}
	tc.mu.Unlock()
	jwt, err := AppJWT(c.o.Auth.AppID, c.key, now)
	if err != nil {
		return "", err
	}
	var out struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := c.request(ctx, http.MethodPost, "/app/installations/"+url.PathEscape(c.o.Auth.InstallationID)+"/access_tokens", nil,
		"Bearer "+jwt, &out); err != nil {
		return "", fmt.Errorf("token di installazione non ottenuto: %w", err)
	}
	if out.Token == "" {
		return "", errors.New("GitHub non ha restituito il token di installazione")
	}
	if out.ExpiresAt.IsZero() {
		out.ExpiresAt = now.Add(time.Hour)
	}
	tc.mu.Lock()
	tc.m[key] = cachedToken{token: out.Token, exp: out.ExpiresAt}
	tc.issued++
	tc.mu.Unlock()
	return out.Token, nil
}

func (c *Client) authorization(ctx context.Context, refresh bool) (string, error) {
	switch c.o.Auth.Mode {
	case "token":
		return "Bearer " + strings.TrimSpace(c.o.Auth.Token), nil
	case "none":
		return "", nil
	}
	t, err := c.installationToken(ctx, refresh)
	if err != nil {
		return "", err
	}
	return "Bearer " + t, nil
}

// appAuthorization è l'intestazione per le chiamate come App (JWT), per la prova di connessione.
func (c *Client) appAuthorization() (string, error) {
	if c.key == nil {
		return "", errors.New("non è una GitHub App")
	}
	jwt, err := AppJWT(c.o.Auth.AppID, c.key, c.o.Now())
	if err != nil {
		return "", err
	}
	return "Bearer " + jwt, nil
}
