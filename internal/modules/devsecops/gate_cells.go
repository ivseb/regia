package devsecops

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Da dove il pannello del gate prende la versione (e il change) da valutare.
const (
	CellPlanned      = "planned"       // il prossimo rilascio pianificato per l'applicazione nell'ambiente
	CellDeployed     = "deployed"      // l'ultimo deploy riuscito nell'ambiente
	CellLastDecision = "last_decision" // l'ultima domanda della pipeline
	CellChange       = "change"        // il pannello del change: le versioni collegate al change
	CellNone         = "none"          // non si sa: serve indicare versione e change
)

// cellSeed è una domanda da valutare per il pannello: che cosa, dove, e da dove lo si è saputo.
type cellSeed struct {
	appID      string
	env        string
	version    string
	change     string
	request    string
	source     string
	plannedFor string
}

func (c cellSeed) input() GateInput {
	return GateInput{Application: c.appID, Environment: c.env, Version: c.version, Change: c.change, Request: c.request, Prova: true}
}

// deployedChange è il change dell'ultimo deploy della versione nell'ambiente (anche attraverso il rilascio
// della pipeline): la simulazione lo usa quando nessuno dichiara il change.
func deployedChange(ctx context.Context, tx pgx.Tx, appID string, svcIDs []string, version, env string) (string, error) {
	if version == "" {
		return "", nil
	}
	var number string
	err := tx.QueryRow(ctx, `select coalesce(c.number, (select c2.number from release_changes rc
				join changes c2 on c2.tenant_id = rc.tenant_id and c2.id = rc.change_id where rc.release_id = d.release_id limit 1), '')
		from application_deployments_live d
		join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		left join changes c on c.tenant_id = d.tenant_id and c.id = d.change_id
		where lower(d.version) = lower($1) and lower(e.name) = lower($2)
		  and (d.application_element_id::text = $3 or d.service_id::text = any($4))
		order by (d.change_id is null), d.started_at desc limit 1`, version, env, appID, svcIDs).Scan(&number)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return number, err
}

// appSeed dice che cosa valutare per l'applicazione in un ambiente: il prossimo rilascio pianificato, altrimenti la
// versione in esercizio con il suo change, altrimenti l'ultima domanda della pipeline. Senza niente di tutto
// questo la fonte è CellNone: il pannello chiede versione e change invece di rispondere «bloccato».
func appSeed(ctx context.Context, tx pgx.Tx, appID, env string) (cellSeed, error) {
	c := cellSeed{appID: appID, env: env, source: CellNone}
	err := tx.QueryRow(ctx, `select p.version, coalesce(ch.number, ''), coalesce(to_char(p.planned_for, 'YYYY-MM-DD'), '')
		from release_plans p
		left join application_release_services sv on sv.tenant_id = p.tenant_id and sv.id = p.service_id
		left join changes ch on ch.tenant_id = p.tenant_id and ch.id = p.change_id
		where p.status = 'planned' and (p.service_id is null or sv.id is not null) and (p.application_id::text = $1 or sv.application_element_id::text = $1)
		  and (p.environment is null or lower(p.environment) = lower($2))
		order by p.planned_for nulls last, p.created_at limit 1`, appID, env).Scan(&c.version, &c.change, &c.plannedFor)
	if err == nil {
		c.source = CellPlanned
		return c, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	err = tx.QueryRow(ctx, `select d.version, coalesce(c.number, (select c2.number from release_changes rc
				join changes c2 on c2.tenant_id = rc.tenant_id and c2.id = rc.change_id where rc.release_id = d.release_id limit 1), '')
		from application_deployments_live d
		join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		left join changes c on c.tenant_id = d.tenant_id and c.id = d.change_id
		where d.application_element_id::text = $1 and lower(e.name) = lower($2) and d.status = 'succeeded'
		order by d.started_at desc limit 1`, appID, env).Scan(&c.version, &c.change)
	if err == nil {
		c.source = CellDeployed
		return c, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	var reqKey string
	err = tx.QueryRow(ctx, `select coalesce(r.ref, ''), coalesce(d.version, ''), coalesce(d.change_number, '') from gate_decisions d
		left join elements r on r.tenant_id = d.tenant_id and r.id = d.request_element_id
		where d.application_element_id::text = $1 and lower(d.environment) = lower($2) and (d.version is not null or d.change_number is not null or d.request_element_id is not null)
		order by d.created_at desc limit 1`, appID, env).Scan(&reqKey, &c.version, &c.change)
	if err == nil {
		c.request, c.source = reqKey, CellLastDecision
		return c, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	return c, nil
}

// changeSeeds sono le versioni collegate a un change, per ambiente: i rilasci pianificati con quel change e i
// deploy fatti con quel change (anche quelli del rilascio della pipeline). envs: gli ambienti da mostrare, per i
// piani senza ambiente. Al massimo max domande.
func changeSeeds(ctx context.Context, tx pgx.Tx, changeID, number string, envs []string, max int) ([]cellSeed, bool, error) {
	rows, err := tx.Query(ctx, `select app, env, version, source, planned from (
			select coalesce(p.application_id, sv.application_element_id)::text as app, coalesce(lower(p.environment), '') as env, p.version as version,
			       'planned' as source, coalesce(to_char(p.planned_for, 'YYYY-MM-DD'), '') as planned, 1 as ord
			from release_plans p left join application_release_services sv on sv.tenant_id = p.tenant_id and sv.id = p.service_id
			where p.status = 'planned' and (p.service_id is null or sv.id is not null) and p.change_id::text = $1
			union all
			select d.application_element_id::text, lower(e.name), d.version, 'deployed', '', 2
			from application_deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
			where d.change_id::text = $1
			union all
			select sv.application_element_id::text, lower(e.name), r.version, 'deployed', '', 3
			from release_changes rc join releases r on r.tenant_id = rc.tenant_id and r.id = rc.release_id
			join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
			join environments e on e.tenant_id = r.tenant_id and e.id = r.environment_id
			where rc.change_id::text = $1
		) x where app is not null order by ord, env, version, app, planned limit 61`, changeID)
	if err != nil {
		return nil, false, err
	}
	type row struct{ app, env, version, source, planned string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.app, &x.env, &x.version, &x.source, &x.planned)
		return x, err
	})
	if err != nil {
		return nil, false, err
	}
	out := []cellSeed{}
	partial := len(list) > 60
	if partial {
		list = list[:60]
	}
	seen := map[[3]string]bool{}
	add := func(x row, env string) {
		k := [3]string{x.app, env, x.version}
		if seen[k] {
			return
		}
		if len(out) >= max {
			partial = true
			return
		}
		seen[k] = true
		out = append(out, cellSeed{appID: x.app, env: env, version: x.version, change: number, source: x.source, plannedFor: x.planned})
	}
	for _, x := range list {
		if x.env != "" || len(envs) == 0 {
			// Una destinazione esplicita resta collegata anche se la relativa regola viene rimossa.
			add(x, x.env)
			continue
		}
		for _, e := range envs { // un piano senza ambiente vale per tutti quelli con regole
			add(x, e)
			if partial && len(out) >= max {
				break
			}
		}
	}
	return out, partial, nil
}

// overrideAbility dice se per quell'esito si può chiedere un override e a chi, come per le decisioni: il pulsante
// a chi può chiederlo davvero (RequestOverride vuole element.write), agli altri i responsabili dell'applicazione.
type overrideAbility struct {
	possible bool
	can      bool
	by       *[]string
	maxHours int
	pending  bool
}

func (s *Service) abilityOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, policies []GatePolicy, appID string, o *GateOutcome) (overrideAbility, error) {
	var a overrideAbility
	pol := policyFor(policies, o.Environment)
	if pol == nil || !pol.OverrideEnabled || o.RawResult != "fail" || o.Result != "fail" {
		return a, nil
	}
	if err := tx.QueryRow(ctx, `select exists (select 1 from gate_overrides where application_element_id::text = $1 and environment = $2 and status = 'pending')`,
		appID, o.Environment).Scan(&a.pending); err != nil {
		return a, err
	}
	if a.pending {
		return a, nil
	}
	a.possible = true
	a.can = actor.Has("element.write")
	if a.can {
		a.maxHours = pol.OverrideHours
		return a, nil
	}
	_, names, err := engine.RoleHolders(ctx, tx, appID, []string{"application_owner"})
	if err != nil {
		return a, err
	}
	if names == nil {
		names = []string{}
	}
	a.by = &names
	return a, nil
}
