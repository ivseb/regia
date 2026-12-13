package risk

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/deadlines"
)

func registerDeadlines() {
	for kind, label := range map[string]string{deadlines.KindReview: "Riesame del rischio", deadlines.KindTreatment: "Trattamento del rischio"} {
		deadlines.Register(deadlines.Source{Kind: kind, Label: label, Load: func(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time) ([]deadlines.Item, error) {
			args := []any{RoleRiskOwner}
			own := ownOnly(actor, RiskType, &args)
			due := "x.review_due"
			condition := ""
			if kind == deadlines.KindTreatment {
				due = "x.treatment_due"
				condition = " and o.category='in_progress' and lower(o.name)='in trattamento'"
			}
			rows, err := tx.Query(ctx, `select e.id::text,e.ref,e.title,`+due+`, owners.name,owners.uid
 from ext_risk x join elements e on e.tenant_id=x.tenant_id and e.id=x.element_id
 left join options o on o.tenant_id=e.tenant_id and o.id=e.state_id
 left join lateral (select coalesce(m.display_name,g.name) as name,sh.member_id::text as uid
  from stakeholders sh join stakeholder_roles sr on sr.tenant_id=sh.tenant_id and sr.id=sh.role_id
  left join members m on m.tenant_id=sh.tenant_id and m.id=sh.member_id
  left join groups g on g.tenant_id=sh.tenant_id and g.id=sh.group_id
  where sh.tenant_id=e.tenant_id and sh.element_id=e.id and sr.key=$1 order by sh.member_id limit 1) owners on true
 where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 and coalesce(o.category,'') not in ('done','cancelled') and `+due+" is not null"+condition+own, args...)
			if err != nil {
				return nil, err
			}
			return pgx.CollectRows(rows, func(row pgx.CollectableRow) (deadlines.Item, error) {
				var id, key, title string
				var date time.Time
				var owner, uid *string
				if err := row.Scan(&id, &key, &title, &date, &owner, &uid); err != nil {
					return deadlines.Item{}, err
				}
				it := deadlines.DueItem(kind, id, key, title, date, today)
				if owner != nil {
					it.Owner = *owner
				}
				if uid != nil {
					it.OwnerID = *uid
				}
				return it, nil
			})
		}})
	}
}
