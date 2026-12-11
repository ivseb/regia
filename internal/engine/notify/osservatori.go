package notify

import (
	"context"

	"github.com/jackc/pgx/v5"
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
	rows, err := tx.Query(ctx, `
		with f as (`+followersSQL+`)
		select m.id::text, m.display_name,
		       case when exists (select 1 from watchers w where w.element_id = $1 and w.member_id = m.id and not w.muted) then 'watcher'
		            when exists (select 1 from elements e where e.id = $1 and e.reporter_id = m.id) then 'reporter'
		            else 'stakeholder' end
		from f join members m on m.id = f.member_id and m.status = 'active'
		order by lower(m.display_name), m.id limit 200`, elementID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Follower])
	if out == nil {
		out = []Follower{}
	}
	return out, err
}

// MemberCanRead dice se la persona può leggere l'elemento (la stessa regola degli avvisi).
func MemberCanRead(ctx context.Context, tx pgx.Tx, elementID, memberID string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from members m where m.id = $2 and m.status = 'active' and `+canReadSQL+`)`, elementID, memberID).Scan(&ok)
	return ok, err
}
