package setup

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// StarterCatalog è un catalogo di norme di partenza con lo stato della verifica dei testi.
type StarterCatalog struct {
	Key        string     `json:"key"`
	Name       string     `json:"name"`
	Starter    string     `json:"starter"`
	Unverified bool       `json:"unverified"`
	VerifiedAt *time.Time `json:"verified_at"`
	VerifiedBy *string    `json:"verified_by"`
	// Model: il modello che ha portato il catalogo, se il registro lo dice; vuoto = non si sa.
	Model string `json:"model"`
}

// AppliedModel è un modello applicato, con chi e quando.
type AppliedModel struct {
	Key       string    `json:"key"`
	AppliedAt time.Time `json:"applied_at"`
	AppliedBy *string   `json:"applied_by"`
}

// ProcessBaselineVersion è l'ultima versione pubblicata creata insieme alla prima del processo, cioè il
// pacchetto di partenza con le integrazioni dei moduli già dentro; 0 se non c'è una versione di riferimento.
func ProcessBaselineVersion(ctx context.Context, tx pgx.Tx, processKey string) (int, error) {
	var n *int
	err := tx.QueryRow(ctx, `select max(v.number) from process_versions v join process_definitions d on d.id = v.process_id
		where d.key = $1 and v.status <> 'draft'
		  and v.created_at = (select min(x.created_at) from process_versions x where x.process_id = d.id)`, processKey).Scan(&n)
	if err != nil || n == nil {
		return 0, err
	}
	return *n, nil
}

// AppliedModels elenca i modelli applicati in ordine di data.
func AppliedModels(ctx context.Context, tx pgx.Tx) ([]AppliedModel, error) {
	rows, err := tx.Query(ctx, `select a.key, a.applied_at, m.display_name from setup_applied_models a
		left join members m on m.tenant_id = a.tenant_id and m.id = a.applied_by where a.kind = 'model' order by a.applied_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AppliedModel])
}

// RestoredProcesses dà, per chiave, quando il processo è stato riportato al pacchetto di partenza.
func RestoredProcesses(ctx context.Context, tx pgx.Tx) (map[string]time.Time, error) {
	restored := map[string]time.Time{}
	rr, err := tx.Query(ctx, `select key, restored_at from setup_applied_models where kind = 'process' and restored_at is not null`)
	if err != nil {
		return nil, err
	}
	for rr.Next() {
		var k string
		var at time.Time
		if err := rr.Scan(&k, &at); err != nil {
			rr.Close()
			return nil, err
		}
		restored[k] = at
	}
	rr.Close()
	return restored, nil
}

// ProcessModels dà, per chiave di processo, il modello che l'ha portato; le righe di ripristino e di
// verifica non dicono da dove viene il processo.
func ProcessModels(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	carried := map[string]string{}
	pr, err := tx.Query(ctx, `select key, model from setup_applied_models where kind = 'process' and model not in ('restore', 'check')`)
	if err != nil {
		return nil, err
	}
	for pr.Next() {
		var k, m string
		if err := pr.Scan(&k, &m); err != nil {
			pr.Close()
			return nil, err
		}
		carried[k] = m
	}
	pr.Close()
	return carried, nil
}

// StarterCatalogs elenca i cataloghi di norme di partenza del tenant con lo stato della verifica.
func StarterCatalogs(ctx context.Context, tx pgx.Tx) ([]StarterCatalog, error) {
	crows, err := tx.Query(ctx, `select f.key, f.name, f.starter, (a.verified_at is null), a.verified_at, vm.display_name,
		       case when a.model in ('check', 'restore') then '' else coalesce(a.model, '') end
		from frameworks f
		left join setup_applied_models a on a.kind = 'catalog' and a.key = f.key
		left join members vm on vm.tenant_id = a.tenant_id and vm.id = a.verified_by
		where f.owner_tenant_id = app_tenant() and f.starter is not null order by f.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(crows, pgx.RowToStructByPos[StarterCatalog])
}

// AppliedBody cerca l'organo portato da un modello: la chiave, il nome in uso (o la chiave se l'organo
// non c'è più) e il modello; torna pgx.ErrNoRows se il modello non l'ha portato.
func AppliedBody(ctx context.Context, tx pgx.Tx, bodyKey string, names []string, model string) (key, name, from string, err error) {
	err = tx.QueryRow(ctx, `select a.key, coalesce((select g.name from governance_bodies g where g.name = any($2) limit 1), a.key), a.model
				from setup_applied_models a where a.kind = 'body' and a.key = $1 and a.model = $3`, bodyKey, names, model).Scan(&key, &name, &from)
	return key, name, from, err
}

// RecordProcessRestore registra che il processo è stato riportato al pacchetto di partenza.
func RecordProcessRestore(ctx context.Context, tx pgx.Tx, processKey, memberID string) error {
	_, err := tx.Exec(ctx, `insert into setup_applied_models (tenant_id, model, kind, key, applied_by, restored_by, restored_at)
			values (app_tenant(), 'restore', 'process', $1, $2, $2, now())
			on conflict (tenant_id, kind, key) do update set restored_by = excluded.restored_by, restored_at = now()`, processKey, memberID)
	return err
}

// StarterFrameworkExists dice se il tenant ha il catalogo di partenza con quella chiave.
func StarterFrameworkExists(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from frameworks where owner_tenant_id = app_tenant() and key = $1 and starter is not null)`, key).Scan(&ok)
	return ok, err
}

// RecordCatalogVerified registra che una persona ha verificato i testi del catalogo.
func RecordCatalogVerified(ctx context.Context, tx pgx.Tx, catalogKey, memberID string) error {
	_, err := tx.Exec(ctx, `insert into setup_applied_models (tenant_id, model, kind, key, applied_by, unverified, verified_by, verified_at)
			values (app_tenant(), 'check', 'catalog', $1, $2, false, $2, now())
			on conflict (tenant_id, kind, key) do update set unverified = false, verified_by = excluded.verified_by, verified_at = now()`, catalogKey, memberID)
	return err
}

// AppliedModelKeysByDate elenca le chiavi dei modelli applicati in ordine di applicazione.
func AppliedModelKeysByDate(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `select key from setup_applied_models where kind = 'model' order by applied_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// BodyModels dà, per chiave dell'organo, il modello che l'ha portato.
func BodyModels(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := tx.Query(ctx, `select key, model from setup_applied_models where kind = 'body'`)
	if err != nil {
		return nil, err
	}
	byKey := map[string]string{}
	for rows.Next() {
		var k, m string
		if err := rows.Scan(&k, &m); err != nil {
			rows.Close()
			return nil, err
		}
		byKey[k] = m
	}
	rows.Close()
	return byKey, rows.Err()
}
