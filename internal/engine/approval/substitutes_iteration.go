package approval

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Sostituto nello stesso iter. Con la separazione dei passi (approval.go) chi
// decide un passo non ne decide un altro della stessa richiesta. Se il sostituto scelto decide già un
// altro passo di un'approvazione in cui decide anche chi lo nomina, da sostituto potrà decidere uno solo
// dei due passi: l'altro resta agli altri del passo o al loro sostituto. Profilo → Sostituti lo dice
// prima di salvare (CheckDelegation) e dopo, tra gli avvisi della nomina.

// sharedIterLimit: quante approvazioni si citano nell'avviso.
const sharedIterLimit = 5

// sharedIters elenca le approvazioni in corso in cui fromID e toID decidono passi diversi.
func sharedIters(ctx context.Context, tx pgx.Tx, fromID, toID string) ([]string, error) {
	// SQL testuale: incolla il frammento condiviso candidatesSQL per due passi diversi, riscrivendo il
	// parametro del passo; sqlc non compone frammenti a runtime.
	cand := func(step string) string { return strings.ReplaceAll(candidatesSQL, "$1", step) }
	rows, err := tx.Query(ctx, `select distinct coalesce(e.ref, rq.stage)
		from approval_requests rq
		join approval_steps s1 on s1.tenant_id = rq.tenant_id and s1.request_id = rq.id and s1.decision = 'pending'
		join approval_steps s2 on s2.tenant_id = rq.tenant_id and s2.request_id = rq.id and s2.decision = 'pending' and s2.id <> s1.id
		left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id and e.deleted_at is null
		left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where rq.status = 'pending'
		  and $1::uuid in (`+cand("s1.id")+`)
		  and $2::uuid in (`+cand("s2.id")+`)
		order by 1 limit `+strconv.Itoa(sharedIterLimit), fromID, toID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// sharedIterWarning è l'avviso «decidono passi diversi della stessa approvazione» (nil se non serve).
func sharedIterWarning(ctx context.Context, tx pgx.Tx, fromID, fromName, toID, toName string) (*DelegationWarning, error) {
	keys, err := sharedIters(ctx, tx, fromID, toID)
	if err != nil || len(keys) == 0 {
		return nil, err
	}
	list := strings.Join(keys, ", ")
	return &DelegationWarning{Code: "shared_iter",
		Params: map[string]any{"substitute": toName, "absent": fromName, "keys": list, "count": len(keys)},
		Text: toName + " e " + fromName + " decidono passi diversi della stessa approvazione (" + list + "): da sostituto " + toName +
			" potrà decidere un solo passo, l'altro resterà agli altri del passo o al loro sostituto."}, nil
}

// CheckDelegation dice, prima di salvare, se il sostituto scelto decide già passi delle stesse
// approvazioni di chi si assenta. Gli stessi permessi della nomina.
func (s *Service) CheckDelegation(ctx context.Context, tx pgx.Tx, actor engine.Actor, fromMemberID, toMemberID string) ([]DelegationWarning, error) {
	out := []DelegationWarning{}
	if !canManageDelegations(actor, fromMemberID) {
		return out, engine.ErrForbidden
	}
	toMemberID = strings.TrimSpace(toMemberID)
	if !isUUID(fromMemberID) || !isUUID(toMemberID) || fromMemberID == toMemberID {
		return out, nil
	}
	fromName, _, _, err := memberForDelegation(ctx, tx, fromMemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	toName, _, _, err := memberForDelegation(ctx, tx, toMemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	w, err := sharedIterWarning(ctx, tx, fromMemberID, fromName, toMemberID, toName)
	if err != nil || w == nil {
		return out, err
	}
	return append(out, *w), nil
}
