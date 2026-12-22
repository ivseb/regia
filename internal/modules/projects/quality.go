package projects

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/modules/work"
)

// Semaforo di qualità dei progetti, accanto a tempi, budget e perimetro.
//   - rosso: le applicazioni dei work package hanno vulnerabilità critiche aperte, oppure i difetti
//     bloccanti aperti (bug con priorità «bloccante» sotto gli epic dei work package) superano la
//     soglia del tenant (project_settings.quality_blockers_max);
//   - giallo: ci sono vulnerabilità alte aperte;
//   - verde: nessuna delle due; none: il progetto non ha applicazioni né epic da misurare.
// «Aperte» come nel cruscotto delle vulnerabilità: stadi open, taken e in_progress (le eccezioni e i falsi
// positivi non contano).

// QualityReasons: i motivi del semaforo di qualità.
const (
	QualityCriticalVulns   = "critical_vulns"
	QualityBlockingDefects = "blocking_defects"
	QualityHighVulns       = "high_vulns"
)

// qualityScope raccoglie le applicazioni e gli epic dei work package non annullati del piano.
func qualityScope(ctx context.Context, tx pgx.Tx, p *Plan) (map[string]bool, []string, error) {
	apps := map[string]bool{}
	var epics []string
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != TypeWorkPackage || it.StateCategory == "cancelled" {
			continue
		}
		if it.ApplicationID != nil {
			apps[*it.ApplicationID] = true
		}
		ids, err := work.EpicsOfWorkPackage(ctx, tx, it.ID)
		if err != nil {
			return nil, nil, err
		}
		epics = append(epics, ids...)
	}
	return apps, epics, nil
}

// openVulnerabilityCounts conta le vulnerabilità critiche e alte aperte delle applicazioni, con le stesse regole del cruscotto.
func openVulnerabilityCounts(ctx context.Context, tx pgx.Tx, apps map[string]bool) (int, int, error) {
	ids := make([]string, 0, len(apps))
	for id := range apps {
		ids = append(ids, id)
	}
	// Stesse regole del cruscotto e degli indicatori: stadi aperti, senza eccezioni, falsi positivi e
	// servizi archiviati.
	now := time.Now()
	c, err := devsecops.OpenVulnerabilityStatsOf(ctx, tx, []string{"critical"}, ids, now)
	if err != nil {
		return 0, 0, err
	}
	h, err := devsecops.OpenVulnerabilityStatsOf(ctx, tx, []string{"high"}, ids, now)
	if err != nil {
		return 0, 0, err
	}
	return c.Count, h.Count, nil
}

// qualityOf calcola il semaforo di qualità del progetto del piano.
func (s *Service) qualityOf(ctx context.Context, tx pgx.Tx, p *Plan) (string, []string, error) {
	apps, epics, err := qualityScope(ctx, tx, p)
	if err != nil {
		return "none", nil, err
	}
	if len(apps) == 0 && len(epics) == 0 {
		return "none", []string{}, nil
	}
	reasons := []string{}
	var crit, high int
	if len(apps) > 0 {
		if crit, high, err = openVulnerabilityCounts(ctx, tx, apps); err != nil {
			return "none", nil, err
		}
	}
	var blockers, max int
	if len(epics) > 0 {
		count, err := projectsql.New(tx).BlockingDefects(ctx, epics)
		if err != nil {
			return "none", nil, err
		}
		blockers = int(count)
		if max, err = QualityThreshold(ctx, tx); err != nil {
			return "none", nil, err
		}
	}
	level := "green"
	if crit > 0 {
		reasons = append(reasons, QualityCriticalVulns)
	}
	if blockers > max {
		reasons = append(reasons, QualityBlockingDefects)
	}
	if high > 0 {
		reasons = append(reasons, QualityHighVulns)
	}
	switch {
	case crit > 0 || blockers > max:
		level = "red"
	case high > 0:
		level = "amber"
	}
	return level, reasons, nil
}

// QualityThreshold è la soglia dei difetti bloccanti oltre la quale il progetto è rosso.
func QualityThreshold(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := projectsql.New(tx).QualityThreshold(ctx)
	return int(n), err
}

// SetQualityThreshold cambia la soglia (solo chi amministra).
func SetQualityThreshold(ctx context.Context, tx pgx.Tx, actor engine.Actor, max int) error {
	if !actor.Has("tenant.admin") && !actor.Has("portfolio.admin") {
		return engine.ErrForbidden
	}
	if max < 0 || max > 1000 {
		return engine.InvalidCode("validation.indicators.threshold_range", "quality_blockers_max", "la soglia va da 0 a 1000")
	}
	return projectsql.New(tx).SetQualityThreshold(ctx, projectsql.SetQualityThresholdParams{QualityBlockersMax: int32(max), Actor: actor.MemberID})
}

// OutOfTolerance elenca gli ambiti fuori tolleranza di un progetto: tempi, budget e qualità se rossi, perimetro
// se è cambiato rispetto alla baseline. Vuoto se il progetto è dentro.
func (sg Signals) OutOfTolerance() []string {
	out := []string{}
	if sg.Schedule == "red" {
		out = append(out, "schedule")
	}
	if sg.Budget == "red" {
		out = append(out, "budget")
	}
	if sg.Scope == "red" || sg.Scope == "amber" {
		out = append(out, "scope")
	}
	if sg.Quality == "red" {
		out = append(out, "quality")
	}
	return out
}
