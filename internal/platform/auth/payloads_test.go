package auth

import (
	"encoding/json"
	"testing"
	"time"
)

// Il JSON dei payload è quello che scrivevano le mappe: stesse chiavi, interi e
// booleani presenti anche a zero, liste vuote come [] e non null.
func TestAuditPayloadsKeepJSONContract(t *testing.T) {
	expires := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		value any
		want  string
	}{
		{"login", loginPayload{Method: "password", MFA: true}, `{"method":"password","mfa":true}`},
		{"login senza mfa", loginPayload{Method: "oidc"}, `{"method":"oidc","mfa":false}`},
		{"accesso fallito", loginFailedPayload{EmailDomain: "example.test"}, `{"email_domain":"example.test"}`},
		{"codice sbagliato al login", mfaFailedPayload{}, `{}`},
		{"codice sbagliato in attivazione", mfaFailedPayload{Setup: true}, `{"setup":true}`},
		{"codice sbagliato in disattivazione", mfaFailedPayload{Disable: true}, `{"disable":true}`},
		{"codice sbagliato nei codici di recupero", mfaFailedPayload{RecoveryCodes: true}, `{"recovery_codes":true}`},
		{"account creato", provisionPayload{Method: "oidc"}, `{"method":"oidc"}`},
		{"identità collegata", identityLinkPayload{Identity: "i1"}, `{"identity":"i1"}`},
		{"token senza ambiti", apiTokenCreatePayload{Scopes: []string{}, ExpiresAt: expires}, `{"scopes":[],"expires_at":"2026-03-01T10:00:00Z"}`},
		{"token con ambiti", apiTokenCreatePayload{Scopes: []string{"a.read"}, ExpiresAt: expires}, `{"scopes":["a.read"],"expires_at":"2026-03-01T10:00:00Z"}`},
		{"simulazione", impersonationPayload{}, `{"read_only":false}`},
		{"impostazioni OAuth", oauthSettingsPayload{Enabled: true}, `{"enabled":true,"registration_enabled":false}`},
		{"client registrato", oauthClientRegisterPayload{RedirectHosts: []string{}}, `{"redirect_hosts":[],"software_id":""}`},
		{"consenso", oauthConsentPayload{ClientID: "c", RedirectHost: []string{"h"}}, `{"client_id":"c","read_only":false,"redirect_host":["h"]}`},
		{"codice riusato", oauthClientPayload{ClientID: "c"}, `{"client_id":"c"}`},
		{"token emesso", oauthTokenIssuePayload{ClientID: "c", ReadOnly: true}, `{"client_id":"c","read_only":true}`},
		{"token revocato", oauthTokenRevokePayload{ClientID: "c", Kind: "access"}, `{"client_id":"c","kind":"access"}`},
		{"consenso revocato", oauthGrantRevokePayload{ClientID: "c", MemberID: "m", Reason: "admin"}, `{"client_id":"c","member_id":"m","reason":"admin"}`},
		{"impostazione dell'organizzazione", enabledPayload{}, `{"enabled":false}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.value)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if string(got) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}
