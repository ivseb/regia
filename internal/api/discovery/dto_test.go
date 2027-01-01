package discovery

import (
	"encoding/json"
	"testing"

	dsc "regia/internal/modules/discovery"
)

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestIndexResponseJSON(t *testing.T) {
	if got, want := jsonOf(t, indexResponse{Items: []dsc.Head{}, Create: true}), `{"items":[],"create":true}`; got != want {
		t.Fatalf("elenco: %s", got)
	}
}

func TestEditResultJSON(t *testing.T) {
	if got, want := jsonOf(t, editResult{ID: "a"}), `{"id":"a"}`; got != want {
		t.Fatalf("semplice: %s", got)
	}
	var none []string
	if got, want := jsonOf(t, editResult{ID: "a", Requests: &none}), `{"id":"a","requests":null}`; got != want {
		t.Fatalf("pubblicazione senza richieste: %s", got)
	}
	project := "p"
	if got, want := jsonOf(t, editResult{ID: "a", Project: &project}), `{"id":"a","project":"p"}`; got != want {
		t.Fatalf("trasferimento: %s", got)
	}
	if got, want := jsonOf(t, editResult{ID: "d", Duplicate: true}), `{"id":"d","duplicate":true}`; got != want {
		t.Fatalf("duplicato: %s", got)
	}
}

func TestDiscoveryActionResponsesJSON(t *testing.T) {
	for _, c := range []struct {
		value any
		want  string
	}{
		{startResponse{ID: "a"}, `{"id":"a"}`},
		{actionResponse{OK: true}, `{"ok":true}`},
		{uploadResponse{ID: "f"}, `{"id":"f"}`},
		{uploadResponse{ID: "f", Duplicate: true}, `{"id":"f","duplicate":true}`},
	} {
		if got := jsonOf(t, c.value); got != c.want {
			t.Errorf("%T: got %s, want %s", c.value, got, c.want)
		}
	}
}

func TestAuditPayloadsJSON(t *testing.T) {
	until := ""
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"vuoto", editAudit{}, `{}`},
		{"fonte", editAudit{Entry: "e", Version: 2}, `{"entry":"e","version":2}`},
		{"invito", editAudit{Access: "edit", Assignment: "x", Holder: &holderAudit{Member: "m"}, Reason: "r"},
			`{"access":"edit","assignment":"x","holder":{"member":"m","group":"","unit":""},"reason":"r"}`},
		{"incarico nuovo", assignmentAudit{DiscoveryID: "d", Reason: "r", RoleID: "ro", Until: &until, Origin: "manual", MemberID: "m"},
			`{"discovery_id":"d","reason":"r","role_id":"ro","until":"","origin":"manual","member_id":"m","group_id":"","holder_unit_id":""}`},
		{"revoca di tutti", assignmentAudit{DiscoveryID: "d", Reason: "r"},
			`{"discovery_id":"d","reason":"r","member_id":"","group_id":"","holder_unit_id":""}`},
		{"file letti", repositoryFilesAudit{}, `{"files":0}`},
		{"commit", repositoryCommitAudit{Commit: "c"}, `{"commit":"c"}`},
		{"assistente", assistantAudit{Tokens: 3, Sources: 1}, `{"tokens":3,"sources":1}`},
		{"modifica di chi amministra", overrideAudit{Reason: "r"}, `{"reason":"r"}`},
		{"cronologia", historyResponse{Records: []dsc.Record{}, Sources: []dsc.Source{}, Topics: []dsc.TopicVersion{}}, `{"records":[],"sources":[],"topics":[]}`},
	}
	for _, c := range cases {
		if got := jsonOf(t, c.v); got != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}

func TestViewResponseKeys(t *testing.T) {
	var out map[string]json.RawMessage
	if err := json.Unmarshal([]byte(jsonOf(t, viewResponse{})), &out); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"production", "space", "people", "sources", "records", "links", "ai", "ai_reason",
		"configure", "repositories", "demand", "projects", "knowledge", "architecture", "repository", "readings", "assistant", "lookups", "picture", "document",
		"topics", "leads", "materials", "decisions", "needs", "replies"} {
		if _, ok := out[key]; !ok {
			t.Errorf("manca la chiave %s", key)
		}
	}
	if len(out) != 26 {
		t.Errorf("chiavi: %d, attese 26", len(out))
	}
}
