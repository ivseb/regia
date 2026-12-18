package grc

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/deadlines"
)

// Una sola riga per evidenza, anche quando copre più controlli.
func registerDeadlines() {
	deadlines.Register(deadlines.Source{Kind: deadlines.KindEvidence, Label: "Rinnovo evidenza", Load: evidenceDeadlines})
}

func evidenceDeadlines(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time) ([]deadlines.Item, error) {
	if !CanRead(actor) {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select e.id::text,e.ref,e.title,x.valid_until,
    string_agg(distinct ce.ref, ', ' order by ce.ref),
    string_agg(distinct m.display_name, ', ' order by m.display_name),
    case when count(distinct c.owner_id)=1 then min(c.owner_id::text) end
 from ext_evidence x
 join elements e on e.tenant_id=x.tenant_id and e.id=x.element_id
 join grc_evidence_controls g on g.tenant_id=x.tenant_id and g.evidence_element_id=x.element_id
 join ext_control c on c.tenant_id=g.tenant_id and c.element_id=g.control_element_id
 join elements ce on ce.tenant_id=c.tenant_id and ce.id=c.element_id
 left join members m on m.tenant_id=c.tenant_id and m.id=c.owner_id
 where x.status='valid' and x.valid_until is not null and e.deleted_at is null and ce.deleted_at is null
 and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 and (ce.confidential_root_id is null or conf_viewer_ok(ce.confidential_root_id))
 group by e.tenant_id,e.id,e.ref,e.title,x.valid_until`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (deadlines.Item, error) {
		var id, key, title, refs string
		var due time.Time
		var owner, ownerID *string
		if err := row.Scan(&id, &key, &title, &due, &refs, &owner, &ownerID); err != nil {
			return deadlines.Item{}, err
		}
		it := deadlines.DueItem(deadlines.KindEvidence, id, key, title+" · "+refs, due, today)
		if owner != nil {
			it.Owner = *owner
		}
		if ownerID != nil {
			it.OwnerID = *ownerID
		}
		return it, nil
	})
}
