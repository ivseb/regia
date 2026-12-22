package responsibilities

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/responsibilities"
	"regia/internal/platform/rbac"
)

func TestOutJSONContract(t *testing.T) {
	none := []responsibilities.ProjectManager{}
	for _, c := range []struct {
		name string
		v    any
		want string
	}{
		{"senza progetti", whoDoesWhatOut{Items: []dutyCoverage{}}, `{"items":[],"blocking_gaps":0}`},
		{"elenco vuoto presente", whoDoesWhatOut{Items: []dutyCoverage{}, ProjectManagers: &none}, `{"items":[],"blocking_gaps":0,"project_managers":[]}`},
		{"chi può", whoCanOut{Perm: "p", Roles: []string{}, Holders: []string{"A"}, More: 2, Grantors: []string{}}, `{"perm":"p","roles":[],"holders":["A"],"more":2,"grantors":[]}`},
		{"chi concede", grantorsOut{Names: []string{"A"}}, `{"names":["A"]}`},
		{"registro senza regole", mandateAudit{Note: "n"}, `{"note":"n"}`},
	} {
		b, err := json.Marshal(c.v)
		if err != nil || string(b) != c.want {
			t.Errorf("%s: %s %v", c.name, b, err)
		}
	}
	r := rbac.Rules{}
	b, _ := json.Marshal(mandateAudit{Note: "n", Before: &r, After: &r})
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil || m["before"] == nil || m["after"] == nil {
		t.Errorf("before e after devono esserci per le regole: %s", b)
	}
}
