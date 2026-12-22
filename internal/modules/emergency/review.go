package emergency

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/emergency/internal/emergencysql"
	"regia/internal/platform/sqlval"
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

// withAdminReview aggiunge il riesame a chi amministra: la query sa solo dei responsabili dell'unità.
func withAdminReview(x Access, a engine.Actor) Access {
	x.CanReview = x.CanReview || (x.ReviewStatus == "open" && engine.ActsAsAdmin(a))
	return x
}

// One legge un accesso d'emergenza.
func One(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (*Access, error) {
	row, err := emergencysql.New(tx).AccessByID(ctx, emergencysql.AccessByIDParams{Me: sqlval.OptionalString(a.MemberID), ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	x := withAdminReview(Access(row), a)
	return &x, nil
}

// List elenca gli accessi d'emergenza. «mine»: i propri. «open» e «closed»: quelli da riesaminare o già riesaminati
// che chi legge può vedere: tutti per chi amministra, quelli delle proprie unità per un responsabile.
func List(ctx context.Context, tx pgx.Tx, a engine.Actor, scope string) ([]Access, error) {
	switch scope {
	case "open", "closed", "mine":
	default:
		return nil, invalid("validation.emergency.scope", "scope", "elenco non valido")
	}
	rows, err := emergencysql.New(tx).ListAccesses(ctx, emergencysql.ListAccessesParams{Me: sqlval.OptionalString(a.MemberID), Scope: scope, AllUnits: engine.ActsAsAdmin(a)})
	if err != nil {
		return nil, err
	}
	out := []Access{}
	for _, r := range rows {
		out = append(out, withAdminReview(Access(r), a))
	}
	return out, nil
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
	q := emergencysql.New(tx)
	if err := q.CloseReview(ctx, emergencysql.CloseReviewParams{ID: id, ReviewOutcome: &in.Outcome, ReviewNote: &note, ReviewedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return err
	}
	if in.Outcome == "not_justified" && cur.Active {
		if err := q.RevokeAccessAssignment(ctx, emergencysql.RevokeAccessAssignmentParams{AccessID: id, RevokedBy: sqlval.OptionalString(a.MemberID), Note: note}); err != nil {
			return err
		}
	}
	return appendAudit(ctx, tx, a, "emergency.review", "emergency_access", id, reviewAudit{Outcome: in.Outcome, MemberID: cur.MemberID})
}
