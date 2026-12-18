package discovery

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// MarkRead ricorda l'ultima revisione letta dalla persona.
func MarkRead(ctx context.Context, tx pgx.Tx, id string, rev int) error {
	_, err := tx.Exec(ctx, `insert into discovery_reads(discovery_id,rev)values($1,$2) on conflict(tenant_id,discovery_id,member_id) do update set rev=greatest(discovery_reads.rev,excluded.rev)`, id, rev)
	return err
}

// SetArchived archivia o ripristina un'area.
func SetArchived(ctx context.Context, tx pgx.Tx, id string, archived bool) error {
	_, err := tx.Exec(ctx, `update discoveries set archived=$2 where id=$1`, id, archived)
	return err
}

// RemoveMember toglie l'invito a una persona.
func RemoveMember(ctx context.Context, tx pgx.Tx, id, member string) error {
	_, err := tx.Exec(ctx, `delete from discovery_members where discovery_id=$1 and member_id=$2`, id, member)
	return err
}

// InviteMember invita una persona (non il proprietario) o ne cambia l'accesso; restituisce le righe toccate.
func InviteMember(ctx context.Context, tx pgx.Tx, id, member, access string) (int64, error) {
	tag, err := tx.Exec(ctx, `insert into discovery_members(discovery_id,member_id,access) select id,$2,$3 from discoveries where id=$1 and owner_id<>$2 on conflict(tenant_id,discovery_id,member_id) do update set access=excluded.access`, id, member, access)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// DeleteMemberSummaries scarta le sintesi di una persona quando cambia il suo accesso.
func DeleteMemberSummaries(ctx context.Context, tx pgx.Tx, id, member string) error {
	_, err := tx.Exec(ctx, `delete from discovery_summaries where discovery_id=$1 and member_id=$2`, id, member)
	return err
}

// SourceIsCurrent verifica che la versione indicata sia l'ultima, con la stessa riservatezza e un autore ammesso.
func SourceIsCurrent(ctx context.Context, tx pgx.Tx, id, source string, version int, private, admin bool) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select max(version)=$3 and bool_and(private=$4 and (author_id=app_member() or $5)) from discovery_sources where discovery_id=$1 and id=$2 having count(*)>0`, id, source, version, private, admin).Scan(&ok)
	return ok, err
}

// DuplicateSource cerca una fonte con lo stesso contenuto e la stessa riservatezza.
func DuplicateSource(ctx context.Context, tx pgx.Tx, id, digest string, private bool) (string, error) {
	var dupe string
	err := tx.QueryRow(ctx, `select id::text from discovery_sources where discovery_id=$1 and digest=$2 and private=$3 limit 1`, id, digest, private).Scan(&dupe)
	return dupe, err
}

// InsertSource aggiunge una versione della fonte; l'autore resta quello della prima versione.
func InsertSource(ctx context.Context, tx pgx.Tx, id, source string, version int, title, kind, body, digest string, private bool) error {
	_, err := tx.Exec(ctx, `insert into discovery_sources(discovery_id,id,version,author_id,title,kind,body,digest,private) values($1,$2,$3,coalesce((select author_id from discovery_sources where discovery_id=$1 and id=$2 limit 1),app_member()),$4,$5,$6,$7,$8)`, id, source, version, title, kind, body, digest, private)
	return err
}

// HasVision dice se l'area ha già una Vision.
func HasVision(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `select exists(select from discovery_notes where discovery_id=$1 and kind='vision')`, id).Scan(&exists)
	return exists, err
}

// LatestNoteState legge versione e conferma dell'ultima versione di una nota.
func LatestNoteState(ctx context.Context, tx pgx.Tx, id, note, kind string) (version int, confirmed bool, err error) {
	err = tx.QueryRow(ctx, `select version,coalesce((content->>'confirmed')::boolean,false) from discovery_notes where discovery_id=$1 and id=$2 and kind=$3 order by version desc limit 1`, id, note, kind).Scan(&version, &confirmed)
	return
}

// PublicSourceExists controlla che un riferimento «id:versione» punti a una fonte non riservata.
func PublicSourceExists(ctx context.Context, tx pgx.Tx, id, ref string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists(select from discovery_sources where discovery_id=$1 and not private and id::text||':'||version::text=$2)`, id, ref).Scan(&ok)
	return ok, err
}

// InsertNote aggiunge una versione della nota.
func InsertNote(ctx context.Context, tx pgx.Tx, id, note string, version int, kind string, content Proposal) error {
	_, err := tx.Exec(ctx, `insert into discovery_notes(discovery_id,id,version,author_id,kind,content)values($1,$2,$3,app_member(),$4,$5)`, id, note, version, kind, content)
	return err
}

// Touch alza la revisione dell'area e ne aggiorna la data di modifica.
func Touch(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `update discoveries set rev=rev+1,changed=now() where id=$1`, id)
	return err
}

// ApplicationCapabilityRef trova la capacità verificata, collegata all'applicazione, con quel titolo.
func ApplicationCapabilityRef(ctx context.Context, tx pgx.Tx, application, capability string) (string, error) {
	var ref string
	err := tx.QueryRow(ctx, `select c.id::text from elements c join ext_capability x on x.element_id=c.id join relations r on r.target_id=c.id and r.tenant_id=c.tenant_id join relation_types rt on rt.id=r.type_id and rt.tenant_id=c.tenant_id where r.source_id=$1 and c.title=$2 and rt.ea_category='capability' and not rt.archived and c.deleted_at is null and not c.is_draft order by c.id limit 1`, application, capability).Scan(&ref)
	return ref, err
}
