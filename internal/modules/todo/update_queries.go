package todo

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
)

// UpdateAsks legge gli aggiornamenti dello status report chiesti al membro (PMO o sponsor) negli ultimi 60 giorni
// e non ancora soddisfatti da uno status report inviato dopo la richiesta; le più vecchie restano nelle notifiche.
func UpdateAsks(ctx context.Context, tx pgx.Tx, memberID string) ([]Item, error) {
	if memberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		select distinct on (e.id) e.id::text, e.ref, e.title, coalesce(a.display_name, ''),
		       coalesce(n.payload->>'quote', ''), n.created_at
		from notifications n
		join elements e on e.tenant_id = n.tenant_id and e.id = n.element_id and e.deleted_at is null and e.resolved_at is null
		     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join members a on a.tenant_id = n.tenant_id and a.id = n.actor_id
		where n.member_id = $1 and n.kind = $2 and n.payload->>'event' = 'update_requested'
		  and n.created_at > now() - interval '60 days'
		  and not exists (select 1 from status_reports r where r.tenant_id = e.tenant_id and r.element_id = e.id and r.submitted_at >= n.created_at)
		order by e.id, n.created_at desc`, memberID, notify.KindReport)
	if err != nil {
		return nil, err
	}
	var out []Item
	var (
		id, key, title, by, quote string
		at                        time.Time
	)
	_, err = pgx.ForEachRow(rows, []any{&id, &key, &title, &by, &quote, &at}, func() error {
		since := at
		out = append(out, Item{Kind: "update_asked", ID: id, Key: key, Title: title, By: by, Note: quote, Since: &since})
		return nil
	})
	return out, err
}
