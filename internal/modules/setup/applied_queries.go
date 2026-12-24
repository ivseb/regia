package setup

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/setup/internal/setupsql"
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

// ProcessBaselineVersion è l'ultima versione pubblicata creata insieme alla prima del processo o insieme a un
// modello applicato, cioè il pacchetto di partenza con le integrazioni dei moduli e della scelta iniziale già
// dentro; 0 se non c'è una versione di riferimento.
func ProcessBaselineVersion(ctx context.Context, tx pgx.Tx, processKey string) (int, error) {
	n, err := setupsql.New(tx).ProcessBaselineVersion(ctx, processKey)
	if err != nil || n == nil {
		return 0, err
	}
	return int(*n), nil
}

// AppliedModels elenca i modelli applicati in ordine di data.
func AppliedModels(ctx context.Context, tx pgx.Tx) ([]AppliedModel, error) {
	rows, err := setupsql.New(tx).AppliedModels(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AppliedModel, len(rows))
	for i, r := range rows {
		out[i] = AppliedModel{Key: r.Key, AppliedAt: r.AppliedAt, AppliedBy: r.DisplayName}
	}
	return out, nil
}

// RestoredProcesses dà, per chiave, quando il processo è stato riportato al pacchetto di partenza.
func RestoredProcesses(ctx context.Context, tx pgx.Tx) (map[string]time.Time, error) {
	rows, err := setupsql.New(tx).RestoredProcesses(ctx)
	if err != nil {
		return nil, err
	}
	restored := map[string]time.Time{}
	for _, r := range rows {
		// La query esclude le righe senza data di ripristino.
		restored[r.Key] = *r.RestoredAt
	}
	return restored, nil
}

// ProcessModels dà, per chiave di processo, il modello che l'ha portato; le righe di ripristino e di
// verifica non dicono da dove viene il processo.
func ProcessModels(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := setupsql.New(tx).ProcessModels(ctx)
	if err != nil {
		return nil, err
	}
	carried := map[string]string{}
	for _, r := range rows {
		carried[r.Key] = r.Model
	}
	return carried, nil
}

// StarterCatalogs elenca i cataloghi di norme di partenza del tenant con lo stato della verifica.
func StarterCatalogs(ctx context.Context, tx pgx.Tx) ([]StarterCatalog, error) {
	rows, err := setupsql.New(tx).StarterCatalogs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]StarterCatalog, len(rows))
	for i, r := range rows {
		out[i] = StarterCatalog(r)
	}
	return out, nil
}

// AppliedBody cerca l'organo portato da un modello: la chiave, il nome in uso (o la chiave se l'organo
// non c'è più) e il modello; torna pgx.ErrNoRows se il modello non l'ha portato.
func AppliedBody(ctx context.Context, tx pgx.Tx, bodyKey string, names []string, model string) (key, name, from string, err error) {
	r, err := setupsql.New(tx).AppliedBody(ctx, setupsql.AppliedBodyParams{BodyKey: bodyKey, Names: names, Model: model})
	return r.Key, r.Name, r.Model, err
}

// RecordProcessRestore registra che il processo è stato riportato al pacchetto di partenza.
func RecordProcessRestore(ctx context.Context, tx pgx.Tx, processKey, memberID string) error {
	return setupsql.New(tx).RecordProcessRestore(ctx, setupsql.RecordProcessRestoreParams{ProcessKey: processKey, MemberID: memberID})
}

// StarterFrameworkExists dice se il tenant ha il catalogo di partenza con quella chiave.
func StarterFrameworkExists(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	return setupsql.New(tx).StarterFrameworkExists(ctx, key)
}

// RecordCatalogVerified registra che una persona ha verificato i testi del catalogo.
func RecordCatalogVerified(ctx context.Context, tx pgx.Tx, catalogKey, memberID string) error {
	return setupsql.New(tx).RecordCatalogVerified(ctx, setupsql.RecordCatalogVerifiedParams{CatalogKey: catalogKey, MemberID: memberID})
}

// AppliedModelKeysByDate elenca le chiavi dei modelli applicati in ordine di applicazione.
func AppliedModelKeysByDate(ctx context.Context, tx pgx.Tx) ([]string, error) {
	return setupsql.New(tx).AppliedModelKeysByDate(ctx)
}

// BodyModels dà, per chiave dell'organo, il modello che l'ha portato.
func BodyModels(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := setupsql.New(tx).BodyModels(ctx)
	if err != nil {
		return nil, err
	}
	byKey := map[string]string{}
	for _, r := range rows {
		byKey[r.Key] = r.Model
	}
	return byKey, nil
}
