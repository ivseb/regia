package ai

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// timestamptz passa un istante facoltativo come parametro tipizzato: nil diventa NULL.
func timestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}
