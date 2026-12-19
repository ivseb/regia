package admin

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5"
)

// MemberSyncFunc ricalcola, nella stessa transazione, ciò che dipende dall'identità aziendale di
// queste persone: unità principale e incarichi dati dalle regole. La piattaforma non conosce i
// moduli: chi avvia il server registra la funzione con SetMemberSync.
type MemberSyncFunc func(ctx context.Context, tx pgx.Tx, memberIDs []string) error

var (
	syncMu     sync.RWMutex
	memberSync MemberSyncFunc
)

// SetMemberSync registra la funzione chiamata a ogni cambio di gruppi, reparto o regole.
func SetMemberSync(f MemberSyncFunc) {
	syncMu.Lock()
	defer syncMu.Unlock()
	memberSync = f
}

func syncMembers(ctx context.Context, tx pgx.Tx, memberIDs []string) error {
	syncMu.RLock()
	f := memberSync
	syncMu.RUnlock()
	if f == nil || len(memberIDs) == 0 {
		return nil
	}
	return f(ctx, tx, memberIDs)
}
