package devboard

import (
	"testing"
	"time"
)

func TestWhoseTurnItIs(t *testing.T) {
	pr := func(state, pipeline string, a *Attention) DevBranch {
		return DevBranch{Kind: "pull_request", State: state, Pipeline: Pipeline{State: pipeline}, Attention: a}
	}
	failed := &Attention{Code: "failed"}
	for _, c := range []struct {
		name   string
		branch DevBranch
		loose  bool // dal servizio non è mai arrivato un controllo
		want   string
	}{
		{name: "main fails", branch: DevBranch{Default: true, Pipeline: Pipeline{State: PipelineFailed}, Attention: failed}, want: TurnBroken},
		{name: "main never scanned", branch: DevBranch{Default: true, Attention: &Attention{Code: "never_scanned"}}, want: ""},
		{name: "proposal passed today", branch: pr("open", PipelinePassed, nil), want: TurnReview},
		{name: "draft passed", branch: pr("draft", PipelinePassed, nil), want: TurnGoing},
		{name: "proposal fails", branch: pr("open", PipelineFailed, failed), want: TurnFix},
		{name: "proposal brings vulnerabilities", branch: pr("open", PipelinePassed, &Attention{Code: "new_vulns"}), want: TurnFix},
		{name: "work in progress fails", branch: DevBranch{Kind: "branch", State: "open", Pipeline: Pipeline{State: PipelineFailed}, Attention: failed}, want: TurnGoing},
		{name: "environment branch fails", branch: DevBranch{Kind: "branch", State: "open", Lasting: true, Attention: failed}, want: TurnFix},
		{name: "pipeline never started", branch: pr("open", PipelineNone, &Attention{Code: "never_ran"}), want: TurnFix},
		{name: "no pipeline at all", branch: pr("open", PipelineNone, &Attention{Code: "never_ran"}), loose: true, want: TurnGoing},
		{name: "hotfix never merged", branch: DevBranch{Kind: "branch", State: "open", Attention: &Attention{Code: "hotfix"}}, want: TurnFix},
		{name: "lasting and fine", branch: DevBranch{Kind: "branch", State: "open", Lasting: true}, want: ""},
	} {
		if got := turnOf(&c.branch, !c.loose); got != c.want {
			t.Errorf("%s: %q, atteso %q", c.name, got, c.want)
		}
	}
}

func TestMainFailsSinceTheFirstFailureInARow(t *testing.T) {
	day := func(n int) time.Time { return time.Date(2026, 3, n, 9, 0, 0, 0, time.UTC) }
	b := &BoardService{
		Branches: []boardBranch{{Ref: "main", Default: true, State: "open"}},
		Results:  []Result{{At: day(9), Failed: true}, {At: day(7), Failed: true}, {At: day(5)}, {At: day(3), Failed: true}},
	}
	if since, atLeast := b.FailingSince(); since == nil || !since.Equal(day(7)) || atLeast {
		t.Errorf("rotto dal 7: %v %v", since, atLeast)
	}
	at := day(9)
	main := b.defaultBranch()
	main.Pipeline = Pipeline{State: PipelineFailed, At: &at}
	if a := b.attention(main, BranchDiff{}, day(10)); a == nil || a.Days != 3 {
		t.Errorf("i giorni si contano dal primo fallimento, non dall'ultimo tentativo: %+v", a)
	}
	b.Results = nil
	for i := range resultsRead {
		b.Results = append(b.Results, Result{At: day(20 - i), Failed: true})
	}
	if since, atLeast := b.FailingSince(); !atLeast || !since.Equal(day(20-resultsRead+1)) {
		t.Errorf("gli esiti letti sono tutti falliti: era già rotto prima. %v %v", since, atLeast)
	}
	b.Results = []Result{{At: day(9)}, {At: day(7), Failed: true}}
	if since, _ := b.FailingSince(); since != nil {
		t.Errorf("l'ultimo è passato: %v", since)
	}
}
