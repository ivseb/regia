package notify

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine/notify/internal/notifysql"
	"regia/internal/platform/sqlval"
)

// emitLooseApproval: l'avviso di un'approvazione che non riguarda un elemento (un trasferimento di stanziamento tra due
// aree). I destinatari sono gli stessi di Emit; il titolo della richiesta («Da → A») sta nel payload, al posto della chiave.
// Le settimane di timesheet non hanno un titolo: hanno i loro avvisi (KindTimesheet).
func emitLooseApproval(ctx context.Context, tx pgx.Tx, n Notice) ([]string, error) {
	reqID, _ := n.Payload["request_id"].(string)
	q := notifysql.New(tx)
	title, err := q.LooseApprovalTitle(ctx, reqID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if title == "" {
		return nil, nil
	}
	to, err := q.LooseApprovalRecipients(ctx, notifysql.LooseApprovalRecipientsParams{Members: ids(n.Members),
		Groups: ids(n.Groups), Bodies: ids(n.Bodies), ActorID: sqlval.OptionalString(n.ActorID), Exclude: ids(n.Exclude)})
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"title": title}
	for k, v := range n.Payload {
		payload[k] = v
	}
	return EmitDirect(ctx, tx, KindApproval, to, payload)
}
