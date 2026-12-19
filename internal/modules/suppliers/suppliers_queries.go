// Package suppliers raccoglie le query dei fornitori delegati: l'anagrafica, gli affidamenti di
// applicazioni con data di fine, il perimetro di chi lavora per un fornitore e gli incarichi di
// collaudo di sicurezza. Un fornitore è un'unità dell'albero di tipo «supplier», le sue persone ne sono
// membri e un affidamento è un incarico del ruolo «Fornitore» sull'applicazione, con titolare l'unità.
package suppliers

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Row è un fornitore con i conteggi mostrati in elenco.
type Row struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Note        string    `json:"note"`
	Archived    bool      `json:"archived"`
	CreatedAt   time.Time `json:"created_at"`
	People      int       `json:"people"`
	ActiveApps  int       `json:"active_applications"`
	NextEndDate *string   `json:"next_end"`
}

// Person è una persona di un fornitore.
type Person struct {
	ID     string `json:"id"`
	Name   string `json:"display_name"`
	Email  string `json:"email"`
	Status string `json:"status"`
}

// Assignment è l'affidamento di un'applicazione a un fornitore, sempre con una data di fine.
type Assignment struct {
	ID         string     `json:"id"`
	SupplierID string     `json:"supplier_id"`
	Supplier   string     `json:"supplier"`
	AppID      string     `json:"application_id"`
	AppKey     string     `json:"application_key"`
	App        string     `json:"application"`
	StartsOn   string     `json:"starts_on"`
	EndsOn     string     `json:"ends_on"`
	Note       string     `json:"note"`
	GrantedBy  *string    `json:"granted_by"`
	CreatedAt  time.Time  `json:"created_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	RevokedBy  *string    `json:"revoked_by"`
	RevokeNote string     `json:"revoke_note"`
	State      string     `json:"state"` // active | scheduled | expired | revoked
}

// PortalApp è un'applicazione del perimetro con le vulnerabilità aperte, come la vede il portale.
type PortalApp struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	Criticality *string    `json:"criticality"`
	Team        *string    `json:"team"`
	EndsOn      string     `json:"ends_on"`
	Critical    int        `json:"critical"`
	High        int        `json:"high"`
	Medium      int        `json:"medium"`
	Low         int        `json:"low"`
	Overdue     int        `json:"overdue"`
	NextDue     *time.Time `json:"next_due"`
}

// supplierRole: gli incarichi del ruolo «Fornitore» sulle applicazioni, cioè gli affidamenti.
const supplierRole = `(select id from roles where key = 'supplier')`

// Le date dell'affidamento sono giorni: l'inizio è il primo giorno valido, la fine il primo giorno che non lo è più.
const rowSQL = `
	select s.id::text, s.name, s.note, s.archived, s.created_at,
	       (select count(*) from unit_members sm join members m on m.tenant_id = sm.tenant_id and m.id = sm.member_id
	          where sm.unit_id = s.id and m.status in ('active', 'invited'))::int,
	       (select count(distinct sa.element_id) from role_assignments sa where sa.holder_unit_id = s.id and sa.role_id = ` + supplierRole + `
	          and assignment_active(sa.valid_from, sa.expires_at))::int,
	       (select to_char(min(sa.expires_at), 'YYYY-MM-DD') from role_assignments sa where sa.holder_unit_id = s.id
	          and sa.role_id = ` + supplierRole + ` and sa.revoked_at is null and sa.expires_at > now())
	from org_units s`

const assignmentSQL = `
	select sa.id::text, s.id::text, s.name, e.id::text, e.ref, e.title, to_char(sa.valid_from, 'YYYY-MM-DD'), to_char(sa.expires_at, 'YYYY-MM-DD'),
	       coalesce(sa.reason, ''), g.display_name, sa.created_at, sa.revoked_at, rv.display_name, coalesce(sa.revoke_reason, ''),
	       case when sa.revoked_at is not null then 'revoked'
	            when now() < sa.valid_from then 'scheduled'
	            when now() >= sa.expires_at then 'expired' else 'active' end
	from role_assignments sa
	join org_units s on s.tenant_id = sa.tenant_id and s.id = sa.holder_unit_id
	join elements e on e.tenant_id = sa.tenant_id and e.id = sa.element_id
	left join members g on g.tenant_id = sa.tenant_id and g.id = sa.granted_by
	left join members rv on rv.tenant_id = sa.tenant_id and rv.id = sa.revoked_by`

func scanRow(row pgx.Row) (Row, error) {
	var o Row
	err := row.Scan(&o.ID, &o.Name, &o.Note, &o.Archived, &o.CreatedAt, &o.People, &o.ActiveApps, &o.NextEndDate)
	return o, err
}

func listAssignments(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]Assignment, error) {
	rows, err := tx.Query(ctx, assignmentSQL+" "+where, args...)
	if err != nil {
		return nil, err
	}
	out := []Assignment{}
	for rows.Next() {
		var a Assignment
		if err := rows.Scan(&a.ID, &a.SupplierID, &a.Supplier, &a.AppID, &a.AppKey, &a.App, &a.StartsOn, &a.EndsOn, &a.Note, &a.GrantedBy,
			&a.CreatedAt, &a.RevokedAt, &a.RevokedBy, &a.RevokeNote, &a.State); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	rows.Close()
	return out, rows.Err()
}

// List elenca i fornitori, quelli attivi per primi.
func List(ctx context.Context, tx pgx.Tx) ([]Row, error) {
	rows, err := tx.Query(ctx, rowSQL+" where s.kind = 'supplier' order by s.archived, lower(s.name)")
	if err != nil {
		return nil, err
	}
	items := []Row{}
	for rows.Next() {
		o, err := scanRow(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, o)
	}
	rows.Close()
	return items, rows.Err()
}

// Create inserisce un fornitore; il nome duplicato restituisce l'errore del database (violazione di unicità).
func Create(ctx context.Context, tx pgx.Tx, name, note string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `insert into org_units (tenant_id, name, kind, note, visibility) values (app_tenant(), $1, 'supplier', $2, 'restricted') returning id::text`,
		name, note).Scan(&id)
	return id, err
}

// ByID legge un fornitore per identificativo.
func ByID(ctx context.Context, tx pgx.Tx, id string) (Row, error) {
	return scanRow(tx.QueryRow(ctx, rowSQL+" where s.kind = 'supplier' and s.id = $1", id))
}

// ByIDText legge un fornitore da un identificativo ricevuto come testo (percorso della richiesta).
func ByIDText(ctx context.Context, tx pgx.Tx, id string) (Row, error) {
	return scanRow(tx.QueryRow(ctx, rowSQL+" where s.kind = 'supplier' and s.id::text = $1", id))
}

// People elenca le persone del fornitore, quelle attive per prime.
func People(ctx context.Context, tx pgx.Tx, supplier string) ([]Person, error) {
	rows, err := tx.Query(ctx, `select m.id::text, m.display_name, coalesce(m.email, ''), m.status
			from unit_members sm join members m on m.tenant_id = sm.tenant_id and m.id = sm.member_id
			where sm.unit_id = $1 order by m.status = 'active' desc, lower(m.display_name)`, supplier)
	if err != nil {
		return nil, err
	}
	people := []Person{}
	for rows.Next() {
		var o Person
		if err := rows.Scan(&o.ID, &o.Name, &o.Email, &o.Status); err != nil {
			rows.Close()
			return nil, err
		}
		people = append(people, o)
	}
	rows.Close()
	return people, rows.Err()
}

// AssignmentsOfSupplier elenca gli affidamenti di un fornitore, quelli in corso per primi.
func AssignmentsOfSupplier(ctx context.Context, tx pgx.Tx, supplier string) ([]Assignment, error) {
	return listAssignments(ctx, tx, "where sa.role_id = "+supplierRole+" and sa.holder_unit_id = $1 order by sa.revoked_at is not null, sa.expires_at desc, lower(e.title)", supplier)
}

// AssignmentByID legge un affidamento; se non esiste la lista è vuota.
func AssignmentByID(ctx context.Context, tx pgx.Tx, id string) ([]Assignment, error) {
	return listAssignments(ctx, tx, "where sa.role_id = "+supplierRole+" and sa.id = $1", id)
}

// AssignmentsOfApplication elenca gli affidamenti di un'applicazione, indicata per identificativo o chiave.
func AssignmentsOfApplication(ctx context.Context, tx pgx.Tx, app string) ([]Assignment, error) {
	return listAssignments(ctx, tx, "where sa.role_id = "+supplierRole+" and (sa.element_id::text = $1 or sa.element_id = element_ref_id($1)) order by sa.revoked_at is not null, sa.expires_at desc", app)
}

// ActiveAssignments elenca gli affidamenti in corso di tutti i fornitori.
func ActiveAssignments(ctx context.Context, tx pgx.Tx) ([]Assignment, error) {
	return listAssignments(ctx, tx, "where sa.role_id = "+supplierRole+" and sa.revoked_at is null and sa.expires_at > now() order by lower(s.name), lower(e.title)")
}

// LockID blocca il fornitore per la modifica e ne restituisce l'identificativo.
func LockID(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	var cur string
	err := tx.QueryRow(ctx, "select id::text from org_units where kind = 'supplier' and id::text = $1 for update", id).Scan(&cur)
	return cur, err
}

// Rename cambia il nome; un nome già usato restituisce la violazione di unicità del database.
func Rename(ctx context.Context, tx pgx.Tx, id, name string) error {
	_, err := tx.Exec(ctx, "update org_units set name = $2 where kind = 'supplier' and id = $1", id, name)
	return err
}

// SetNote cambia la nota del fornitore.
func SetNote(ctx context.Context, tx pgx.Tx, id, note string) error {
	_, err := tx.Exec(ctx, "update org_units set note = $2 where kind = 'supplier' and id = $1", id, note)
	return err
}

// SetArchived archivia o riattiva il fornitore; da archiviato perde subito il perimetro, gli affidamenti restano nella storia.
func SetArchived(ctx context.Context, tx pgx.Tx, id string, archived bool) error {
	_, err := tx.Exec(ctx, "update org_units set archived = $2 where kind = 'supplier' and id = $1", id, archived)
	return err
}

// IsArchived dice se il fornitore è archiviato.
func IsArchived(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var archived bool
	err := tx.QueryRow(ctx, "select archived from org_units where kind = 'supplier' and id::text = $1", id).Scan(&archived)
	return archived, err
}

// IDAndArchived restituisce identificativo e stato di archiviazione del fornitore.
func IDAndArchived(ctx context.Context, tx pgx.Tx, id string) (supplierID string, archived bool, err error) {
	err = tx.QueryRow(ctx, "select id::text, archived from org_units where kind = 'supplier' and id::text = $1", id).Scan(&supplierID, &archived)
	return
}

// ApplicationID risolve un'applicazione del catalogo da identificativo o chiave.
func ApplicationID(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	var appID string
	err := tx.QueryRow(ctx, `select e.id::text from elements e join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
			where (e.id::text = $1 or e.id = element_ref_id($1)) and e.deleted_at is null`, ref).Scan(&appID)
	return appID, err
}

// Today restituisce la data di oggi secondo il database, lo stesso giorno che decide se un affidamento è in corso.
func Today(ctx context.Context, tx pgx.Tx) (string, error) {
	var today string
	err := tx.QueryRow(ctx, `select to_char(current_date, 'YYYY-MM-DD')`).Scan(&today)
	return today, err
}

// Assign crea l'affidamento; un affidamento già in corso restituisce la violazione di unicità.
func Assign(ctx context.Context, tx pgx.Tx, supplier, app string, starts, ends time.Time, note, grantedBy string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `insert into role_assignments (tenant_id, role_id, holder_unit_id, element_id, valid_from, expires_at, origin, reason, granted_by)
			values (app_tenant(), `+supplierRole+`, $1, $2, $3::date::timestamptz, $4::date::timestamptz, 'manual', nullif($5, ''), nullif($6, '')::uuid)
			returning id::text`,
		supplier, app, starts.Format(time.DateOnly), ends.Format(time.DateOnly), note, grantedBy).Scan(&id)
	return id, err
}

// Revoke revoca un affidamento ancora valido e ne restituisce fornitore e applicazione.
func Revoke(ctx context.Context, tx pgx.Tx, id, revokedBy, note string) (assignmentID, supplierID, appID string, err error) {
	err = tx.QueryRow(ctx, `update role_assignments set revoked_at = now(), revoked_by = nullif($2, '')::uuid, revoke_reason = nullif($3, ''),
			expires_at = greatest(valid_from, least(expires_at, now()))
			where role_id = `+supplierRole+` and id::text = $1 and revoked_at is null returning id::text, holder_unit_id::text, element_id::text`,
		id, revokedBy, note).Scan(&assignmentID, &supplierID, &appID)
	return
}

// Perimeter elenca le applicazioni affidate alla persona del fornitore.
func Perimeter(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	rows, err := tx.Query(ctx, "select id::text from perimeter_apps($1::uuid) as id", memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// SupplierNameOfMember restituisce il nome del fornitore della persona (nil se non ne ha).
func SupplierNameOfMember(ctx context.Context, tx pgx.Tx, memberID string) (*string, error) {
	var name *string
	err := tx.QueryRow(ctx, `select s.name from unit_members sm join org_units s on s.tenant_id = sm.tenant_id and s.id = sm.unit_id
			where s.kind = 'supplier' and sm.member_id = $1::uuid`, memberID).Scan(&name)
	return name, err
}

// PortalApps elenca le applicazioni del perimetro con le vulnerabilità aperte per gravità.
func PortalApps(ctx context.Context, tx pgx.Tx, memberID string) ([]PortalApp, error) {
	rows, err := tx.Query(ctx, `
			with apps as (select perimeter_apps($1::uuid) as id),
			ends as (select sa.element_id as id, to_char(max(sa.expires_at), 'YYYY-MM-DD') as ends_on
			         from role_assignments sa join unit_members sm on sm.tenant_id = sa.tenant_id and sm.unit_id = sa.holder_unit_id
			         where sa.role_id = `+supplierRole+` and sm.member_id = $1::uuid and assignment_active(sa.valid_from, sa.expires_at)
			         group by 1)
			select e.id::text, e.ref, e.title, a.criticality, t.name, coalesce(en.ends_on, ''),
			       count(f.id) filter (where f.severity = 'critical')::int, count(f.id) filter (where f.severity = 'high')::int,
			       count(f.id) filter (where f.severity = 'medium')::int, count(f.id) filter (where f.severity = 'low')::int,
			       count(f.id) filter (where f.due_at < now())::int, min(f.due_at)
			from apps join elements e on e.id = apps.id and e.deleted_at is null
			left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
			left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
			left join ends en on en.id = e.id
			left join findings f on f.tenant_id = e.tenant_id and f.application_element_id = e.id
			     and f.stage in ('open', 'taken', 'in_progress') and f.severity <> 'info'
			group by e.id, e.ref, e.title, a.criticality, t.name, en.ends_on
			order by lower(e.title)`, memberID)
	if err != nil {
		return nil, err
	}
	apps := []PortalApp{}
	for rows.Next() {
		var o PortalApp
		if err := rows.Scan(&o.ID, &o.Key, &o.Title, &o.Criticality, &o.Team, &o.EndsOn, &o.Critical, &o.High, &o.Medium, &o.Low, &o.Overdue, &o.NextDue); err != nil {
			rows.Close()
			return nil, err
		}
		apps = append(apps, o)
	}
	rows.Close()
	return apps, rows.Err()
}

// FindingsInPerimeter conta quante delle vulnerabilità indicate sono di applicazioni del perimetro.
func FindingsInPerimeter(ctx context.Context, tx pgx.Tx, memberID string, ids []string) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `select count(*) from findings f where f.id::text = any($1::text[])
		and f.application_element_id in (select perimeter_apps($2::uuid))`, ids, memberID).Scan(&n)
	return n, err
}
