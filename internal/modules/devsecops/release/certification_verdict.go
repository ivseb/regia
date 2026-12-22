package release

import (
	"strings"

	"regia/internal/modules/devsecops/plan"
)

// Verdetto della certificazione: in testa al documento, prima delle sezioni, dice se i dati
// raccolti hanno rilievi. La certificazione si genera comunque (è una fotografia, non un
// cancello), ma chi la legge non deve scoprire a pagina due che un test è fallito.

// Esiti del verdetto.
const (
	VerdictClean      = "clean"      // nessun rilievo nei dati raccolti
	VerdictFindings   = "findings"   // ci sono rilievi
	VerdictIncomplete = "incomplete" // nessun rilievo, ma mancano dati (per esempio nessun test)
)

// CertVerdict è il verdetto: l'esito e i rilievi, i più gravi prima.
type CertVerdict struct {
	Outcome  string        `json:"outcome"`
	Findings []CertFinding `json:"findings"`
	Missing  []string      `json:"missing"` // tests | security
}

// CertFinding è un rilievo: di che tipo e quanti.
type CertFinding struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// certVerdict legge i dati della certificazione e ne ricava il verdetto.
func certVerdict(d *CertData) *CertVerdict {
	v := &CertVerdict{Findings: []CertFinding{}, Missing: []string{}}
	add := func(kind string, n int) {
		if n > 0 {
			v.Findings = append(v.Findings, CertFinding{Kind: kind, Count: n})
		}
	}
	// Test: i numeri se ci sono, altrimenti gli esiti delle singole esecuzioni.
	failed, failedRuns := d.TestTotals.Failed, 0
	for _, t := range d.Tests {
		if t.Outcome == "failed" && t.Failed == nil {
			failedRuns++
		}
	}
	add("tests_failed", failed+failedRuns)
	if d.Defects != nil {
		add("defects_critical", d.Defects.BySeverity["critical"])
		add("defects_high", d.Defects.BySeverity["high"])
	}
	// Bug e incidenti del rilascio ancora aperti.
	open := 0
	for _, it := range d.Items {
		if plan.NoteGroup(it.Type) == plan.NoteFix && it.StateCategory != "done" && it.StateCategory != "cancelled" {
			open++
		}
	}
	add("open_bugs", open)
	crit, scanned := 0, false
	for _, s := range d.Security {
		if s.CVEs != nil {
			scanned = true
			crit += s.CVEs.Critical
		}
	}
	add("cves_critical", crit)
	gateFail, overridden := 0, 0
	for _, g := range d.Gate {
		switch {
		case g.Overridden:
			overridden++
		case g.Outcome == "fail":
			gateFail++
		}
	}
	add("gate_failed", gateFail)
	add("gate_overridden", overridden)
	sonar := 0
	for _, c := range d.Sonar {
		if c.Outcome == "failed" {
			sonar++
		}
	}
	add("sonar_failed", sonar)
	add("tests_not_run", d.TestTotals.Blocked+d.TestTotals.NotRun)
	// Fascicolo del change: verifiche dopo il rilascio con esito negativo e condizioni del CAB ancora aperte.
	if f := d.ChangeFile; f != nil {
		ko, openConds := 0, 0
		for _, c := range f.Verifications {
			if c.Outcome == "ko" {
				ko++
			}
		}
		for _, c := range f.Conditions {
			if c.Status == "open" {
				openConds++
			}
		}
		add("change_checks_ko", ko)
		add("change_conditions_open", openConds)
	}

	// Le prove storiche si conservano, distinguendo la consegna che coprono.
	pending, different := false, false
	for _, test := range d.Tests {
		if test.Outcome == "not_run" || (test.Blocked != nil && *test.Blocked > 0) || (test.NotRun != nil && *test.NotRun > 0) {
			pending = true
		}
		if test.Origin != "native" || len(d.Releases) == 0 {
			continue
		}
		covered := false
		for _, r := range d.Releases {
			if test.ApplicationID != "" && r.ApplicationID != nil && test.ApplicationID == *r.ApplicationID && test.Version != "" && strings.EqualFold(test.Version, r.Version) {
				covered = true
				break
			}
		}
		if !covered {
			different = true
		}
	}
	if pending {
		v.Missing = append(v.Missing, "incomplete_runs")
	}
	if different {
		v.Missing = append(v.Missing, "test_scope")
	}
	if len(d.Tests) == 0 {
		v.Missing = append(v.Missing, "tests")
	}
	if len(d.Releases) > 0 && !scanned {
		v.Missing = append(v.Missing, "security")
	}
	switch {
	case len(v.Findings) > 0:
		v.Outcome = VerdictFindings
	case len(v.Missing) > 0:
		v.Outcome = VerdictIncomplete
	default:
		v.Outcome = VerdictClean
	}
	return v
}
