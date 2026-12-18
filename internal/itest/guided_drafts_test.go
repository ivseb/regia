//go:build devtools

package itest

import (
	"regia/internal/ai"
	"regia/internal/devtools/fakeai"
	"testing"
)

func verifyGuided(t *testing.T, admin, other *user, tenant, approved string) {
	t.Helper()
	const cfg = "/api/v1/tenant/guided-drafts"
	const base = "/api/v1/demand/guides"
	idea := map[string]any{"tenant": tenant, "text": "Polizza emessa a dicembre, pagamento a gennaio. Quale imposta vale per il Backend?"}
	admin.do("PUT", cfg, map[string]any{"tenant": "altro", "enabled": true}, 403)
	admin.do("POST", base, idea, 404)
	other.do("PUT", cfg, map[string]any{"tenant": tenant, "enabled": true}, 403)
	admin.do("PUT", cfg, map[string]any{"tenant": tenant, "enabled": true}, 200)
	// Caso senza il nome dell'applicazione nel testo. Si parte dalla capability,
	// poi si segue il verso della dipendenza senza oltrepassare il primo vicino.
	const arc = "/api/v1/architecture"
	api := admin.do("POST", arc+"/applications", map[string]any{"name": "Polizze", "code": "POL-T"}, 201)
	admin.do("POST", arc+"/applications", map[string]any{"name": "Sportello", "code": "SPO-T"}, 201)
	admin.do("POST", arc+"/capabilities", map[string]any{"name": "Ricalcolo provvigioni", "code": "PROVV"}, 201)
	admin.do("POST", arc+"/capabilities/PROVV/links", map[string]any{"element_id": api["id"]}, 204)
	admin.do("POST", arc+"/relations", map[string]any{"type": "calls_api", "source": "SPO-T", "target": "POL-T"}, 201)
	probe := admin.do("POST", base, map[string]any{"tenant": tenant, "text": "Aggiornare le provvigioni al rinnovo"}, 200)
	results := probe["advice"].(map[string]any)["matches"].([]any)
	if probe["advice"].(map[string]any)["focus"] != "commission" || probe["advice"].(map[string]any)["scenario"] != "transfer" || len(results) != 2 || results[0].(map[string]any)["capability"] != "Ricalcolo provvigioni" || results[1].(map[string]any)["via"] != "POL-T" {
		t.Fatalf("dipendenze: %v", results)
	}
	admin.do("DELETE", base+"/"+probe["id"].(string), map[string]any{"tenant": tenant, "revision": 1}, 204)
	probe = admin.do("POST", base, map[string]any{"tenant": tenant, "text": "Adeguare (POL-T). Solo online o anche in agenzia per il pagamento?"}, 200)
	conflict := probe["advice"].(map[string]any)
	if conflict["focus"] != "digital" || conflict["clash"] != true || conflict["scenario"] != "transfer" {
		t.Fatalf("canali: %v", conflict)
	}
	admin.do("DELETE", base+"/"+probe["id"].(string), map[string]any{"tenant": tenant, "revision": 1}, 204)
	for _, test := range []struct{ input, focus, next string }{
		{"Cambiare le impostazioni del portale", "digital", "people"},
		{"Polizza emessa a dicembre e incassata a gennaio, quale aliquota?", "tax", "boundary"},
		{"Non cambiare la parte sinistri, concentriamoci sui consensi.", "data", "people"},
		{"Escludiamo le provvigioni. Rivedere i recapiti.", "data", "people"},
	} {
		item := admin.do("POST", base, map[string]any{"tenant": tenant, "text": test.input}, 200)
		hint := item["advice"].(map[string]any)
		if hint["focus"] != test.focus || hint["next"] != test.next {
			t.Fatalf("%s: %v", test.input, hint)
		}
		if test.focus == "data" && hint["matches"] != nil {
			t.Fatalf("applicazione esclusa proposta: %v", hint)
		}
		admin.do("DELETE", base+"/"+item["id"].(string), map[string]any{"tenant": tenant, "revision": 1}, 204)
	}
	draft := admin.do("POST", base, idea, 200)
	url := base + "/" + draft["id"].(string)
	a := draft["advice"].(map[string]any)
	if a["next"] != "boundary" || a["clash"] != true || len(a["matches"].([]any)) == 0 {
		t.Fatalf("contesto %v", a)
	}
	other.do("GET", url, nil, 404)
	edit := func(u *user, rev int, field, text string, status int) map[string]any {
		return u.do("PATCH", url, map[string]any{"tenant": tenant, "field": field, "text": text, "revision": rev, "title": "Regola sui premi"}, status)
	}
	edit(admin, 1, "invite", other.member, 200)
	edit(other, 2, "boundary", "Conta la data di incasso.", 200)
	edit(admin, 2, "boundary", "Conta la data di emissione.", 409)
	edit(other, 3, "invite", admin.member, 403)
	edit(admin, 3, "revoke", other.member, 200)
	other.do("GET", url, nil, 404)
	other.do("GET", base, nil, 200)
	admin.do("POST", url+"/suggest", map[string]any{"tenant": tenant, "revision": 4}, 403)
	admin.do("PATCH", url, map[string]any{"tenant": "altro", "revision": 4, "field": "goal", "text": "obiettivo"}, 403)
	edit(admin, 4, "publish", "premi", 409)
	// Il controllo della connessione e il credito del fornitore sono cose distinte.
	const scenario = "bozze-senza-credito"
	fakeai.Program(scenario, fakeai.Step{Err: &ai.ProviderError{Code: "billing", Status: 402}})
	blocked := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Credito esaurito"}, 201)
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": blocked["id"], "model": "scenario:" + scenario}}, 200)
	for i := 0; i < 2; i++ {
		result := admin.do("POST", url+"/suggest", map[string]any{"tenant": tenant, "revision": 4, "consent": true}, 409)
		if result["code"] != "ai.provider_billing" {
			t.Fatalf("credito: %v", result)
		}
	}
	if len(fakeai.Requests(scenario)) != 1 {
		t.Fatal("secondo invio al fornitore sospeso")
	}
	status := admin.do("GET", "/api/v1/ai/status", nil, 200)
	if status["billing_paused"].(map[string]any)["drafts"] != true || status["features"].(map[string]any)["drafts"] == true {
		t.Fatalf("stato: %v", status)
	}
	admin.do("GET", url, nil, 200)
	fake := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Bozze"}, 201)
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelDeep}, "fast": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelFast}}, 200)
	hint := admin.do("POST", url+"/suggest", map[string]any{"tenant": tenant, "revision": 4, "consent": true}, 200)
	if hint["title"] == nil || hint["question"] == nil {
		t.Fatalf("nota %v", hint)
	}
	for i, k := range []string{"people", "goal", "scope", "example", "constraint"} {
		draft = edit(admin, 4+i, k, "Risposta di prova per "+k, 200)
	}
	if draft["advice"].(map[string]any)["size"] == nil {
		t.Fatal("manca la stima")
	}
	linked := edit(admin, 9, "publish", "Applicare la regola al premio incassato", 200)
	edit(admin, 9, "publish", "Doppione", 409)
	admin.do("POST", base, map[string]any{"tenant": tenant, "request": linked["published"]}, 409)
	next := map[string]any{"tenant": tenant, "request": approved}
	demand := admin.do("POST", base, next, 200)
	if len(demand["advice"].(map[string]any)["matches"].([]any)) < 2 {
		t.Fatal("mancano gli impatti già censiti")
	}
	if demand["stage"] != "demand" || demand["id"] != admin.do("POST", base, next, 200)["id"] {
		t.Fatal("Demand duplicato")
	}
	admin.do("PUT", cfg, map[string]any{"tenant": tenant, "enabled": false}, 200)
	admin.do("GET", url, nil, 404)
	admin.do("PUT", cfg, map[string]any{"tenant": tenant, "enabled": true}, 200)
	admin.do("DELETE", base+"/"+demand["id"].(string), map[string]any{"tenant": tenant, "revision": 1}, 204)
	admin.do("GET", base+"/"+demand["id"].(string), nil, 404)
}
