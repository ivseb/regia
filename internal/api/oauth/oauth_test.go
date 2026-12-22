package oauth

import (
	"encoding/json"
	"testing"
	"time"

	"regia/internal/platform/auth"
)

func checkJSON(t *testing.T, v any, want string) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != want {
		t.Errorf("JSON diverso\n got: %s\nwant: %s", b, want)
	}
}

func TestOAuthMetadataJSON(t *testing.T) {
	checkJSON(t, oauthResourceMetadata{Resource: "https://r.test/mcp", AuthorizationServers: []string{"https://r.test"},
		ScopesSupported: auth.OAuthScopes, BearerMethodsSupported: []string{"header"}, ResourceName: "Regia"},
		`{"authorization_servers":["https://r.test"],"bearer_methods_supported":["header"],"resource":"https://r.test/mcp","resource_name":"Regia","scopes_supported":["mcp:read","mcp:write"]}`)
	meta := oauthServerMetadata{Issuer: "i", AuthorizationEndpoint: "a", TokenEndpoint: "t", RevocationEndpoint: "r",
		ResponseTypesSupported: []string{"code"}, GrantTypesSupported: []string{"authorization_code", "refresh_token"},
		CodeChallengeMethodsSupported: []string{"S256"}, TokenEndpointAuthMethodsSupported: []string{"none"},
		RevocationEndpointAuthMethodsSupported: []string{"none"}, ScopesSupported: []string{"s"}, AuthorizationResponseIssParameterSupported: true}
	const base = `"authorization_endpoint":"a","authorization_response_iss_parameter_supported":true,"code_challenge_methods_supported":["S256"],` +
		`"grant_types_supported":["authorization_code","refresh_token"],"issuer":"i",`
	const tail = `"response_types_supported":["code"],"revocation_endpoint":"r","revocation_endpoint_auth_methods_supported":["none"],` +
		`"scopes_supported":["s"],"token_endpoint":"t","token_endpoint_auth_methods_supported":["none"]}`
	checkJSON(t, meta, `{`+base+tail)
	meta.RegistrationEndpoint = "g"
	checkJSON(t, meta, `{`+base+`"registration_endpoint":"g",`+tail)
}

func TestOAuthRegisteredJSON(t *testing.T) {
	r := oauthRegistered{ClientID: "c", ClientIDIssuedAt: 1700000000, ClientName: "n", RedirectURIs: []string{"http://localhost/cb"},
		GrantTypes: []string{"authorization_code", "refresh_token"}, ResponseTypes: []string{"code"}, TokenEndpointAuthMethod: "none", Scope: "mcp:read mcp:write"}
	const tail = `"grant_types":["authorization_code","refresh_token"],"redirect_uris":["http://localhost/cb"],"response_types":["code"],"scope":"mcp:read mcp:write","token_endpoint_auth_method":"none"}`
	checkJSON(t, r, `{"client_id":"c","client_id_issued_at":1700000000,"client_name":"n",`+tail)
	r.ClientURI = "https://c.test"
	checkJSON(t, r, `{"client_id":"c","client_id_issued_at":1700000000,"client_name":"n","client_uri":"https://c.test",`+tail)
}

func TestOAuthConsentJSON(t *testing.T) {
	at := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	checkJSON(t, oauthConsentView{AccountEmail: "a@x.test", ActiveTenantID: "t", Client: oauthConsentClient{ID: "c", Name: "n", RegisteredAt: at},
		CSRF: "k", ExpiresAt: at, RedirectHost: "localhost:1", RedirectURI: "http://localhost:1/cb"},
		`{"account_email":"a@x.test","active_tenant_id":"t","client":{"client_uri":"","id":"c","name":"n","registered_at":"2024-01-02T03:04:05Z","software_id":""},`+
			`"csrf":"k","expires_at":"2024-01-02T03:04:05Z","organizations":null,"read_only_requested":false,"redirect_host":"localhost:1","redirect_loopback":false,`+
			`"redirect_uri":"http://localhost:1/cb","write_requested":false}`)
}

func TestOAuthSmallBodiesJSON(t *testing.T) {
	checkJSON(t, oauthRedirectBody{Redirect: "x"}, `{"redirect":"x"}`)
	checkJSON(t, oauthTokenResponse{AccessToken: "a", TokenType: "Bearer", ExpiresIn: 3600, RefreshToken: "r", Scope: "mcp:read"},
		`{"access_token":"a","expires_in":3600,"refresh_token":"r","scope":"mcp:read","token_type":"Bearer"}`)
	checkJSON(t, oauthMyGrants{Items: []auth.OAuthGrant{}, McpURL: "u"}, `{"available":false,"items":[],"mcp_url":"u"}`)
	checkJSON(t, oauthMyGrants{McpURL: "u"}, `{"available":false,"items":null,"mcp_url":"u"}`)
	checkJSON(t, oauthTenantBody{Enabled: true, Instance: oauthInstanceState{Enabled: true}},
		`{"enabled":true,"grants":null,"instance":{"enabled":true,"registration_enabled":false},"mcp_enabled":false}`)
	checkJSON(t, oauthPlatformBody{Clients: []auth.OAuthClientView{}, MaxClients: auth.MaxOAuthClients, Issuer: "i"},
		`{"base_url_set":false,"clients":[],"issuer":"i","max_clients":500,"settings":`+settingsJSON(t)+`}`)
}

// settingsJSON ricava il JSON delle impostazioni a zero con lo stesso tipo, che la struct inserisce così com'è.
func settingsJSON(t *testing.T) string {
	t.Helper()
	b, err := json.Marshal(auth.OAuthSettings{})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
