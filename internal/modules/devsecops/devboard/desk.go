package devboard

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/rbac"
)

// Le statistiche precedono i filtri di lavoro e la paginazione. Il catalogo
// viene sempre limitato ai permessi e ai filtri di portafoglio del chiamante.
func deskScope(fl MatrixFilter, a engine.Actor, args *[]any) string {
	return `select sv.id,sv.name,ae.ref,ae.title,t.name team,sv.repository,a.supports_critical_function critical_function,
 a.criticality,sv.application_element_id app ` + EnvServiceFrom + ` where (sv.application_element_id is null or ae.id is not null) and ` +
		EnvServiceScope(fl.Team, fl.Application, fl.Origin, fl.Mine, a.MemberID, fl.Q, args)
}

// readDesk esegue una query testuale: il perimetro (deskScope) si compone a runtime con envServiceScope.
func readDesk(ctx context.Context, tx pgx.Tx, q string, args []any) (json.RawMessage, error) {
	var raw []byte
	if err := tx.QueryRow(ctx, q, args...).Scan(&raw); err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// PipelineDesk restituisce, già in JSON, il quadro dei controlli della pipeline: per ogni servizio
// l'ultimo esito, l'ultimo rilascio in produzione e le statistiche degli ultimi 30 giorni, filtrabile
// per stato. Con service indicato restituisce invece i check run di quel servizio, a pagine di 20.
// Un esito più vecchio di 8 giorni è «stale». Richiede il permesso di lettura.
func (s *Service) PipelineDesk(ctx context.Context, tx pgx.Tx, a engine.Actor, fl MatrixFilter, status, service string, offset int) (json.RawMessage, error) {
	if !a.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	args := []any{status, max(0, offset), service, s.NowUTC()}
	scope := deskScope(fl, a, &args)
	if service != "" {
		return readDesk(ctx, tx, `with fleet as (`+scope+`),
   runs as (select r.id,r.commit,r.at,r.verdict,r.url,r.checks,r.duration_ms,r.ref,r.run_id
    from check_runs r join fleet f on f.id=r.service_id where f.id::text=$3 and $1::text is not null and $4::timestamptz is not null),
   page as(select * from runs order by at desc,id desc limit 20 offset $2)
   select jsonb_build_object('total',(select count(*) from runs),'items',coalesce(jsonb_agg(page order by at desc,id desc),'[]')) from page`, args)
	}
	return readDesk(ctx, tx, `with fleet as (`+scope+`), recent as(
 select c.service_id,c.commit,c.ref,c.verdict,c.at,c.duration_ms,lead(c.at) over w as next_at,lead(c.verdict) over w as next_verdict from check_runs c join fleet f on f.id=c.service_id
 where c.at between $4::timestamptz-interval '30 days' and $4 window w as(partition by c.service_id,c.ref order by c.at,c.id)
 ), totals as (
 select service_id,count(*) runs,count(*) filter(where verdict='failed') failed,round(avg(duration_ms)) duration_ms,
 round(avg(extract(epoch from next_at-at)) filter(where verdict='failed' and next_verdict='passed')) recovery_seconds
 from recent group by service_id
 ), repeated as (
 select service_id,count(*) retries from (select service_id,commit,ref from recent group by service_id,commit,ref
 having bool_or(verdict='passed') and bool_or(verdict='failed')) x group by service_id
 ), report as (
 select f.*,coalesce(z.runs,0) runs,coalesce(z.failed,0) failed,z.duration_ms,z.recovery_seconds,coalesce(rr.retries,0) retries,
 x.at,x.url,x.commit,x.ref branch,coalesce(x.checks,'[]') checks,
 case when x.at is null then 'missing' when x.at > $4 then 'future' when x.at < $4-interval '8 days' then 'stale' else x.verdict end status,
 rel.version,rel.environment,rel.started_at
 from fleet f left join totals z on z.service_id=f.id left join repeated rr on rr.service_id=f.id
 left join lateral (
  select * from (
  (select at,commit,ref,checks,url,verdict from check_runs where service_id=f.id order by at desc,received_at desc,id desc limit 1)
  union all (select at,commit,ref,checks,url,status from check_runs_active where service_id=f.id order by at desc,id desc limit 1)
  ) u order by at desc limit 1) x on true
 left join lateral (select d.version,e.name environment,d.started_at from deployments_live d join environments e on e.id=d.environment_id
 where d.service_id=f.id and d.status='succeeded' and e.is_production and not e.ignored and not e.temporary order by d.started_at desc limit 1) rel on true
 where $3::text=''
 ), filt as(select * from report where $1='' or status=$1 or ($1='unknown' and status in('missing','stale','future')) or ($1='active' and status in ('running','queued'))),
 page as(select * from filt order by (status='failed') desc,(status in('missing','stale','future')) desc, lower(name),id limit 25 offset $2)
 select jsonb_build_object('total',(select count(*) from filt),'fleet',count(*),
 'failed',count(*) filter(where status='failed'),'unknown',count(*) filter(where status in ('missing','stale','future')),
 'active',count(*) filter(where status in ('running','queued')),'passed',count(*) filter(where status='passed'),
 'items',coalesce((select jsonb_agg(page) from page),'[]')) from report`, args)
}

// Confronto tra ultimo deploy confermato e ultimo report per ciascun
// analizzatore. Una stessa segnalazione trovata da due fonti conta una volta
// per installazione. Una deroga non rimuove il rischio dal portafoglio.
func (s *Service) ExposureDesk(ctx context.Context, tx pgx.Tx, a engine.Actor, fl MatrixFilter, status string, offset int) (json.RawMessage, error) {
	if !a.Has(rbac.VulnRead) {
		return nil, engine.ErrForbidden
	}
	args := []any{status, max(offset, 0), s.NowUTC(), a.Has(rbac.ProviderRead)}
	scope := deskScope(fl, a, &args)
	return readDesk(ctx, tx, `with fleet as (`+scope+`),
 prod as (`+vulns.EnvRunningSQL("d.status='succeeded' and e.is_production and d.service_id in (select id from fleet)")+`),
 reports as (select p.*,r.id rid,r.scanned_at,coalesce(r.digest<>'' and inst.digest<>'' and lower(r.digest)<>lower(inst.digest),false) mismatch from prod p
 left join lateral (select digest from deployments where service_id=p.service_id and environment_id=p.environment_id and started_at=p.started_at and version=p.version and status='succeeded' order by id desc limit 1) inst on true
 left join lateral
 (select distinct on(scanner) id,scanned_at,digest from vuln_reports where service_id=p.service_id and lower(version)=lower(p.version)
 order by scanner,scanned_at desc,received_at desc,id desc) r on true),
 coverage as (select service_id,environment_id,min(scanned_at) oldest,
 bool_or(mismatch or rid is null or scanned_at<$3::timestamptz-interval '8 days' or scanned_at>$3) unknown from reports group by 1,2),
 risks as (
 select distinct on (f.id,p.service_id,p.environment_id) f.id,f.cve,f.package,f.kev,f.epss,f.stage,f.severity,f.due_at,
 coalesce(f.stage='exception' and x.status='approved' and x.until >= $3::date,false) accepted,
 x.until,sv.name,sv.team,sv.ref,sv.title,sv.critical_function,sv.criticality,p.service_id,p.environment_id,p.name environment,p.version,
 i.exposure,m.display_name owner,coalesce(f.due_at<$3 and f.stage in ('open','taken','in_progress'),false) overdue
 from reports p join fleet sv on sv.id=p.service_id join vuln_report_findings l on l.report_id=p.rid
 join findings f on f.id=l.finding_id and f.service_id=p.service_id
 left join vuln_exceptions x on x.id=f.exception_id left join members m on m.id=f.assignee_id
 left join installations i on i.service_id=p.service_id and i.environment_id=p.environment_id and i.retired_at is null
 where not p.mismatch and f.stage not in ('false_positive','not_affected') and f.category='vulnerability'
 ), filt as (select * from risks where $1='' or ($1='accepted' and accepted) or ($1='open' and not accepted) or ($1='kev' and kev) or ($1='overdue' and overdue) or ($1='internet' and exposure='internet')),
 page as (select * from filt order by kev desc nulls last,accepted,(exposure='internet') desc nulls last,critical_function desc nulls last,
 overdue desc,(severity='critical') desc,epss desc nulls last,due_at,id,environment_id limit 25 offset $2),
 partners as (select distinct sp.id,sp.name,f.id service_id from fleet f cross join lateral app_suppliers(f.app) sp where $4),
 cards as (select p.id,p.name,count(distinct c.service_id) services,count(distinct (c.environment_id,p.service_id)) filter(where c.unknown) unknown,
 count(r.id) issues,count(r.id) filter(where r.accepted) accepted,count(r.id) filter(where r.overdue) overdue,count(r.id) filter(where r.kev) kev
 from partners p join coverage c using(service_id) left join risks r on r.service_id=p.service_id and r.environment_id=c.environment_id group by p.id,p.name)
 select jsonb_build_object('total',(select count(*) from filt),'installs',(select count(*) from coverage),'unverified',(select count(*) from coverage where unknown),
 'open',count(*) filter(where not accepted),'accepted',count(*) filter(where accepted),'kev',count(*) filter(where kev),
 'overdue',count(*) filter(where overdue),'internet',count(*) filter(where exposure='internet'),
 'items',coalesce((select jsonb_agg(page) from page),'[]'),'suppliers',coalesce((select jsonb_agg(cards order by overdue desc,issues desc,name) from cards),'[]')) from risks`, args)
}

// Consegne fuori piano dichiarate e intervallo dal primo errore al successivo
// deploy riuscito per servizio e ambiente. Un gruppo di tentativi falliti è
// un solo episodio. Gli episodi aperti restano visibili fuori dalla media.
func (s *Service) DeliveryDesk(ctx context.Context, tx pgx.Tx, a engine.Actor, fl MatrixFilter) (json.RawMessage, error) {
	if !a.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	args := []any{s.NowUTC()}
	scope := deskScope(fl, a, &args)
	return readDesk(ctx, tx, `with fleet as (`+scope+`),
 events as(select d.service_id,d.environment_id,d.status,d.started_at,v.rework_for,
 count(*) filter(where d.status='succeeded') over(partition by d.service_id,d.environment_id order by d.started_at,d.id rows between unbounded preceding and 1 preceding) batch
 from deployments_live d join deployments v on v.id=d.id join environments e on d.environment_id=e.id join fleet f on f.id=d.service_id
 where e.is_production and not e.ignored and not e.temporary and d.status in('failed','succeeded') and d.started_at between $1::timestamptz-interval '90 days' and $1),
 episodes as(select min(started_at) filter(where status='failed') first_failure,max(started_at) filter(where status='succeeded') restored
 from events group by service_id,environment_id,batch)
 select jsonb_build_object('successful',(select count(*) from events where status='succeeded'),'reworked',(select count(*) from events where status='succeeded' and rework_for is not null),
 'episodes',count(*),'pending',count(*) filter(where restored is null),'recovery_seconds',round(avg(extract(epoch from restored-first_failure))))
 from episodes where first_failure is not null`, args)
}
