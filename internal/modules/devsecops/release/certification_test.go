package release

import (
	"testing"

	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
)

func TestTestRunOf(t *testing.T) {
	n := func(p *int) int {
		if p == nil {
			return -1
		}
		return *p
	}
	cases := []struct {
		summary                           string
		executed, passed, failed, skipped int
	}{
		{"120 passed, 2 skipped", 122, 120, -1, 2},
		{"Tests: 50, 48 passati, 2 falliti", 50, 48, 2, -1},
		{"tutto verde", -1, -1, -1, -1},
	}
	for _, c := range cases {
		r := testRunOf("pipeline", vulns.ReleaseView{Service: "s", Version: "1"}, contract.CheckResult{Name: "test", Outcome: "passed", Summary: c.summary})
		if n(r.Executed) != c.executed || n(r.Passed) != c.passed || n(r.Failed) != c.failed || n(r.Skipped) != c.skipped {
			t.Errorf("%q: %d/%d/%d/%d", c.summary, n(r.Executed), n(r.Passed), n(r.Failed), n(r.Skipped))
		}
	}
	for name, want := range map[string]bool{"test": true, "unit-tests": true, "e2e": true, "lint": false, "sonar": false, "integration-test": true} {
		if isTestCheck(name) != want {
			t.Errorf("isTestCheck(%q) = %v", name, !want)
		}
	}
	if !isSonarCheck("sonarqube") || isSonarCheck("semgrep") {
		t.Error("isSonarCheck")
	}
}

func TestNoteGroup(t *testing.T) {
	for k, want := range map[string]string{"story": plan.NoteNew, "bug": plan.NoteFix, "incident": plan.NoteFix, "task": plan.NoteOther, "epic": plan.NoteNew} {
		if plan.NoteGroup(k) != want {
			t.Errorf("noteGroup(%q) = %q", k, plan.NoteGroup(k))
		}
	}
}

// Il verdetto: un test fallito e un bug aperto sono rilievi; senza test i dati sono incompleti.
func TestCertVerdict(t *testing.T) {
	one := 1
	d := &CertData{
		Tests:      []TestRun{{Outcome: "failed", Failed: &one}},
		TestTotals: TestTotals{Failed: 1, Counted: true},
		Items:      []plan.ReleaseItem{{Type: "bug", StateCategory: "doing"}, {Type: "bug", StateCategory: "done"}, {Type: "story", StateCategory: "doing"}},
		Gate:       []CertGate{{Outcome: "fail", Overridden: true}},
	}
	v := certVerdict(d)
	got := map[string]int{}
	for _, f := range v.Findings {
		got[f.Kind] = f.Count
	}
	if v.Outcome != VerdictFindings || got["tests_failed"] != 1 || got["open_bugs"] != 1 || got["gate_overridden"] != 1 || got["gate_failed"] != 0 {
		t.Fatalf("verdetto con rilievi: %+v", v)
	}
	if v := certVerdict(&CertData{Releases: []vulns.ReleaseView{{}}}); v.Outcome != VerdictIncomplete || len(v.Missing) != 2 {
		t.Fatalf("verdetto senza dati: %+v", v)
	}
	passed := "passed"
	clean := &CertData{Tests: []TestRun{{Outcome: passed}}}
	if v := certVerdict(clean); v.Outcome != VerdictClean {
		t.Fatalf("verdetto pulito: %+v", v)
	}
}

func TestCertVerdictScope(t *testing.T) {
	app := "crm"
	data := &CertData{Tests: []TestRun{{ApplicationID: app, Origin: "native", Version: "2.4.0", Outcome: "passed"}}, Releases: []vulns.ReleaseView{{ApplicationID: &app, Version: "2.4.1"}}}
	if v := certVerdict(data); v.Missing[0] != "test_scope" {
		t.Fatalf("versioni diverse: %v", v)
	}
	data.Tests[0].Version = "2.4.1"
	data.Tests[0].Outcome = "not_run"
	if v := certVerdict(data); v.Missing[0] != "incomplete_runs" || len(v.Missing) != 2 {
		t.Fatalf("esiti incompleti: %v", v)
	}
	for _, x := range []struct {
		counts testCounts
		want   int
	}{{testCounts{passed: 3, blocked: 1}, 3}, {testCounts{passed: 3, notCompleted: 1}, 3}, {testCounts{passed: 3, failed: 1}, 4}, {testCounts{na: 4}, 0}} {
		if got := x.counts.executed(); got != x.want {
			t.Fatal(got)
		}
	}
}
