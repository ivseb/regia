//go:build devtools

package itest

import (
	"strings"
	"testing"
	"time"

	"regia/internal/devtools/fakeai"
)

// lookUp fa una domanda al codice e aspetta l'esito; status diverso da 200 è il rifiuto atteso.
func lookUp(t *testing.T, u *user, url, tenantID, repo, question string, status int) map[string]any {
	t.Helper()
	res := u.do("POST", url, map[string]any{"tenant": tenantID, "rev": 1, "action": "lookup", "consent": true,
		"lookup": map[string]any{"question": question, "repository": repo}}, status)
	if status != 200 {
		return nil
	}
	return waitLookup(t, u, url, res["id"].(string))
}

func waitLookup(t *testing.T, u *user, url, id string) map[string]any {
	t.Helper()
	var last map[string]any
	for range 100 {
		for _, v := range u.do("GET", url, nil, 200)["lookups"].([]any) {
			if last = v.(map[string]any); last["id"] == id && (last["state"] == "done" || last["state"] == "failed") {
				return last
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("ricerca non conclusa: %v", last)
	return nil
}

func TestDiscoveryLookup(t *testing.T) {
	e := newGHEnv(t)
	i, _ := e.setup()
	a := e.admin
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"architecture": true, "discovery": true, "devsecops": true}}, 200)
	turnOnDiscoveryModel(a)
	const repository = "esempio/ordini-api"
	repo := e.repos(i)[repository]
	sources := "/api/v1/devsecops/elements/" + repo["application"].(map[string]any)["id"].(string) + "/sources"
	const branch = "release/next"
	e.fg.SetFile(repository, branch, "orders.go", []byte("package orders\n\n// Oltre la soglia serve una firma.\nfunc Threshold() int { return 5000 }"))
	e.fg.SetFile(repository, branch, "secret/keys.go", []byte("package threshold\n// Threshold nascosta"))
	sha := e.fg.SetFile(repository, branch, "config.go", []byte("package orders\nvar Threshold = \"x\"\nvar password = \"supersegreta1\""))
	e.fg.SetFile(repository, "main", "orders.go", []byte("package obsolete // Threshold"))
	c := map[string]any{"tenant": e.ten.TenantID, "action": "create", "title": "Orders", "text": "Analizzare ordini e correzioni"}
	url := "/api/v1/discovery/" + a.do("POST", "/api/v1/discovery", c, 200)["id"].(string)
	const question = "C'è già una Threshold?"
	lookUp(t, a, url, e.ten.TenantID, "", question, 403)
	config := map[string]any{"repository": repo["id"], "branch": branch, "enabled": true, "reason": "Verifica del ramo della simulazione"}
	first := a.do("PUT", sources, config, 200)["items"].([]any)[0].(map[string]any)
	lookUp(t, a, url, e.ten.TenantID, "esempio/altro", question, 403)
	got := lookUp(t, a, url, e.ten.TenantID, "", question, 200)
	if got["state"] != "done" || got["outcome"] != "partial" || got["targets"].([]any)[0].(map[string]any)["commit"] != sha {
		t.Fatal(got)
	}
	proof := got["result"].(map[string]any)["evidence"].([]any)[0].(map[string]any)
	if proof["file"] != "orders.go" || proof["line"] != 4.0 || !strings.HasSuffix(proof["url"].(string), "/"+repository+"/blob/"+sha+"/orders.go#L4") {
		t.Fatal(proof)
	}
	for _, req := range fakeai.Requests("fake-deep") {
		for _, m := range req.Messages {
			for _, r := range m.ToolResults {
				if strings.Contains(r.Content, "keys.go") || strings.Contains(r.Content, "config.go") || strings.Contains(r.Content, "obsolete") {
					t.Fatal("un file riservato o di un altro ramo è arrivato al modello", r.Content)
				}
			}
		}
	}
	// La risposta è una fonte come le altre: si vede, si cita e non si rilegge.
	source := got["source_id"].(string)
	view := a.do("GET", url, nil, 200)
	if s := view["sources"].([]any)[0].(map[string]any); s["id"] != source || s["kind"] != "code" || s["private"] != false {
		t.Fatal(view["sources"])
	}
	a.do("POST", url, map[string]any{"tenant": e.ten.TenantID, "rev": 1, "action": "read", "id": source, "consent": true}, 422)
	a.do("POST", url, map[string]any{"tenant": e.ten.TenantID, "rev": 1, "action": "source_visibility", "id": source, "version": 1, "private": true}, 422)
	a.do("POST", url, map[string]any{"tenant": e.ten.TenantID, "rev": 1, "action": "source", "id": source, "version": 1, "kind": "note", "title": "Altro", "text": "Altro", "consent": true}, 422)
	if missing := lookUp(t, a, url, e.ten.TenantID, repository, "Esiste il qualcosadimaivisto?", 200); missing["outcome"] != "no" {
		t.Fatal(missing)
	}
	a.do("POST", url, map[string]any{"tenant": e.ten.TenantID, "rev": 1, "action": "source_delete", "id": source, "version": 1}, 200)
	if n := len(a.do("GET", url, nil, 200)["lookups"].([]any)); n != 1 {
		t.Fatal("la ricerca resta senza la sua risposta", n)
	}
	config["revision"], config["enabled"] = first["revision"], false
	a.do("PUT", sources, config, 200)
	lookUp(t, a, url, e.ten.TenantID, "", question, 403)
}
