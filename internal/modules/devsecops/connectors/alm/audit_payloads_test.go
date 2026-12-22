package alm

import (
	"encoding/json"
	"testing"
)

// Le chiavi e i tipi dei payload del registro sono quelli delle mappe che sostituiscono: ogni chiave c'è
// sempre, anche vuota, e l'applicazione assente resta null.
func TestAuditPayloadsKeepKeys(t *testing.T) {
	c := Config{BaseURL: "https://alm.example", Auth: "user", Projects: []Project{{Domain: "D", Project: "P"}}, IntervalMinutes: 60}
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"config", auditConfig(c), `{"app_field":"","app_source":"","auth":"user","base_url":"https://alm.example","ca":false,"change_field":"","change_pattern":"","change_source":"","client_id":"","defect_closed":null,"interval_minutes":60,"keep_tester":false,"lookback_days":0,"private_network":false,"projects":["D/P"],"timezone":"","use_proxy":false,"username":""}`},
		{"update", updateAudit{configAudit: auditConfig(Config{}), Active: true, CursorsReset: true}, `{"active":true,"app_field":"","app_source":"","auth":"","base_url":"","ca":false,"change_field":"","change_pattern":"","change_source":"","client_id":"","cursors_reset":true,"defect_closed":null,"interval_minutes":0,"keep_tester":false,"lookback_days":0,"private_network":false,"projects":[],"secrets_changed":false,"timezone":"","use_proxy":false,"username":""}`},
		{"unit", unitMapAudit{Unit: "p", Kind: "project", Status: "none"}, `{"application":null,"kind":"project","status":"none","unit":"p"}`},
		{"test", testAudit{OK: true, Method: "user"}, `{"method":"user","ok":true}`},
		{"sync", syncAudit{Full: true, Run: "r"}, `{"full":true,"run":"r"}`},
		{"discover", discoverAudit{Found: 3}, `{"found":3,"missing":0,"new":0}`},
	}
	for _, tc := range cases {
		b, err := json.Marshal(tc.v)
		if err != nil {
			t.Fatal(err)
		}
		var got, want map[string]any
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
			t.Fatal(err)
		}
		gb, _ := json.Marshal(got)
		wb, _ := json.Marshal(want)
		if string(gb) != string(wb) {
			t.Errorf("%s: %s, atteso %s", tc.name, gb, wb)
		}
	}
}
