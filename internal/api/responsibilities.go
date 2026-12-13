package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

type mandateInput struct {
	Action   string     `json:"action"`
	Rules    rbac.Rules `json:"rules"`
	Revision int        `json:"revision"`
	ID       string     `json:"id"`
	Note     string     `json:"note"`
}

// I dati riguardano il solo tenant selezionato. Nessun potere di piattaforma è implicito.
func (s *Server) responsibilities(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	a := actorOf(r, p)
	write := r.Method == http.MethodPost
	var in mandateInput
	if write && !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, !write, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !engine.ActsAsAdmin(a) {
			return nil, engine.ErrForbidden
		}
		if write {
			if err := setMandates(ctx, tx, a, in); err != nil {
				return nil, err
			}
		}
		var data json.RawMessage
		if err := tx.QueryRow(ctx, organizationSQL, a.MemberID).Scan(&data); err != nil {
			return nil, err
		}
		return data, nil
	})
}

func setMandates(ctx context.Context, tx pgx.Tx, a engine.Actor, in mandateInput) error {
	in.Note = strings.TrimSpace(in.Note)
	if in.Note == "" || len([]rune(in.Note)) > 1000 {
		return engine.Invalid("note", "Indica la motivazione entro 1.000 caratteri")
	}
	ev := audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, EntityType: "responsibilities", Payload: map[string]any{"note": in.Note}}
	switch in.Action {
	case "rules":
		ev.Action = "responsibilities.rules"
		old, err := rbac.Governance(ctx, tx)
		if err != nil {
			return err
		}
		ev.Payload["before"] = old
		ev.Payload["after"] = in.Rules
		tag, err := tx.Exec(ctx, `insert into responsibility_rules(tenant_id,rules) select app_tenant(),$1 where $2::int=0 or exists(select 1 from responsibility_rules where revision=$2)
 on conflict(tenant_id) do update set rules=excluded.rules,revision=responsibility_rules.revision+1
 where responsibility_rules.revision=$2`, in.Rules, in.Revision)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return engine.Invalid("revision", "Le regole sono cambiate. Aggiorna la scheda prima di confermare.")
		}
		if err = engine.QueueAdminReview(ctx, tx, a, ev.Action, "", in.Note); err != nil {
			return err
		}
	case "review":
		ev.Action = "responsibilities.review"
		tag, err := tx.Exec(ctx, `update admin_reviews set reviewed_at=now(),reviewed_by=$1,note=$2 where id::text=$3 and actor<>$1 and reviewed_at is null`, a.MemberID, in.Note, in.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return engine.Invalid("review", "Il riesame richiede un’altra persona e una voce ancora aperta")
		}
		ev.EntityID = in.ID
	case "tom":
		ev.Action = "responsibilities.tom"
		// Aggiunge incarichi privi di permessi, senza alterare nomine o denominazioni personalizzate.
		if _, e := tx.Exec(ctx, `insert into stakeholder_roles(tenant_id,key,name) values
 (app_tenant(),'ops_hub','OPS HUB · coordinamento di programma'),
 (app_tenant(),'ops_program','Referente OPS · programma'),
 (app_tenant(),'ops_stream','PM OPS · stream'),
 (app_tenant(),'data_owner','Titolare del dato · misurazione')
 on conflict(tenant_id,key) do nothing`); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `update stakeholder_roles set name=case key when 'grc_reviewer' then 'Compliance · controlli' when 'compliance' then 'Compliance · domanda' else 'Referente rischi · incarico' end
 where (key in ('grc_reviewer','compliance') and name='Compliance') or (key='risk_committee' and name='Comitato rischi')`); e != nil {
			return e
		}
		if err := engine.QueueAdminReview(ctx, tx, a, ev.Action, "", in.Note); err != nil {
			return err
		}
	default:
		return engine.Invalid("action", "Operazione non prevista")
	}
	return audit.Append(ctx, tx, ev)
}

// I votanti sono deduplicati da body_effective_members. Il margine è una
// simulazione di assenza e non una dichiarazione di presenza in seduta.
const organizationSQL = `with voters as materialized (
select b.id,b.name,b.quorum,array(select distinct m.id from body_effective_members(b.id) bm
 join members m on m.id=bm.member_id and m.status='active' where bm.voting) ids
 from governance_bodies b where not b.archived
), teams as materialized (
select g.id,g.name,array(select distinct m.id from group_effective_members(g.id) gm(member_id)
 join members m on m.id=gm.member_id and m.status='active') ids
 from groups g
), assigned as (
select distinct a.id,a.name,ap->>'member' member
 from approval_policies a cross join lateral jsonb_array_elements(nullif(a.rules->'rules','null'::jsonb)) r
 cross join lateral jsonb_array_elements(nullif(r->'steps','null'::jsonb)) st
 cross join lateral jsonb_array_elements(nullif(st->'approvers','null'::jsonb)) ap
 where a.active and ap ? 'member'
), offices as (
select co.area,co.kind,co.key,array(select distinct m.id from members m where m.status='active' and (m.id=co.member_id or m.id in(select unnest(t.ids) from teams t where t.id=co.group_id))) ids
 from config_owners co
)
select jsonb_build_object(
 'rules',coalesce((select rules from responsibility_rules),'{}'),
 'revision',coalesce((select revision from responsibility_rules),0),
 'tom',(select count(*)=4 from stakeholder_roles where key in ('ops_hub','ops_program','ops_stream','data_owner')),
 'reviews',coalesce((select jsonb_agg(x) from (select r.id,r.action,coalesce(m.display_name,'—') as actor,r.actor=$1 as mine,r.reason, r.created_at as at,e.ref as ref
 from admin_reviews r left join members m on m.id=r.actor left join elements e on e.id=r.element_id
 where r.reviewed_at is null order by (r.actor=$1),r.created_at limit 100)x),'[]'),
 'pending',(select count(*) from admin_reviews where reviewed_at is null),
 'groups',coalesce((select jsonb_agg(x) from (select t.id,t.name,cardinality(t.ids) as size,(select count(*) from stakeholders s where s.group_id=t.id) as uses from teams t order by cardinality(t.ids),t.name)x),'[]'),
 'bodies',coalesce((select jsonb_agg(x) from (select b.name,cardinality(b.ids) as size,coalesce(b.quorum,cardinality(b.ids)/2+1) as quorum,
 array(select o.name from voters o where o.id<>b.id and o.ids && b.ids order by o.name) as shared
 from voters b order by b.name)x),'[]'),
 'named',coalesce((select jsonb_agg(x) from (select a.name,coalesce(m.display_name,'—') person,coalesce(m.status='active',false) active,
 array(select distinct n.display_name from delegations d join members n on n.id=d.to_member_id and n.status='active'
 where d.from_member_id=m.id and d.to_member_id<>m.id and d.scope in ('approvals','all') and now() between d.valid_from and d.valid_to
 and not exists(select 1 from assigned aa where aa.id=a.id and aa.member=n.id::text)) as backups
 from assigned a left join members m on m.id::text=a.member order by a.name,person)x),'[]'),
 'offices',coalesce((select jsonb_agg(x) from (select o.area,o.kind,o.key,cardinality(o.ids) as size from offices o where cardinality(o.ids)<2 order by 4,1,2,3)x),'[]')
)`
