//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"

	"regia/internal/api"
)

// Autorizzazione OAuth 2.1 del server MCP (migrazione 0161, docs/development/ai.md «OAuth del
// server MCP»): metadati, registrazione dinamica, authorize con PKCE e consenso, token, chiamata
// MCP con lo stesso Caller dei token personali, rinnovo con rotazione e riuso rilevato, revoca,
// casi negativi e interruttori dell'organizzazione e dell'istanza.

const oauthRedirect = "http://127.0.0.1:53682/callback"

// noRedirect è un client con i cookie della persona che non segue i redirect.
func noRedirect(u *user) *http.Client {
	return &http.Client{Jar: u.c.Jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func oauthPost(t *testing.T, base, path string, v url.Values) (int, map[string]any) {
	t.Helper()
	resp, err := http.PostForm(base+path, v)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func oauthGetJSON(t *testing.T, rawURL string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Get(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func registerClient(t *testing.T, base string, body map[string]any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(base+"/oauth/register", "application/json", strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

// authorizeURL è la richiesta di autorizzazione di un client con PKCE S256.
func authorizeURL(base, clientID, redirect, scope, verifier, state string, extra url.Values) string {
	v := url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirect}, "state": {state},
		"code_challenge": {oauth2.S256ChallengeFromVerifier(verifier)}, "code_challenge_method": {"S256"}, "resource": {base + api.MCPPath}}
	if scope != "" {
		v.Set("scope", scope)
	}
	for k, vs := range extra {
		v[k] = vs
	}
	return base + "/oauth/authorize?" + v.Encode()
}

// consent segue /oauth/authorize con la sessione della persona fino al consenso e restituisce
// i parametri con cui Regia torna al client.
func consent(t *testing.T, u *user, authURL, tenantID string, readOnly, approve bool) url.Values {
	t.Helper()
	resp, err := noRedirect(u).Get(authURL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusFound || !strings.HasPrefix(loc, "/authorize?request=") {
		t.Fatalf("authorize: stato %d, Location %q", resp.StatusCode, loc)
	}
	id := strings.TrimPrefix(loc, "/authorize?request=")
	view := u.do("GET", "/api/v1/auth/oauth/requests/"+id, nil, http.StatusOK)
	res := u.do("POST", "/api/v1/auth/oauth/requests/"+id, map[string]any{"csrf": view["csrf"], "approve": approve, "tenant_id": tenantID, "read_only": readOnly}, http.StatusOK)
	r, err := url.Parse(res["redirect"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(r.String(), oauthRedirect) {
		t.Fatalf("redirect verso %q, atteso %q", r, oauthRedirect)
	}
	return r.Query()
}

func exchange(t *testing.T, base, clientID, code, verifier string) (int, map[string]any) {
	return oauthPost(t, base, "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"redirect_uri": {oauthRedirect}, "code_verifier": {verifier}, "resource": {base + api.MCPPath}})
}

func refresh(t *testing.T, base, clientID, rt string) (int, map[string]any) {
	return oauthPost(t, base, "/oauth/token", url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {rt}})
}

// mcpStatus chiama tools/list con l'access token e restituisce lo stato e i nomi degli strumenti.
func mcpStatus(t *testing.T, base, token, host string) (int, []string, http.Header) {
	t.Helper()
	req, _ := http.NewRequest("POST", base+api.MCPPath, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if host != "" {
		req.Host = host
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	names := []string{}
	for _, tl := range out.Result.Tools {
		names = append(names, tl.Name)
	}
	return resp.StatusCode, names, resp.Header
}

func TestOAuthMCP(t *testing.T) {
	e := newOndata2(t, "oauth")
	base := e.srv.URL
	e.admin.do("PUT", "/api/v1/ai/settings", map[string]any{"mcp_enabled": true}, http.StatusOK)

	// --- 401 senza token, con i metadati della risorsa protetta.
	st, _, h := mcpStatus(t, base, "", "")
	prmURL := base + "/.well-known/oauth-protected-resource" + api.MCPPath
	if st != http.StatusUnauthorized || !strings.Contains(h.Get("WWW-Authenticate"), `resource_metadata="`+prmURL+`"`) {
		t.Fatalf("senza token: %d %q", st, h.Get("WWW-Authenticate"))
	}
	st, prm := oauthGetJSON(t, prmURL)
	if st != http.StatusOK || prm["resource"] != base+api.MCPPath || prm["authorization_servers"].([]any)[0] != base {
		t.Fatalf("metadati della risorsa: %d %v", st, prm)
	}
	if _, root := oauthGetJSON(t, base+"/.well-known/oauth-protected-resource"); root["resource"] != base {
		t.Fatalf("metadati della risorsa alla radice: %v", root)
	}
	st, asm := oauthGetJSON(t, base+"/.well-known/oauth-authorization-server")
	if st != http.StatusOK || asm["issuer"] != base || asm["registration_endpoint"] != base+"/oauth/register" ||
		!slices.Contains(asm["code_challenge_methods_supported"].([]any), any("S256")) || asm["authorization_response_iss_parameter_supported"] != true {
		t.Fatalf("metadati dell'authorization server: %d %v", st, asm)
	}

	// --- Registrazione dinamica: solo https o loopback.
	for _, bad := range []string{"http://evil.example/cb", "cursor://anysphere/cb", "https://x.example/cb#frammento", "https://*.example/cb"} {
		if st, out := registerClient(t, base, map[string]any{"client_name": "X", "redirect_uris": []string{bad}}); st != http.StatusBadRequest || out["error"] != "invalid_redirect_uri" {
			t.Fatalf("redirect %q: %d %v", bad, st, out)
		}
	}
	st, reg := registerClient(t, base, map[string]any{"client_name": "Claude Code\u202e prova", "redirect_uris": []string{oauthRedirect},
		"grant_types": []string{"authorization_code", "refresh_token"}, "token_endpoint_auth_method": "none"})
	if st != http.StatusCreated || reg["token_endpoint_auth_method"] != "none" || reg["client_name"] != "Claude Code prova" {
		t.Fatalf("registrazione: %d %v", st, reg)
	}
	clientID := reg["client_id"].(string)
	if n := countGlobal(t, e, `select count(*) from audit_log where tenant_id is null and action = 'oauth.client_register' and entity_id = $1`, clientID); n != 1 {
		t.Fatalf("audit della registrazione: %d", n)
	}

	// --- Authorize: errori che non tornano al client (client o redirect sconosciuti).
	verifier := oauth2.GenerateVerifier()
	for _, c := range []struct{ url, want string }{
		{authorizeURL(base, clientID, "http://127.0.0.1:53682/altro", "", verifier, "s1", nil), "error=redirect"},
		{authorizeURL(base, clientID, "http://127.0.0.1:53683/callback", "", verifier, "s1", nil), "error=redirect"},
		{authorizeURL(base, "00000000-0000-4000-8000-000000000000", oauthRedirect, "", verifier, "s1", nil), "error=client"},
	} {
		resp, err := noRedirect(e.ed).Get(c.url)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if loc := resp.Header.Get("Location"); !strings.HasPrefix(loc, "/authorize?") || !strings.Contains(loc, c.want) {
			t.Fatalf("authorize %s: Location %q", c.want, loc)
		}
	}
	// Neanche gli altri errori tornano al client prima del consenso (niente open redirect): la pagina
	// dice il motivo. PKCE mancante o plain, risorsa diversa, scope sconosciuto, response_type.
	for _, c := range []struct {
		extra url.Values
		want  string
	}{
		{url.Values{"code_challenge_method": {"plain"}}, "pkce"},
		{url.Values{"code_challenge": {""}}, "pkce"},
		{url.Values{"resource": {"https://altro.example/mcp"}}, "invalid_target"},
		{url.Values{"scope": {"admin"}}, "invalid_scope"},
		{url.Values{"response_type": {"token"}}, "unsupported_response_type"},
	} {
		resp, err := noRedirect(e.ed).Get(authorizeURL(base, clientID, oauthRedirect, "", verifier, "s2", c.extra))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if loc := resp.Header.Get("Location"); loc != "/authorize?error=invalid_request&reason="+c.want {
			t.Fatalf("authorize %s: Location %q", c.want, loc)
		}
	}

	// --- Consenso: legato all'account che apre la richiesta, CSRF obbligatorio.
	resp, err := noRedirect(e.ed).Get(authorizeURL(base, clientID, oauthRedirect, "mcp:read mcp:write", verifier, "s3", nil))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	reqID := strings.TrimPrefix(resp.Header.Get("Location"), "/authorize?request=")
	view := e.ed.do("GET", "/api/v1/auth/oauth/requests/"+reqID, nil, http.StatusOK)
	if view["client"].(map[string]any)["name"] != "Claude Code prova" || view["write_requested"] != true || view["redirect_loopback"] != true {
		t.Fatalf("vista del consenso: %v", view)
	}
	orgs := view["organizations"].([]any)
	if len(orgs) != 1 || orgs[0].(map[string]any)["available"] != true || orgs[0].(map[string]any)["can_write"] != true {
		t.Fatalf("organizzazioni nel consenso: %v", orgs)
	}
	e.cur.do("GET", "/api/v1/auth/oauth/requests/"+reqID, nil, http.StatusNotFound)
	e.ed.do("POST", "/api/v1/auth/oauth/requests/"+reqID, map[string]any{"csrf": "falso", "approve": true, "tenant_id": e.tid}, http.StatusForbidden)
	dec := e.ed.do("POST", "/api/v1/auth/oauth/requests/"+reqID, map[string]any{"csrf": view["csrf"], "approve": true, "tenant_id": e.tid}, http.StatusOK)
	back, _ := url.Parse(dec["redirect"].(string))
	code := back.Query().Get("code")
	if code == "" || back.Query().Get("state") != "s3" || back.Query().Get("iss") != base {
		t.Fatalf("ritorno al client: %v", back)
	}
	// La richiesta vale una volta sola.
	e.ed.do("POST", "/api/v1/auth/oauth/requests/"+reqID, map[string]any{"csrf": view["csrf"], "approve": true, "tenant_id": e.tid}, http.StatusNotFound)

	// --- Token: PKCE sbagliato, redirect diverso, risorsa diversa, client diverso.
	if st, out := exchange(t, base, clientID, code, oauth2.GenerateVerifier()); st != http.StatusBadRequest || out["error"] != "invalid_grant" {
		t.Fatalf("PKCE sbagliato: %d %v", st, out)
	}
	if st, out := oauthPost(t, base, "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"redirect_uri": {"http://127.0.0.1:53682/altro"}, "code_verifier": {verifier}}); st != http.StatusBadRequest || out["error"] != "invalid_grant" {
		t.Fatalf("redirect diverso: %d %v", st, out)
	}
	if st, out := oauthPost(t, base, "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"redirect_uri": {oauthRedirect}, "code_verifier": {verifier}, "resource": {"https://altro.example/mcp"}}); st != http.StatusBadRequest || out["error"] != "invalid_target" {
		t.Fatalf("risorsa diversa: %d %v", st, out)
	}
	if st, out := oauthPost(t, base, "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {oauthRedirect}, "code_verifier": {verifier}}); st != http.StatusUnauthorized || out["error"] != "invalid_client" {
		t.Fatalf("senza client: %d %v", st, out)
	}
	st, tok := exchange(t, base, clientID, code, verifier)
	if st != http.StatusOK || tok["token_type"] != "Bearer" || tok["scope"] != "mcp:read mcp:write" || tok["expires_in"].(float64) != 3600 {
		t.Fatalf("scambio del codice: %d %v", st, tok)
	}
	access, rt := tok["access_token"].(string), tok["refresh_token"].(string)
	if !strings.HasPrefix(access, "myo_") || !strings.HasPrefix(rt, "myr_") {
		t.Fatalf("prefissi dei token: %q %q", access[:4], rt[:4])
	}
	// Dei token si conserva solo l'impronta.
	if n := e.count(t, `select count(*) from oauth_tokens where token_hash = sha256(convert_to($1, 'UTF8'))`, access); n != 1 {
		t.Fatalf("impronta dell'access token: %d", n)
	}

	// --- Chiamata MCP: stessi strumenti e stesso registro dei token personali.
	st, tools, _ := mcpStatus(t, base, access, "")
	if st != http.StatusOK || !slices.Contains(tools, "confirm") || !slices.Contains(tools, "search") {
		t.Fatalf("tools/list con OAuth: %d %v", st, tools)
	}
	s := e.mcpSession(t, access)
	if _, err := s.CallTool(e.ctx, &mcp.CallToolParams{Name: "search", Arguments: map[string]any{"text": "qualcosa"}}); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `select count(*) from ai_calls where feature = 'mcp' and provider = 'client' and member_id = $1`, e.ed.member); n < 1 {
		t.Fatalf("chiamata OAuth nel registro ai_calls: %d", n)
	}
	// L'access token vale solo sul server MCP e solo per la sua risorsa (audience).
	req, _ := http.NewRequest("GET", base+"/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	if r2, err := http.DefaultClient.Do(req); err != nil || r2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("access token OAuth fuori dal server MCP: %v %v", r2.StatusCode, err)
	}
	host := strings.Replace(strings.TrimPrefix(base, "http://"), "127.0.0.1", "localhost", 1)
	if st, _, h := mcpStatus(t, base, access, host); st != http.StatusUnauthorized || !strings.Contains(h.Get("WWW-Authenticate"), `error="invalid_token"`) {
		t.Fatalf("audience diversa: %d %q", st, h.Get("WWW-Authenticate"))
	}

	// --- Rinnovo con rotazione; il vecchio refresh token riusato revoca il collegamento.
	st, tok2 := refresh(t, base, clientID, rt)
	if st != http.StatusOK || tok2["refresh_token"] == rt || tok2["access_token"] == access {
		t.Fatalf("rinnovo: %d %v", st, tok2)
	}
	if st, _, _ := mcpStatus(t, base, tok2["access_token"].(string), ""); st != http.StatusOK {
		t.Fatalf("access token rinnovato: %d", st)
	}
	if st, out := refresh(t, base, "00000000-0000-4000-8000-000000000000", tok2["refresh_token"].(string)); st != http.StatusBadRequest || out["error"] != "invalid_grant" {
		t.Fatalf("rinnovo da un altro client: %d %v", st, out)
	}
	if st, out := refresh(t, base, clientID, rt); st != http.StatusBadRequest || out["error"] != "invalid_grant" {
		t.Fatalf("riuso del refresh token: %d %v", st, out)
	}
	if st, _, _ := mcpStatus(t, base, tok2["access_token"].(string), ""); st != http.StatusUnauthorized {
		t.Fatalf("dopo il riuso l'access token vale ancora: %d", st)
	}
	if st, _ := refresh(t, base, clientID, tok2["refresh_token"].(string)); st != http.StatusBadRequest {
		t.Fatalf("dopo il riuso il nuovo refresh token vale ancora: %d", st)
	}
	if n := countGlobal(t, e, `select count(*) from audit_log where tenant_id = $1 and action = 'oauth.refresh_reuse'`, e.tid); n != 1 {
		t.Fatalf("audit del riuso: %d", n)
	}

	// --- Sola lettura: niente strumenti di proposta; codice riusato = collegamento revocato.
	v2 := oauth2.GenerateVerifier()
	q := consent(t, e.ed, authorizeURL(base, clientID, oauthRedirect, "", v2, "s4", nil), e.tid, true, true)
	st, ro := exchange(t, base, clientID, q.Get("code"), v2)
	if st != http.StatusOK || ro["scope"] != "mcp:read" {
		t.Fatalf("scambio in sola lettura: %d %v", st, ro)
	}
	st, tools, _ = mcpStatus(t, base, ro["access_token"].(string), "")
	if st != http.StatusOK || slices.Contains(tools, "confirm") || slices.Contains(tools, "comment") || !slices.Contains(tools, "read") {
		t.Fatalf("strumenti in sola lettura: %v", tools)
	}
	if st, out := exchange(t, base, clientID, q.Get("code"), v2); st != http.StatusBadRequest || out["error"] != "invalid_grant" {
		t.Fatalf("codice riusato: %d %v", st, out)
	}
	if st, _, _ := mcpStatus(t, base, ro["access_token"].(string), ""); st != http.StatusUnauthorized {
		t.Fatalf("dopo il codice riusato l'access token vale ancora: %d", st)
	}

	// --- No della persona: access_denied con lo state.
	q = consent(t, e.ed, authorizeURL(base, clientID, oauthRedirect, "", v2, "s5", nil), e.tid, false, false)
	if q.Get("error") != "access_denied" || q.Get("state") != "s5" || q.Get("code") != "" {
		t.Fatalf("rifiuto: %v", q)
	}

	// --- Revoca (RFC 7009) del refresh token: tutto il collegamento.
	newTokens := func() map[string]any {
		v := oauth2.GenerateVerifier()
		q := consent(t, e.ed, authorizeURL(base, clientID, oauthRedirect, "", v, "s6", nil), e.tid, false, true)
		st, out := exchange(t, base, clientID, q.Get("code"), v)
		if st != http.StatusOK {
			t.Fatalf("nuovi token: %d %v", st, out)
		}
		return out
	}
	t3 := newTokens()
	if st, _ := oauthPost(t, base, "/oauth/revoke", url.Values{"token": {t3["refresh_token"].(string)}, "client_id": {clientID}}); st != http.StatusOK {
		t.Fatalf("revoca: %d", st)
	}
	if st, _, _ := mcpStatus(t, base, t3["access_token"].(string), ""); st != http.StatusUnauthorized {
		t.Fatalf("dopo la revoca l'access token vale ancora: %d", st)
	}
	if st, _ := oauthPost(t, base, "/oauth/revoke", url.Values{"token": {"myr_sconosciuto"}, "client_id": {clientID}}); st != http.StatusOK {
		t.Fatalf("revoca di un token sconosciuto: %d", st)
	}

	// --- App collegate: la persona le vede e le scollega; un altro non le tocca.
	t4 := newTokens()
	grants := e.ed.do("GET", "/api/v1/me/oauth-grants", nil, http.StatusOK)["items"].([]any)
	if len(grants) != 1 || grants[0].(map[string]any)["client_name"] != "Claude Code prova" {
		t.Fatalf("app collegate: %v", grants)
	}
	gid := grants[0].(map[string]any)["id"].(string)
	e.cur.do("DELETE", "/api/v1/me/oauth-grants/"+gid, nil, http.StatusNotFound)
	if len(e.admin.do("GET", "/api/v1/ai/mcp-oauth", nil, http.StatusOK)["grants"].([]any)) != 1 {
		t.Fatal("chi amministra non vede l'app collegata")
	}
	e.ed.do("DELETE", "/api/v1/me/oauth-grants/"+gid, nil, http.StatusNoContent)
	if st, _, _ := mcpStatus(t, base, t4["access_token"].(string), ""); st != http.StatusUnauthorized {
		t.Fatalf("dopo «Scollega» l'access token vale ancora: %d", st)
	}
	if n := countGlobal(t, e, `select count(distinct action) from audit_log where tenant_id = $1
		and action in ('oauth.consent', 'oauth.token_issue', 'oauth.token_revoke', 'oauth.grant_revoke', 'oauth.code_reuse')`, e.tid); n != 5 {
		t.Fatalf("eventi di audit OAuth: %d tipi su 5", n)
	}

	// --- OAuth spento nell'organizzazione: token rifiutati, organizzazione non proponibile.
	t5 := newTokens()
	e.ed.do("PUT", "/api/v1/ai/mcp-oauth", map[string]any{"enabled": false}, http.StatusForbidden)
	e.admin.do("PUT", "/api/v1/ai/mcp-oauth", map[string]any{"enabled": false}, http.StatusOK)
	if st, _, _ := mcpStatus(t, base, t5["access_token"].(string), ""); st != http.StatusUnauthorized {
		t.Fatalf("OAuth spento nell'organizzazione: %d", st)
	}
	if st, _ := refresh(t, base, clientID, t5["refresh_token"].(string)); st != http.StatusBadRequest {
		t.Fatalf("rinnovo con l'OAuth spento: %d", st)
	}
	resp, _ = noRedirect(e.ed).Get(authorizeURL(base, clientID, oauthRedirect, "", v2, "s7", nil))
	resp.Body.Close()
	id7 := strings.TrimPrefix(resp.Header.Get("Location"), "/authorize?request=")
	v7 := e.ed.do("GET", "/api/v1/auth/oauth/requests/"+id7, nil, http.StatusOK)
	if o := v7["organizations"].([]any)[0].(map[string]any); o["available"] != false || o["reason"] != "oauth_off" {
		t.Fatalf("organizzazione con OAuth spento: %v", o)
	}
	e.ed.do("POST", "/api/v1/auth/oauth/requests/"+id7, map[string]any{"csrf": v7["csrf"], "approve": true, "tenant_id": e.tid}, http.StatusConflict)
	e.admin.do("PUT", "/api/v1/ai/mcp-oauth", map[string]any{"enabled": true}, http.StatusOK)
	// I token personali continuano a valere.
	pt := e.ed.do("POST", "/api/v1/me/tokens", map[string]any{"name": "personale"}, http.StatusCreated)["token"].(string)
	if st, _, _ := mcpStatus(t, base, pt, ""); st != http.StatusOK {
		t.Fatalf("token personale: %d", st)
	}

	// --- Client revocato dal superamministratore.
	if _, err := e.d.Owner.Exec(e.ctx, `update accounts set is_platform_admin = true where lower(email) = $1`, "admin@"+e.slug+".test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = e.d.Owner.Exec(context.Background(), `update accounts set is_platform_admin = false where lower(email) = $1`, "admin@"+e.slug+".test")
		_, _ = e.d.Owner.Exec(context.Background(), `update oauth_settings set enabled = true, registration_enabled = true`)
	})
	t6 := newTokens()
	clients := e.admin.do("GET", "/api/v1/platform/oauth", nil, http.StatusOK)["clients"].([]any)
	if !slices.ContainsFunc(clients, func(c any) bool { return c.(map[string]any)["id"] == clientID }) {
		t.Fatal("il client non compare nell'elenco del superamministratore")
	}
	e.ed.do("GET", "/api/v1/platform/oauth", nil, http.StatusForbidden)
	e.admin.do("POST", "/api/v1/platform/oauth/clients/"+clientID+"/revoke", nil, http.StatusNoContent)
	if st, _, _ := mcpStatus(t, base, t6["access_token"].(string), ""); st != http.StatusUnauthorized {
		t.Fatalf("client revocato: %d", st)
	}
	resp, _ = noRedirect(e.ed).Get(authorizeURL(base, clientID, oauthRedirect, "", v2, "s8", nil))
	resp.Body.Close()
	if loc := resp.Header.Get("Location"); !strings.Contains(loc, "error=client") {
		t.Fatalf("authorize con il client revocato: %q", loc)
	}

	// --- Registrazione spenta e OAuth spento nell'istanza.
	e.admin.do("PUT", "/api/v1/platform/oauth", map[string]any{"enabled": true, "registration_enabled": false}, http.StatusOK)
	if _, asm := oauthGetJSON(t, base+"/.well-known/oauth-authorization-server"); asm["registration_endpoint"] != nil {
		t.Fatalf("registrazione spenta ma nei metadati: %v", asm)
	}
	if st, _ := registerClient(t, base, map[string]any{"client_name": "Y", "redirect_uris": []string{oauthRedirect}}); st != http.StatusForbidden {
		t.Fatalf("registrazione spenta: %d", st)
	}
	e.admin.do("PUT", "/api/v1/platform/oauth", map[string]any{"enabled": false, "registration_enabled": true}, http.StatusOK)
	if st, _ := oauthGetJSON(t, prmURL); st != http.StatusNotFound {
		t.Fatalf("OAuth spento, metadati: %d", st)
	}
	if st, _, h := mcpStatus(t, base, "", ""); st != http.StatusUnauthorized || strings.Contains(h.Get("WWW-Authenticate"), "resource_metadata") {
		t.Fatalf("OAuth spento, 401: %d %q", st, h.Get("WWW-Authenticate"))
	}
	e.admin.do("PUT", "/api/v1/platform/oauth", map[string]any{"enabled": true, "registration_enabled": true}, http.StatusOK)
}

func countGlobal(t *testing.T, e *ondata2Env, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.d.Owner.QueryRow(e.ctx, sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Il flusso completo con il client OAuth dell'SDK MCP (come Claude Code o VS Code): scoperta dal
// 401, metadati, registrazione dinamica, PKCE, consenso, token, chiamata e controllo dell'iss.
func TestOAuthMCPWithSDKClient(t *testing.T) {
	e := newOndata2(t, "oauthsdk")
	e.admin.do("PUT", "/api/v1/ai/settings", map[string]any{"mcp_enabled": true}, http.StatusOK)
	fetch := func(ctx context.Context, args *mcpauth.AuthorizationArgs) (*mcpauth.AuthorizationResult, error) {
		u, _ := url.Parse(args.URL)
		q := consent(t, e.ed, args.URL, e.tid, false, true)
		if u.Query().Get("resource") != e.srv.URL+api.MCPPath {
			t.Errorf("risorsa chiesta dal client: %q", u.Query().Get("resource"))
		}
		return &mcpauth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}, nil
	}
	h, err := mcpauth.NewAuthorizationCodeHandler(&mcpauth.AuthorizationCodeHandlerConfig{
		DynamicClientRegistrationConfig: &mcpauth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
			RedirectURIs: []string{oauthRedirect}, ClientName: "SDK di prova", GrantTypes: []string{"authorization_code", "refresh_token"}}},
		AuthorizationCodeFetcher: fetch,
	})
	if err != nil {
		t.Fatal(err)
	}
	c := mcp.NewClient(&mcp.Implementation{Name: "sdk", Version: "1"}, nil)
	s, err := c.Connect(e.ctx, &mcp.StreamableClientTransport{Endpoint: e.srv.URL + api.MCPPath, OAuthHandler: h, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatalf("connessione MCP con OAuth: %v", err)
	}
	defer s.Close()
	res, err := s.ListTools(e.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(res.Tools, func(tl *mcp.Tool) bool { return tl.Name == "confirm" }) {
		t.Fatal("con il consenso a lettura e proposte manca «conferma»")
	}
}

func TestReadOnlyOAuthWithUnitGrant(t *testing.T) {
	e := newOndata2(t, "unitgrant")
	base := e.srv.URL
	e.admin.do("PUT", "/api/v1/ai/settings", map[string]any{"mcp_enabled": true}, 200)
	unit := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Canali", "kind": "department"}, 201)["id"]
	if _, err := e.d.Owner.Exec(e.ctx, `insert into role_assignments(tenant_id,role_id,member_id,unit_id)
 select tenant_id,id,$2,$3 from roles where tenant_id=$1 and key='editor'`, e.tid, e.ed.member, unit); err != nil {
		t.Fatal(err)
	}
	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo portale"}, 201)
	status, client := registerClient(t, base, map[string]any{"client_name": "Lettura", "redirect_uris": []string{oauthRedirect}, "token_endpoint_auth_method": "none"})
	if status != 201 {
		t.Fatalf("registrazione: %d", status)
	}
	id := client["client_id"].(string)
	verifier := oauth2.GenerateVerifier()
	q := consent(t, e.ed, authorizeURL(base, id, oauthRedirect, "mcp:read", verifier, "read", nil), e.tid, true, true)
	status, tokens := exchange(t, base, id, q.Get("code"), verifier)
	if status != 200 || tokens["scope"] != "mcp:read" {
		t.Fatalf("consenso: %d", status)
	}
	session := e.mcpSession(t, tokens["access_token"].(string))
	list, err := session.ListTools(e.ctx, nil)
	if err != nil || len(list.Tools) == 0 {
		t.Fatalf("catalogo: %v", err)
	}
	for _, tool := range list.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("strumento di scrittura: %s", tool.Name)
		}
	}
	result, err := session.CallTool(e.ctx, &mcp.CallToolParams{Name: "comment", Arguments: map[string]any{"element": req["key"], "text": "Lettura"}})
	if err == nil && !result.IsError {
		t.Error("commento accettato")
	}
	if n := e.count(t, "select count(*) from ai_proposals"); n != 0 {
		t.Errorf("proposte create: %d", n)
	}
	if n := e.count(t, "select count(*) from comments"); n != 0 {
		t.Errorf("commenti creati: %d", n)
	}
}
