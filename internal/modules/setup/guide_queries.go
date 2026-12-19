package setup

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// ReadGuide legge le scelte salvate della guida: la revisione, il piano (nel valore puntato da plan) e
// la data di aggiornamento. Se non c'è niente di salvato torna pgx.ErrNoRows.
func ReadGuide(ctx context.Context, tx pgx.Tx, plan any) (revision int, updated *time.Time, err error) {
	err = tx.QueryRow(ctx, "select revision,plan,updated_at from setup_guide").Scan(&revision, plan, &updated)
	return revision, updated, err
}

// SaveGuide salva il piano se la revisione è quella attesa (0 = prima scrittura); restituisce le righe
// toccate, che sono 0 quando un altro utente ha già cambiato la guida.
func SaveGuide(ctx context.Context, tx pgx.Tx, plan any, revision int) (int64, error) {
	tag, err := tx.Exec(ctx, `insert into setup_guide(tenant_id,plan)
 select app_tenant(),$1::jsonb where $2::int=0 or exists(select from setup_guide where revision=$2)
 on conflict(tenant_id) do update set plan=excluded.plan,revision=setup_guide.revision+1,updated_at=now()
 where setup_guide.revision=$2`, plan, revision)
	return tag.RowsAffected(), err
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

// Il titolare di una delega è il membro, uno dei suoi gruppi o una delle sue unità.
const myTasks = `assignment_held(o.member_id,o.group_id,o.holder_unit_id,$1::uuid)`

// ChangeAssignment applica il cambio di stato di un incarico secondo il ruolo di chi lo chiede e
// restituisce le righe toccate (1 se la revisione era quella attesa). Un cambio non consentito torna
// engine.ErrForbidden.
func ChangeAssignment(ctx context.Context, tx pgx.Tx, memberID, owner string, revision int, state string, admin bool) (int64, error) {
	var sql string
	args := []any{memberID, owner, revision, state}
	switch {
	case admin && state == "open" && revision == 0:
		args = []any{memberID, owner}
		sql = `insert into setup_assignments(tenant_id,owner_id,changed_by)
 select app_tenant(),id,$1 from config_assignments where id=$2
 on conflict do nothing`
	case admin && state == "cancel":
		args = []any{owner, revision}
		sql = `delete from setup_assignments where owner_id=$1 and revision=$2`
	case admin && (state == "done" || state == "open"):
		sql = `update setup_assignments set changed_by=$1,state=$4,revision=revision+1,changed_at=now()
 where owner_id=$2 and revision=$3 and state<>$4`
	case state == "review":
		// Il titolare manda l'incarico in revisione; chi amministra può farlo per chiunque.
		args = append(args, admin)
		sql = `update setup_assignments i set changed_by=$1,state=$4,revision=i.revision+1,changed_at=now()
 from config_assignments o where i.owner_id=o.id and i.owner_id=$2 and i.revision=$3 and i.state='open' and ($5::bool or ` + myTasks + `)`
	default:
		return 0, engine.ErrForbidden
	}
	tag, err := tx.Exec(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// Assignments elenca gli incarichi: tutti per chi amministra, altrimenti solo quelli del membro.
func Assignments(ctx context.Context, tx pgx.Tx, memberID string, admin bool) ([]Assignment, error) {
	rows, err := tx.Query(ctx, `select o.id::text,o.area,o.kind,o.key,i.state,i.revision from setup_assignments i
 join config_assignments o on o.id=i.owner_id where $2::bool or `+myTasks+` order by o.area,o.id`, memberID, admin)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Assignment])
}
