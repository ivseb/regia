package oauth

import (
	"time"

	"regia/internal/platform/auth"
)

// Le risposte dei protocolli OAuth (RFC 6749, 7591, 8414, 9728) e quelle della pagina del consenso hanno
// forma fissa. I campi sono in ordine alfabetico della chiave JSON, lo stesso con cui una mappa verrebbe
// serializzata, così il testo prodotto non cambia.

type oauthResourceMetadata struct {
	AuthorizationServers   []string `json:"authorization_servers"`
	BearerMethodsSupported []string `json:"bearer_methods_supported"`
	Resource               string   `json:"resource"`
	ResourceName           string   `json:"resource_name"`
	ScopesSupported        []string `json:"scopes_supported"`
}

// oauthServerMetadata: registration_endpoint compare solo con la registrazione dinamica attiva.
type oauthServerMetadata struct {
	AuthorizationEndpoint                      string   `json:"authorization_endpoint"`
	AuthorizationResponseIssParameterSupported bool     `json:"authorization_response_iss_parameter_supported"`
	CodeChallengeMethodsSupported              []string `json:"code_challenge_methods_supported"`
	GrantTypesSupported                        []string `json:"grant_types_supported"`
	Issuer                                     string   `json:"issuer"`
	RegistrationEndpoint                       string   `json:"registration_endpoint,omitempty"`
	ResponseTypesSupported                     []string `json:"response_types_supported"`
	RevocationEndpoint                         string   `json:"revocation_endpoint"`
	RevocationEndpointAuthMethodsSupported     []string `json:"revocation_endpoint_auth_methods_supported"`
	ScopesSupported                            []string `json:"scopes_supported"`
	TokenEndpoint                              string   `json:"token_endpoint"`
	TokenEndpointAuthMethodsSupported          []string `json:"token_endpoint_auth_methods_supported"`
}

// oauthRegistered è la risposta di registrazione dinamica (RFC 7591 §3.2.1); client_uri solo se presente.
type oauthRegistered struct {
	ClientID                string   `json:"client_id"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
	ClientName              string   `json:"client_name"`
	ClientURI               string   `json:"client_uri,omitempty"`
	GrantTypes              []string `json:"grant_types"`
	RedirectURIs            []string `json:"redirect_uris"`
	ResponseTypes           []string `json:"response_types"`
	Scope                   string   `json:"scope"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

type oauthConsentClient struct {
	ClientURI    string    `json:"client_uri"`
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	RegisteredAt time.Time `json:"registered_at"`
	SoftwareID   string    `json:"software_id"`
}

type oauthConsentView struct {
	AccountEmail      string                   `json:"account_email"`
	ActiveTenantID    string                   `json:"active_tenant_id"`
	Client            oauthConsentClient       `json:"client"`
	CSRF              string                   `json:"csrf"`
	ExpiresAt         time.Time                `json:"expires_at"`
	Organizations     []auth.OAuthTenantChoice `json:"organizations"`
	ReadOnlyRequested bool                     `json:"read_only_requested"`
	RedirectHost      string                   `json:"redirect_host"`
	RedirectLoopback  bool                     `json:"redirect_loopback"`
	RedirectURI       string                   `json:"redirect_uri"`
	WriteRequested    bool                     `json:"write_requested"`
}

type oauthRedirectBody struct {
	Redirect string `json:"redirect"`
}

type oauthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	TokenType    string `json:"token_type"`
}

type oauthMyGrants struct {
	Available bool              `json:"available"`
	Items     []auth.OAuthGrant `json:"items"`
	McpURL    string            `json:"mcp_url"`
}

type oauthInstanceState struct {
	Enabled             bool `json:"enabled"`
	RegistrationEnabled bool `json:"registration_enabled"`
}

type oauthTenantBody struct {
	Enabled    bool               `json:"enabled"`
	Grants     []auth.OAuthGrant  `json:"grants"`
	Instance   oauthInstanceState `json:"instance"`
	McpEnabled bool               `json:"mcp_enabled"`
}

type oauthPlatformBody struct {
	BaseURLSet bool                   `json:"base_url_set"`
	Clients    []auth.OAuthClientView `json:"clients"`
	Issuer     string                 `json:"issuer"`
	MaxClients int                    `json:"max_clients"`
	Settings   auth.OAuthSettings     `json:"settings"`
}

type oauthErrorBody struct {
	Error       string `json:"error"`
	Description string `json:"error_description"`
}
