package setup

import (
	"context"
	"encoding/json"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/setup/internal/setupsql"
	"regia/internal/platform/sqlval"
)

// ReadGuide legge le scelte salvate della guida: la revisione, il piano (nel valore puntato da plan) e
// la data di aggiornamento. Se non c'è niente di salvato torna pgx.ErrNoRows.
func ReadGuide(ctx context.Context, tx pgx.Tx, plan any) (revision int, updated *time.Time, err error) {
	row, err := setupsql.New(tx).ReadGuide(ctx)
	if err != nil {
		return 0, nil, err
	}
	// Il piano letto sostituisce per intero i valori di partenza del chiamante: una scelta assente nel
	// documento salvato resta vuota, non prende il valore predefinito.
	if v := reflect.ValueOf(plan); v.Kind() == reflect.Pointer && !v.IsNil() {
		v.Elem().SetZero()
	}
	if err = json.Unmarshal(row.Plan, plan); err != nil {
		return 0, nil, err
	}
	return int(row.Revision), &row.UpdatedAt, nil
}

// SaveGuide salva il piano se la revisione è quella attesa (0 = prima scrittura); restituisce le righe
// toccate, che sono 0 quando un altro utente ha già cambiato la guida.
func SaveGuide(ctx context.Context, tx pgx.Tx, plan any, revision int) (int64, error) {
	raw, err := json.Marshal(plan)
	if err != nil {
		return 0, err
	}
	rev, err := sqlval.Int32(revision)
	if err != nil {
		return 0, err
	}
	return setupsql.New(tx).SaveGuide(ctx, setupsql.SaveGuideParams{Plan: raw, Revision: rev})
}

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
