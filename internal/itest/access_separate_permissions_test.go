//go:build devtools

package itest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

// process.admin comprende requirements.admin. La configurazione DevSecOps
// richiede una delega distinta dal catalogo, anche con un token limitato.
func TestSeparatePermissions(t *testing.T) {
	e := newAdminEnv(t)
	pa := e.createMember("processi", "process_admin")
	arch := e.createMember("architetto", "architect")
	req := e.createMember("requisiti", "requirements_admin")
	dso := e.createMember("devsecops", "devsecops_admin")
	viewer := e.createMember("lettore", "viewer")

	perms := func(u *user) []string {
		out := []string{}
		active, _ := u.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"].(map[string]any)
		for _, p := range active["permissions"].([]any) {
			out = append(out, p.(string))
		}
		return out
	}
	if p := perms(pa); !slices.Contains(p, "requirements.admin") {
		t.Fatalf("process.admin deve portare requirements.admin: %v", p)
	}
	if p := perms(arch); slices.Contains(p, "devsecops.admin") {
		t.Fatalf("architecture.write non deve portare devsecops.admin: %v", p)
	}
	if p := perms(req); slices.Contains(p, "process.admin") {
		t.Fatalf("requirements.admin non porta process.admin: %v", p)
	}

	// Leggere gli esiti delle pipeline non concede accesso ai dettagli delle CVE.
	for _, profile := range []struct {
		member   *user
		exposure int
	}{
		{e.admin, http.StatusOK}, {dso, http.StatusOK}, {arch, http.StatusOK},
		{pa, http.StatusForbidden}, {req, http.StatusForbidden}, {viewer, http.StatusForbidden},
	} {
		profile.member.do("GET", "/api/v1/devsecops/pipelines", nil, http.StatusOK)
		profile.member.do("GET", "/api/v1/devsecops/delivery-summary", nil, http.StatusOK)
		profile.member.do("GET", "/api/v1/devsecops/vuln/exposure", nil, profile.exposure)
	}

	// Requisiti: modifica chi ha requirements.admin (anche per implicazione), non gli altri.
	canEdit := func(u *user) bool {
		return u.do("GET", "/api/v1/requirement-config", nil, http.StatusOK)["can_edit"] == true
	}
	validate := func(u *user) int {
		return u.doRaw("POST", "/api/v1/requirement-config/catalogs/validate", map[string]any{"definition": map[string]any{}}).status
	}
	for name, u := range map[string]*user{"process_admin": pa, "requirements_admin": req, "admin": e.admin} {
		if !canEdit(u) || validate(u) == http.StatusForbidden {
			t.Errorf("%s deve configurare i requisiti", name)
		}
	}
	for name, u := range map[string]*user{"architect": arch, "devsecops_admin": dso, "viewer": viewer} {
		if canEdit(u) || validate(u) != http.StatusForbidden {
			t.Errorf("%s non deve configurare i requisiti (can_edit %v, validate %d)", name, canEdit(u), validate(u))
		}
	}
	// Il responsabile dei requisiti non apre i processi.
	req.do("GET", "/api/v1/processes", nil, http.StatusForbidden)

	// DevSecOps: soglie DORA di chi ha devsecops.admin o amministra il tenant.
	settings := e.admin.do("GET", "/api/v1/devsecops/dora/settings", nil, http.StatusOK)
	for _, u := range []*user{dso, e.admin} {
		u.do("PUT", "/api/v1/devsecops/dora/settings", settings, http.StatusOK)
	}
	for _, u := range []*user{arch, pa, req, viewer} {
		u.do("PUT", "/api/v1/devsecops/dora/settings", settings, http.StatusForbidden)
	}
	// Il responsabile DevSecOps non modifica il catalogo dell'architettura.
	if p := perms(dso); slices.Contains(p, "architecture.write") {
		t.Fatalf("devsecops.admin non porta architecture.write: %v", p)
	}

	// Un token limitato al permesso di prima porta anche quello nuovo.
	tok := pa.do("POST", "/api/v1/me/tokens", map[string]any{"name": "script", "scopes": []string{"process.admin", "element.read"}}, http.StatusCreated)["token"].(string)
	r, _ := http.NewRequest("GET", e.base+"/api/v1/requirement-config", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(r)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("token: %v %v", resp, err)
	}
	resp.Body.Close()
	tokArch := arch.do("POST", "/api/v1/me/tokens", map[string]any{"name": "pipeline", "scopes": []string{"architecture.write"}}, http.StatusCreated)["token"].(string)
	r, _ = http.NewRequest("PUT", e.base+"/api/v1/devsecops/dora/settings", bytes.NewReader(mustBytes(json.Marshal(settings))))
	r.Header.Set("Authorization", "Bearer "+tokArch)
	r.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(r)
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("token con architecture.write sulle soglie DORA: %v %v", resp, err)
	}
	resp.Body.Close()
}

func mustBytes(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}
