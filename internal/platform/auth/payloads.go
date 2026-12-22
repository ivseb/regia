package auth

import "time"

// Dati degli eventi di registro scritti dal pacchetto. Le chiavi JSON sono quelle
// storiche: i consumatori del registro le leggono per nome.

type loginPayload struct {
	Method string `json:"method"`
	MFA    bool   `json:"mfa"`
}

type loginFailedPayload struct {
	EmailDomain string `json:"email_domain"`
}

// mfaFailedPayload indica quale operazione ha ricevuto il codice sbagliato; un
// login con codice errato non porta chiavi.
type mfaFailedPayload struct {
	Setup         bool `json:"setup,omitempty"`
	Disable       bool `json:"disable,omitempty"`
	RecoveryCodes bool `json:"recovery_codes,omitempty"`
}

type provisionPayload struct {
	Method string `json:"method"`
}

type identityLinkPayload struct {
	Identity string `json:"identity"`
}

type apiTokenCreatePayload struct {
	Scopes    []string  `json:"scopes"`
	ExpiresAt time.Time `json:"expires_at"`
}

type impersonationPayload struct {
	ReadOnly bool `json:"read_only"`
}

type oauthSettingsPayload struct {
	Enabled             bool `json:"enabled"`
	RegistrationEnabled bool `json:"registration_enabled"`
}

type oauthClientRegisterPayload struct {
	RedirectHosts []string `json:"redirect_hosts"`
	SoftwareID    string   `json:"software_id"`
}

type oauthConsentPayload struct {
	ClientID     string   `json:"client_id"`
	ReadOnly     bool     `json:"read_only"`
	RedirectHost []string `json:"redirect_host"`
}

type oauthClientPayload struct {
	ClientID string `json:"client_id"`
}

type oauthTokenIssuePayload struct {
	ClientID string `json:"client_id"`
	ReadOnly bool   `json:"read_only"`
}

type oauthTokenRevokePayload struct {
	ClientID string `json:"client_id"`
	Kind     string `json:"kind"`
}

type oauthGrantRevokePayload struct {
	ClientID string `json:"client_id"`
	MemberID string `json:"member_id"`
	Reason   string `json:"reason"`
}

type enabledPayload struct {
	Enabled bool `json:"enabled"`
}
