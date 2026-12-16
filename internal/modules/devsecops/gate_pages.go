package devsecops

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// Pagina per consegna, mai per evento. Una verifica post-installazione non
// sostituisce la decisione presa prima di installare.
func (s *Service) gatePage(ctx context.Context, tx pgx.Tx, p *GatePage, size int) ([]string, error) {
	p.Offset = max(p.Offset, 0)
	var ids []string
	err := tx.QueryRow(ctx, `with live as (
 select d.application_element_id app,d.service_id svc,lower(e.name) env,lower(d.version) ver,max(d.started_at)+interval '10 minutes' as cutoff
 from deployments_live d join environments e on e.id=d.environment_id and e.tenant_id=d.tenant_id where d.status='succeeded' and d.service_id is not null
 group by grouping sets ((d.application_element_id,d.service_id,lower(e.name),lower(d.version)),(d.application_element_id,lower(e.name),lower(d.version)))
 ), ranked as (
 select d.id,d.created_at, d.outcome='fail' and not d.overridden blocked,
 row_number() over w as rn, first_value(d.id) over w as leader
 from gate_decisions d left join live l on l.app=d.application_element_id and l.svc is not distinct from d.service_id and l.env=lower(d.environment) and l.ver=lower(d.version)
 join elements a on a.id=d.application_element_id and a.deleted_at is null
 left join elements r on r.id=d.request_element_id
 where (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
 and (d.request_element_id is null or (r.id is not null and r.deleted_at is null and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id))))
 window w as (partition by d.application_element_id,d.service_id,d.environment,d.version,d.change_number,d.request_element_id,case when coalesce(d.version,'')='' then d.id end
 order by coalesce(d.created_at>l.cutoff,false),d.created_at desc,d.id desc)
 ), heads as(select * from ranked where rn=1),
 page as (select leader from heads order by blocked desc,created_at desc,id desc limit $1 offset $2)
 select count(*),count(*) filter(where blocked),array(select id::text from ranked join page using(leader)) from heads`, size, p.Offset).Scan(&p.Total, &p.Blocks, &ids)
	return ids, err
}
