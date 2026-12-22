package importer

import (
	"encoding/json"
	"reflect"
	"testing"
)

// jsonEqual confronta due JSON chiave per chiave, distinguendo assente, null e lista vuota.
func jsonEqual(t *testing.T, name string, got any, want string) {
	t.Helper()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var a, b any
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatalf("%s: JSON non valido: %v", name, err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatalf("%s: atteso non valido: %v", name, err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("%s:\n  ottenuto %s\n  atteso   %s", name, raw, want)
	}
}

// I dati del registro hanno le stesse chiavi delle vecchie mappe.
func TestAuditPayloadsKeepKeys(t *testing.T) {
	jsonEqual(t, "upload", uploadPayload{Source: "jira_csv", Rows: 3, FileSHA256: "ab"}, `{"source":"jira_csv","rows":3,"file_sha256":"ab"}`)
	jsonEqual(t, "start", startPayload{}, `{"resume":false}`)
	jsonEqual(t, "done", donePayload{Created: 1, SpaceID: "s", DurationMS: 5},
		`{"created":1,"updated":0,"comments":0,"worklogs":0,"relations":0,"errors":0,"space_id":"s","duration_ms":5}`)
	jsonEqual(t, "rollback", rollbackPayload{Deleted: 2, Kept: 1}, `{"deleted":2,"kept":1,"comments":0,"worklogs":0}`)
	jsonEqual(t, "sprint", sprintCreated{Source: "jira", Sprint: "S1", RunID: "r"}, `{"source":"jira","sprint":"S1","run_id":"r"}`)
}

// Il catalogo espone origini come elenco di oggetti con «key» e «name»; le sezioni vuote restano «[]».
func TestCatalogJSON(t *testing.T) {
	c := Catalog{Spaces: []CatalogSpace{}, Members: []CatalogMember{{ID: "m", Name: "Ada", Status: "active"}},
		Fields: []CatalogField{{Key: "k", Name: "N", DataType: "string"}}, Relations: []CatalogRelation{{Key: "blocks", Name: "blocca"}},
		Sources: []CatalogSource{{Key: SourceCSV, Name: "CSV generico"}}}
	raw, _ := json.Marshal(c)
	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if string(got["spaces"]) != `[]` || string(got["types"]) != `null` {
		t.Errorf("sezioni: spaces=%s types=%s", got["spaces"], got["types"])
	}
	if string(got["sources"]) != `[{"key":"csv","name":"CSV generico"}]` {
		t.Errorf("origini: %s", got["sources"])
	}
	if string(got["members"]) != `[{"id":"m","name":"Ada","status":"active"}]` {
		t.Errorf("persone senza email: %s", got["members"])
	}
	if string(got["fields"]) != `[{"key":"k","name":"N","data_type":"string","multi":false}]` {
		t.Errorf("campi senza opzioni: %s", got["fields"])
	}
}
