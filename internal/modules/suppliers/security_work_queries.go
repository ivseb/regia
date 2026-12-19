package suppliers

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// WorkOption è una voce da scegliere (persona o cambiamento) nel conferimento di un incarico.
type WorkOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// WorkItem è un incarico di collaudo come lo vede il fornitore.
type WorkItem struct {
	ID          string     `json:"id"`
	Scope       string     `json:"scope"`
	Materials   string     `json:"materials"`
	ExpiresAt   time.Time  `json:"expires_at"`
	TakenAt     *time.Time `json:"taken_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	Report      string     `json:"report"`
}

// InternalWork è un incarico come lo vede chi lo ha conferito.
type InternalWork struct {
	WorkItem
	Person     string     `json:"person"`
	Change     string     `json:"change"`
	Test       string     `json:"test"`
	ApprovedAt *time.Time `json:"approved_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	Approver   string     `json:"approver"`
	Active     bool       `json:"active"`
	OtherID    string     `json:"-"`
}

const activePeopleSQL = `
 select sm.tenant_id, sm.member_id, sm.unit_id as supplier_id, s.name || ' · ' || m.display_name as person
 from unit_members sm
 join members m on m.tenant_id=sm.tenant_id and m.id=sm.member_id and m.member_type='supplier'
  and m.status='active' and (m.access_until is null or m.access_until > clock_timestamp())
 join org_units s on s.tenant_id=sm.tenant_id and s.id=sm.unit_id and s.kind='supplier' and not s.archived`

// Lo stesso vincolo applicativo vale per l'elenco, per il conferimento e per il portale.
const workLinkSQL = `
 select distinct x.tenant_id, x.element_id as test_id, c.id as change_id, c.ref, c.title, x.stage
 from ext_security_test x
 join elements t on t.tenant_id=x.tenant_id and t.id=x.element_id and t.deleted_at is null and not t.is_draft
 join relations r on r.tenant_id=x.tenant_id and r.target_id=any(x.application_ids)
 join elements app on app.tenant_id=x.tenant_id and app.id=r.target_id and app.deleted_at is null
 join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='change_concerns'
 join elements c on c.tenant_id=r.tenant_id and c.id=r.source_id and c.deleted_at is null and not c.is_draft
 join element_types ct on ct.tenant_id=c.tenant_id and ct.id=c.type_id and ct.key='change'
 where x.stage <> 'cancelled'`

const activeWork = `w.revoked_at is null and w.approved_at is null and w.expires_at > clock_timestamp()
 and exists (select 1 from (` + activePeopleSQL + `) u where u.tenant_id=w.tenant_id and u.supplier_id=w.supplier_id and u.member_id=w.recipient_id)
 and exists (select 1 from (` + workLinkSQL + `) lk where lk.tenant_id=w.tenant_id and lk.test_id=w.test_id and lk.change_id=w.change_id and lk.stage <> 'concluded')`
const workColumns = `w.id::text, w.scope, w.materials, w.expires_at, w.taken_at, w.submitted_at, coalesce(w.report,'')`

// WorkRecords elenca gli incarichi di un collaudo, o gli incarichi approvati di un cambiamento.
func WorkRecords(ctx context.Context, tx pgx.Tx, id string, atChange bool) ([]InternalWork, error) {
	filter, other := "w.test_id=$1", "w.change_id"
	if atChange {
		filter, other = "w.change_id=$1 and w.approved_at is not null", "w.test_id"
	}
	rows, err := tx.Query(ctx, `select `+workColumns+`, s.name || ' · ' || m.display_name, c.ref,t.ref,w.approved_at,w.revoked_at,coalesce(am.display_name,''), `+activeWork+`, `+other+`::text
 from supplier_security_work w
 join elements c on c.tenant_id=w.tenant_id and c.id=w.change_id and c.deleted_at is null
 join elements t on t.tenant_id=w.tenant_id and t.id=w.test_id and t.deleted_at is null
 join members m on m.tenant_id=w.tenant_id and m.id=w.recipient_id
 join org_units s on s.tenant_id=w.tenant_id and s.id=w.supplier_id
 left join members am on am.tenant_id=w.tenant_id and am.id=w.approved_by
 where `+filter+` order by w.created_at desc limit 200`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (InternalWork, error) {
		var x InternalWork
		err := row.Scan(&x.ID, &x.Scope, &x.Materials, &x.ExpiresAt, &x.TakenAt, &x.SubmittedAt, &x.Report, &x.Person, &x.Change, &x.Test, &x.ApprovedAt, &x.RevokedAt, &x.Approver, &x.Active, &x.OtherID)
		return x, err
	})
}

// ActivePeople elenca le persone dei fornitori a cui si può conferire un incarico.
func ActivePeople(ctx context.Context, tx pgx.Tx) ([]WorkOption, error) {
	rows, err := tx.Query(ctx, `select member_id::text,person from (`+activePeopleSQL+`) u order by lower(person),member_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[WorkOption])
}

// LinkedChanges elenca i cambiamenti collegati al collaudo a cui si può ancora conferire un incarico.
func LinkedChanges(ctx context.Context, tx pgx.Tx, test string) ([]WorkOption, error) {
	rows, err := tx.Query(ctx, `select change_id::text,ref || ' · ' || title from (`+workLinkSQL+`) lk where test_id=$1 and stage <> 'concluded' order by ref`, test)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[WorkOption])
}

// LockSecurityTest serializza anche il doppio invio della scheda del collaudo.
func LockSecurityTest(ctx context.Context, tx pgx.Tx, test string) error {
	_, err := tx.Exec(ctx, `select 1 from ext_security_test where element_id=$1 for update`, test)
	return err
}

// CreateWork conferisce l'incarico; senza righe (pgx.ErrNoRows) la persona o il cambiamento non sono ammessi o l'incarico c'è già.
func CreateWork(ctx context.Context, tx pgx.Tx, member, test, change, scope, materials string, expires time.Time, createdBy string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `insert into supplier_security_work (tenant_id,test_id,change_id,supplier_id,recipient_id,scope,materials,expires_at,created_by)
     select u.tenant_id,lk.test_id,lk.change_id,u.supplier_id,u.member_id,$4,$5,$6,$7
     from (`+activePeopleSQL+`) u join (`+workLinkSQL+`) lk on lk.tenant_id=u.tenant_id
     where u.member_id=$1 and lk.test_id=$2 and lk.change_id=$3 and lk.stage <> 'concluded'
       and not exists(select 1 from supplier_security_work w where w.recipient_id=$1 and w.test_id=$2 and w.change_id=$3
          and w.revoked_at is null and w.approved_at is null and (w.expires_at>now() or w.submitted_at is not null))
     returning id::text`, member, test, change, scope, materials, expires, createdBy).Scan(&id)
	return id, err
}

// LockWorkChange blocca l'incarico del collaudo e ne restituisce il cambiamento.
func LockWorkChange(ctx context.Context, tx pgx.Tx, id, test string) (string, error) {
	var changeID string
	err := tx.QueryRow(ctx, `select change_id::text from supplier_security_work where id=$1 and test_id=$2 for update`, id, test).Scan(&changeID)
	return changeID, err
}

// ReviewWork approva (approve) o revoca un incarico ancora aperto; restituisce le righe toccate.
func ReviewWork(ctx context.Context, tx pgx.Tx, id, test, member string, approve bool) (int64, error) {
	set, guard := "revoked_at=now(),revoked_by=$3", ""
	if approve {
		set = "approved_at=now(),approved_by=$3"
		guard = ` and w.submitted_at is not null and exists(select 1 from (` + workLinkSQL + `) lk where lk.test_id=w.test_id and lk.change_id=w.change_id)`
	}
	cmd, err := tx.Exec(ctx, `update supplier_security_work w set `+set+` where w.id=$1 and w.test_id=$2 and w.revoked_at is null and w.approved_at is null`+guard, id, test, member)
	if err != nil {
		return 0, err
	}
	return cmd.RowsAffected(), nil
}

// ExternalWork elenca gli incarichi attivi della persona del fornitore.
func ExternalWork(ctx context.Context, tx pgx.Tx, member string) ([]WorkItem, error) {
	rows, err := tx.Query(ctx, `select `+workColumns+` from supplier_security_work w
   where w.recipient_id=$1 and `+activeWork+` order by w.expires_at,w.created_at`, member)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[WorkItem])
}

// TakeWork prende in carico l'incarico; restituisce il collaudo (pgx.ErrNoRows se non è disponibile).
func TakeWork(ctx context.Context, tx pgx.Tx, member, id string) (string, error) {
	return deliver(ctx, tx, "taken_at=now()", "w.taken_at is null", member, id)
}

// ReturnWork consegna il rapporto dell'incarico preso in carico; restituisce il collaudo.
func ReturnWork(ctx context.Context, tx pgx.Tx, member, id, report string) (string, error) {
	return deliver(ctx, tx, "submitted_at=now(),report=$3", "w.taken_at is not null and w.submitted_at is null", member, id, report)
}

func deliver(ctx context.Context, tx pgx.Tx, set, guard string, args ...any) (string, error) {
	var testID string
	err := tx.QueryRow(ctx, `update supplier_security_work w set `+set+`
   where w.recipient_id=$1 and w.id=$2 and `+guard+` and `+activeWork+` returning w.test_id::text`, args...).Scan(&testID)
	return testID, err
}
