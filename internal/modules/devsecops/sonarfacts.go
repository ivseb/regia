package devsecops

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
)

// Qualità del codice dal connettore Sonar in sola lettura (connectors/sonar): l'ultima lettura
// del quality gate e delle metriche dei progetti Sonar associati all'applicazione, nella
// tabella code_quality. Diventa fatti per le condizioni (per esempio «sonar_gate_superato: sì»
// in un gate o in una regola) e la regola «Qualità del codice» del gate di rilascio
// (gate_quality.go). Contano solo i progetti confermati, non scomparsi, di integrazioni attive.

// qualityRow è la lettura di un progetto Sonar dell'applicazione.
type qualityRow struct {
	key, name, gate, url                 string
	conditions                           []qualityCond
	bugs, vulns, hotspots, smells, lines *int
	coverage, dup                        *float64
	security                             string
	analysis                             *time.Time
}

type qualityCond struct {
	Metric     string `json:"metric"`
	Status     string `json:"status"`
	Comparator string `json:"comparator"`
	Threshold  string `json:"threshold"`
	Actual     string `json:"actual"`
}

func appQuality(ctx context.Context, tx pgx.Tx, appID string) ([]qualityRow, error) {
	rows, err := tx.Query(ctx, `
		select q.project_key, r.name, q.gate_status, q.url, q.conditions, q.bugs, q.vulnerabilities, q.hotspots, q.code_smells, q.lines_of_code,
		  q.coverage::float8, q.duplications::float8, coalesce(q.security_rating, ''), q.analysis_at
		from code_quality q
		join connector_repositories r on r.tenant_id = q.tenant_id and r.id = q.repository_id
		join integrations i on i.tenant_id = q.tenant_id and i.id = q.integration_id and i.active
		where r.application_element_id = $1 and r.mapping_status = 'confirmed' and r.missing_since is null
		order by lower(r.name), q.project_key`, appID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (qualityRow, error) {
		var q qualityRow
		var conds []byte
		err := r.Scan(&q.key, &q.name, &q.gate, &q.url, &conds, &q.bugs, &q.vulns, &q.hotspots, &q.smells, &q.lines,
			&q.coverage, &q.dup, &q.security, &q.analysis)
		_ = json.Unmarshal(conds, &q.conditions)
		return q, err
	})
}

func (s *Service) registerSonarFacts(eng *engine.Service) {
	eng.Facts(architecture.AppType, s.sonarFacts)
	eng.DescribeFacts(architecture.AppType,
		engine.FactInfo{Key: "sonar_progetti", Name: "Progetti Sonar letti dell'applicazione", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "sonar_gate_superato", Name: "Quality gate Sonar superato da tutti i progetti dell'applicazione", Kind: "bool", Values: []string{"sì", "no"}},
		engine.FactInfo{Key: "sonar_gate_falliti", Name: "Progetti Sonar con il quality gate non superato", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "sonar_bug", Name: "Bug segnalati da Sonar", Kind: "number", Example: "3"},
		engine.FactInfo{Key: "sonar_vulnerabilita", Name: "Vulnerabilità segnalate da Sonar (analisi del codice)", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "sonar_hotspot_da_rivedere", Name: "Security hotspot di Sonar da rivedere", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "sonar_code_smell", Name: "Code smell segnalati da Sonar", Kind: "number", Example: "120"},
		engine.FactInfo{Key: "sonar_copertura", Name: "Copertura dei test secondo Sonar, la più bassa tra i progetti (%)", Kind: "number", Example: "80"},
		engine.FactInfo{Key: "sonar_duplicazioni", Name: "Righe duplicate secondo Sonar, la quota più alta tra i progetti (%)", Kind: "number", Example: "3"},
		engine.FactInfo{Key: "sonar_rating_sicurezza", Name: "Rating di sicurezza di Sonar, il peggiore tra i progetti", Kind: "text", Values: []string{"A", "B", "C", "D", "E"}, Example: "A"},
		engine.FactInfo{Key: "sonar_analisi_giorni", Name: "Giorni dall'analisi Sonar più vecchia tra i progetti", Kind: "number", Example: "1"},
	)
}

// sonarFacts: senza progetti Sonar letti c'è solo sonar_progetti = 0 (gli altri fatti non
// esistono, e una condizione su di essi non è vera).
func (s *Service) sonarFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	list, err := appQuality(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	f.Set("sonar_progetti", len(list))
	if len(list) == 0 {
		return nil
	}
	failed, passed := 0, true
	sum := func(get func(q qualityRow) *int) *int {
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
	var cov, dup *float64
	worst := ""
	var oldest *time.Time
	missing := false
	for _, q := range list {
		if q.gate == "error" {
			failed++
		}
		if q.gate != "ok" && q.gate != "warn" {
			passed = false
		}
		if q.coverage != nil && (cov == nil || *q.coverage < *cov) {
			cov = q.coverage
		}
		if q.dup != nil && (dup == nil || *q.dup > *dup) {
			dup = q.dup
		}
		if q.security > worst {
			worst = q.security
		}
		if q.analysis == nil {
			missing = true
		} else if oldest == nil || q.analysis.Before(*oldest) {
			oldest = q.analysis
		}
	}
	f.Set("sonar_gate_superato", passed)
	f.Set("sonar_gate_falliti", failed)
	f.Set("sonar_bug", intFact(sum(func(q qualityRow) *int { return q.bugs })))
	f.Set("sonar_vulnerabilita", intFact(sum(func(q qualityRow) *int { return q.vulns })))
	f.Set("sonar_hotspot_da_rivedere", intFact(sum(func(q qualityRow) *int { return q.hotspots })))
	f.Set("sonar_code_smell", intFact(sum(func(q qualityRow) *int { return q.smells })))
	f.Set("sonar_copertura", cov)
	f.Set("sonar_duplicazioni", dup)
	if worst != "" {
		f.Set("sonar_rating_sicurezza", worst)
	}
	if oldest != nil && !missing {
		f.Set("sonar_analisi_giorni", int(s.now().Sub(*oldest).Hours()/24))
	}
	return nil
}

func intFact(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

// text spiega una condizione del quality gate: «new_coverage 62.5 (minimo 80)».
func (c qualityCond) text() string {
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
