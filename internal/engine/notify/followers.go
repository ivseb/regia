package notify

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify/internal/notifysql"
)

// Follower è una persona che segue un elemento, con il motivo.
type Follower struct {
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
	// Reason: watcher (lo segue di sua scelta o l'ha aggiunta qualcuno), reporter (l'ha segnalato) o stakeholder.
	Reason string `json:"reason"`
}

// Followers elenca chi segue l'elemento (al massimo 200), per nome.
func Followers(ctx context.Context, tx pgx.Tx, elementID string) ([]Follower, error) {
	rows, err := notifysql.New(tx).ListFollowers(ctx, elementID)
	out := make([]Follower, 0, len(rows))
	for _, r := range rows {
		out = append(out, Follower{MemberID: r.MemberID, Name: r.DisplayName, Reason: r.Reason})
	}
	return out, err
}

// MemberCanRead dice se la persona può leggere l'elemento (la stessa regola degli avvisi).
func MemberCanRead(ctx context.Context, tx pgx.Tx, elementID, memberID string) (bool, error) {
	return notifysql.New(tx).MemberCanRead(ctx, notifysql.MemberCanReadParams{ElementID: elementID, MemberID: memberID})
}
