//go:build devtools

// Provider d'identità finto, applicazione SSO e aiuti per le prove di accesso e identità aziendale.

package itest

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/config"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/tenant"
)

type idpEnv struct {
	*adminEnv
	idp *fakeIdP
	app *ssoApp
	srv *api.Server
}

func newIdPEnv(t *testing.T) *idpEnv {
	d := needDB(t)
	ctx := context.Background()
	adminSeq++
	slug := fmt.Sprintf("idp%d-%s", adminSeq, strings.ReplaceAll(time.Now().Format("150405.000000"), ".", ""))
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "IdP " + slug, AdminEmail: "admin@" + slug + ".test", AdminName: "Amministratrice", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision},
	})
	if err != nil {
		t.Fatal(err)
	}
	idp := newFakeIdP(t, "regia", "segreto-del-client")
	hs := httptest.NewUnstartedServer(nil)
	hs.Start()
	t.Cleanup(hs.Close)
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	svc := auth.NewService(d, time.Hour)
	box := secretbox.Random()
	svc.SetSecretBox(box)
	cfg := config.OIDC{Issuer: idp.URL, ClientID: idp.clientID, ClientSecret: idp.secret, RedirectURL: hs.URL + "/api/v1/auth/oidc/callback",
		Name: "IdP aziendale", Scopes: []string{"openid", "email", "profile"}}
	srv := api.New(api.Options{
		DB: d, Auth: svc, Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, SecretBox: box,
		OIDC: auth.NewOIDC(cfg, nil),
	})
	hs.Config.Handler = srv.Handler()
	t.Cleanup(srv.Close)
	e := &adminEnv{t: t, base: hs.URL, slug: slug, ten: ten, auth: svc, eng: eng, box: box}
	e.admin = login(t, hs.URL, "admin@"+slug+".test", testPassword)
	return &idpEnv{adminEnv: e, idp: idp, app: &ssoApp{Server: hs, auth: svc}, srv: srv}
}

// oidc entra con l'IdP finto; restituisce la sessione e dove è finito il browser.
func (e *idpEnv) oidc(sub, email string, extra map[string]any) (*user, string) {
	e.t.Helper()
	claims := map[string]any{"sub": sub, "email": email, "email_verified": true, "name": "Persona " + sub}
	for k, v := range extra {
		claims[k] = v
	}
	e.idp.next(claims)
	c := browser()
	loc := ssoLogin(e.t, c, e.app, "/", nil)
	return &user{t: e.t, base: e.base, c: c}, loc
}

func (e *idpEnv) memberByEmail(email string) map[string]any {
	e.t.Helper()
	for _, it := range e.admin.do("GET", "/api/v1/admin/members?q="+email, nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		if m["email"] == email {
			return m
		}
	}
	return nil
}

type scimClient struct {
	t     *testing.T
	base  string
	token string
}

func (c *scimClient) do(method, path string, body any, want int) map[string]any {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+"/scim/v2"+path, rd)
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/scim+json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		c.t.Fatalf("SCIM %s %s: stato %d, atteso %d: %s", method, path, resp.StatusCode, want, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func patchOp(ops ...map[string]any) map[string]any {
	return map[string]any{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:PatchOp"}, "Operations": ops}
}

type fakeIdP struct {
	*httptest.Server
	t        *testing.T
	key      *ecdsa.PrivateKey
	clientID string
	secret   string // vuoto = client pubblico

	mu       sync.Mutex
	codes    map[string]idpCode
	claims   map[string]any    // claim del prossimo accesso; nil come valore toglie il claim
	signWith *ecdsa.PrivateKey // se impostata, firma con una chiave che non è nella JWKS
}

func newFakeIdP(t *testing.T, clientID, secret string) *fakeIdP {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIdP{t: t, key: key, clientID: clientID, secret: secret, codes: map[string]idpCode{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeJSONT(w, map[string]any{
			"issuer": f.URL, "authorization_endpoint": f.URL + "/authorize", "token_endpoint": f.URL + "/token",
			"jwks_uri": f.URL + "/keys", "response_types_supported": []string{"code"},
			"subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"ES256"},
			"code_challenge_methods_supported": []string{"S256"},
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, r *http.Request) {
		writeJSONT(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &f.key.PublicKey, KeyID: "k1", Algorithm: "ES256", Use: "sig"}}})
	})
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("response_type") != "code" || q.Get("client_id") != f.clientID || q.Get("code_challenge_method") != "S256" ||
			q.Get("code_challenge") == "" || q.Get("nonce") == "" || !strings.Contains(q.Get("scope"), "openid") {
			http.Error(w, "richiesta di autorizzazione non valida: "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		code := randomID()
		f.mu.Lock()
		f.codes[code] = idpCode{nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), redirect: q.Get("redirect_uri"), claims: f.claims}
		f.mu.Unlock()
		http.Redirect(w, r, q.Get("redirect_uri")+"?code="+url.QueryEscape(code)+"&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		id, sec, basic := r.BasicAuth()
		if !basic {
			id, sec = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
		}
		if id != f.clientID || sec != f.secret {
			http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		c, ok := f.codes[r.PostForm.Get("code")]
		delete(f.codes, r.PostForm.Get("code"))
		f.mu.Unlock()
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !ok || c.redirect != r.PostForm.Get("redirect_uri") || base64.RawURLEncoding.EncodeToString(sum[:]) != c.challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		claims := map[string]any{"iss": f.URL, "aud": f.clientID, "iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(), "nonce": c.nonce}
		for k, v := range c.claims {
			if v == nil {
				delete(claims, k)
			} else {
				claims[k] = v
			}
		}
		key := f.key
		if f.signWith != nil {
			key = f.signWith
		}
		writeJSONT(w, map[string]any{"access_token": randomID(), "token_type": "Bearer", "expires_in": 300, "id_token": signJWT(t, key, claims)})
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

// next imposta i claim del prossimo accesso.
func (f *fakeIdP) next(claims map[string]any) {
	f.mu.Lock()
	f.claims, f.signWith = claims, nil
	f.mu.Unlock()
}

type ssoApp struct {
	*httptest.Server
	auth *auth.Service
}

func newSSOApp(t *testing.T, idp *fakeIdP, only bool) *ssoApp {
	d := needDB(t)
	app := httptest.NewUnstartedServer(nil)
	app.Start()
	t.Cleanup(app.Close)
	svc := auth.NewService(d, time.Hour)
	svc.DisablePasswordLogin(only)
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	cfg := config.OIDC{Issuer: idp.URL, ClientID: idp.clientID, ClientSecret: idp.secret, RedirectURL: app.URL + "/api/v1/auth/oidc/callback",
		Name: "Kanidm", Scopes: []string{"openid", "email", "profile"}, Only: only}
	srv := api.New(api.Options{
		DB: d, Auth: svc, Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
		OIDC: auth.NewOIDC(cfg, nil),
	})
	app.Config.Handler = srv.Handler()
	t.Cleanup(srv.Close)
	return &ssoApp{Server: app, auth: svc}
}

// ssoLogin percorre il flusso: avvio, IdP, callback. tweak può alterare la callback
// (per simulare uno state falso). Restituisce dove l'app manda il browser alla fine.
func ssoLogin(t *testing.T, c *http.Client, app *ssoApp, next string, tweak func(*url.URL)) string {
	t.Helper()
	authz := getLoc(t, c, app.URL+"/api/v1/auth/oidc/start?next="+url.QueryEscape(next), http.StatusFound)
	cb := getLoc(t, c, authz, http.StatusFound)
	u, err := url.Parse(cb)
	if err != nil {
		t.Fatal(err)
	}
	if tweak != nil {
		tweak(u)
	}
	return getLoc(t, c, u.String(), http.StatusSeeOther)
}

type idpCode struct {
	nonce, challenge, redirect string
	claims                     map[string]any
}

func signJWT(t *testing.T, key *ecdsa.PrivateKey, claims map[string]any) string {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "k1"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(claims)
	obj, err := signer.Sign(b)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := obj.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func writeJSONT(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func randomID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func getLoc(t *testing.T, c *http.Client, u string, want int) string {
	t.Helper()
	resp, err := c.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("GET %s: stato %d, atteso %d", u, resp.StatusCode, want)
	}
	return resp.Header.Get("Location")
}
