package projects

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/work"
)

// Semaforo di qualità dei progetti (C15, ondata 5), accanto a tempi, budget e perimetro.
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

// qualityOf calcola il semaforo di qualità del progetto del piano.
func (s *Service) qualityOf(ctx context.Context, tx pgx.Tx, p *Plan) (string, []string, error) {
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
			return "none", nil, err
		}
		epics = append(epics, ids...)
	}
	if len(apps) == 0 && len(epics) == 0 {
		return "none", []string{}, nil
	}
	reasons := []string{}
	var crit, high int
	if len(apps) > 0 {
		ids := make([]string, 0, len(apps))
		for id := range apps {
			ids = append(ids, id)
		}
		// Stesse regole del cruscotto e degli indicatori: stadi aperti, senza eccezioni, falsi positivi e
		// servizi archiviati.
		now := time.Now()
		c, err := devsecops.OpenVulnerabilityStatsOf(ctx, tx, []string{"critical"}, ids, now)
		if err != nil {
			return "none", nil, err
		}
		h, err := devsecops.OpenVulnerabilityStatsOf(ctx, tx, []string{"high"}, ids, now)
		if err != nil {
			return "none", nil, err
		}
		crit, high = c.Count, h.Count
	}
	var blockers, max int
	if len(epics) > 0 {
		if err := tx.QueryRow(ctx, `select count(*)::int from elements e
			join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'bug'
			left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
			left join options po on po.tenant_id = e.tenant_id and po.id::text = e.fields->>'priorita'
			where e.deleted_at is null and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
			  and test_defect_severity(po.name) = 'critical'
			  and (e.parent_id::text = any($1) or e.parent_id in (select c.id from elements c where c.parent_id::text = any($1)))`, epics).Scan(&blockers); err != nil {
			return "none", nil, err
		}
		if err := tx.QueryRow(ctx, `select coalesce((select quality_blockers_max from project_settings), 0)`).Scan(&max); err != nil {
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
	var n int
	err := tx.QueryRow(ctx, `select coalesce((select quality_blockers_max from project_settings), 0)`).Scan(&n)
	return n, err
}

// SetQualityThreshold cambia la soglia (solo chi amministra).
func SetQualityThreshold(ctx context.Context, tx pgx.Tx, actor engine.Actor, max int) error {
	if !actor.Has("tenant.admin") && !actor.Has("portfolio.admin") {
		return engine.ErrForbidden
	}
	if max < 0 || max > 1000 {
		return engine.InvalidCode("validation.indicatori.threshold_range", "quality_blockers_max", "la soglia va da 0 a 1000")
	}
	_, err := tx.Exec(ctx, `insert into project_settings (tenant_id, quality_blockers_max, updated_by) values (app_tenant(), $1, nullif($2, '')::uuid)
		on conflict (tenant_id) do update set quality_blockers_max = $1, updated_at = now(), updated_by = nullif($2, '')::uuid`, max, actor.MemberID)
	return err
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
