package devsecops

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/deadlines"
)

// Fatti per le condizioni dei processi (es. "production_critical_cves: 0" in un gate, o una
// regola che apre un rischio se "runtime_out_of_support: sì").

func (s *Service) appFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	// Metriche DORA dell'applicazione (dora_store.go).
	if err := s.doraFacts(ctx, tx, el.ID, f); err != nil {
		return err
	}
	// Tappe dei piani di rimedio in vigore scadute e non fatte (vulnplan.go).
	var late int
	if err := tx.QueryRow(ctx, `select count(*) from vuln_remediation_steps st join vuln_exceptions x on x.tenant_id = st.tenant_id and x.id = st.exception_id
		where x.application_id = $1 and x.status = 'approved' and not st.done and st.due < $2`, el.ID, s.today()).Scan(&late); err != nil {
		return err
	}
	f.Set("late_steps", late)
	denied, err := deadlines.RatificationDenied(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	f.Set("ratification_denied", denied)
	rows, err := tx.Query(ctx, "select id::text, first_seen_at is not null from application_release_services where archived_at is null and application_element_id = $1", el.ID)
	if err != nil {
		return err
	}
	var ids []string
	off := 0
	var id string
	var on bool
	if _, err := pgx.ForEachRow(rows, []any{&id, &on}, func() error {
		ids = append(ids, id)
		if !on {
			off++
		}
		return nil
	}); err != nil {
		return err
	}
	f.Set("services", len(ids))
	f.Set("services_outside_pipeline", off)
	if len(ids) == 0 {
		return nil
	}
	now := s.now()
	states, err := statesAt(ctx, tx, ids, now.Add(time.Minute), true)
	if err != nil {
		return err
	}
	crit, high := 0, 0
	var last *time.Time
	var verSvc, verVer []string
	for sid, st := range states {
		if st.CVE != nil {
			crit += st.CVE.Critical
			high += st.CVE.High
		}
		if st.LastProdRelease != nil && (last == nil || st.LastProdRelease.After(*last)) {
			last = st.LastProdRelease
		}
		if st.ProdVersion != "" {
			verSvc, verVer = append(verSvc, sid), append(verVer, st.ProdVersion)
		}
	}
	f.Set("production_critical_cves", crit)
	f.Set("production_high_cves", high)
	if last != nil {
		f.Set("last_release_days", int(now.Sub(*last).Hours()/24))
	}
	settings, err := loadSettings(ctx, tx)
	if err != nil {
		return err
	}
	rts, err := runtimes(ctx, tx, verSvc, verVer, settings, now)
	if err != nil {
		return err
	}
	if len(rts) > 0 {
		unsupported := false
		for _, list := range rts {
			for _, r := range list {
				unsupported = unsupported || r.Unsupported
			}
		}
		f.Set("runtime_out_of_support", unsupported)
	}
	return nil
}

func (s *Service) requestFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	var total, prod int
	var last *time.Time
	var changes, services []string
	err := tx.QueryRow(ctx, `select count(distinct r.id), count(distinct r.id) filter (where exists (select 1 from release_arrivals ra
			join environments e on e.tenant_id = ra.tenant_id and e.id = ra.environment_id and e.is_production where ra.release_id = r.id)), max(r.released_at),
		coalesce(array_agg(distinct c.number) filter (where c.number is not null), '{}'),
		coalesce(array_agg(distinct sv.name) filter (where sv.name is not null), '{}')
		from changes c
		left join release_changes rc on rc.tenant_id = c.tenant_id and rc.change_id = c.id
		left join releases r on r.tenant_id = rc.tenant_id and r.id = rc.release_id and r.service_id in (select id from application_release_services)
		left join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
		where c.request_element_id = $1`, el.ID).Scan(&total, &prod, &last, &changes, &services)
	if err != nil {
		return err
	}
	f.Set("releases", total)
	f.Set("production_releases", prod)
	f.Set("released", prod > 0)
	f.Set("last_release", last)
	f.Set("change", toAny(changes)...)
	f.Set("released_services", toAny(services)...)
	return nil
}

func toAny(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}
