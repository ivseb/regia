package gate

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/core"
)

// Le due query restano testuali: il filtro (where), il numero di righe e la posizione si compongono a runtime
// con i filtri facoltativi dell'elenco delle decisioni, e sqlc non esprime un frammento di SQL passato come parametro.
//
// Pagina per consegna, mai per evento. Una verifica post-installazione non
// sostituisce la decisione presa prima di installare.
func (s *Service) gatePage(ctx context.Context, tx pgx.Tx, p *GatePage, size int, where string, args []any) ([]string, error) {
	p.Offset = max(p.Offset, 0)
	var ids []string
	// Il dettaglio non deve ricalcolare l'intero portafoglio. Identità e
	// visibilità coincidono con la partizione usata per la decisione di testa.
	if p.Leader != "" {
		args = append(args, p.Leader)
		err := tx.QueryRow(ctx, `with prior as (
   select d.id,d.created_at from gate_decisions d
   join gate_decisions h on h.tenant_id=d.tenant_id and h.id::text=$`+core.Itoa(len(args))+` and d.id<>h.id
    and h.version<>'' and d.application_element_id=h.application_element_id and h.version=d.version and h.environment=d.environment
    and d.service_id is not distinct from h.service_id and d.request_element_id is not distinct from h.request_element_id
    and d.change_number is not distinct from h.change_number
   where `+where+`)
   select count(*),array(select id::text from prior order by created_at desc,id desc limit `+core.Itoa(size)+` offset `+core.Itoa(p.Offset)+`) from prior`, args...).Scan(&p.Total, &ids)
		return ids, err
	}
	selection := `array(select id::text from ranked join page using(leader)),null::jsonb`
	if p.Compact {
		selection = `array(select leader::text from page),
    (select jsonb_object_agg(leader,jsonb_build_object('older',older,'prior_failed',failed)) from (
      select leader,count(*)-1 older,coalesce(bool_or(prior_failed) filter(where rn>1),false) failed
      from ranked join page using(leader) group by leader
    ) summary)`
	}
	err := tx.QueryRow(ctx, `with live as (
 select d.application_element_id app,d.service_id svc,lower(e.name) env,lower(d.version) ver,max(d.started_at)+interval '10 minutes' as cutoff
 from application_deployments_live d join environments e on e.id=d.environment_id and e.tenant_id=d.tenant_id where d.status='succeeded' and d.service_id is not null
 group by grouping sets ((d.application_element_id,d.service_id,lower(e.name),lower(d.version)),(d.application_element_id,lower(e.name),lower(d.version)))
 ), ranked as (
 select d.id,d.created_at, d.outcome='fail' and not d.overridden blocked,
 d.outcome='fail' and not coalesce(d.created_at>l.cutoff,false) as prior_failed,
 row_number() over w as rn, first_value(d.id) over w as leader
 from gate_decisions d left join live l on l.app=d.application_element_id and l.svc is not distinct from d.service_id and l.env=lower(d.environment) and l.ver=lower(d.version)
 where `+where+`
 window w as (partition by d.application_element_id,d.service_id,d.environment,d.version,d.change_number,d.request_element_id,case when coalesce(d.version,'')='' then d.id end
 order by coalesce(d.created_at>l.cutoff,false),d.created_at desc,d.id desc)
 ), heads as(select * from ranked where rn=1),
 page as (select leader from heads order by blocked desc,created_at desc,id desc limit `+core.Itoa(size)+` offset `+core.Itoa(p.Offset)+`)
 select count(*),count(*) filter(where blocked),`+selection+` from heads`, args...).Scan(&p.Total, &p.Blocks, &ids, &p.history)
	return ids, err
}
