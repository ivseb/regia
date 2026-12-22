package fields

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/platform/audit"
)

// AuditType scrive nel registro un'azione su un tipo di elemento.
func AuditType(ctx context.Context, tx pgx.Tx, actor core.Actor, action, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "element_type", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}
