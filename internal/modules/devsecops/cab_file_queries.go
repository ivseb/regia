package devsecops

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// CABTask è un punto all'ordine del giorno di una riunione CAB che riguarda un change.
type CABTask struct {
	Meeting string    `json:"meeting"`
	Body    string    `json:"body"`
	At      time.Time `json:"at"`
	Key     string    `json:"key"`
	Title   string    `json:"title"`
	Purpose string    `json:"purpose"`
	Outcome string    `json:"outcome"`
	Version string    `json:"version,omitempty"`
}

// CABTasks elenca i punti del change indicato (ref) o, senza ref, quelli ancora aperti di cui la persona
// è presidente, segretaria o convocata.
func CABTasks(ctx context.Context, tx pgx.Tx, ref, memberID string) ([]CABTask, error) {
	rows, err := tx.Query(ctx, `select m.id::text,b.name,m.scheduled_at,e.ref,e.title,i.purpose,coalesce(i.outcome,''),
 coalesce((select v.version from cab_reviews v join changes c on c.id=v.change_id and c.tenant_id=v.tenant_id
 where v.meeting_id=m.id and c.element_id=e.id order by v.reviewed_at desc limit 1),'')
 from meetings m join governance_bodies b on b.tenant_id=m.tenant_id and b.id=m.body_id
 join meeting_items i on i.tenant_id=m.tenant_id and i.meeting_id=m.id
 join elements e on e.id=i.element_id and e.tenant_id=i.tenant_id and e.deleted_at is null
 join element_types t on t.id=e.type_id and t.tenant_id=e.tenant_id and t.key='change'
 where b.kind=any($1) and m.status<>'cancelled' and
 (($2<>'' and e.ref=$2) or ($2='' and i.outcome is null and m.status in ('planned','convened','held') and
 (b.chair_id::text=$3 or b.secretary_id::text=$3 or exists(select 1 from meeting_attendance ma where ma.meeting_id=m.id and ma.member_id::text=$3))))
 order by m.scheduled_at desc,m.id,e.ref limit 200`, cabKinds, ref, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CABTask])
}

// HandoffTickets elenca i ticket esterni collegati ai riferimenti del change.
func HandoffTickets(ctx context.Context, tx pgx.Tx, refs []string) ([]string, error) {
	rows, err := tx.Query(ctx, `select distinct ticket from cve_handoffs where upper(change_ref)=any($1) and ticket<>'' order by ticket`, refs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// LastCABReview legge l'ultima revisione del fascicolo fatta dalla persona; senza revisioni restituisce pgx.ErrNoRows.
func LastCABReview(ctx context.Context, tx pgx.Tx, changeID, memberID string) (version string, at *time.Time, sections map[string]string, err error) {
	err = tx.QueryRow(ctx, `select version,reviewed_at,sections from cab_reviews where change_id=$1 and member_id::text=$2 order by reviewed_at desc,id limit 1`, changeID, memberID).Scan(&version, &at, &sections)
	return
}

// InsertCABReview registra che la persona ha visto la versione del fascicolo (la riunione è facoltativa).
func InsertCABReview(ctx context.Context, tx pgx.Tx, changeID, memberID, meeting, version string, sections map[string]string) error {
	_, err := tx.Exec(ctx, `insert into cab_reviews(tenant_id,change_id,member_id,meeting_id,version,sections)
 values(app_tenant(),$1,$2,nullif($3,'')::uuid,$4,$5)`, changeID, memberID, meeting, version, sections)
	return err
}

// IsCABMeeting dice se l'identificativo è una riunione CAB con soli change o modelli di change all'ordine del giorno.
func IsCABMeeting(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists(select 1 from meetings m join governance_bodies b on b.tenant_id=m.tenant_id and b.id=m.body_id
 where m.id::text=$1 and b.kind=any($2) and not exists(
 select 1 from meeting_items i join elements e on e.tenant_id=i.tenant_id and e.id=i.element_id
 join element_types t on t.tenant_id=e.tenant_id and t.id=e.type_id
 where i.meeting_id=m.id and t.key not in ('change','change_model')))`, id, cabKinds).Scan(&ok)
	return ok, err
}

// IsCABBody dice se l'identificativo è un organo di tipo CAB.
func IsCABBody(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists(select 1 from governance_bodies where id::text=$1 and kind=any($2))`, id, cabKinds).Scan(&ok)
	return ok, err
}

// IsChangeSubject dice se l'elemento è un change o un modello di change non eliminato.
func IsChangeSubject(ctx context.Context, tx pgx.Tx, elementID string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists(select 1 from elements e join element_types t on t.id=e.type_id and t.tenant_id=e.tenant_id where e.id=$1 and e.deleted_at is null and t.key in ('change','change_model'))`, elementID).Scan(&ok)
	return ok, err
}
