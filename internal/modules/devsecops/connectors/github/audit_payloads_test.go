package github

import (
	"encoding/json"
	"testing"
	"time"

	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
)

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Il registro conserva queste chiavi: il JSON deve restare quello che scriveva la mappa di prima.
func TestGithubConfigAuditKeepsKeys(t *testing.T) {
	c := Config{BaseURL: "https://api.example.test", AuthMode: "app", AppID: "7", IntervalMinutes: 30}
	got := jsonOf(t, auditConfig(c, secrets{WebhookSecret: "x"}))
	want := `{"base_url":"https://api.example.test","owners":null,"auth_mode":"app","app_id":"7","installation_id":"","interval_minutes":30,` +
		`"profile_id":"","private_network":false,"webhook":true,"ca":false,"actions_app_id":"","actions_installation_id":""}`
	if got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
	p := auditConfig(c, secrets{})
	on, off := true, false
	p.Active, p.SecretsChanged = &on, &off
	var m map[string]any
	if err := json.Unmarshal([]byte(jsonOf(t, p)), &m); err != nil {
		t.Fatal(err)
	}
	if m["active"] != true || m["secrets_changed"] != false {
		t.Fatalf("active e secrets_changed devono comparire anche quando valgono false o true: %v", m)
	}
	if _, ok := m["manifest"]; ok {
		t.Fatal("manifest compare solo alla creazione dal manifest")
	}
}

func TestRepositoryMapAuditNullApplication(t *testing.T) {
	got := jsonOf(t, repositoryMapAudit{Repository: "a/b", Status: "ignored", Service: "b"})
	want := `{"repository":"a/b","status":"ignored","service":"b","application":null,"role":"","reason":""}`
	if got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}

// Una pull request senza versione della politica né classe resta con null; i file illeggibili danno la lista vuota.
func TestAdoptionOfNullsAndEmptyFiles(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	p := adoptionOf(githubsql.AdoptionByIDRow{ID: "1", Repository: "a/b", PrNumber: 7, State: "open", Files: []byte("non json"), CreatedAt: at})
	got := jsonOf(t, p)
	want := `{"id":"1","application_id":null,"integration_id":null,"repository":"a/b","base_branch":"","branch":"","number":7,"url":"","title":"","state":"open",` +
		`"policy_version":null,"class":null,"files":[],"last_error":null,"created_at":"2026-01-02T03:04:05Z","synced_at":null,"closed_at":null}`
	if got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}
