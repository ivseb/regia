package requirements

import (
	"encoding/json"
	"reflect"
	"testing"
)

// I dati di registro, storia e avvisi erano mappe: le chiavi e i tipi devono restare quelli.
func TestPayloadsJSON(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"create senza origini", requirementCreateAudit{Origin: "manual", Scope: "project", Request: "REQ-1"},
			`{"origin":"manual","scope":"project","request":"REQ-1"}`},
		{"create da catalogo", requirementCreateAudit{Origin: "catalog", Scope: "application", Request: "REQ-1", Project: "PRJ-1",
			catalogOrigin: &catalogOrigin{Catalog: "c", CatalogVersion: 2, Item: "i", Baseline: "b"}},
			`{"origin":"catalog","scope":"application","request":"REQ-1","project":"PRJ-1","catalog":"c","catalog_version":2,"item":"i","baseline":"b"}`},
		{"create da prescrizione", requirementCreateAudit{Origin: "prescription", Scope: "project", Request: "REQ-1",
			prescriptionOrigin: &prescriptionOrigin{Prescription: "p", Review: "r"}},
			`{"origin":"prescription","scope":"project","request":"REQ-1","prescription":"p","review":"r"}`},
		{"gate", releaseGateAudit{Allowed: true, Request: "R", Impacts: []string{"a"}, Missing: 0},
			`{"allowed":true,"request":"R","impacts":["a"],"missing":0}`},
		{"richiesta di deroga", exceptionRequestedAudit{Requirement: "x", Impacts: nil, RenewalCount: 0},
			`{"requirement":"x","impacts":null,"risk":"","expires_on":"","renewal_of":"","renewal_count":0,"class":""}`},
		{"azioni sulla deroga", exceptionCan{Edit: true}, `{"edit":true,"by_admin":false}`},
		{"avviso senza evento", exceptionNotice{Exception: "E", Requirement: "R"}, `{"exception":"E","requirement":"R"}`},
		{"importazione", configImportAudit{Catalogs: []string{}, Processes: nil}, `{"catalogs":[],"processes":null,"settings":false,"policy":false}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(c.name, err)
		}
		var g, w any
		if err := json.Unmarshal(got, &g); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(c.want), &w); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(g, w) {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}
