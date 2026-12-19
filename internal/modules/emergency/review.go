package emergency

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Access è un accesso d'emergenza come lo leggono la persona, il responsabile e chi amministra.
type Access struct {
	ID            string     `json:"id"`
	MemberID      string     `json:"member_id"`
	MemberName    string     `json:"member_name"`
	RoleName      string     `json:"role_name"`
	UnitID        *string    `json:"unit_id"`
	ElementID     *string    `json:"element_id"`
	Target        string     `json:"target"`
	Reason        string     `json:"reason"`
	StartsAt      time.Time  `json:"starts_at"`
	EndsAt        time.Time  `json:"ends_at"`
	Active        bool       `json:"active"`
	ReviewStatus  string     `json:"review_status"`
	ReviewOutcome *string    `json:"review_outcome"`
	ReviewNote    string     `json:"review_note"`
	ReviewedBy    *string    `json:"reviewed_by"`
	ReviewedAt    *time.Time `json:"reviewed_at"`
	// CanReview: chi legge può chiudere il riesame (responsabile dell'unità o chi amministra, mai chi ha chiesto).
	CanReview bool `json:"can_review"`
}

const accessSelect = `select x.id::text, x.member_id::text, m.display_name, r.name, x.unit_id::text, x.element_id::text, x.target_label, x.reason,
	x.starts_at, x.ends_at, x.ends_at > now() and coalesce(ra.revoked_at is null, true), x.review_status, x.review_outcome,
	coalesce(x.review_note, ''), rb.display_name, x.reviewed_at,
	x.review_status = 'open' and ($1::uuid is not null and x.member_id <> $1::uuid and $1::uuid = any(unit_manager_chain(x.owner_unit_id)))
from emergency_accesses x
join members m on m.tenant_id = x.tenant_id and m.id = x.member_id
join roles r on r.tenant_id = x.tenant_id and r.id = x.role_id
left join role_assignments ra on ra.tenant_id = x.tenant_id and ra.id = x.assignment_id
left join members rb on rb.tenant_id = x.tenant_id and rb.id = x.reviewed_by`

func scanAccesses(rows pgx.Rows, a engine.Actor) ([]Access, error) {
	out := []Access{}
	var x Access
	_, err := pgx.ForEachRow(rows, []any{&x.ID, &x.MemberID, &x.MemberName, &x.RoleName, &x.UnitID, &x.ElementID, &x.Target, &x.Reason,
		&x.StartsAt, &x.EndsAt, &x.Active, &x.ReviewStatus, &x.ReviewOutcome, &x.ReviewNote, &x.ReviewedBy, &x.ReviewedAt, &x.CanReview}, func() error {
		x.CanReview = x.CanReview || (x.ReviewStatus == "open" && engine.ActsAsAdmin(a))
		out = append(out, x)
		return nil
	})
	return out, err
}

// One legge un accesso d'emergenza.
func One(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (*Access, error) {
	rows, err := tx.Query(ctx, accessSelect+` where x.id = $2::uuid`, nullID(a.MemberID), id)
	if err != nil {
		return nil, err
	}
	list, err := scanAccesses(rows, a)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

func nullID(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// List elenca gli accessi d'emergenza. «mine»: i propri. «open» e «closed»: quelli da riesaminare o già riesaminati
// che chi legge può vedere: tutti per chi amministra, quelli delle proprie unità per un responsabile.
func List(ctx context.Context, tx pgx.Tx, a engine.Actor, scope string) ([]Access, error) {
	where := ` where x.member_id = $1::uuid`
	switch scope {
	case "open", "closed":
		where = ` where x.review_status = '` + scope + `'`
		if !engine.ActsAsAdmin(a) {
			where += ` and $1::uuid is not null and $1::uuid = any(unit_manager_chain(x.owner_unit_id))`
		}
	case "mine":
	default:
		return nil, invalid("validation.emergency.scope", "scope", "elenco non valido")
	}
	rows, err := tx.Query(ctx, accessSelect+where+` order by x.ends_at desc limit 500`, nullID(a.MemberID))
	if err != nil {
		return nil, err
	}
	return scanAccesses(rows, a)
}

// ReviewInput chiude il riesame: l'accesso era giustificato oppure no, con una nota.
type ReviewInput struct {
	Outcome string `json:"outcome"`
	Note    string `json:"note"`
}

// Review chiude il riesame di un accesso d'emergenza. Lo fa il responsabile dell'unità o chi amministra, non
// chi ha chiesto l'accesso. Se non era giustificato e l'accesso è ancora in corso, finisce subito.
func Review(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in ReviewInput) error {
	if !engine.IsUUID(id) {
		return engine.ErrNotFound
	}
	note := clean(in.Note)
	if in.Outcome != "justified" && in.Outcome != "not_justified" {
		return invalid("validation.emergency.outcome", "outcome", "esito: giustificato o non giustificato")
	}
	if note == "" || len([]rune(note)) > 2000 {
		return invalid("validation.emergency.note", "note", "scrivi la nota del riesame (al massimo 2000 caratteri)")
	}
	cur, err := One(ctx, tx, a, id)
	if err != nil {
		return err
	}
	if !cur.CanReview {
		if cur.ReviewStatus == "closed" {
			return invalid("validation.emergency.reviewed", "id", "il riesame è già chiuso")
		}
		return engine.ErrForbidden
	}
	if _, err := tx.Exec(ctx, `update emergency_accesses set review_status = 'closed', review_outcome = $2, review_note = $3,
		reviewed_by = $4, reviewed_at = now() where id = $1`, id, in.Outcome, note, nullID(a.MemberID)); err != nil {
		return err
	}
	if in.Outcome == "not_justified" && cur.Active {
		if _, err := tx.Exec(ctx, `update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(), revoked_by = $2,
			revoke_reason = left($3, 2000) where id = (select assignment_id from emergency_accesses where id = $1) and revoked_at is null`,
			id, nullID(a.MemberID), note); err != nil {
			return err
		}
	}
	return appendAudit(ctx, tx, a, "emergency.review", "emergency_access", id, map[string]any{"outcome": in.Outcome, "member_id": cur.MemberID})
}
