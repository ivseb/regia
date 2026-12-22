package setup

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/setup/internal/setupsql"
)

// FirstBodyNamed cerca un organo di governo con uno dei nomi indicati; torna pgx.ErrNoRows se non c'è.
func FirstBodyNamed(ctx context.Context, tx pgx.Tx, names []string) (string, error) {
	return setupsql.New(tx).FirstBodyNamed(ctx, names)
}

// FirstBodyOfKind cerca il primo organo non archiviato del tipo (per nome); torna pgx.ErrNoRows se non c'è.
func FirstBodyOfKind(ctx context.Context, tx pgx.Tx, kind string) (string, error) {
	return setupsql.New(tx).FirstBodyOfKind(ctx, kind)
}

// TypeNames aggiunge a into i tipi di elemento (chiave → nome).
func TypeNames(ctx context.Context, tx pgx.Tx, into map[string]string) error {
	rows, err := setupsql.New(tx).TypeNames(ctx)
	for _, r := range rows {
		into[r.Key] = r.Name
	}
	return err
}

// ProcessNames aggiunge a into i processi (chiave → nome).
func ProcessNames(ctx context.Context, tx pgx.Tx, into map[string]string) error {
	rows, err := setupsql.New(tx).ProcessNames(ctx)
	for _, r := range rows {
		into[r.Key] = r.Name
	}
	return err
}

// BodyNames aggiunge a into i nomi di tutti gli organi di governo.
func BodyNames(ctx context.Context, tx pgx.Tx, into map[string]string) error {
	rows, err := setupsql.New(tx).BodyNames(ctx)
	for _, r := range rows {
		into[r.Name] = r.Label
	}
	return err
}

// BodyNamesByKind aggiunge a into, per ogni tipo di organo, il nome del primo non archiviato in ordine alfabetico.
func BodyNamesByKind(ctx context.Context, tx pgx.Tx, into map[string]string) error {
	rows, err := setupsql.New(tx).BodyNamesByKind(ctx)
	for _, r := range rows {
		into[r.Kind] = r.Name
	}
	return err
}

// FrameworkNames aggiunge a into i cataloghi di norme del tenant (chiave → nome).
func FrameworkNames(ctx context.Context, tx pgx.Tx, into map[string]string) error {
	rows, err := setupsql.New(tx).FrameworkNames(ctx)
	for _, r := range rows {
		into[r.Key] = r.Name
	}
	return err
}

// FrameworkExists dice se il tenant ha già il catalogo di norme con quella chiave.
func FrameworkExists(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	return setupsql.New(tx).FrameworkExists(ctx, key)
}

// RenameProjectComplianceReview toglie DORA dal nome del parere di conformità del progetto.
func RenameProjectComplianceReview(ctx context.Context, tx pgx.Tx) error {
	return setupsql.New(tx).RenameProjectComplianceReview(ctx)
}

// InsertBody crea un organo di governo con il suo presidente.
func InsertBody(ctx context.Context, tx pgx.Tx, id, name, kind, chairID string) error {
	return setupsql.New(tx).InsertBody(ctx, setupsql.InsertBodyParams{ID: id, Name: name, Kind: kind, ChairID: chairID})
}

// AddBodyMember aggiunge un membro all'organo.
func AddBodyMember(ctx context.Context, tx pgx.Tx, bodyID, memberID string) error {
	return setupsql.New(tx).AddBodyMember(ctx, setupsql.AddBodyMemberParams{BodyID: bodyID, MemberID: memberID})
}

// MakeBodyBookable rende l'organo prenotabile in agenda.
func MakeBodyBookable(ctx context.Context, tx pgx.Tx, id string) error {
	return setupsql.New(tx).MakeBodyBookable(ctx, id)
}

// EnableModule accende un modulo del tenant corrente.
func EnableModule(ctx context.Context, tx pgx.Tx, module, memberID string) error {
	return setupsql.New(tx).EnableModule(ctx, setupsql.EnableModuleParams{Module: module, MemberID: memberID})
}

// ReviewTypeName legge il nome di un tipo di valutazione; ok è falso se non c'è.
func ReviewTypeName(ctx context.Context, tx pgx.Tx, key string) (name string, ok bool) {
	name, err := setupsql.New(tx).ReviewTypeName(ctx, key)
	return name, err == nil
}

// ProcessName legge il nome di un processo; ok è falso se non c'è.
func ProcessName(ctx context.Context, tx pgx.Tx, key string) (name string, ok bool) {
	name, err := setupsql.New(tx).ProcessName(ctx, key)
	return name, err == nil
}

// AppliedModelKeys elenca le chiavi dei modelli applicati.
func AppliedModelKeys(ctx context.Context, tx pgx.Tx) ([]string, error) {
	return setupsql.New(tx).AppliedModelKeys(ctx)
}

// ModelApplied dice se il modello è stato applicato.
func ModelApplied(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	return setupsql.New(tx).ModelApplied(ctx, key)
}

// RecordApplied registra che un modello (o un suo oggetto) è stato applicato; by è nil per le azioni di sistema.
func RecordApplied(ctx context.Context, tx pgx.Tx, model, kind, key string, by *string, unverified bool) error {
	return setupsql.New(tx).RecordApplied(ctx, setupsql.RecordAppliedParams{Model: model, Kind: kind, Key: key, AppliedBy: by, Unverified: unverified})
}
