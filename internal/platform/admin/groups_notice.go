package admin

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/idpsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// GroupsNoticeFunc avvisa chi amministra che i gruppi dell'accesso aziendale non sono leggibili. Le notifiche stanno
// nel nucleo, che la piattaforma non conosce: la funzione la registra chi avvia il server.
type GroupsNoticeFunc func(ctx context.Context, tx pgx.Tx) error

var (
	noticeMu     sync.RWMutex
	groupsNotice GroupsNoticeFunc
)

// SetGroupsNotice registra la funzione chiamata la prima volta che i gruppi non si leggono.
func SetGroupsNotice(f GroupsNoticeFunc) {
	noticeMu.Lock()
	defer noticeMu.Unlock()
	groupsNotice = f
}

func (s IdPSettings) groupsSpec() auth.ClaimSpec {
	return auth.ClaimSpec{Path: s.GroupsClaim, Separator: s.GroupsSeparator}
}

// groupsUnreadable segna il problema nelle impostazioni; registro e avviso partono una volta sola, finché i gruppi
// non tornano leggibili.
func groupsUnreadable(ctx context.Context, tx pgx.Tx) error {
	first, err := idpsql.New(tx).MarkGroupsUnreadable(ctx)
	if err != nil || first == 0 {
		return err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "idp.groups_unreadable", EntityType: "tenant"}, struct{}{}); err != nil {
		return err
	}
	noticeMu.RLock()
	f := groupsNotice
	noticeMu.RUnlock()
	if f == nil {
		return nil
	}
	return f(ctx, tx)
}
