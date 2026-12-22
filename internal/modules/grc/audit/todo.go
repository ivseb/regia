package audit

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
)

// OpenRequests sono le richieste dell'auditor ancora aperte sui controlli, rivolte ad altri: le segue
// in sola lettura chi governa la conformità (il permesso proprio, non quello dell'amministratore),
// per vedere le scadenze del perimetro senza essere il responsabile di ogni controllo (verifica per
// compiti, «Da fare» del compliance officer). Quelle rivolte all'attore stanno già in MyRequests.
func (s *Service) OpenRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Request, error) {
	if actor.MemberID == "" || !slices.Contains(actor.Permissions, core.PermAdmin) {
		return []Request{}, nil
	}
	return s.requests(ctx, tx, actor, requestFilter{onlyOpen: true, otherThanAssignee: actor.MemberID})
}
