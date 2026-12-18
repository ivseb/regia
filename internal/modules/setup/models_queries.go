package setup

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// FirstBodyNamed cerca un organo di governo con uno dei nomi indicati; torna pgx.ErrNoRows se non c'è.
func FirstBodyNamed(ctx context.Context, tx pgx.Tx, names []string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select name from governance_bodies where name = any($1) limit 1`, names).Scan(&name)
	return name, err
}

// FirstBodyOfKind cerca il primo organo non archiviato del tipo (per nome); torna pgx.ErrNoRows se non c'è.
func FirstBodyOfKind(ctx context.Context, tx pgx.Tx, kind string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select name from governance_bodies where kind = $1 and not archived order by lower(name) limit 1`, kind).Scan(&name)
	return name, err
}

// keyNames legge coppie chiave → nome da una query a due colonne.
func keyNames(ctx context.Context, tx pgx.Tx, sql string, into map[string]string) error {
	rows, err := tx.Query(ctx, sql)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k, n string
		if err := rows.Scan(&k, &n); err != nil {
			return err
		}
		into[k] = n
	}
	return rows.Err()
}

// TypeNames aggiunge a into i tipi di elemento (chiave → nome).
func TypeNames(ctx context.Context, tx pgx.Tx, into map[string]string) error {
	return keyNames(ctx, tx, `select key, name from element_types`, into)
}

// ProcessNames aggiunge a into i processi (chiave → nome).
func ProcessNames(ctx context.Context, tx pgx.Tx, into map[string]string) error {
	return keyNames(ctx, tx, `select key, name from process_definitions`, into)
}

// BodyNames aggiunge a into i nomi di tutti gli organi di governo.
func BodyNames(ctx context.Context, tx pgx.Tx, into map[string]string) error {
	return keyNames(ctx, tx, `select name, name from governance_bodies`, into)
}

// BodyNamesByKind aggiunge a into, per ogni tipo di organo, il nome del primo non archiviato in ordine alfabetico.
func BodyNamesByKind(ctx context.Context, tx pgx.Tx, into map[string]string) error {
	return keyNames(ctx, tx, `select kind, name from governance_bodies where not archived order by lower(name) desc`, into)
}

// FrameworkNames aggiunge a into i cataloghi di norme del tenant (chiave → nome).
func FrameworkNames(ctx context.Context, tx pgx.Tx, into map[string]string) error {
	return keyNames(ctx, tx, `select key, name from frameworks where owner_tenant_id = app_tenant()`, into)
}

// FrameworkExists dice se il tenant ha già il catalogo di norme con quella chiave.
func FrameworkExists(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `select exists (select 1 from frameworks where owner_tenant_id = app_tenant() and key = $1)`, key).Scan(&exists)
	return exists, err
}

// RenameProjectComplianceReview toglie DORA dal nome del parere di conformità del progetto.
func RenameProjectComplianceReview(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `update review_types set name = 'Parere di conformità del progetto'
			where key = 'project_compliance_opinion' and name = 'Parere compliance e DORA del progetto'`)
	return err
}

// InsertBody crea un organo di governo con il suo presidente.
func InsertBody(ctx context.Context, tx pgx.Tx, id, name, kind, chairID string) error {
	_, err := tx.Exec(ctx, `insert into governance_bodies (tenant_id, id, name, kind, chair_id) values (app_tenant(), $1, $2, $3, $4)`, id, name, kind, chairID)
	return err
}

// AddBodyMember aggiunge un membro all'organo.
func AddBodyMember(ctx context.Context, tx pgx.Tx, bodyID, memberID string) error {
	_, err := tx.Exec(ctx, `insert into governance_body_members (tenant_id, body_id, member_id) values (app_tenant(), $1, $2)`, bodyID, memberID)
	return err
}

// MakeBodyBookable rende l'organo prenotabile in agenda.
func MakeBodyBookable(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `update governance_bodies set bookable = true where id = $1`, id)
	return err
}

// EnableModule accende un modulo del tenant corrente.
func EnableModule(ctx context.Context, tx pgx.Tx, module, memberID string) error {
	_, err := tx.Exec(ctx, `insert into tenant_modules (tenant_id, module, enabled, updated_by) values (app_tenant(), $1, true, $2)
			on conflict (tenant_id, module) do update set enabled = true, updated_by = excluded.updated_by, updated_at = now()`, module, memberID)
	return err
}

// ReviewTypeName legge il nome di un tipo di valutazione; ok è falso se non c'è.
func ReviewTypeName(ctx context.Context, tx pgx.Tx, key string) (name string, ok bool) {
	return name, tx.QueryRow(ctx, "select name from review_types where key = $1", key).Scan(&name) == nil
}

// ProcessName legge il nome di un processo; ok è falso se non c'è.
func ProcessName(ctx context.Context, tx pgx.Tx, key string) (name string, ok bool) {
	return name, tx.QueryRow(ctx, "select name from process_definitions where key = $1", key).Scan(&name) == nil
}

// AppliedModelKeys elenca le chiavi dei modelli applicati.
func AppliedModelKeys(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `select key from setup_applied_models where kind = 'model'`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// ModelApplied dice se il modello è stato applicato.
func ModelApplied(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	var applied bool
	err := tx.QueryRow(ctx, `select exists (select 1 from setup_applied_models where kind = 'model' and key = $1)`, key).Scan(&applied)
	return applied, err
}

// RecordApplied registra che un modello (o un suo oggetto) è stato applicato; by è nil per le azioni di sistema.
func RecordApplied(ctx context.Context, tx pgx.Tx, model, kind, key string, by any, unverified bool) error {
	_, err := tx.Exec(ctx, `insert into setup_applied_models (tenant_id, model, kind, key, applied_by, unverified)
			values (app_tenant(), $1, $2, $3, $4, $5)
			on conflict (tenant_id, kind, key) do update set applied_by = excluded.applied_by, applied_at = now()`, model, kind, key, by, unverified)
	return err
}
