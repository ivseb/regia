package discovery

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Head è la riga di un'area di lavoro così come la vede la persona che la apre.
type Head struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Goal     string    `json:"goal"`
	Access   string    `json:"access"`
	Rev      int       `json:"rev"`
	Archived bool      `json:"archived"`
	Changed  time.Time `json:"changed"`
	Unread   bool      `json:"unread"`
}

// Person è una persona legata a un'area di lavoro (proprietario, invitato o creatore).
type Person struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Access string `json:"access"`
}

// L'accesso effettivo dipende dall'accesso d'emergenza della sessione, dal proprietario e dall'invito:
// lo calcola il database perché la visibilità si decide con le stesse regole di sicurezza della riga.
const roleExpr = `case
 when exists(select from discovery_overrides o where o.discovery_id=d.id and o.member_id=app_member() and o.session_hash=current_setting('regia.discovery_override',true) and o.expires>now()) then 'admin'
 when d.owner_id=app_member() then 'owner'
 else coalesce((select access from discovery_members where discovery_id=d.id and member_id=app_member()),'') end`

const recordQuery = `select n.id::text,n.kind,n.version,m.display_name,n.added,n.content from discovery_notes n join members m on m.id=n.author_id where n.discovery_id=$1 `
const sourceQuery = `select s.id::text,s.version,m.display_name,s.title,s.kind,s.private,s.added,s.author_id=app_member(),s.body from discovery_sources s join members m on m.id=s.author_id where s.discovery_id=$1 `

// SetOverrideSession registra nella transazione la sessione che può usare l'accesso d'emergenza.
func SetOverrideSession(ctx context.Context, tx pgx.Tx, session string) error {
	_, err := tx.Exec(ctx, `select set_config('regia.discovery_override',$1,true)`, session)
	return err
}

// LoadHead legge un'area di lavoro visibile; con lock la blocca per la modifica.
func LoadHead(ctx context.Context, tx pgx.Tx, id string, lock bool) (Head, error) {
	var h Head
	q := `select d.id::text,d.title,d.goal,` + roleExpr + `,d.rev,d.archived,d.changed,coalesce((select r.rev from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member()),0)<d.rev from discoveries d where d.id=$1 and discovery_visible(d.id)`
	if lock {
		q += " for update"
	}
	err := tx.QueryRow(ctx, q, id).Scan(&h.ID, &h.Title, &h.Goal, &h.Access, &h.Rev, &h.Archived, &h.Changed, &h.Unread)
	return h, err
}

// CreatorsAndRepositories dice se la persona può creare aree di lavoro e quali archivi sono configurati.
func CreatorsAndRepositories(ctx context.Context, tx pgx.Tx) (create bool, repos []string, err error) {
	err = tx.QueryRow(ctx, `select exists(select from discovery_config where app_member()=any(creators)),coalesce((select repositories from discovery_config),'{}')`).Scan(&create, &repos)
	return
}

// ListHeads elenca le aree visibili il cui titolo contiene il testo cercato.
func ListHeads(ctx context.Context, tx pgx.Tx, q string, offset int) ([]Head, error) {
	rows, err := tx.Query(ctx, `select id::text,title,left(goal,200),`+roleExpr+`,rev,archived,changed,coalesce((select r.rev from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member()),0)<d.rev from discoveries d where discovery_visible(id) and position(lower($1) in lower(title))>0 order by archived,changed desc,id limit 51 offset $2`, q, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Head])
}

// ListCreators elenca chi può creare aree di lavoro.
func ListCreators(ctx context.Context, tx pgx.Tx) ([]Person, error) {
	rows, err := tx.Query(ctx, `select id::text,display_name,'creator' from members where id=any((select creators from discovery_config)::uuid[]) order by display_name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Person])
}

// IsActiveStandardMember controlla che la persona indicata sia attiva e di tipo standard.
func IsActiveStandardMember(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists(select from members where id=$1 and status='active' and member_type='standard')`, id).Scan(&ok)
	return ok, err
}

// CurrentMemberStillActive ricontrolla, a lavoro del fornitore finito, che chi chiede abbia ancora l'accesso.
func CurrentMemberStillActive(ctx context.Context, tx pgx.Tx) (bool, error) {
	var active bool
	err := tx.QueryRow(ctx, `select exists(select from members where id=app_member() and member_type='standard' and status='active' and (access_until is null or access_until>now()))`).Scan(&active)
	return active, err
}

// CreateSpace crea un'area di lavoro se la persona può farlo (amministratore o creatore); senza diritto non restituisce righe.
func CreateSpace(ctx context.Context, tx pgx.Tx, title, goal string, admin bool) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `insert into discoveries(owner_id,title,goal) select app_member(),$1,$2 where $3 or exists(select from discovery_config where app_member()=any(creators)) returning id::text`, title, goal, admin).Scan(&id)
	return id, err
}

// EnsureConfig crea la riga di configurazione dell'organizzazione se manca.
func EnsureConfig(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `insert into discovery_config default values on conflict do nothing`)
	return err
}

// SetRepositories sostituisce l'elenco degli archivi consultabili.
func SetRepositories(ctx context.Context, tx pgx.Tx, repos []string) error {
	_, err := tx.Exec(ctx, `update discovery_config set repositories=$1`, repos)
	return err
}

// SetCreator aggiunge o toglie una persona dai creatori.
func SetCreator(ctx context.Context, tx pgx.Tx, member string, grant bool) error {
	_, err := tx.Exec(ctx, `update discovery_config set creators=case when $2 then array_append(array_remove(creators,$1::uuid),$1) else array_remove(creators,$1) end`, member, grant)
	return err
}

// UpsertOverride apre o rinnova l'accesso d'emergenza dell'amministratore per quindici minuti.
func UpsertOverride(ctx context.Context, tx pgx.Tx, id, session, reason string) error {
	_, err := tx.Exec(ctx, `insert into discovery_overrides(discovery_id,member_id,session_hash,reason,expires)
 select id,app_member(),$2,$3,now()+interval '15 min' from discoveries where id=$1
 on conflict(tenant_id,discovery_id,member_id,session_hash) do update set reason=excluded.reason,expires=excluded.expires`, id, session, reason)
	return err
}

// EndOverride chiude l'accesso d'emergenza della sessione.
func EndOverride(ctx context.Context, tx pgx.Tx, id, session string) error {
	_, err := tx.Exec(ctx, `delete from discovery_overrides where discovery_id=$1 and member_id=app_member() and session_hash=$2`, id, session)
	return err
}

// SourceVersions elenca le versioni di una fonte, dalla più recente.
func SourceVersions(ctx context.Context, tx pgx.Tx, id, entry string) ([]Source, error) {
	rows, err := tx.Query(ctx, sourceQuery+`and s.id=$2 order by s.version desc limit 10`, id, entry)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Source])
}

// RecordVersions elenca le versioni di una nota, dalla più recente.
func RecordVersions(ctx context.Context, tx pgx.Tx, id, entry string) ([]Record, error) {
	rows, err := tx.Query(ctx, recordQuery+`and n.id=$2 order by n.version desc limit 50`, id, entry)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Record])
}

// ListPeople elenca proprietario e invitati di un'area.
func ListPeople(ctx context.Context, tx pgx.Tx, id string) ([]Person, error) {
	rows, err := tx.Query(ctx, `select member_id::text,display_name,access from (select owner_id member_id,'owner' access from discoveries where id=$1 union all select member_id,access from discovery_members where discovery_id=$1) a join members m on m.id=a.member_id order by access='owner' desc,display_name`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Person])
}

// LatestSources elenca l'ultima versione di ogni fonte, senza il testo.
func LatestSources(ctx context.Context, tx pgx.Tx, id string) ([]Source, error) {
	rows, err := tx.Query(ctx, `select distinct on(s.id) s.id::text,s.version,m.display_name,s.title,s.kind,s.private,s.added,s.author_id=app_member(),'' from discovery_sources s join members m on m.id=s.author_id where discovery_id=$1 order by s.id,s.version desc`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Source])
}

// LatestRecords elenca l'ultima versione di ogni nota.
func LatestRecords(ctx context.Context, tx pgx.Tx, id string) ([]Record, error) {
	rows, err := tx.Query(ctx, `select distinct on(n.id) n.id::text,n.kind,n.version,m.display_name,n.added,n.content from discovery_notes n join members m on m.id=n.author_id where discovery_id=$1 order by n.id,n.version desc`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Record])
}

// ConfiguredRepositories legge gli archivi configurati; senza configurazione l'elenco è vuoto.
func ConfiguredRepositories(ctx context.Context, tx pgx.Tx) ([]string, error) {
	var repos []string
	err := tx.QueryRow(ctx, `select coalesce((select repositories from discovery_config),'{}')`).Scan(&repos)
	return repos, err
}
