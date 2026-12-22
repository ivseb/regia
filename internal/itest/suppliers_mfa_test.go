//go:build devtools

package itest

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestSupplierRequiresMFAProof(t *testing.T) {
	e := newTracEnv(t)
	email := "ref2@" + e.slug + ".test"
	tok := e.ref2.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Portale", "scopes": []string{"element.read"}}, 201)["token"].(string)
	idp := newFakeIdP(t, "regia", "test-client")
	app := newSSOApp(t, idp, false)
	oidc := func(method, want string) int {
		idp.next(map[string]any{"sub": "supplier", "email": email, "email_verified": true, "amr": []string{method}})
		client := browser()
		if loc := ssoLogin(t, client, app, "/", nil); loc != want {
			t.Fatalf("esito del secondo fattore OIDC inatteso")
		}
		return status(t, client, app.URL+"/api/v1/me")
	}
	idp.next(map[string]any{"sub": "supplier", "email": email, "email_verified": true, "amr": []string{"pwd", "mfa"}})
	verified := &user{t: t, base: app.URL, c: browser()}
	ssoLogin(t, verified.c, app, "/", nil)
	proven := verified.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Verificato", "scopes": []string{"element.read"}}, 201)["token"].(string)
	if got := oidc("pwd", "/"); got != 200 {
		t.Fatalf("sessione iniziale: %d", got)
	}
	ctx := context.Background()
	if _, err := testDB.Owner.Exec(ctx, "delete from role_assignments where tenant_id=$1 and member_id=$2", e.tenantID, e.ref2.member); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.Owner.Exec(ctx, "update members set member_type='supplier' where tenant_id=$1 and id=$2", e.tenantID, e.ref2.member); err != nil {
		t.Fatal(err)
	}
	const portal = "/api/v1/supplier-portal"
	for _, path := range []string{"/api/v1/me", portal} {
		if code := e.ref2.doRaw("GET", path, nil).status; code != 401 {
			t.Errorf("vecchia sessione su %s: %d", path, code)
		}
	}
	if got := oidc("pwd", "/?sso_error=mfa_required"); got != 401 {
		t.Errorf("OIDC senza secondo fattore: %d", got)
	}
	if got := oidc("mfa", "/"); got != 200 {
		t.Errorf("OIDC con secondo fattore: %d", got)
	}
	if got := bearerStatus(t, e.url, proven, portal); got != 200 {
		t.Errorf("token verificato: %d", got)
	}
	if got := bearerStatus(t, e.url, tok, portal); got != 401 {
		t.Errorf("token precedente: %d", got)
	}
	u := anonClient(t, e.url)
	u.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": testPassword}, 200)
	setup := u.do("POST", "/api/v1/auth/mfa/setup", nil, 200)
	u.do("POST", "/api/v1/auth/mfa/setup/confirm", map[string]any{"code": codeAt(t, strings.ReplaceAll(setup["secret"].(string), " ", ""), time.Now())}, 200)
	u.do("GET", portal, nil, 200)
	if got := bearerStatus(t, e.url, tok, portal); got != 401 {
		t.Errorf("token precedente dopo attivazione: %d", got)
	}
}
