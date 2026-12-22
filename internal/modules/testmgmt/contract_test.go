package testmgmt

import (
	"encoding/json"
	"testing"
)

// Le strutture che hanno preso il posto delle mappe devono dare lo stesso JSON di prima:
// il registro e l'interfaccia leggono quelle chiavi.
func TestJSONContracts(t *testing.T) {
	day, folder, kind := 3, "f1", "manual"
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"setup", SetupResult{Ready: true}, `{"ready":true}`},
		{"aggiunta casi", AddItemsResult{Added: 2, Skipped: 1}, `{"added":2,"skipped":1}`},
		{"aggiunta casi a zero", AddItemsResult{}, `{"added":0,"skipped":0}`},
		{"notifica riserva", conditionNotice{ID: "c1", Condition: "testo"}, `{"_condition":"c1","condition":"testo"}`},
		{"ciclo nel registro", cycleRefPayload{Cycle: "Collaudo", CycleID: "i1"}, `{"cycle":"Collaudo","cycle_id":"i1"}`},
		{"motivo", reasonPayload{Reason: "ok"}, `{"reason":"ok"}`},
		{"bug del passo", stepBugPayload{Bug: "BUG-1", Step: 2}, `{"bug":"BUG-1","step":2}`},
		{"bersaglio", targetPayload{Target: "STORY-1"}, `{"target":"STORY-1"}`},
		{"annullamento migrazione", rollbackRemoved{Bugs: 1}, `{"bugs":1,"defects":0,"runs":0,"sets":0,"cases":0,"folders":0}`},
		{"caso senza modifiche", caseChanges{}, `{}`},
		{"caso con cartella vuota", caseChanges{Folder: new("")}, `{"folder":""}`},
		{"caso modificato", caseChanges{StepsVersion: &day, Folder: &folder, Kind: &kind}, `{"steps_version":3,"folder":"f1","kind":"manual"}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", c.name, got, err, c.want)
		}
	}
}

func TestCaseChangesEmpty(t *testing.T) {
	if !(caseChanges{}).empty() {
		t.Fatal("nessuna modifica deve risultare vuota")
	}
	if (caseChanges{AssigneeID: new("")}).empty() {
		t.Fatal("togliere il responsabile è una modifica")
	}
}
