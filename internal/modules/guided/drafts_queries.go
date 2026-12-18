package guided

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Edit è una modifica registrata nella storia di una bozza.
type Edit struct {
	Revision int       `json:"revision"`
	Author   string    `json:"author"`
	Field    string    `json:"field"`
	Text     string    `json:"text"`
	At       time.Time `json:"at"`
}

// Person è chi partecipa alla bozza (il proprietario e i collaboratori).
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Summary è la riga dell'elenco delle bozze di chi guarda.
type Summary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Stage     string    `json:"stage"`
	Owner     string    `json:"owner"`
	At        time.Time `json:"at"`
	Published bool      `json:"published"`
	Source    string    `json:"source,omitempty"`
}

// DraftRow è la bozza com'è nel database, con il riferimento della richiesta pubblicata e il canale del portale.
type DraftRow struct {
	ID, Owner, Stage, RequestID, Published string
	Revision                               int
	Answers                                map[string]string
	PortalID, Entry                        string
}

// SetEnabled accende o spegne la guida per l'organizzazione.
func SetEnabled(ctx context.Context, tx pgx.Tx, enabled bool) error {
	_, err := tx.Exec(ctx, `insert into guided_settings(enabled) values($1) on conflict (tenant_id) do update set enabled=excluded.enabled`, enabled)
	return err
}

// IsEnabled dice se la guida è accesa.
func IsEnabled(ctx context.Context, tx pgx.Tx) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists(select from guided_settings where enabled)`).Scan(&ok)
	return ok, err
}

// Summaries elenca le ultime bozze di cui il membro è proprietario o collaboratore. Quelle di una
// richiesta non si vedono se il modulo progetti è spento.
func Summaries(ctx context.Context, tx pgx.Tx, memberID string) ([]Summary, error) {
	rows, err := tx.Query(ctx, `select d.id::text, left(coalesce(nullif(d.answers->>'title',''),d.answers->>'idea',''),110), d.stage,m.display_name,d.updated_at,d.published_id is not null,coalesce(d.request_id::text,'')
  from guided_drafts d join members m on m.id=d.owner_id
  where (d.owner_id=$1 or d.collaborators @> array[$1::uuid]) and
   (d.stage='idea' or not exists(select from tenant_modules where module='projects' and not enabled))
  order by d.updated_at desc limit 100`, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Summary])
}

// ReadDraft legge una bozza visibile al membro (o a chi vede tutto); con lock la blocca per la modifica.
// Se non c'è o non è visibile torna pgx.ErrNoRows.
func ReadDraft(ctx context.Context, tx pgx.Tx, id, memberID string, seeAll, lock bool) (*DraftRow, error) {
	d := &DraftRow{}
	q := `select d.id::text,d.owner_id::text,d.stage,coalesce(d.request_id::text,''),coalesce(e.ref,''),d.revision,d.answers,
  coalesce(pd.id::text,''),coalesce(pd.entry_key,'')
 from guided_drafts d left join elements e on e.id=d.published_id
 left join portal_drafts pd on pd.id=d.portal_id and pd.tenant_id=d.tenant_id
 where d.id=$1 and (d.stage='idea' or not exists(select from tenant_modules where module='projects' and not enabled)) and (d.owner_id=$2 or $2=any(d.collaborators) or $3)`
	if lock {
		q += " for update of d"
	}
	err := tx.QueryRow(ctx, q, id, memberID, seeAll).Scan(&d.ID, &d.Owner, &d.Stage, &d.RequestID, &d.Published, &d.Revision, &d.Answers, &d.PortalID, &d.Entry)
	return d, err
}

// PreviousAnswers legge le risposte della bozza da cui è stata pubblicata la richiesta; se non c'è
// torna pgx.ErrNoRows.
func PreviousAnswers(ctx context.Context, tx pgx.Tx, publishedID string) (map[string]string, error) {
	var previous map[string]string
	err := tx.QueryRow(ctx, `select answers from guided_drafts where published_id=$1 limit 1`, publishedID).Scan(&previous)
	return previous, err
}

// InsertDraft crea la bozza; se esiste già una bozza per la stessa richiesta torna pgx.ErrNoRows.
func InsertDraft(ctx context.Context, tx pgx.Tx, ownerID, stage, source string, answers map[string]string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `insert into guided_drafts(owner_id,stage,request_id,answers) values($1,$2,nullif($3,'')::uuid,$4) on conflict do nothing returning id::text`, ownerID, stage, source, answers).Scan(&id)
	return id, err
}

// DraftOfRequest cerca la bozza già aperta per la richiesta, se il membro la può vedere; altrimenti pgx.ErrNoRows.
func DraftOfRequest(ctx context.Context, tx pgx.Tx, request, memberID string, seeAll bool) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `select id::text from guided_drafts where request_id=$1 and (owner_id=$2 or $2=any(collaborators) or $3)`, request, memberID, seeAll).Scan(&id)
	return id, err
}

// InsertFirstEdit registra la prima revisione dell'idea.
func InsertFirstEdit(ctx context.Context, tx pgx.Tx, draftID, authorID, idea string) error {
	_, err := tx.Exec(ctx, `insert into guided_edits(draft_id,revision,author_id,field,content) values($1,1,$2,'idea',$3)`, draftID, authorID, idea)
	return err
}

// DeleteDraft cancella la bozza.
func DeleteDraft(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `delete from guided_drafts where id=$1`, id)
	return err
}

// ChangeCollaborator aggiunge (invite) o toglie un collaboratore; restituisce le righe toccate, che sono
// 0 se la persona non è invitabile (non attiva, già presente, bozza al completo) o non c'era.
func ChangeCollaborator(ctx context.Context, tx pgx.Tx, draftID, memberID string, invite bool) (int64, error) {
	cmd := `update guided_drafts set collaborators=array_remove(collaborators,$2) where id=$1 and $2=any(collaborators)`
	if invite {
		cmd = `update guided_drafts set collaborators=array_append(collaborators,$2) where id=$1 and not ($2=any(collaborators)) and cardinality(collaborators)<12 and exists(select from members where id=$2 and status='active' and member_type in ('requester','standard'))`
	}
	tag, err := tx.Exec(ctx, cmd, draftID, memberID)
	return tag.RowsAffected(), err
}

// SetPortalDraft collega la bozza a quella del portale.
func SetPortalDraft(ctx context.Context, tx pgx.Tx, id, portalID string) error {
	_, err := tx.Exec(ctx, `update guided_drafts set portal_id=$2 where id=$1`, id, portalID)
	return err
}

// SetPublished collega la bozza alla richiesta pubblicata.
func SetPublished(ctx context.Context, tx pgx.Tx, id, elementID string) error {
	_, err := tx.Exec(ctx, `update guided_drafts set published_id=$2 where id=$1`, id, elementID)
	return err
}

// SaveRevision salva la nuova revisione e le risposte.
func SaveRevision(ctx context.Context, tx pgx.Tx, id string, revision int, answers map[string]string) error {
	_, err := tx.Exec(ctx, `update guided_drafts set revision=$2,answers=$3,updated_at=now() where id=$1`, id, revision, answers)
	return err
}

// InsertEdit registra una modifica nella storia della bozza.
func InsertEdit(ctx context.Context, tx pgx.Tx, draftID string, revision int, authorID, field, text string) error {
	_, err := tx.Exec(ctx, `insert into guided_edits(draft_id,revision,author_id,field,content) values($1,$2,$3,$4,$5)`, draftID, revision, authorID, field, text)
	return err
}

// People elenca chi partecipa alla bozza: prima il proprietario, poi gli altri per nome.
func People(ctx context.Context, tx pgx.Tx, draftID string) ([]Person, error) {
	rows, err := tx.Query(ctx, `select m.id::text,m.display_name from guided_drafts d join members m on m.id=any(d.collaborators) or m.id=d.owner_id where d.id=$1 order by m.id=d.owner_id desc,m.display_name`, draftID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Person])
}

// RecentEdits elenca le ultime 25 modifiche della bozza.
func RecentEdits(ctx context.Context, tx pgx.Tx, draftID string) ([]Edit, error) {
	rows, err := tx.Query(ctx, `select e.revision,m.display_name,e.field,e.content,e.at from guided_edits e join members m on m.id=e.author_id where e.draft_id=$1 order by revision desc limit 25`, draftID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Edit])
}
