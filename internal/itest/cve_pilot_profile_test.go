//go:build devtools

package itest

import (
	"testing"
	"time"

	"regia/internal/platform/tenant"
)

func TestProfiloCVEPilota(t *testing.T) {
	e := newSGEnv(t, "pilotacve")
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	usr := func(name, role string) *user { return e.member(name, tenant.MemberInput{Roles: []string{role}}) }
	op, outside, ordinary := usr("pilota", "security_ops"), usr("seconda", "security_ops"), usr("senza", "requester")
	const scope = "/api/v1/tenant/cve-profile"
	const groups = "/api/v1/admin/groups"
	const modules = "/api/v1/tenant/modules"
	const api = "/api/v1/devsecops/"
	group := admin.do("POST", groups, map[string]any{"name": "Sicurezza operativa pilota"}, 201)["id"].(string)
	config := map[string]any{"scope": "group", "group_id": group}
	op.do("PUT", scope, config, 403)
	admin.do("PUT", scope, map[string]any{"scope": "group", "group_id": "abc"}, 422)
	admin.do("PUT", scope, config, 200)
	check := func(u *user, want bool) {
		t.Helper()
		f := u.do("GET", "/api/v1/me", nil, 200)["active_tenant"].(map[string]any)["cve_only"]
		if (f == true) != want {
			t.Fatalf("profilo %v atteso %v", f, want)
		}
	}
	check(op, false)
	for _, u := range []*user{admin, op, ordinary} {
		admin.do("POST", groups+"/"+group+"/members", map[string]any{"member_id": u.member}, 204)
	}
	check(op, true)
	check(ordinary, false)
	check(admin, false)
	check(outside, false)
	op.do("GET", api+"releases", nil, 404)
	op.do("POST", api+"release-plans", map[string]any{}, 404)
	op.do("POST", api+"artifact-evidence", map[string]any{}, 404)
	op.do("POST", api+"artifact-evidence/exceptions", map[string]any{}, 404)
	op.do("GET", api+"vuln/dashboard", nil, 200)
	admin.do("GET", api+"releases", nil, 200)
	admin.do("PUT", scope, map[string]any{"scope": "group", "group_id": group, "features": []string{"cab"}}, 422)
	admin.do("PUT", scope, map[string]any{"scope": "group", "group_id": group, "features": []string{"unknown"}}, 422)
	admin.do("PUT", scope, map[string]any{"scope": "group", "group_id": group, "features": []string{"releases"}}, 200)
	op.do("GET", api+"releases", nil, 200)
	op.do("GET", api+"release-board", nil, 200)
	op.do("GET", api+"env-matrix", nil, 404)
	op.do("GET", "/api/v1/changes/calendar", nil, 404)
	op.do("GET", api+"ops/ready", nil, 404)
	op.do("GET", api+"vuln/dashboard", nil, 200)
	admin.do("PUT", scope, map[string]any{"scope": "group", "group_id": group, "features": []string{}}, 200)
	op.do("GET", api+"release-board", nil, 404)
	admin.do("DELETE", groups+"/"+group+"/members/"+op.member, nil, 204)
	check(op, false)
	admin.do("PUT", scope, map[string]any{"scope": "all"}, 200)
	check(outside, true)
	check(admin, false)
	admin.do("PUT", scope, map[string]any{"scope": "off"}, 200)
	check(outside, false)

	token := func(right string) string {
		return admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI " + right, "scopes": []string{right}}, 201)["token"].(string)
	}
	tok, reader := token("devsecops.write"), token("element.read")
	svc := map[string]any{"name": "vendite-api", "repository": "ordini/monorepo"}
	probe := map[string]any{"format": "regia.devsecops/v1", "service": svc}
	push := func(path string, data map[string]any, status int) map[string]any {
		t.Helper()
		return bearerDo(t, e.srv.URL, tok, "POST", api+path, data, status)
	}
	if admin.do("POST", api+"pipeline-checks", probe, 200)["recorded"] != false {
		t.Fatal("la verifica in sessione non deve simulare la consegna")
	}
	if len(admin.do("GET", api+"pipeline-checks", nil, 200)["items"].([]any)) != 0 {
		t.Fatal("ricevuta senza token")
	}
	bearerDo(t, e.srv.URL, reader, "POST", api+"pipeline-checks", probe, 403)
	for _, key := range []string{"vendite-api", "vendite-web", "vendite-api"} {
		svc["name"] = key
		push("pipeline-checks", probe, 200)
	}
	if len(admin.do("GET", api+"pipeline-checks", nil, 200)["items"].([]any)) != 2 {
		t.Fatal("ricevute per servizio")
	}
	info := func() map[string]any { return admin.do("GET", scope, nil, 200) }
	if info()["services"] != float64(0) {
		t.Fatal("servizio creato da una prova")
	}
	data := map[string]any{"format": "regia.devsecops/v1", "service": svc, "commit": "a1", "verdict": "passed", "at": time.Now().UTC().Truncate(time.Second)}
	push("check-runs", data, 202)
	if push("check-runs", data, 200)["result"].(map[string]any)["changed"] != false {
		t.Fatal("evento duplicato")
	}
	late := map[string]any{"format": "regia.devsecops/v1", "service": svc, "commit": "a1", "verdict": "failed", "at": time.Now().UTC().Add(-time.Hour)}
	if push("check-runs", late, 200)["result"].(map[string]any)["changed"] != false {
		t.Fatal("un evento più vecchio ha cambiato l'esito")
	}
	signals := func() map[string]any {
		return admin.do("GET", api+"signals", nil, 200)["items"].([]any)[0].(map[string]any)
	}
	serviceURL := api + "services/" + signals()["service_id"].(string)
	assignment := map[string]any{"intake_owner_id": op.member}
	op.do("PATCH", serviceURL, assignment, 403)
	admin.do("PATCH", serviceURL, assignment, 200)
	if signals()["intake_owner_id"] != op.member {
		t.Fatal("manca il referente del servizio")
	}
	svc["repository"] = "altro/repo"
	push("pipeline-checks", probe, 422)
	svc["repository"] = "ordini/monorepo"
	status := func(on bool) {
		admin.do("PUT", modules, map[string]any{"modules": map[string]bool{"devsecops": on}}, 200)
	}
	status(false)
	status(false)
	push("pipeline-checks", probe, 404)
	push("check-runs", data, 404)
	gaps := info()["gaps"].([]any)
	if len(gaps) != 1 {
		t.Fatalf("intervalli %v", gaps)
	}
	receipt := "/api/v1/tenant/cve-gaps/" + gaps[0].(map[string]any)["id"].(string)
	evidence := map[string]any{"evidence": "CI-verifica-1"}
	admin.do("POST", receipt, evidence, 422)
	replay := map[string]any{"format": "regia.devsecops/v1", "service": svc, "commit": "b2", "verdict": "passed", "at": time.Now().UTC()}
	status(true)
	push("pipeline-checks", probe, 200)
	if push("check-runs", data, 200)["result"].(map[string]any)["changed"] != false {
		t.Fatal("evento duplicato al recupero")
	}
	admin.do("POST", receipt, evidence, 422)
	op.do("GET", receipt, nil, 403)
	result := push("check-runs", replay, 202)["receipt"].(map[string]any)
	if result["id"] == nil || push("check-runs", replay, 200)["receipt"].(map[string]any)["attempts"] != float64(2) {
		t.Fatal("ricevuta duplicata")
	}
	g := admin.do("GET", receipt, nil, 200)
	sources := g["sources"].([]any)
	if len(sources) != 1 {
		t.Fatalf("fonti %v", sources)
	}
	f := sources[0].(map[string]any)
	if len(f["received"].([]any)) != 1 {
		t.Fatalf("eventi fuori intervallo o duplicati %v", f)
	}
	manifest := map[string]any{"service_id": f["service_id"], "source": f["source"], "kind": f["kind"], "retention_days": 30, "replay": "manual", "expected": []any{"assente"}}
	evidence["sources"] = []any{manifest}
	admin.do("POST", receipt, evidence, 422)
	manifest["expected"] = []any{result["event_id"], result["event_id"]}
	admin.do("POST", receipt, evidence, 422)
	manifest["expected"] = []any{result["event_id"]}
	admin.do("POST", receipt, evidence, 204)
	if admin.do("GET", receipt, nil, 200)["checked_by"] != admin.member || len(admin.do("GET", "/api/v1/tenant/cve-gaps", nil, 200)["items"].([]any)) != 1 {
		t.Fatal("storico verifica assente")
	}
	admin.do("POST", receipt, evidence, 422)
	if len(info()["gaps"].([]any)) != 0 {
		t.Fatal("intervallo non chiuso")
	}
}
