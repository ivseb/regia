//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"regia/internal/modules/architecture"
	"regia/internal/modules/change"
	"regia/internal/modules/demand"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/tenant"
)

// Il release manager crea un change (CHG-n) senza ricevere 403; chi può solo leggere continua a riceverlo.
func TestReleaseManagerCreaIlChange(t *testing.T) {
	e := newChangeEnv(t, "chgrm", []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, change.Provision})
	ctx := context.Background()
	for email, role := range map[string]string{"rm": "release_manager", "lettore": "viewer"} {
		if _, err := tenant.AddMember(ctx, e.d, tenant.MemberInput{TenantSlug: e.slug, Email: email + "@" + e.slug + ".test", Name: email, Password: testPassword, Roles: []string{role}}); err != nil {
			t.Fatal(err)
		}
	}
	rm := login(t, e.srv.URL, "rm@"+e.slug+".test", testPassword)
	lettore := login(t, e.srv.URL, "lettore@"+e.slug+".test", testPassword)

	lettore.do("POST", "/api/v1/changes", map[string]any{"title": "Non deve passare", "class": "Normale"}, http.StatusForbidden)
	chg := rm.do("POST", "/api/v1/changes", map[string]any{"title": "Rilascio del portale clienti", "class": "Normale"}, http.StatusCreated)
	if n, _ := chg["number"].(string); n == "" {
		t.Fatalf("il change creato dal release manager non ha il numero: %v", chg)
	}
	// Anche dalla scheda generale: un elemento di tipo change.
	rm.do("GET", "/api/v1/changes/"+chg["number"].(string), nil, http.StatusOK)
}
