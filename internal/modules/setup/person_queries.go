// Package setup contiene le query dei modelli di avvio e della configurazione guidata di un'organizzazione.
package setup

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// SetModuleEnabled accende o spegne un modulo del tenant corrente.
func SetModuleEnabled(ctx context.Context, tx pgx.Tx, module, memberID string, enabled bool) error {
	_, err := tx.Exec(ctx, `insert into tenant_modules (tenant_id, module, enabled, updated_by) values (app_tenant(), $1, $3, $2)
			on conflict (tenant_id, module) do update set enabled = excluded.enabled, updated_by = excluded.updated_by, updated_at = now()`, module, memberID, enabled)
	return err
}

// RenameTaskType rinomina il tipo task in «Attività» (l'inglese resta «Task») solo se non è già stato
// personalizzato; restituisce quante righe ha cambiato.
func RenameTaskType(ctx context.Context, tx pgx.Tx) (int64, error) {
	tag, err := tx.Exec(ctx, `update element_types set name = 'Attività', plural_name = 'Attività',
		labels = labels || jsonb_build_object('en', jsonb_build_object('name', 'Task', 'plural', 'Tasks')), updated_at = now()
		where key = 'task' and name in ('Task', 'Attività') and (name = 'Task' or not (labels ? 'en'))`)
	return tag.RowsAffected(), err
}

// BugTypeName legge il nome del tipo bug.
func BugTypeName(ctx context.Context, tx pgx.Tx) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select name from element_types where key = 'bug'`).Scan(&name)
	return name, err
}

// IdeaTypeArchivedAt legge quando il tipo idea è stato archiviato (nil se è attivo); se il tipo non
// esiste torna pgx.ErrNoRows.
func IdeaTypeArchivedAt(ctx context.Context, tx pgx.Tx) (*string, error) {
	var archived *string
	err := tx.QueryRow(ctx, `select archived_at::text from element_types where key = 'idea'`).Scan(&archived)
	return archived, err
}

// RestoreIdeaType ripristina il tipo idea archiviato.
func RestoreIdeaType(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `update element_types set archived_at = null, updated_at = now() where key = 'idea'`)
	return err
}

// LabelIdeaEnglish dà al tipo idea le etichette inglesi se non le ha.
func LabelIdeaEnglish(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `update element_types set labels = labels || jsonb_build_object('en', jsonb_build_object('name', 'Idea', 'plural', 'Ideas'))
		where key = 'idea' and not (labels ? 'en')`)
	return err
}

// RemoveTypeFields toglie dai tipi indicati i campi indicati (per chiave); restituisce quante righe.
func RemoveTypeFields(ctx context.Context, tx pgx.Tx, typeKeys, fieldKeys []string) (int64, error) {
	tag, err := tx.Exec(ctx, `delete from type_fields tf using element_types t, field_defs f
		where tf.type_id = t.id and tf.field_id = f.id and t.key = any($1) and f.key = any($2)`, typeKeys, fieldKeys)
	return tag.RowsAffected(), err
}

// FieldName legge il nome di un campo dalla chiave.
func FieldName(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select name from field_defs where key = $1`, key).Scan(&name)
	return name, err
}

// RetiredType è un tipo di partenza che il modello può archiviare.
type RetiredType struct {
	Key, Name       string
	Archived, Empty bool
}

// RetiredTypes dice, per ogni tipo indicato, se è già archiviato e se non ha elementi.
func RetiredTypes(ctx context.Context, tx pgx.Tx, keys []string) ([]RetiredType, error) {
	rows, err := tx.Query(ctx, `select key, name, archived_at is not null,
		not exists (select 1 from elements e where e.type_id = element_types.id and e.deleted_at is null)
		from element_types where key = any($1)`, keys)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (RetiredType, error) {
		var x RetiredType
		return x, r.Scan(&x.Key, &x.Name, &x.Archived, &x.Empty)
	})
}

// ArchiveType archivia il tipo (se non lo è già).
func ArchiveType(ctx context.Context, tx pgx.Tx, key string) error {
	_, err := tx.Exec(ctx, `update element_types set archived_at = coalesce(archived_at, now()), updated_at = now() where key = $1`, key)
	return err
}

// FirstProcessKey legge la chiave del primo processo non archiviato del tipo.
func FirstProcessKey(ctx context.Context, tx pgx.Tx, typeKey string) (string, error) {
	var ref string
	err := tx.QueryRow(ctx, `select pd.key from process_definitions pd join element_types t on t.tenant_id = pd.tenant_id and t.id = pd.type_id
		where t.key = $1 and not pd.archived order by pd.priority, pd.key limit 1`, typeKey).Scan(&ref)
	return ref, err
}

// ArchiveUnusedPhases archivia le fasi del tipo che il flusso non usa più e che non hanno elementi.
func ArchiveUnusedPhases(ctx context.Context, tx pgx.Tx, typeKey string, keepNames []string) error {
	_, err := tx.Exec(ctx, `update options o set archived = true from element_types t
		where t.key = $1 and o.option_set_id = t.state_set_id and not o.archived and not (o.name = any($2))
		and not exists (select 1 from elements e where e.state_id = o.id)`, typeKey, keepNames)
	return err
}

// SpaceKeyUsed dice se la chiave è già usata da uno spazio.
func SpaceKeyUsed(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	var used bool
	err := tx.QueryRow(ctx, "select exists (select 1 from spaces where key = $1)", key).Scan(&used)
	return used, err
}

// TeamWithSpace è un team trovato per nome con il suo spazio di delivery, se ce l'ha.
type TeamWithSpace struct {
	ID       string
	SpaceID  *string
	SpaceKey *string
}

// FindTeamByName cerca un team non archiviato per nome; se non c'è torna pgx.ErrNoRows.
func FindTeamByName(ctx context.Context, tx pgx.Tx, name string) (TeamWithSpace, error) {
	var t TeamWithSpace
	err := tx.QueryRow(ctx, `select t.id, t.space_id, s.key from org_units t left join spaces s on s.tenant_id = t.tenant_id and s.id = t.space_id
		where t.kind = 'team' and lower(t.name) = lower($1) and not t.archived`, name).Scan(&t.ID, &t.SpaceID, &t.SpaceKey)
	return t, err
}

// AddTeamMember aggiunge un membro al team, se non c'è già.
func AddTeamMember(ctx context.Context, tx pgx.Tx, teamID, memberID string) error {
	_, err := tx.Exec(ctx, `insert into unit_members (tenant_id, unit_id, member_id) values (app_tenant(), $1, $2) on conflict do nothing`, teamID, memberID)
	return err
}

// AddSpaceTypes abilita nello spazio i tipi indicati (per chiave).
func AddSpaceTypes(ctx context.Context, tx pgx.Tx, spaceID string, typeKeys []string) error {
	_, err := tx.Exec(ctx, `insert into space_types (tenant_id, space_id, type_id)
		select app_tenant(), $1, id from element_types where key = any($2) on conflict do nothing`, spaceID, typeKeys)
	return err
}

// UpsertBoardView crea (o aggiorna per chiave di sistema) la vista board dello spazio.
func UpsertBoardView(ctx context.Context, tx pgx.Tx, viewID, name string, settings []byte, spaceID, systemKey string) error {
	_, err := tx.Exec(ctx, `insert into views (tenant_id, id, name, kind, settings, space_id, shared, system_key)
		values (app_tenant(), $1, $2, 'board', $3, $4, true, $5)
		on conflict (tenant_id, system_key) where system_key is not null do update set settings = excluded.settings, updated_at = now()`,
		viewID, name, settings, spaceID, systemKey)
	return err
}
