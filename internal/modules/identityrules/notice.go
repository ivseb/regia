package identityrules

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/modules/identityrules/internal/identityrulessql"
)

type groupsUnreadableNotice struct {
	Event string `json:"event"`
}

// WarnGroupsUnreadable avvisa chi amministra che i gruppi dell'accesso aziendale non sono leggibili. Si registra come
// admin.GroupsNoticeFunc.
func WarnGroupsUnreadable(ctx context.Context, tx pgx.Tx) error {
	to, err := identityrulessql.New(tx).AdminMembers(ctx)
	if err != nil || len(to) == 0 {
		return err
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindAccess, to, groupsUnreadableNotice{Event: "groups_unreadable"})
	return err
}
