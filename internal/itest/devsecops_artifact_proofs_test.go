//go:build devtools

package itest

import (
	"regia/internal/platform/tenant"
	"testing"
	"time"
)

func TestArtifactEvidenceLifecycle(t *testing.T) {
	e := newSGEnv(t, "artifactproof")
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	other := e.member("ordinary", tenant.MemberInput{Roles: []string{"requester"}})
	const api = "/api/v1/devsecops/"
	const endpoint = api + "artifact-evidence"
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "consegna", "scopes": []string{"devsecops.write"}}, 201)["token"].(string)
	data := map[string]any{"format": "regia.devsecops/v1", "service": map[string]any{"name": "catalogo", "repository": "org/catalogo"}, "version": "1.0", "commit": "a1", "at": time.Now().UTC()}
	push := func(path string, data map[string]any, status int) map[string]any {
		t.Helper()
		return bearerDo(t, e.srv.URL, tok, "POST", api+path, data, status)
	}
	service := push("releases", data, 202)["result"].(map[string]any)["service_id"].(string)
	url := endpoint + "?service=" + service + "&version=1.0"
	other.do("GET", url, nil, 403)
	admin.do("GET", url+"&commit=other", nil, 422)
	summary := func() map[string]any { return admin.do("GET", url, nil, 200)["summary"].(map[string]any) }
	if summary()["missing"] != float64(5) {
		t.Fatalf("prove non ricevute %v", summary())
	}
	proof := map[string]any{"service": service, "version": "1.0", "kind": "test", "reference": "T-100", "source": "QA", "source_version": "1.1", "source_commit": "a1", "observed_at": time.Now().UTC(), "outcome": "passed"}
	// Il campo dell'errore è quello della fonte che non coincide, non sempre la versione.
	if f := push("artifact-evidence", proof, 422)["field"]; f != "source_version" {
		t.Fatalf("campo con la versione della fonte diversa: %v", f)
	}
	proof["source_version"] = "1.0"
	proof["source_commit"] = "a2"
	if f := push("artifact-evidence", proof, 422)["field"]; f != "source_commit" {
		t.Fatalf("campo con il commit della fonte diverso: %v", f)
	}
	proof["source_commit"] = "a1"
	other.do("POST", endpoint, proof, 403)
	push("artifact-evidence", proof, 201)
	proof["kind"] = "quality"
	proof["source"] = "CI"
	push("artifact-evidence", proof, 201)
	if summary()["valid"] != float64(2) {
		t.Fatal("fonti non distinte")
	}
	spec := map[string]any{"openapi": "3.1.0", "info": map[string]any{"version": "2.0"}, "paths": map[string]any{}}
	check := map[string]any{"service": service, "version": "1.0", "kind": "api", "reference": "CAT-api", "phase": "design", "rule_version": "1", "specification": spec}
	admin.do("POST", endpoint, check, 422)
	spec["info"] = map[string]any{"version": "1.0"}
	admin.do("POST", endpoint, check, 201)
	if summary()["review"] != float64(1) {
		t.Fatalf("v1 %v", summary())
	}
	check["rule_version"] = "2"
	blocked := admin.do("POST", endpoint, check, 201)["id"]
	if summary()["blocked"] != float64(1) {
		t.Fatalf("v2 %v", summary())
	}
	waiver := map[string]any{"owner": admin.member, "reason": "Prova in sviluppo", "proof": blocked, "until": time.Now().UTC().Add(-time.Hour)}
	admin.do("POST", endpoint+"/exceptions", waiver, 422)
	waiver["until"] = time.Now().UTC().Add(time.Hour)
	admin.do("POST", endpoint+"/exceptions", waiver, 201)
	admin.do("POST", endpoint+"/exceptions", waiver, 422)
	if summary()["blocked"] != float64(0) || summary()["review"] != float64(1) {
		t.Fatalf("deroga %v", summary())
	}
	spec["paths"] = map[string]any{"/catalogo": map[string]any{"get": map[string]any{"operationId": "list", "summary": "Catalogo", "responses": map[string]any{"200": map[string]string{"description": "OK"}}}}}
	for _, phase := range []string{"design", "validation", "delivery"} {
		check["phase"] = phase
		admin.do("POST", endpoint, check, 201)
	}
	if s := summary(); s["valid"] != float64(5) || s["review"] != float64(0) || s["missing"] != float64(3) {
		t.Fatalf("ciclo API %v", s)
	}
}
