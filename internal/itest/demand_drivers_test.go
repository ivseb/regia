//go:build devtools

package itest

import (
	"net/http"
	"net/url"
	"testing"
)

// TestRequestDriversAreTheOrganizations: l'organizzazione rinomina, toglie e aggiunge le motivazioni; le richieste che
// usano una motivazione tolta la tengono, le ricerche capiscono il nome nuovo e quello di partenza.
func TestRequestDriversAreTheOrganizations(t *testing.T) {
	admin := newDpEnv(t, "motivi").users["admin"]
	const path = "/api/v1/demand/drivers"
	list := func() []any { return admin.do("GET", path, nil, http.StatusOK)["items"].([]any) }
	if got := list(); len(got) != 5 {
		t.Fatalf("di partenza sono cinque: %v", got)
	}
	open := func(driver string, want int) map[string]any {
		return admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta " + driver, "driver": driver}, want)
	}
	usesRisk := open("risk", http.StatusCreated)["key"].(string)
	open("continuita-del-servizio", http.StatusUnprocessableEntity)

	admin.do("PUT", path, map[string]any{"items": []any{
		map[string]any{"name": "Continuità del servizio"},
		map[string]any{"key": "regulatory", "name": "Adeguamento di legge"},
		map[string]any{"key": "strategic"},
	}}, http.StatusOK)
	got := list()
	first, last := got[0].(map[string]any), got[len(got)-1].(map[string]any)
	if len(got) != 4 || first["key"] != "continuita-del-servizio" || last["key"] != "risk" || last["archived"] != true {
		t.Fatalf("attese tre motivazioni e «risk» archiviata perché usata: %v", got)
	}
	if name := got[2].(map[string]any)["name"]; name != nil {
		t.Errorf("una motivazione di partenza lasciata com'è non ha un nome suo: %v", name)
	}
	added := open("continuita-del-servizio", http.StatusCreated)["key"].(string)
	law := open("regulatory", http.StatusCreated)["key"].(string)
	if d := admin.do("GET", "/api/v1/elements/"+usesRisk, nil, http.StatusOK)["demand"].(map[string]any); d["driver"] != "risk" {
		t.Errorf("la richiesta tiene la motivazione tolta: %v", d["driver"])
	}
	for query, key := range map[string]string{`motivazione: "continuità del servizio"`: added, `motivazione: "adeguamento di legge"`: law, "motivazione: normativo": law} {
		items := admin.do("GET", "/api/v1/elements?q="+url.QueryEscape(query), nil, http.StatusOK)["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["key"] != key {
			t.Errorf("%s: %v", query, items)
		}
	}

	admin.do("PUT", path, map[string]any{"items": []any{}}, http.StatusUnprocessableEntity)
	admin.do("PUT", path, map[string]any{"items": []any{map[string]any{"name": "Normativo"}, map[string]any{"key": "regulatory"}}}, http.StatusUnprocessableEntity)
}
