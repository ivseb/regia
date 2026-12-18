package notify

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"regia/internal/platform/sqlval"
)

// emitLooseApproval: l'avviso di un'approvazione che non riguarda un elemento (un trasferimento di stanziamento tra due
// aree). I destinatari sono gli stessi di Emit; il titolo della richiesta («Da → A») sta nel payload, al posto della chiave.
// Le settimane di timesheet non hanno un titolo: hanno i loro avvisi (KindTimesheet).
func emitLooseApproval(ctx context.Context, tx pgx.Tx, n Notice) ([]string, error) {
	reqID, _ := n.Payload["request_id"].(string)
	var title string
	if err := tx.QueryRow(ctx, "select title from approval_requests where id::text = $1", reqID).Scan(&title); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if title == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		select distinct c.member_id::text from (
			select unnest($1::uuid[]) as member_id
			union
			select gm.member_id from unnest($2::uuid[]) g(id), lateral group_effective_members(g.id) gm(member_id)
			union
			select bm.member_id from unnest($3::uuid[]) b(id), lateral body_effective_members(b.id) bm where bm.voting
		) c where c.member_id is distinct from $4::uuid and not (c.member_id = any($5::uuid[]))`,
		ids(n.Members), ids(n.Groups), ids(n.Bodies), sqlval.Nullable(n.ActorID), ids(n.Exclude))
	if err != nil {
		return nil, err
	}
	to, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"title": title}
	for k, v := range n.Payload {
		payload[k] = v
	}
	return EmitDirect(ctx, tx, KindApproval, to, payload)
}
