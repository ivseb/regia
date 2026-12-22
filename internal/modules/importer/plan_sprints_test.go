package importer

import "testing"

// Gli sprint si riordinano per nome naturale: ogni elemento deve restare sul suo sprint anche
// quando l'ordine d'arrivo è diverso da quello finale.
func TestRenumberSprintsKeepsEachIssueOnItsSprint(t *testing.T) {
	arrival := []string{"Sprint 10", "Sprint 2", "Sprint 1"}
	p := &plan{}
	for i, name := range arrival {
		p.sprints = append(p.sprints, &pSprint{name: name})
		p.issues = append(p.issues, &pIssue{sprint: i})
	}
	p.issues = append(p.issues, &pIssue{sprint: -1})
	p.renumberSprints()
	for i, want := range []string{"Sprint 1", "Sprint 2", "Sprint 10"} {
		if p.sprints[i].name != want {
			t.Fatalf("sprint %d: %s, atteso %s", i, p.sprints[i].name, want)
		}
	}
	for i, name := range arrival {
		if got := p.sprints[p.issues[i].sprint].name; got != name {
			t.Errorf("elemento %d: finito su %s, atteso %s", i, got, name)
		}
	}
	if p.issues[3].sprint != -1 {
		t.Errorf("elemento senza sprint: %d", p.issues[3].sprint)
	}
}
