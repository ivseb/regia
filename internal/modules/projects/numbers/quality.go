package numbers

import (
	"context"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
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
func qualityScope(p *core.Plan) (apps, epics map[string]bool) {
	apps, epics = map[string]bool{}, map[string]bool{}
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != core.TypeWorkPackage || it.StateCategory == "cancelled" {
			continue
		}
		if it.ApplicationID != nil {
			apps[*it.ApplicationID] = true
		}
		for _, id := range it.EpicIDs {
			epics[id] = true
		}
	}
	return apps, epics
}

// attachQuality calcola il semaforo di qualità di ogni piano: vulnerabilità e difetti si leggono una volta per tutti.
func attachQuality(ctx context.Context, tx pgx.Tx, plans []*core.Plan, out map[string]*Numbers) error {
	allApps, allEpics := map[string]bool{}, map[string]bool{}
	for _, p := range plans {
		apps, epics := qualityScope(p)
		maps.Copy(allApps, apps)
		maps.Copy(allEpics, epics)
	}
	// Stesse regole del cruscotto e degli indicatori: stadi aperti, senza eccezioni, falsi positivi e
	// servizi archiviati.
	open, err := devsecops.OpenVulnerabilitiesOf(ctx, tx, []string{"critical", "high"}, slices.Collect(maps.Keys(allApps)))
	if err != nil {
		return err
	}
	var defects []projectsql.BlockingDefectsRow
	var most int
	if len(allEpics) > 0 {
		if defects, err = projectsql.New(tx).BlockingDefects(ctx, slices.Collect(maps.Keys(allEpics))); err != nil {
			return err
		}
		if most, err = QualityThreshold(ctx, tx); err != nil {
			return err
		}
	}
	for _, p := range plans {
		n := out[p.Project.ID]
		n.Quality, n.QualityReasons = qualityOf(p, open, defects, most)
	}
	return nil
}

// qualityOf è il semaforo di qualità di un piano, con le vulnerabilità aperte per applicazione e i difetti bloccanti
// già letti; oltre most difetti il progetto è rosso.
func qualityOf(p *core.Plan, open map[string]map[string]int, defects []projectsql.BlockingDefectsRow, most int) (string, []string) {
	apps, epics := qualityScope(p)
	if len(apps) == 0 && len(epics) == 0 {
		return "none", []string{}
	}
	var critical, high, blockers int
	for id := range apps {
		critical += open[id]["critical"]
		high += open[id]["high"]
	}
	for _, d := range defects {
		if epics[d.ParentID] || epics[d.GrandparentID] {
			blockers++
		}
	}
	reasons := []string{}
	if critical > 0 {
		reasons = append(reasons, QualityCriticalVulns)
	}
	if blockers > most {
		reasons = append(reasons, QualityBlockingDefects)
	}
	if high > 0 {
		reasons = append(reasons, QualityHighVulns)
	}
	level := "green"
	switch {
	case critical > 0 || blockers > most:
		level = "red"
	case high > 0:
		level = "amber"
	}
	return level, reasons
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
