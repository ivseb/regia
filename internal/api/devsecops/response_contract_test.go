package devsecops

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/devsecops"
)

// Le stringhe attese sono quelle che producevano le mappe sostituite (chiavi in ordine alfabetico).
func TestResponsesJSONContract(t *testing.T) {
	yes := true
	no := false
	l := []string{"a"}
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"elenco nullo", itemsOut{}, `{"items":null}`},
		{"elenco pieno", itemsOut{Items: l}, `{"items":["a"]}`},
		{"elenco vuoto", itemsOut{Items: []string{}}, `{"items":[]}`},
		{"id", idOut{ID: "i"}, `{"id":"i"}`},
		{"id vuoto", idOut{}, `{"id":""}`},
		{"confermati zero", confirmedOut{}, `{"confirmed":0}`},
		{"confermati", confirmedOut{Confirmed: 3}, `{"confirmed":3}`},
		{"esecuzione", runOut{RunID: "r"}, `{"run_id":"r"}`},
		{"segreto zero", secretOut{}, `{"secret":""}`},
		{"segreto", secretOut{Secret: "s"}, `{"secret":"s"}`},
		{"preset zero", presetsOut{}, `{"presets":null}`},
		{"preset", presetsOut{Presets: l}, `{"presets":["a"]}`},
		{"ok", okOut{OK: true}, `{"ok":true}`},
		{"servizi zero", servicesOut{}, `{"services":null}`},
		{"servizi", servicesOut{Services: map[string]int{"x": 1}}, `{"services":{"x":1}}`},
		{"versione zero", versionOut{}, `{"version":null}`},
		{"versione", versionOut{Version: 2}, `{"version":2}`},
		{"profilo zero", profileOut{}, `{"profile":null,"versions":null}`},
		{"profilo", profileOut{Profile: "p", Versions: l}, `{"profile":"p","versions":["a"]}`},
		{"validazione zero", validOut{}, `{"problems":null,"valid":false}`},
		{"validazione", validOut{Problems: []string{}, Valid: true}, `{"problems":[],"valid":true}`},
		{"differenza zero", diffOut{}, `{"changes":null,"from":null,"to":null}`},
		{"differenza", diffOut{Changes: l, From: 1, To: 2}, `{"changes":["a"],"from":1,"to":2}`},
		{"adozioni zero", adoptionsOut{}, `{"adoptions":null,"pipeline":null}`},
		{"adozioni", adoptionsOut{Adoptions: l, Pipeline: "p"}, `{"adoptions":["a"],"pipeline":"p"}`},
		{"verificate zero", checkedOut{}, `{"adoptions":null,"checked":0}`},
		{"verificate", checkedOut{Adoptions: l, Checked: 4}, `{"adoptions":["a"],"checked":4}`},
		{"politica zero", policyOut{}, `{"policy":null,"recomputed":0}`},
		{"politica", policyOut{Policy: "p", Recomputed: 5}, `{"policy":"p","recomputed":5}`},
		{"cancelli zero", gatesOut{}, `{"can_configure":false,"items":null}`},
		{"cancelli", gatesOut{CanConfigure: true, Items: l}, `{"can_configure":true,"items":["a"]}`},
		{"paginato zero", pagedOut{}, `{"items":null,"page":null}`},
		{"paginato", pagedOut{Items: l, Page: map[string]int{"limit": 1}}, `{"items":["a"],"page":{"limit":1}}`},
		{"ricette zero", recipesOut{}, `{"can_manage":false,"items":null,"strategies":null}`},
		{"ricette", recipesOut{CanManage: true, Items: l, Strategies: l}, `{"can_manage":true,"items":["a"],"strategies":["a"]}`},
		{"formato zero", formatOut{}, `{"format":null,"result":null}`},
		{"formato", formatOut{Format: "f", Result: 1}, `{"format":"f","result":1}`},
		{"ricevuta zero", receiptOut{}, `{"format":null,"receipt":null,"result":null}`},
		{"ricevuta", receiptOut{Format: "f", Receipt: "r", Result: 1}, `{"format":"f","receipt":"r","result":1}`},
		{"verifica", validationOut{Validated: true}, `{"recorded":false,"validated":true}`},
		{"altri zero", moreOut{}, `{"items":null,"more":false}`},
		{"altri", moreOut{Items: l, More: true}, `{"items":["a"],"more":true}`},
		{"fonti zero", sourcesOut{}, `{"configure":null,"discovery":false,"edit":null,"items":null,"readers":null}`},
		{"fonti", sourcesOut{Configure: true, Discovery: true, Edit: false, Items: l, Readers: l},
			`{"configure":true,"discovery":true,"edit":false,"items":["a"],"readers":["a"]}`},
		{"profilo CVE zero", cveProfileOut{}, `{"gaps":null,"open":null,"profile":null,"services":null,"unowned":null}`},
		{"profilo CVE", cveProfileOut{Gaps: l, Open: 1, Profile: "p", Services: 2, Unowned: 3},
			`{"gaps":["a"],"open":1,"profile":"p","services":2,"unowned":3}`},
		{"connettori proxy zero", proxyConnectorsOut{}, `{"allow_private":false,"dev":false,"items":null,"proxy":null}`},
		{"connettori proxy", proxyConnectorsOut{AllowPrivate: true, Dev: true, Items: l, Proxy: "p"},
			`{"allow_private":true,"dev":true,"items":["a"],"proxy":"p"}`},
		{"connettori storing zero", storingConnectorsOut{}, `{"allow_private":false,"base_url":"","dev":false,"items":null,"storing":null}`},
		{"connettori storing", storingConnectorsOut{AllowPrivate: true, BaseURL: "u", Dev: true, Items: l, Storing: true},
			`{"allow_private":true,"base_url":"u","dev":true,"items":["a"],"storing":true}`},
		{"servicenow zero", serviceNowConnectorsOut{}, `{"allow_private":false,"base_url":"","dev":false,"items":null,"proxy":null}`},
		{"servicenow", serviceNowConnectorsOut{AllowPrivate: true, BaseURL: "u", Dev: true, Items: l, Proxy: "p"},
			`{"allow_private":true,"base_url":"u","dev":true,"items":["a"],"proxy":"p"}`},
		{"profili zero", profilesOut{}, `{"format":null,"gitops_fields":null,"items":null,"presets":null,"record_fields":null}`},
		{"profili", profilesOut{Format: 1, GitOpsFields: l, Items: l, Presets: l, RecordFields: l},
			`{"format":1,"gitops_fields":["a"],"items":["a"],"presets":["a"],"record_fields":["a"]}`},
		{"dipendenze zero", dependencyViewOut{},
			`{"application":null,"comparison":null,"config":null,"criticality":null,"locks":null,"path":null,"service":null}`},
		{"dipendenze", dependencyViewOut{Application: "a", Comparison: l, Config: "c", Criticality: "k", Locks: l, Path: "p", Service: "s"},
			`{"application":"a","comparison":["a"],"config":"c","criticality":"k","locks":["a"],"path":"p","service":"s"}`},
		{"storico senza pagina", historyOut{}, `{"items":null}`},
		{"storico", historyOut{Items: l, Page: &devsecops.HistoryPage{}}, string(mustJSON(t, map[string]any{"items": l, "page": &devsecops.HistoryPage{}}))},
		{"storico campagne no", historyOut{CanManage: &no, Items: l}, `{"can_manage":false,"items":["a"]}`},
		{"storico campagne sì", historyOut{CanManage: &yes, Items: l}, `{"can_manage":true,"items":["a"]}`},
		{"storico parziale", historyOut{Items: l, Partial: true}, `{"items":["a"],"partial":true}`},
	}
	for _, c := range cases {
		if got := string(mustJSON(t, c.got)); got != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
