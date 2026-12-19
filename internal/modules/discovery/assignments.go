package discovery

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/sqlval"
)

// roleKeys associa il livello di accesso alla chiave del ruolo di sistema che lo dà.
var roleKeys = map[string]string{"read": "discovery_reader", "edit": "discovery_editor", "publish": "discovery_publisher"}

// Holder è il titolare di un incarico sulla Discovery: esattamente uno fra persona, gruppo e unità.
type Holder struct{ Member, Group, Unit string }

// Grant è un incarico da dare su una Discovery.
type Grant struct {
	Holder Holder
	Access string
	Reason string
	// Until è l'ultimo giorno (AAAA-MM-GG) in cui l'incarico vale; vuoto se non scade.
	Until string
}

// Granted è l'incarico creato.
type Granted struct {
	ID, RoleID string
}

func (h Holder) validate() error {
	n := 0
	for _, id := range []string{h.Member, h.Group, h.Unit} {
		if id != "" {
			if !engine.IsUUID(id) {
				return engine.ErrNotFound
			}
			n++
		}
	}
	if n != 1 {
		return engine.InvalidCode("validation.assignment.holder", "member", "indica una persona, un gruppo o un'unità")
	}
	return nil
}

// Assign dà l'incarico sulla Discovery. Se il titolare ne ha già uno valido lo chiude con lo stesso motivo:
// cambiare livello è revocare e riassegnare, e resta nella storia.
func Assign(ctx context.Context, tx pgx.Tx, actor engine.Actor, discoveryID string, g Grant) (Granted, error) {
	key, ok := roleKeys[g.Access]
	reason := strings.TrimSpace(g.Reason)
	if !ok || !engine.IsUUID(discoveryID) {
		return Granted{}, engine.ErrForbidden
	}
	if err := g.Holder.validate(); err != nil {
		return Granted{}, err
	}
	if reason == "" || !Valid(reason, 500) {
		return Granted{}, engine.InvalidCode("validation.assignment.reason", "reason", "scrivi il motivo dell'incarico")
	}
	if g.Until != "" {
		if d, err := time.Parse(time.DateOnly, g.Until); err != nil || d.Before(time.Now().AddDate(0, 0, -1)) {
			return Granted{}, engine.InvalidCode("validation.assignment.dates", "until", "data non valida")
		}
	}
	if err := checkHolder(ctx, tx, discoveryID, g.Holder); err != nil {
		return Granted{}, err
	}
	if _, err := closeHeld(ctx, tx, actor, discoveryID, g.Holder, reason); err != nil {
		return Granted{}, err
	}
	var out Granted
	err := tx.QueryRow(ctx, `insert into role_assignments (tenant_id, role_id, discovery_id, member_id, group_id, holder_unit_id,
		valid_from, expires_at, origin, reason, granted_by)
		select app_tenant(), r.id, $2, $3, $4, $5, now(), ($6::text::date + 1)::timestamptz, 'manual', $7, $8
		from roles r where r.key = $1 and 'discovery' = any(r.scopes)
		returning id::text, role_id::text`,
		key, discoveryID, sqlval.Nullable(g.Holder.Member), sqlval.Nullable(g.Holder.Group), sqlval.Nullable(g.Holder.Unit),
		sqlval.Nullable(g.Until), reason, sqlval.Nullable(actor.MemberID)).Scan(&out.ID, &out.RoleID)
	return out, err
}

// checkHolder verifica che il titolare esista e non sia il proprietario, che ha già tutto.
func checkHolder(ctx context.Context, tx pgx.Tx, discoveryID string, h Holder) error {
	var ok bool
	var err error
	switch {
	case h.Member != "":
		err = tx.QueryRow(ctx, `select exists(select from members where id=$1 and status='active' and member_type='standard')`, h.Member).Scan(&ok)
		if err == nil && ok {
			var owner bool
			err = tx.QueryRow(ctx, `select exists(select from discoveries where id=$1 and owner_id=$2)`, discoveryID, h.Member).Scan(&owner)
			if owner {
				return engine.ErrConflict
			}
		}
	case h.Group != "":
		err = tx.QueryRow(ctx, `select exists(select from groups where id=$1)`, h.Group).Scan(&ok)
	default:
		err = tx.QueryRow(ctx, `select exists(select from org_units where id=$1 and not archived and kind <> 'supplier')`, h.Unit).Scan(&ok)
	}
	if err != nil {
		return err
	}
	if !ok {
		return engine.ErrNotFound
	}
	return nil
}

// closeHeld chiude gli incarichi validi del titolare sulla Discovery e restituisce quanti erano.
func closeHeld(ctx context.Context, tx pgx.Tx, actor engine.Actor, discoveryID string, h Holder, reason string) (int64, error) {
	tag, err := tx.Exec(ctx, `update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
		revoked_by = nullif($5, '')::uuid, revoke_reason = $6
		where discovery_id = $1 and revoked_at is null and (expires_at is null or expires_at > now())
		and member_id is not distinct from $2::uuid and group_id is not distinct from $3::uuid and holder_unit_id is not distinct from $4::uuid`,
		discoveryID, sqlval.Nullable(h.Member), sqlval.Nullable(h.Group), sqlval.Nullable(h.Unit), actor.MemberID, reason)
	return tag.RowsAffected(), err
}

// Revoked è l'incarico chiuso: di chi era, per scartare le sintesi di chi ha perso l'accesso.
type Revoked struct {
	Holder Holder
	RoleID string
}

// Revoke chiude adesso un incarico sulla Discovery: resta nella storia con chi l'ha chiuso e il motivo.
func Revoke(ctx context.Context, tx pgx.Tx, actor engine.Actor, discoveryID, assignmentID, reason string) (Revoked, error) {
	reason = strings.TrimSpace(reason)
	if !engine.IsUUID(assignmentID) {
		return Revoked{}, engine.ErrNotFound
	}
	if reason == "" || !Valid(reason, 500) {
		return Revoked{}, engine.InvalidCode("validation.assignment.reason", "reason", "scrivi il motivo dell'incarico")
	}
	var out Revoked
	var member, group, unit *string
	err := tx.QueryRow(ctx, `update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
		revoked_by = nullif($3, '')::uuid, revoke_reason = $4
		where id = $1 and discovery_id = $2 and revoked_at is null and (expires_at is null or expires_at > now())
		returning member_id::text, group_id::text, holder_unit_id::text, role_id::text`,
		assignmentID, discoveryID, actor.MemberID, reason).Scan(&member, &group, &unit, &out.RoleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, engine.ErrNotFound
	}
	out.Holder = Holder{Member: sqlval.Deref(member), Group: sqlval.Deref(group), Unit: sqlval.Deref(unit)}
	return out, err
}

// RevokeHolder chiude tutti gli incarichi validi di un titolare sulla Discovery, quando chi chiede non
// ne indica uno solo.
func RevokeHolder(ctx context.Context, tx pgx.Tx, actor engine.Actor, discoveryID string, h Holder, reason string) error {
	reason = strings.TrimSpace(reason)
	if err := h.validate(); err != nil {
		return err
	}
	if reason == "" || !Valid(reason, 500) {
		return engine.InvalidCode("validation.assignment.reason", "reason", "scrivi il motivo dell'incarico")
	}
	n, err := closeHeld(ctx, tx, actor, discoveryID, h, reason)
	if err == nil && n == 0 {
		err = engine.ErrNotFound
	}
	return err
}

// ForgetSummaries scarta le sintesi personali di chi cambia accesso: di una persona, o di tutti se il
// titolare è un gruppo o un'unità.
func ForgetSummaries(ctx context.Context, tx pgx.Tx, discoveryID string, h Holder) error {
	if h.Member != "" {
		return DeleteMemberSummaries(ctx, tx, discoveryID, h.Member)
	}
	_, err := tx.Exec(ctx, `delete from discovery_summaries where discovery_id=$1`, discoveryID)
	return err
}
