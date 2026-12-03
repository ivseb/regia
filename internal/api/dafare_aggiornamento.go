package api

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
)

// «Ti hanno chiesto un aggiornamento» (verifica per compiti): il PMO o lo sponsor chiede al PM di
// aggiornare lo status report (report/chiedi_aggiornamento.go) e la richiesta arriva come notifica.
// Qui diventa una voce della sezione «Progetti» del «Da fare» del PM, con la nota e il pulsante
// «Scrivi lo status report»; sparisce quando sull'elemento si invia uno status report dopo la richiesta.
// Si guardano le richieste degli ultimi 60 giorni: le più vecchie restano nelle notifiche.

func (s *Server) todoUpdateAsks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		select distinct on (e.id) e.id::text, sp.key || '-' || e.number, e.title, coalesce(a.display_name, ''),
		       coalesce(n.payload->>'quote', ''), n.created_at
		from notifications n
		join elements e on e.tenant_id = n.tenant_id and e.id = n.element_id and e.deleted_at is null and e.resolved_at is null
		     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join members a on a.tenant_id = n.tenant_id and a.id = n.actor_id
		where n.member_id = $1 and n.kind = $2 and n.payload->>'event' = 'update_requested'
		  and n.created_at > now() - interval '60 days'
		  and not exists (select 1 from status_reports r where r.tenant_id = e.tenant_id and r.element_id = e.id and r.submitted_at >= n.created_at)
		order by e.id, n.created_at desc`, actor.MemberID, notify.KindReport)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	var (
		id, key, title, by, quote string
		at                        time.Time
	)
	_, err = pgx.ForEachRow(rows, []any{&id, &key, &title, &by, &quote, &at}, func() error {
		since := at
		out = append(out, todoItem{Kind: "update_asked", ID: id, Key: key, Title: title, By: by, Note: quote, Since: &since})
		return nil
	})
	return out, err
}
