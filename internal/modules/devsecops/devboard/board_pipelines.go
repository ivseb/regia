package devboard

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/internal/devboardsql"
)

// Pipeline è l'ultima esecuzione su un ramo. Le fasi sono quelle che la pipeline racconta, con i suoi nomi.
type Pipeline struct {
	State  string          `json:"state"` // none | queued | running | passed | failed
	Stages []PipelineStage `json:"stages"`
	// Step e Total: a che fase è, o quale si è fermata. Zero se è riuscita o non si sa.
	Step  int        `json:"step"`
	Total int        `json:"total"`
	Stage string     `json:"stage"`
	At    *time.Time `json:"at"`
	URL   string     `json:"url"`
}

// PipelineStage è una fase: passed, failed, running, not_run.
type PipelineStage struct {
	Name    string `json:"name"`
	Outcome string `json:"outcome"`
	URL     string `json:"url,omitempty"`
}

// pipelineOf riassume i controlli di un'esecuzione: una riga per fase, nell'ordine in cui arrivano.
func pipelineOf(state string, checks []contract.CheckResult, at time.Time, url string) Pipeline {
	p := Pipeline{State: state, Stages: []PipelineStage{}, At: &at, URL: url}
	rank := map[string]int{"not_run": 0, "passed": 1, "running": 2, "failed": 3}
	pos := map[string]int{}
	for _, c := range checks {
		name := c.Stage
		if name == "" {
			name = c.Name
		}
		out := c.Outcome
		if out == "skipped" || out == "failed" && state == PipelinePassed { // un avviso non ferma la pipeline
			out = "passed"
		}
		if _, ok := rank[out]; !ok {
			out = "not_run"
		}
		i, ok := pos[name]
		if !ok {
			pos[name] = len(p.Stages)
			p.Stages = append(p.Stages, PipelineStage{Name: name, Outcome: out, URL: c.URL})
			continue
		}
		if rank[out] > rank[p.Stages[i].Outcome] || p.Stages[i].Outcome == "passed" && out == "not_run" && state == PipelineRunning {
			p.Stages[i].Outcome, p.Stages[i].URL = out, c.URL
		}
	}
	p.Total = len(p.Stages)
	want := map[string]string{PipelineFailed: "failed", PipelineRunning: "running"}[state]
	for i, st := range p.Stages {
		if st.Outcome == want && want != "" {
			p.Step, p.Stage = i+1, st.Name
			break
		}
	}
	if state == PipelineRunning && p.Step == 0 { // la fase in corso è la prima non ancora conclusa
		for i, st := range p.Stages {
			if st.Outcome == "not_run" {
				p.Step, p.Stage = i+1, st.Name
				p.Stages[i].Outcome = "running"
				break
			}
		}
	}
	return p
}

// boardPipelines assegna a ogni ramo l'ultima esecuzione: le esecuzioni diverse sullo stesso commit si sommano.
func (s *Service) boardPipelines(ctx context.Context, tx pgx.Tx, by map[string]*BoardService, ids []string) error {
	q := devboardsql.New(tx)
	last, err := q.BoardLastRuns(ctx, ids)
	if err != nil {
		return err
	}
	runs := map[string]Pipeline{}
	for _, r := range last {
		var groups [][]contract.CheckResult
		_ = json.Unmarshal(r.Checks, &groups)
		by[r.ServiceID].anyRun = true
		state := PipelinePassed
		if r.Failed {
			state = PipelineFailed
		}
		runs[r.ServiceID+"|"+r.Ref] = pipelineOf(state, slices.Concat(groups...), r.At.UTC(), r.Url)
	}
	active, err := q.BoardActiveRuns(ctx, devboardsql.BoardActiveRunsParams{Services: ids, Since: s.NowUTC().Add(-activeRunHours * time.Hour)})
	if err != nil {
		return err
	}
	for _, r := range active {
		by[r.ServiceID].anyRun = true
		if old, ok := runs[r.ServiceID+"|"+r.Ref]; ok && old.At.After(r.At) {
			continue
		}
		runs[r.ServiceID+"|"+r.Ref] = pipelineOf(r.Status, boardChecks(r.Checks), r.At.UTC(), r.Url)
	}
	for _, b := range by {
		for i := range b.Branches {
			if p, ok := runs[b.ID+"|"+b.Branches[i].Ref]; ok {
				b.Branches[i].Pipeline = p
			}
		}
	}
	return nil
}
