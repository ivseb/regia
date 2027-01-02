package projects

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"regia/internal/modules/planning"
	"regia/internal/modules/projects"
)

// contractJSON confronta chiave per chiave, distinguendo assente, null e lista vuota.
func contractJSON(t *testing.T, name string, got any, want string) {
	t.Helper()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("%s: serializzazione: %v", name, err)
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

func contractDecode(t *testing.T, body string, dst any) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), dst); err != nil {
		t.Fatalf("decodifica di %s: %v", body, err)
	}
}

// Un campo assente, un null e un valore devono dare gli stessi risultati delle vecchie strutture
// anonime dei gestori.
func TestInputDecoding(t *testing.T) {
	var sched scheduleInput
	contractDecode(t, `{"start":"2026-01-05","end":"2026-01-09"}`, &sched)
	if sched.Cascade != nil || sched.Start != "2026-01-05" {
		t.Errorf("cascade assente deve restare nil: %+v", sched)
	}
	sched = scheduleInput{}
	contractDecode(t, `{"cascade":null}`, &sched)
	if sched.Cascade != nil {
		t.Error("cascade null deve restare nil")
	}
	sched = scheduleInput{}
	contractDecode(t, `{"cascade":false}`, &sched)
	if sched.Cascade == nil || *sched.Cascade {
		t.Error("cascade false deve essere un puntatore a false")
	}

	var auto autoPlanInput
	contractDecode(t, `{"replan":true,"from":"2026-02-01"}`, &auto)
	if !auto.Replan || auto.From != "2026-02-01" {
		t.Errorf("autoPlanInput: %+v", auto)
	}
	auto = autoPlanInput{}
	contractDecode(t, `{"replan":null,"from":null}`, &auto)
	if auto.Replan || auto.From != "" {
		t.Errorf("null su valori semplici lascia il valore zero: %+v", auto)
	}

	var invite inviteInput
	contractDecode(t, `{"email":"a@b.test","display_name":"Ada"}`, &invite)
	if invite.Email != "a@b.test" || invite.Name != "Ada" {
		t.Errorf("inviteInput: %+v", invite)
	}

	var deps dependenciesInput
	contractDecode(t, `{"depends_on":[{"ref":"WP-1","kind":"ss","lag":2},{"ref":"WP-2"}]}`, &deps)
	if !reflect.DeepEqual(deps.Deps, []projects.DepInput{{Ref: "WP-1", Kind: "ss", Lag: 2}, {Ref: "WP-2"}}) {
		t.Errorf("dependenciesInput: %+v", deps)
	}
	deps = dependenciesInput{}
	contractDecode(t, `{}`, &deps)
	if deps.Deps != nil {
		t.Error("depends_on assente deve restare nil")
	}
}

func TestInputDecodingKeys(t *testing.T) {
	cases := []struct {
		name string
		dst  any
		body string
		want any
	}{
		{"scenario", &scenarioInput{}, `{"scenario":{"from":"2026-01-01","move":"x","days":3},"confirm":"si"}`,
			&scenarioInput{Scenario: projects.ScenarioInput{From: "2026-01-01", Move: "x", Days: 3}, Confirm: "si"}},
		{"suggestion", &suggestionInput{}, `{"goal":"g","consent":true}`, &suggestionInput{Goal: "g", Consent: true}},
		{"attach", &attachInput{}, `{"request":"REQ-1"}`, &attachInput{Request: "REQ-1"}},
		{"note", &noteInput{}, `{"note":"n"}`, &noteInput{Note: "n"}},
		{"submit", &submitInput{}, `{"reason":"r"}`, &submitInput{Reason: "r"}},
		{"program", &programInput{}, `{"program":"PRG-1"}`, &programInput{Program: "PRG-1"}},
		{"deadline", &deadlineInput{}, `{"deadline":"2026-03-31"}`, &deadlineInput{Deadline: "2026-03-31"}},
		{"space", &spaceInput{}, `{"space":"DOC"}`, &spaceInput{Space: "DOC"}},
		{"epic", &epicInput{}, `{"epic":"EP-1"}`, &epicInput{Epic: "EP-1"}},
		// Chiave assente o null: valore vuoto, come con le strutture anonime (es. programma vuoto = toglie).
		{"program absent", &programInput{}, `{}`, &programInput{}},
		{"note null", &noteInput{}, `{"note":null}`, &noteInput{}},
	}
	for _, c := range cases {
		contractDecode(t, c.body, c.dst)
		if !reflect.DeepEqual(c.dst, c.want) {
			t.Errorf("%s: ottenuto %+v, atteso %+v", c.name, c.dst, c.want)
		}
	}
}

func TestItemsOutEncoding(t *testing.T) {
	// Le liste di risposta erano mappe {"items": ...}: nessuna lista diventa [] da sola, la nil resta null.
	contractJSON(t, "items", itemList([]string{"a", "b"}), `{"items":["a","b"]}`)
	contractJSON(t, "empty", itemList([]string{}), `{"items":[]}`)
	contractJSON(t, "nil", itemList[string](nil), `{"items":null}`)
	contractJSON(t, "page", projectPage{Items: []projects.Summary{}, More: true, Total: 30}, `{"items":[],"more":true,"total":30}`)
	contractJSON(t, "page nil", projectPage{}, `{"items":null,"more":false,"total":0}`)
}

func TestSmallOutputsEncoding(t *testing.T) {
	contractJSON(t, "schedule", scheduleOut{Changes: []planning.Change{{ID: "i", Key: "WP-1", Start: "2026-01-05", End: "2026-01-06", Cause: "auto"}}},
		`{"changes":[{"id":"i","key":"WP-1","start":"2026-01-05","end":"2026-01-06","cause":"auto"}]}`)
	contractJSON(t, "schedule nil", scheduleOut{}, `{"changes":null}`)
	contractJSON(t, "request project absent", projects.RequestProjects{Projects: []projects.RequestProjectRef{}, Approved: true},
		`{"project":null,"projects":[],"approved":true,"cancelled":false,"can_create":false,"can_add":false}`)
	ref := projects.RequestProjectRef{Ref: projects.Ref{ID: "p", Key: "P-1", Title: "T"}, Cancelled: true}
	contractJSON(t, "request project", projects.RequestProjects{Project: &ref, Projects: []projects.RequestProjectRef{ref}, Cancelled: true},
		`{"project":{"id":"p","key":"P-1","title":"T","cancelled":true},"projects":[{"id":"p","key":"P-1","title":"T","cancelled":true}],"approved":false,"cancelled":true,"can_create":false,"can_add":false}`)
	contractJSON(t, "program none", programOut{}, `{"program":null}`)
	contractJSON(t, "program", programOut{Program: &projects.Ref{ID: "g", Key: "PRG-1", Title: "Programma"}},
		`{"program":{"id":"g","key":"PRG-1","title":"Programma"}}`)
	contractJSON(t, "invitation", invitationOut{Invited: true}, `{"supplier":null,"invited":true,"emailed":false}`)
	contractJSON(t, "created", createdOut{Created: true}, `{"project":null,"created":true}`)
}

func TestBriefOutputsEncoding(t *testing.T) {
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	contractJSON(t, "history", briefHistoryOut{Items: []briefEntry{{Revision: 2, When: when, Who: "Ada", Document: ProjectBrief{}}}, Edit: true},
		`{"items":[{"revision":2,"when":"2026-01-02T03:04:05Z","who":"Ada","document":`+emptyBriefJSON(t)+`}],"edit":true}`)
	// Senza revisioni la lista era nil nella mappa: null.
	contractJSON(t, "history empty", briefHistoryOut{}, `{"items":null,"edit":false}`)
	contractJSON(t, "event", briefEvent{Revision: 3, Kind: "import"}, `{"revision":3,"kind":"import"}`)
}

func emptyBriefJSON(t *testing.T) string {
	t.Helper()
	raw, err := json.Marshal(ProjectBrief{})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// Il contesto per il modello era una mappa con chiavi condizionali: «version», «requirements»,
// «capacity_days_per_week», «phase», «first_available_date», «days», «effects» comparivano solo
// in certi rami, mentre «due» e «items» c'erano sempre (anche null).
func TestPlanContextEncoding(t *testing.T) {
	contractJSON(t, "base", planContext{Mode: "proposal", Scope: "nuovi work package e milestone", Project: "P", Goal: "g", Summary: "s",
		FirstAvailableDate: contractPtr("2026-01-01")},
		`{"mode":"proposal","scope":"nuovi work package e milestone","project":"P","goal":"g","due":null,"summary":"s","items":null,
		"first_available_date":"2026-01-01"}`)

	version, capacity, days := 3, 2.5, 5
	requirements := []string{"r1"}
	effects := []projects.ScenarioLine{}
	end := "2026-01-09"
	contractJSON(t, "full", planContext{Mode: "delay", Scope: "x", Project: "P", Goal: "g", Due: &end, Version: &version, Summary: "s",
		Requirements: &requirements, Capacity: &capacity, Phase: "Analisi", Days: &days, Effects: &effects,
		Items: []suggestedItem{{Item: "i", Kind: "work_package", Start: &end, End: nil, Progress: 10}}},
		`{"mode":"delay","scope":"x","project":"P","goal":"g","due":"2026-01-09","version":3,"summary":"s","requirements":["r1"],
		"capacity_days_per_week":2.5,"phase":"Analisi","items":[{"item":"i","kind":"work_package","start":"2026-01-09","end":null,"progress":10}],
		"days":5,"effects":[]}`)

	// Documento senza requisiti: l'elenco era una slice nulla messa nella mappa, quindi null.
	var none []string
	contractJSON(t, "requirements null", planContext{Requirements: &none}, `{"mode":"","scope":"","project":"","goal":"","due":null,"summary":"","items":null,"requirements":null}`)
}

func contractPtr[T any](v T) *T { return &v }
