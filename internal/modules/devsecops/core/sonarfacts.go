package core

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/internal/coresql"
)

// Qualità del codice dal connettore Sonar in sola lettura (connectors/sonar): l'ultima lettura
// del quality gate e delle metriche dei progetti Sonar associati all'applicazione, nella
// tabella code_quality. Diventa fatti per le condizioni (per esempio «sonar_gate_passed: sì»
// in un gate o in una regola) e la regola «Qualità del codice» del gate di rilascio
// (gate_quality.go). Contano solo i progetti confermati, non scomparsi, di integrazioni attive.

// qualityRow è la lettura di un progetto Sonar dell'applicazione.
type qualityRow struct {
	key, Name, Gate, URL                 string
	Conditions                           []qualityCond
	bugs, vulns, hotspots, smells, lines *int
	coverage, dup                        *float64
	security                             string
	Analysis                             *time.Time
}

type qualityCond struct {
	Metric     string `json:"metric"`
	Status     string `json:"status"`
	Comparator string `json:"comparator"`
	Threshold  string `json:"threshold"`
	Actual     string `json:"actual"`
}

// AppQuality dà l'ultima lettura Sonar dei progetti dell'applicazione (quality gate e metriche);
// l'elenco è vuoto se nessun progetto confermato di un'integrazione attiva è associato.
func AppQuality(ctx context.Context, tx pgx.Tx, appID string) ([]qualityRow, error) {
	rows, err := coresql.New(tx).ApplicationCodeQuality(ctx, &appID)
	if err != nil {
		return nil, err
	}
	out := make([]qualityRow, len(rows))
	for i, r := range rows {
		q := qualityRow{key: r.ProjectKey, Name: r.Name, Gate: r.GateStatus, URL: r.Url, bugs: r.Bugs, vulns: r.Vulnerabilities, hotspots: r.Hotspots,
			smells: r.CodeSmells, lines: r.LinesOfCode, coverage: r.Coverage, dup: r.Duplications, security: r.SecurityRating, Analysis: r.AnalysisAt}
		_ = json.Unmarshal(r.Conditions, &q.Conditions)
		out[i] = q
	}
	return out, nil
}

// RegisterSonarFacts registra nel motore i fatti sonar_* dell'applicazione e il loro
// catalogo descrittivo, così condizioni di gate e regole possono usarli.
func (s *Service) RegisterSonarFacts(eng *engine.Service) {
	eng.Facts(architecture.AppType, s.sonarFacts, "sonar_projects", "sonar_gate_passed", "sonar_gates_failed", "sonar_bug", "sonar_vulnerabilities",
		"sonar_hotspots_to_review", "sonar_code_smell", "sonar_coverage", "sonar_duplications", "sonar_security_rating", "sonar_analysis_days")
	eng.DescribeFacts(architecture.AppType,
		engine.FactInfo{Key: "sonar_projects", Name: "Progetti Sonar letti dell'applicazione", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "sonar_gate_passed", Name: "Quality gate Sonar superato da tutti i progetti dell'applicazione", Kind: "bool", Values: []string{"sì", "no"}},
		engine.FactInfo{Key: "sonar_gates_failed", Name: "Progetti Sonar con il quality gate non superato", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "sonar_bug", Name: "Bug segnalati da Sonar", Kind: "number", Example: "3"},
		engine.FactInfo{Key: "sonar_vulnerabilities", Name: "Vulnerabilità segnalate da Sonar (analisi del codice)", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "sonar_hotspots_to_review", Name: "Security hotspot di Sonar da rivedere", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "sonar_code_smell", Name: "Code smell segnalati da Sonar", Kind: "number", Example: "120"},
		engine.FactInfo{Key: "sonar_coverage", Name: "Copertura dei test secondo Sonar, la più bassa tra i progetti (%)", Kind: "number", Example: "80"},
		engine.FactInfo{Key: "sonar_duplications", Name: "Righe duplicate secondo Sonar, la quota più alta tra i progetti (%)", Kind: "number", Example: "3"},
		engine.FactInfo{Key: "sonar_security_rating", Name: "Rating di sicurezza di Sonar, il peggiore tra i progetti", Kind: "text", Values: []string{"A", "B", "C", "D", "E"}, Example: "A"},
		engine.FactInfo{Key: "sonar_analysis_days", Name: "Giorni dall'analisi Sonar più vecchia tra i progetti", Kind: "number", Example: "1"},
	)
}

// sonarFacts: senza progetti Sonar letti c'è solo sonar_projects = 0 (gli altri fatti non
// esistono, e una condizione su di essi non è vera).
func (s *Service) sonarFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	list, err := AppQuality(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	f.Set("sonar_projects", len(list))
	if len(list) == 0 {
		return nil
	}
	agg := aggregateQuality(list)
	f.Set("sonar_gate_passed", agg.passed)
	f.Set("sonar_gates_failed", agg.failed)
	f.Set("sonar_bug", intFact(sumQuality(list, func(q qualityRow) *int { return q.bugs })))
	f.Set("sonar_vulnerabilities", intFact(sumQuality(list, func(q qualityRow) *int { return q.vulns })))
	f.Set("sonar_hotspots_to_review", intFact(sumQuality(list, func(q qualityRow) *int { return q.hotspots })))
	f.Set("sonar_code_smell", intFact(sumQuality(list, func(q qualityRow) *int { return q.smells })))
	f.Set("sonar_coverage", agg.cov)
	f.Set("sonar_duplications", agg.dup)
	if agg.worst != "" {
		f.Set("sonar_security_rating", agg.worst)
	}
	if agg.oldest != nil && !agg.missing {
		f.Set("sonar_analysis_days", int(s.NowUTC().Sub(*agg.oldest).Hours()/24))
	}
	return nil
}

// qualityAggregate raccoglie i valori peggiori tra i progetti Sonar dell'applicazione.
type qualityAggregate struct {
	failed  int
	passed  bool
	cov     *float64
	dup     *float64
	worst   string
	oldest  *time.Time
	missing bool
}

func aggregateQuality(list []qualityRow) qualityAggregate {
	a := qualityAggregate{passed: true}
	for _, q := range list {
		if q.Gate == "error" {
			a.failed++
		}
		if q.Gate != "ok" && q.Gate != "warn" {
			a.passed = false
		}
		if q.coverage != nil && (a.cov == nil || *q.coverage < *a.cov) {
			a.cov = q.coverage
		}
		if q.dup != nil && (a.dup == nil || *q.dup > *a.dup) {
			a.dup = q.dup
		}
		if q.security > a.worst {
			a.worst = q.security
		}
		if q.Analysis == nil {
			a.missing = true
		} else if a.oldest == nil || q.Analysis.Before(*a.oldest) {
			a.oldest = q.Analysis
		}
	}
	return a
}

func sumQuality(list []qualityRow, get func(q qualityRow) *int) *int {
	var tot *int
	for _, q := range list {
		if v := get(q); v != nil {
			n := *v
			if tot != nil {
				n += *tot
			}
			tot = &n
		}
	}
	return tot
}

func intFact(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

// Text spiega una condizione del quality gate: «new_coverage 62.5 (minimo 80)».
func (c qualityCond) Text() string {
	switch strings.ToUpper(c.Comparator) {
	case "LT":
		return fmt.Sprintf("%s %s (minimo %s)", c.Metric, c.Actual, c.Threshold)
	case "GT":
		return fmt.Sprintf("%s %s (massimo %s)", c.Metric, c.Actual, c.Threshold)
	}
	if c.Threshold != "" {
		return fmt.Sprintf("%s %s (soglia %s)", c.Metric, c.Actual, c.Threshold)
	}
	return c.Metric + " " + c.Actual
}
