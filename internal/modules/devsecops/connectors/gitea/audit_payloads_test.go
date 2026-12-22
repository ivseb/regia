package gitea

import (
	"encoding/json"
	"testing"
)

// Le chiavi e i tipi dei payload del registro sono quelli delle mappe che sostituiscono.
func TestAuditPayloadsKeepKeys(t *testing.T) {
	app := "app-1"
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"config", auditConfig(Config{BaseURL: "https://g.example", IntervalMinutes: 30}, secrets{WebhookSecret: "x"}),
			`{"base_url":"https://g.example","owners":null,"repositories":null,"interval_minutes":30,"profile_id":"","private_network":false,"webhook":true,"ca":false}`},
		{"update", updateAudit{configAudit: auditConfig(Config{Owners: []string{"o"}}, secrets{}), Active: true, SecretsChanged: true},
			`{"base_url":"","owners":["o"],"repositories":null,"interval_minutes":0,"profile_id":"","private_network":false,"webhook":false,"ca":false,"active":true,"secrets_changed":true}`},
		{"repo", repoMapAudit{Repo: "o/r", Status: "none", Service: "r"}, `{"repo":"o/r","status":"none","service":"r","application":null}`},
		{"repo_app", repoMapAudit{Application: &app}, `{"repo":"","status":"","service":"","application":"app-1"}`},
		{"test", testAudit{OK: true}, `{"ok":true}`},
		{"sync", syncAudit{Run: "r"}, `{"full":false,"run":"r"}`},
		{"discover", discoverAudit{New: 1}, `{"found":0,"new":1,"missing":0}`},
	}
	for _, tc := range cases {
		b, err := json.Marshal(tc.v)
		if err != nil {
			t.Fatal(err)
		}
		var got, want map[string]any
		_ = json.Unmarshal(b, &got)
		_ = json.Unmarshal([]byte(tc.want), &want)
		gb, _ := json.Marshal(got)
		wb, _ := json.Marshal(want)
		if string(gb) != string(wb) {
			t.Errorf("%s: %s, atteso %s", tc.name, gb, wb)
		}
	}
}
