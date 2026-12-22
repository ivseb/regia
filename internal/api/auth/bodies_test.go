package auth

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

func TestAuthBodiesJSON(t *testing.T) {
	checkJSON(t, mfaRequiredBody{MFARequired: true}, `{"mfa_required":true,"mfa_setup":false}`)
	checkJSON(t, recoveryCodesBody{RecoveryCodes: []string{"a", "b"}}, `{"recovery_codes":["a","b"]}`)
	checkJSON(t, recoveryCodesBody{}, `{"recovery_codes":null}`)
	checkJSON(t, resetInfoBody{Email: "a@x.test", ExpiresAt: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)},
		`{"email":"a@x.test","expires_at":"2024-01-02T03:04:05Z"}`)
	checkJSON(t, tokenCreatedBody{Token: "t"}, `{"item":`+tokenZeroJSON(t)+`,"token":"t"}`)
}

func tokenZeroJSON(t *testing.T) string {
	t.Helper()
	b, err := json.Marshal(auth.APIToken{})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOIDCConfigAndAccountJSON(t *testing.T) {
	checkJSON(t, oidcConfigBody{PasswordLogin: true}, `{"enabled":false,"name":"","password_login":true}`)
	checkJSON(t, oidcConfigBody{Enabled: true, Name: "IdP", Setup: true}, `{"enabled":true,"name":"IdP","password_login":false,"setup":true}`)
	checkJSON(t, accountBody{AccountID: "a", Email: "e", DisplayName: "d", Method: "session"},
		`{"account_id":"a","display_name":"d","email":"e","has_password":false,"identities":null,"is_platform_admin":false,"last_login_at":null,"method":"session","oidc_name":"","password_login":false}`)
	checkJSON(t, tokenListBody{Items: []auth.APIToken{}, Scopes: []string{"read"}, DefaultDays: auth.DefaultTokenTTL, MaxDays: auth.MaxTokenTTL},
		`{"default_days":90,"items":[],"max_days":365,"scopes":["read"]}`)
}
