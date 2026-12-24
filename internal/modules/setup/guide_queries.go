package setup

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/setup/internal/setupsql"
	"regia/internal/platform/sqlval"
)

// Assignment è un incarico di configurazione assegnato al titolare di una delega.
type Assignment struct {
	Owner    string `json:"owner"`
	Area     string `json:"area"`
	Kind     string `json:"kind"`
	Key      string `json:"key"`
	State    string `json:"state"`
	Revision int    `json:"revision"`
}

// ChangeAssignment applica il cambio di stato di un incarico secondo il ruolo di chi lo chiede e
// restituisce le righe toccate (1 se la revisione era quella attesa). Un cambio non consentito torna
// engine.ErrForbidden.
func ChangeAssignment(ctx context.Context, tx pgx.Tx, memberID, owner string, revision int, state string, admin bool) (int64, error) {
	q := setupsql.New(tx)
	rev, revErr := sqlval.Int32(revision)
	switch {
	case admin && state == "open" && revision == 0:
		return q.OpenAssignment(ctx, setupsql.OpenAssignmentParams{MemberID: memberID, Owner: owner})
	case revErr != nil && (admin && (state == "cancel" || state == "done" || state == "open") || state == "review"):
		return 0, revErr
	case admin && state == "cancel":
		return q.CancelAssignment(ctx, setupsql.CancelAssignmentParams{Owner: owner, Revision: rev})
	case admin && (state == "done" || state == "open"):
		return q.SetAssignmentState(ctx, setupsql.SetAssignmentStateParams{MemberID: memberID, Owner: owner, Revision: rev, State: state})
	case state == "review":
		// Il titolare manda l'incarico in revisione; chi amministra può farlo per chiunque.
		return q.ReviewAssignment(ctx, setupsql.ReviewAssignmentParams{MemberID: memberID, Owner: owner, Revision: rev, State: state, Admin: admin})
	}
	return 0, engine.ErrForbidden
}

// Assignments elenca gli incarichi: tutti per chi amministra, altrimenti solo quelli del membro.
func Assignments(ctx context.Context, tx pgx.Tx, memberID string, admin bool) ([]Assignment, error) {
	rows, err := setupsql.New(tx).ListAssignments(ctx, setupsql.ListAssignmentsParams{MemberID: memberID, Admin: admin})
	if err != nil {
		return nil, err
	}
	out := make([]Assignment, len(rows))
	for i, r := range rows {
		out[i] = Assignment{Owner: r.Owner, Area: r.Area, Kind: r.Kind, Key: r.Key, State: r.State, Revision: int(r.Revision)}
	}
	return out, nil
}
