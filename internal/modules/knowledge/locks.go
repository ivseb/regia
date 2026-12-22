package knowledge

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/audit"
)

// Blocco di modifica leggero (page_locks): chi apre l'editor prende il blocco per LockTTL e
// lo rinnova finché scrive; gli altri vedono «X sta modificando» e possono subentrare
// esplicitamente (il subentro resta nell'audit). Un blocco scaduto non conta più.

// Lock è il blocco attivo su una pagina.
type Lock struct {
	MemberID   string    `json:"member_id"`
	Name       string    `json:"name"`
	AcquiredAt time.Time `json:"acquired_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Mine       bool      `json:"mine"`
}

// activeLock restituisce il blocco non scaduto della pagina (nil se libera).
func activeLock(ctx context.Context, tx pgx.Tx, pageID, memberID string) (*Lock, error) {
	row, err := knowledgesql.New(tx).ActiveLock(ctx, pageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l := Lock{MemberID: row.MemberID, Name: row.Name, AcquiredAt: row.AcquiredAt, ExpiresAt: row.ExpiresAt}
	l.Mine = l.MemberID == memberID
	return &l, nil
}

// LockResult: il blocco dopo la richiesta. Taken = false se lo tiene un'altra persona.
type LockResult struct {
	Lock  *Lock `json:"lock"`
	Taken bool  `json:"taken"`
}

// AcquireLock prende o rinnova il blocco. Con force subentra a chi lo tiene.
func (s *Service) AcquireLock(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, force bool) (*LockResult, error) {
	el, sp, _, err := s.loadPage(ctx, tx, actor, ref, false)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Write || actor.MemberID == "" {
		return nil, engine.ErrForbidden
	}
	cur, err := activeLock(ctx, tx, el.ID, actor.MemberID)
	if err != nil {
		return nil, err
	}
	if cur != nil && !cur.Mine && !force {
		return &LockResult{Lock: cur}, nil
	}
	if err := knowledgesql.New(tx).TakeLock(ctx, knowledgesql.TakeLockParams{PageID: el.ID, MemberID: actor.MemberID, TtlSeconds: LockTTL.Seconds()}); err != nil {
		return nil, err
	}
	if cur != nil && !cur.Mine {
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.lock.takeover", EntityType: TypePage, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
			struct {
				PreviousMemberID string `json:"previous_member_id"`
			}{cur.MemberID}); err != nil {
			return nil, err
		}
	}
	l, err := activeLock(ctx, tx, el.ID, actor.MemberID)
	return &LockResult{Lock: l, Taken: true}, err
}

// ReleaseLock lascia il blocco (solo il proprio).
func (s *Service) ReleaseLock(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) error {
	el, _, _, err := s.loadPage(ctx, tx, actor, ref, false)
	if err != nil {
		return err
	}
	return knowledgesql.New(tx).ReleaseLock(ctx, knowledgesql.ReleaseLockParams{PageID: el.ID, MemberID: actor.MemberID})
}
