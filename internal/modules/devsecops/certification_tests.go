package devsecops

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/grc"
)

// Test del change dalle tabelle generiche dei test (migrazione 0120): test_sets con il numero
// di change, test_set_items con lo stato attuale di ogni test pianificato, test_defects con i
// change dei difetti. Le scrivono il connettore ALM in lettura (origin «alm»), la gestione dei
// test di Regia (origin «native») e la migrazione dello storico (origin «import»). Contano le
// origini dello strumento dei test scelto per l'organizzazione o per l'applicazione
// (test_origin_counts, migrazione 0127); un test set o un difetto di ALM già migrato conta solo
// nella copia migrata (test_set_superseded, test_defect_superseded, migrazione 0129).

const (
	CollectorTests = "devsecops.tests"
	SourceTests    = "tests"
)

// CertDefects sono i difetti aperti dei test del change.
type CertDefects struct {
	Open       int            `json:"open"`
	BySeverity map[string]int `json:"by_severity"` // critical, high, medium, low, unknown
	Items      []CertDefect   `json:"items"`       // al massimo 50, i più gravi prima
}

// CertDefect è un difetto aperto.
type CertDefect struct {
	Key         string `json:"key"` // id nella fonte
	Summary     string `json:"summary"`
	Severity    string `json:"severity"`
	RawSeverity string `json:"raw_severity"`
	Status      string `json:"status"`
	Project     string `json:"project"`
	URL         string `json:"url"`
}

// testCounts sono i numeri dei test pianificati, per stato attuale.
type testCounts struct {
	planned, passed, failed, blocked, notCompleted, noRun, na int
}

func (c testCounts) executed() int { return c.passed + c.failed }

func (c testCounts) outcome() string {
	switch {
	case c.failed > 0:
		return "failed"
	case c.planned == c.na || c.blocked+c.noRun+c.notCompleted > 0:
		return "not_run"
	}
	return "passed"
}

func intp(n int) *int { return &n }

// certTests legge i test set dei numeri del change, uno per riga, con i numeri per stato.
func certTests(ctx context.Context, tx pgx.Tx, numbers []string) ([]TestRun, error) {
	sets, err := releasesql.New(tx).CertTestSets(ctx, numbers)
	if err != nil {
		return nil, err
	}
	out := []TestRun{}
	for _, r := range sets {
		c := testCounts{planned: int(r.Planned), passed: int(r.Passed), failed: int(r.Failed), blocked: int(r.Blocked), notCompleted: int(r.NotCompleted), noRun: int(r.NoRun), na: int(r.Na)}
		svc := r.Application
		if svc == "" {
			svc = r.Project
		}
		ver := r.Cycle
		if ver == "" || r.Origin == "native" {
			ver = r.Release
		}
		parts := []string{}
		for _, p := range []string{r.Project, r.Release, r.Cycle, r.Folder} {
			if p != "" {
				parts = append(parts, p)
			}
		}
		t := TestRun{Origin: r.Origin, Service: svc, Version: ver, Name: r.Name, Outcome: c.outcome(), URL: r.Url, Detail: strings.Join(parts, " · "),
			Planned: intp(c.planned), Executed: intp(c.executed()), Passed: intp(c.passed), Failed: intp(c.failed), Skipped: intp(c.na),
			Blocked: intp(c.blocked), NotRun: intp(c.noRun + c.notCompleted)}
		if r.Origin == "native" {
			t.ApplicationID = r.ApplicationID
			t.CycleID = r.CycleID
			t.Acceptance = r.AcceptanceStatus
		}
		t.Summary = fmt.Sprintf("%d test: %d superati, %d falliti, %d bloccati, %d non eseguiti", c.planned, c.passed, c.failed, c.blocked, c.noRun)
		if c.notCompleted > 0 {
			t.Summary += fmt.Sprintf(", %d non completati", c.notCompleted)
		}
		out = append(out, t)
	}
	return out, nil
}

// certDefects legge i difetti aperti dei numeri del change.
func certDefects(ctx context.Context, tx pgx.Tx, numbers []string) (*CertDefects, error) {
	d := &CertDefects{BySeverity: map[string]int{"critical": 0, "high": 0, "medium": 0, "low": 0, "unknown": 0}, Items: []CertDefect{}}
	q := releasesql.New(tx)
	counts, err := q.CertDefectCounts(ctx, numbers)
	if err != nil {
		return nil, err
	}
	for _, c := range counts {
		d.BySeverity[c.Severity] += int(c.Open)
		d.Open += int(c.Open)
	}
	if d.Open == 0 {
		return d, nil
	}
	items, err := q.CertDefectItems(ctx, numbers)
	if err != nil {
		return nil, err
	}
	for _, x := range items {
		d.Items = append(d.Items, CertDefect{Key: x.ExternalID, Summary: x.Summary, Severity: x.Severity, RawSeverity: x.RawSeverity, Status: x.Status, Project: x.Project, URL: x.Url})
	}
	return d, nil
}

// certTestsEvidence registra l'evidenza GRC dell'esito dei test del change sui controlli mappati
// sulla sorgente «tests», alla generazione della certificazione. Senza mappatura o senza test,
// niente.
func (s *Service) certTestsEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, ch *CertChange, d *CertData, version int) error {
	if s.GRC == nil || !d.TestTotals.Counted {
		return nil
	}
	m, err := s.Mapped(ctx, tx, []string{SourceTests}, true)
	if err != nil || len(m[SourceTests]) == 0 {
		return err
	}
	controls := []string{}
	for _, c := range m[SourceTests] {
		controls = append(controls, c.Key)
	}
	t := d.TestTotals
	summary := fmt.Sprintf("Change %s: %d test pianificati, %d eseguiti, %d superati, %d falliti, %d bloccati, %d non eseguiti.",
		ch.Number, t.Planned, t.Executed, t.Passed, t.Failed, t.Blocked, t.NotRun)
	if d.Defects != nil {
		summary += fmt.Sprintf(" Difetti aperti: %d (critici %d, alti %d).", d.Defects.Open, d.Defects.BySeverity["critical"], d.Defects.BySeverity["high"])
	}
	origins := []string{}
	for _, r := range d.Tests {
		if !containsStr(origins, r.Origin) {
			origins = append(origins, r.Origin)
		}
	}
	summary += " Fonti: " + strings.Join(origins, ", ") + "."
	in := grc.AutoEvidence{Collector: CollectorTests, ExternalRef: fmt.Sprintf("tests:%s:%d", ch.ID, version),
		Title: fmt.Sprintf("Esito dei test del change %s (certificazione v%d)", ch.Number, version), Summary: summary,
		Controls: controls, OccurredAt: &d.At}
	if s.PublicURL != "" {
		in.URL = s.Link(certPath(ch.Number) + "?version=" + fmt.Sprint(version))
	}
	_, err = s.GRC.RecordAutomatic(ctx, tx, SysGRC(actor), in)
	var ve *engine.ValidationError
	if errors.As(err, &ve) {
		return nil
	}
	return err
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
