//go:build devtools

package itest

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"regia/internal/modules/devsecops/contract"
)

// Pipeline e commit letti dal connettore GitHub: l'elenco dei workflow con gli eventi e i job
// letti dal file YAML (consegnato una volta, poi solo se cambia), il motivo quando il collegamento
// non ha il permesso «Actions», e il registro di tutti i commit, anche senza chiavi di elementi.
func TestGitHubWorkflowECommit(t *testing.T) {
	e := newGHEnv(t)
	id, _ := e.setup()
	const repo = "esempio/ordini-api"
	e.fg.AddWorkflow(repo, "CI", ".github/workflows/ci.yml", "name: CI\non:\n  push:\n  pull_request:\njobs:\n  build:\n    runs-on: x\n  test:\n    name: Prove\n    runs-on: x\n")
	e.fg.AddWorkflow(repo, "Pages", "dynamic/pages/pages-build-deployment", "")
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	e.fg.AddCommit(repo, "Sistema l'ordine di consegna\n\ncorpo", "ada", at)

	extra := func(kind string) []any {
		var out []any
		for _, c := range e.ing.takeExtra() {
			if c.kind == kind {
				out = append(out, c.obj)
			}
		}
		return out
	}
	sets := func() []contract.WorkflowSet {
		var out []contract.WorkflowSet
		for _, o := range extra("workflows") {
			if s, ok := o.(contract.WorkflowSet); ok && strings.EqualFold(s.Service.Repository, repo) {
				out = append(out, s)
			}
		}
		return out
	}

	run := e.sync(id, false)
	if run["status"] == "failed" {
		t.Fatalf("sincronizzazione: %v", run)
	}
	// takeExtra svuota: raccolgo i due tipi dalla stessa lettura.
	calls := e.ing.takeExtra()
	_ = calls
	e.sync(id, true)
	all := e.ing.takeExtra()
	var got []contract.WorkflowSet
	var logged []contract.Commit
	for _, c := range all {
		switch o := c.obj.(type) {
		case contract.WorkflowSet:
			if strings.EqualFold(o.Service.Repository, repo) {
				got = append(got, o)
			}
		case struct {
			S contract.Service
			C []contract.Commit
		}:
			if strings.EqualFold(o.S.Repository, repo) {
				logged = append(logged, o.C...)
			}
		}
	}
	if len(got) != 1 || got[0].Unreadable != "" || len(got[0].Items) != 2 {
		t.Fatalf("workflow letti con la lettura completa: %+v", got)
	}
	ci := got[0].Items[0]
	if ci.Name != "CI" || ci.Path != ".github/workflows/ci.yml" || !reflect.DeepEqual(ci.Triggers, []string{"push", "pull_request"}) || !reflect.DeepEqual(ci.Jobs, []string{"build", "Prove"}) {
		t.Fatalf("workflow CI: %+v", ci)
	}
	if pg := got[0].Items[1]; pg.Name != "Pages" || len(pg.Triggers) != 0 || len(pg.Jobs) != 0 {
		t.Fatalf("workflow dinamico: %+v", pg)
	}
	found := false
	for _, c := range logged {
		found = found || (c.Message == "Sistema l'ordine di consegna\n\ncorpo" && c.Author == "ada")
	}
	if !found {
		t.Fatalf("registro dei commit senza chiave: %+v", logged)
	}

	// Elenco invariato: non si consegna di nuovo; cambiato (un nuovo workflow): sì.
	e.sync(id, false)
	if s := sets(); len(s) != 0 {
		t.Fatalf("elenco invariato riconsegnato: %+v", s)
	}
	e.fg.AddWorkflow(repo, "Rilascio", ".github/workflows/release.yml", "on:\n  release:\n    types: [published]\njobs:\n  publish:\n    runs-on: x\n")
	e.sync(id, false)
	if s := sets(); len(s) != 1 || len(s[0].Items) != 3 {
		t.Fatalf("elenco cambiato: %+v", s)
	}

	// Senza il permesso «Actions»: la sincronizzazione non fallisce e il motivo si consegna una volta sola.
	e.fg.NoActions = true
	run = e.sync(id, true)
	if run["status"] == "failed" {
		t.Fatalf("la sincronizzazione non deve fallire senza il permesso Actions: %v", run)
	}
	s := sets()
	if len(s) != 1 || s[0].Unreadable != contract.WorkflowsForbidden || len(s[0].Items) != 0 {
		t.Fatalf("workflow non leggibili: %+v", s)
	}
	e.sync(id, false)
	if s := sets(); len(s) != 0 {
		t.Fatalf("motivo riconsegnato: %+v", s)
	}

	// Il contesto dell'applicazione mostra il repository collegato con la sua descrizione e il ramo.
	app := e.repos(id)[repo]["application"].(map[string]any)["key"].(string)
	cx := e.admin.do("GET", "/api/v1/devsecops/elements/"+app+"/context", nil, http.StatusOK)
	rs, _ := cx["repositories"].([]any)
	if len(rs) != 1 {
		t.Fatalf("contesto, repository: %v", cx)
	}
	r0, _ := rs[0].(map[string]any)
	if r0["full_name"] != repo || r0["provider"] != "github" || r0["default_branch"] == "" || r0["url"] == "" {
		t.Fatalf("contesto, repository: %v", r0)
	}
}
